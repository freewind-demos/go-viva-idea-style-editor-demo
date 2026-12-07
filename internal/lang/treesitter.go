package lang

import (
	"fmt"
	"strings"
	"sync"
	"unsafe"

	"go-viva-idea-style-editor-demo/internal/keymap"

	ts "github.com/tree-sitter/go-tree-sitter"
	tsGo "github.com/tree-sitter/tree-sitter-go/bindings/go"
	tsJSON "github.com/tree-sitter/tree-sitter-json/bindings/go"
	tsPython "github.com/tree-sitter/tree-sitter-python/bindings/go"
	tsTS "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

// tsCacheEntry 缓存最近一次 Tree-sitter 解析产出的非代码区间与大纲条目，避免重复 Cgo 解析。
type tsCacheEntry struct {
	// langID 为缓存条目所属语言。
	langID LanguageID
	// text 为缓存对应的源码快照。
	text string
	// nonCode 为提取出的注释、字符串与正则字节区间。
	nonCode []TextRange
	// outline 为提取出的结构大纲条目。
	outline []OutlineItem
}

var (
	// tsCacheMu 保护 tsCache 的并发读写。
	tsCacheMu sync.Mutex
	// tsCache 保存最近解析过的几门语言缓存结果。
	tsCache = make(map[LanguageID]tsCacheEntry)
)

// parseWithTreeSitter 使用指定语言的原生 Tree-sitter 语法解析源码并执行回调，确保 C 内存及时释放。
func parseWithTreeSitter(langPtr unsafe.Pointer, text string, fn func(root *ts.Node)) {
	// 空文本或空语法指针时直接返回。
	if langPtr == nil || len(text) == 0 {
		return
	}
	// 创建解析器并在结束时释放底层 C 对象。
	parser := ts.NewParser()
	defer parser.Close()
	// 绑定目标语言的语法定义。
	language := ts.NewLanguage(langPtr)
	if err := parser.SetLanguage(language); err != nil {
		return
	}
	// 解析 UTF-8 源码字节流得到语法树，结束后立即释放树内存。
	tree := parser.Parse([]byte(text), nil)
	if tree == nil {
		return
	}
	defer tree.Close()
	// 获取根节点并交由调用方遍历。
	root := tree.RootNode()
	if root != nil {
		fn(root)
	}
}

// collectTSASTScopes 通用的 Tree-sitter 语法树选区扩展候选区间收集器。
func collectTSASTScopes(langPtr unsafe.Pointer, text string, sel TextRange) []TextRange {
	// 存放所有候选覆盖区间，由上层编辑器选取严格大于当前选区的最小区间。
	var scopes []TextRange
	parseWithTreeSitter(langPtr, text, func(root *ts.Node) {
		// 夹紧选区边界防止越界。
		start := max(0, min(sel.Start, len(text)))
		end := max(start, min(sel.End, len(text)))
		// 查询覆盖当前选区的最深语法树节点；折叠光标时向上探测一个有效节点。
		node := root.DescendantForByteRange(uint(start), uint(end))
		if node == nil {
			return
		}
		// 沿着 Parent 指针一路向上收集父节点区间与去定界符内部区间。
		for cur := node; cur != nil; cur = cur.Parent() {
			s := int(cur.StartByte())
			e := int(cur.EndByte())
			if e <= s {
				continue
			}
			// 跳过单字符匿名标点叶节点（例如孤立的 {、}、(、)、[、]），避免其抢占 {} 内部或 AST 块。
			if !cur.IsNamed() && e-s == 1 {
				continue
			}
			scopes = append(scopes, TextRange{Start: s, End: e})
			// 若节点两侧带有成对定界符（如 {...}、(...)、[...]、"..."），追加内部内容区间。
			if e-s >= 2 {
				openCh := text[s]
				closeCh := text[e-1]
				if (openCh == '{' && closeCh == '}') ||
					(openCh == '(' && closeCh == ')') ||
					(openCh == '[' && closeCh == ']') ||
					(openCh == '"' && closeCh == '"') ||
					(openCh == '\'' && closeCh == '\'') ||
					(openCh == '`' && closeCh == '`') {
					scopes = append(scopes, TextRange{Start: s + 1, End: e - 1})
				}
			}
		}
	})
	return scopes
}

// isNonCodeKind 判断语法节点类型是否属于注释、字符串或正则字面量。
func isNonCodeKind(kind string) bool {
	// 覆盖 Go、TypeScript、Python、JSON 的注释与字符串节点名称。
	switch kind {
	case "comment",
		"line_comment",
		"block_comment",
		"interpreted_string_literal",
		"raw_string_literal",
		"rune_literal",
		"string",
		"string_literal",
		"template_string",
		"regex":
		return true
	default:
		return false
	}
}

// walkNonCodeNodes 递归遍历语法树并收集所有非代码字节区间。
func walkNonCodeNodes(node *ts.Node, out *[]TextRange) {
	// 命中非代码节点时直接记录其字节范围，不再深入子节点。
	if node == nil {
		return
	}
	if isNonCodeKind(node.Kind()) {
		s := int(node.StartByte())
		e := int(node.EndByte())
		if e > s {
			*out = append(*out, TextRange{Start: s, End: e})
		}
		return
	}
	// 递归检查全部子节点。
	count := node.ChildCount()
	for i := uint(0); i < count; i++ {
		walkNonCodeNodes(node.Child(i), out)
	}
}

// cachedTSAnalysis 读取或计算并缓存某门语言的非代码区间与大纲条目。
func cachedTSAnalysis(langID LanguageID, langPtr unsafe.Pointer, text string, extract func(*ts.Node, string) []OutlineItem) ([]TextRange, []OutlineItem) {
	// 先查缓存是否命中同一文本。
	tsCacheMu.Lock()
	if entry, ok := tsCache[langID]; ok && entry.text == text {
		tsCacheMu.Unlock()
		return entry.nonCode, entry.outline
	}
	tsCacheMu.Unlock()

	// 未命中时解析语法树并同时提取非代码区间与大纲条目。
	var nonCode []TextRange
	var outline []OutlineItem
	parseWithTreeSitter(langPtr, text, func(root *ts.Node) {
		walkNonCodeNodes(root, &nonCode)
		if extract != nil {
			outline = extract(root, text)
		}
	})

	// 写入缓存并返回切片副本。
	tsCacheMu.Lock()
	tsCache[langID] = tsCacheEntry{
		langID:  langID,
		text:    text,
		nonCode: nonCode,
		outline: outline,
	}
	tsCacheMu.Unlock()
	return nonCode, outline
}

// nodeText 返回节点在源码中的 UTF-8 子串。
func nodeText(node *ts.Node, text string) string {
	// 安全边界裁剪，防止异常语法树越界。
	if node == nil {
		return ""
	}
	s := max(0, min(int(node.StartByte()), len(text)))
	e := max(s, min(int(node.EndByte()), len(text)))
	return text[s:e]
}

// --- Go 语言分析器 ---

// buildGoAnalyzer 构造 Go 语言 Tree-sitter AST + go/format 分析器。
func buildGoAnalyzer() *Analyzer {
	// 返回配置了 Go 语法指针、注释前缀与全部 4 项能力的分析器。
	return &Analyzer{
		ID:            LangGo,
		Title:         "Go",
		CommentPrefix: "//",
		Capabilities:  keymap.Capabilities{Comment: true, Outline: true, AST: true, Format: true},
		SampleCode:    goSampleCode,
		ExtractOutline: func(text string) []OutlineItem {
			_, items := cachedTSAnalysis(LangGo, tsGo.Language(), text, extractGoOutline)
			return items
		},
		ASTScopes: func(text string, sel TextRange) []TextRange {
			return collectTSASTScopes(tsGo.Language(), text, sel)
		},
		NonCodeRanges: func(text string) []TextRange {
			nonCode, _ := cachedTSAnalysis(LangGo, tsGo.Language(), text, extractGoOutline)
			return nonCode
		},
		FormatDocument: formatGoDocument,
	}
}

// extractGoOutline 从 Go 语法树提取结构体、接口、函数、方法与顶层变量/常量大纲。
func extractGoOutline(root *ts.Node, text string) []OutlineItem {
	// 存放按源码出现顺序收集的大纲条目。
	var items []OutlineItem
	var walk func(n *ts.Node, depth int)
	walk = func(n *ts.Node, depth int) {
		if n == nil {
			return
		}
		kind := n.Kind()
		switch kind {
		case "type_spec":
			// 区分 struct、interface 与其他类型定义。
			nameNode := n.ChildByFieldName("name")
			typeNode := n.ChildByFieldName("type")
			name := nodeText(nameNode, text)
			if name != "" {
				itemKind := KindStruct
				if typeNode != nil && typeNode.Kind() == "interface_type" {
					itemKind = KindInterface
				}
				off := int(n.StartByte())
				items = append(items, OutlineItem{
					ID:     fmt.Sprintf("go:%d:%s", off, name),
					Name:   name,
					Kind:   itemKind,
					Depth:  depth,
					Offset: off,
					Line:   lineOfByte(text, off),
				})
				// 深入提取结构体字段或接口方法签名。
				if typeNode != nil {
					walk(typeNode, depth+1)
				}
				return
			}
		case "field_declaration":
			// 提取结构体字段名作为子级大纲条目。
			nameNode := n.ChildByFieldName("name")
			name := nodeText(nameNode, text)
			if name != "" {
				off := int(n.StartByte())
				items = append(items, OutlineItem{
					ID:     fmt.Sprintf("go-field:%d:%s", off, name),
					Name:   name,
					Kind:   KindProperty,
					Depth:  depth,
					Offset: off,
					Line:   lineOfByte(text, off),
				})
			}
			return
		case "method_elem":
			// 提取接口内嵌的方法签名名称。
			nameNode := n.ChildByFieldName("name")
			name := nodeText(nameNode, text)
			if name != "" {
				off := int(n.StartByte())
				items = append(items, OutlineItem{
					ID:     fmt.Sprintf("go-iface-m:%d:%s", off, name),
					Name:   name + "()",
					Kind:   KindMethod,
					Depth:  depth,
					Offset: off,
					Line:   lineOfByte(text, off),
				})
			}
			return
		case "function_declaration":
			// 提取包级函数定义。
			nameNode := n.ChildByFieldName("name")
			name := nodeText(nameNode, text)
			if name != "" {
				off := int(n.StartByte())
				items = append(items, OutlineItem{
					ID:     fmt.Sprintf("go-fn:%d:%s", off, name),
					Name:   name + "()",
					Kind:   KindFunction,
					Depth:  depth,
					Offset: off,
					Line:   lineOfByte(text, off),
				})
			}
			return
		case "method_declaration":
			// 提取带接收者的方法定义。
			nameNode := n.ChildByFieldName("name")
			recvNode := n.ChildByFieldName("receiver")
			name := nodeText(nameNode, text)
			if name != "" {
				label := name + "()"
				if recvNode != nil {
					recv := strings.TrimSpace(nodeText(recvNode, text))
					if recv != "" {
						label = recv + "." + label
					}
				}
				off := int(n.StartByte())
				items = append(items, OutlineItem{
					ID:     fmt.Sprintf("go-m:%d:%s", off, name),
					Name:   label,
					Kind:   KindMethod,
					Depth:  depth,
					Offset: off,
					Line:   lineOfByte(text, off),
				})
			}
			return
		case "const_spec", "var_spec":
			// 仅在顶层提取包级常量与变量声明。
			if depth == 0 {
				nameNode := n.ChildByFieldName("name")
				name := nodeText(nameNode, text)
				if name != "" {
					off := int(n.StartByte())
					items = append(items, OutlineItem{
						ID:     fmt.Sprintf("go-var:%d:%s", off, name),
						Name:   name,
						Kind:   KindVariable,
						Depth:  depth,
						Offset: off,
						Line:   lineOfByte(text, off),
					})
				}
			}
			return
		}
		// 向下遍历其余命名子节点。
		count := n.NamedChildCount()
		for i := uint(0); i < count; i++ {
			walk(n.NamedChild(i), depth)
		}
	}
	walk(root, 0)
	return items
}

// --- TypeScript 语言分析器 ---

// buildTypeScriptAnalyzer 构造 TypeScript 语言 Tree-sitter 分析器。
func buildTypeScriptAnalyzer() *Analyzer {
	// 返回具备完整 AST、大纲、注释与格式化能力的 TypeScript 分析器。
	return &Analyzer{
		ID:            LangTypeScript,
		Title:         "TypeScript",
		CommentPrefix: "//",
		Capabilities:  keymap.Capabilities{Comment: true, Outline: true, AST: true, Format: true},
		SampleCode:    tsSampleCode,
		ExtractOutline: func(text string) []OutlineItem {
			_, items := cachedTSAnalysis(LangTypeScript, tsTS.LanguageTypescript(), text, extractTSOutline)
			return items
		},
		ASTScopes: func(text string, sel TextRange) []TextRange {
			return collectTSASTScopes(tsTS.LanguageTypescript(), text, sel)
		},
		NonCodeRanges: func(text string) []TextRange {
			nonCode, _ := cachedTSAnalysis(LangTypeScript, tsTS.LanguageTypescript(), text, extractTSOutline)
			return nonCode
		},
		FormatDocument: formatBraceDocument,
	}
}

// extractTSOutline 从 TypeScript 语法树提取接口、类、方法、字段与函数大纲。
func extractTSOutline(root *ts.Node, text string) []OutlineItem {
	// 收集顶层及类/接口内部的成员符号。
	var items []OutlineItem
	var walk func(n *ts.Node, depth int)
	walk = func(n *ts.Node, depth int) {
		if n == nil {
			return
		}
		switch n.Kind() {
		case "interface_declaration", "type_alias_declaration":
			// 提取接口或类型别名。
			name := nodeText(n.ChildByFieldName("name"), text)
			if name != "" {
				off := int(n.StartByte())
				items = append(items, OutlineItem{
					ID:     fmt.Sprintf("ts-if:%d:%s", off, name),
					Name:   name,
					Kind:   KindInterface,
					Depth:  depth,
					Offset: off,
					Line:   lineOfByte(text, off),
				})
				if body := n.ChildByFieldName("body"); body != nil {
					walk(body, depth+1)
				}
				return
			}
		case "class_declaration":
			// 提取类声明及其内部成员。
			name := nodeText(n.ChildByFieldName("name"), text)
			if name != "" {
				off := int(n.StartByte())
				items = append(items, OutlineItem{
					ID:     fmt.Sprintf("ts-cls:%d:%s", off, name),
					Name:   name,
					Kind:   KindClass,
					Depth:  depth,
					Offset: off,
					Line:   lineOfByte(text, off),
				})
				if body := n.ChildByFieldName("body"); body != nil {
					walk(body, depth+1)
				}
				return
			}
		case "function_declaration":
			// 提取具名函数声明。
			name := nodeText(n.ChildByFieldName("name"), text)
			if name != "" {
				off := int(n.StartByte())
				items = append(items, OutlineItem{
					ID:     fmt.Sprintf("ts-fn:%d:%s", off, name),
					Name:   name + "()",
					Kind:   KindFunction,
					Depth:  depth,
					Offset: off,
					Line:   lineOfByte(text, off),
				})
			}
			return
		case "method_definition", "method_signature":
			// 提取类方法或接口方法签名。
			name := nodeText(n.ChildByFieldName("name"), text)
			if name != "" {
				off := int(n.StartByte())
				items = append(items, OutlineItem{
					ID:     fmt.Sprintf("ts-m:%d:%s", off, name),
					Name:   name + "()",
					Kind:   KindMethod,
					Depth:  depth,
					Offset: off,
					Line:   lineOfByte(text, off),
				})
			}
			return
		case "property_signature", "public_field_definition":
			// 提取接口属性或类字段。
			name := nodeText(n.ChildByFieldName("name"), text)
			if name != "" {
				off := int(n.StartByte())
				items = append(items, OutlineItem{
					ID:     fmt.Sprintf("ts-prop:%d:%s", off, name),
					Name:   name,
					Kind:   KindProperty,
					Depth:  depth,
					Offset: off,
					Line:   lineOfByte(text, off),
				})
			}
			return
		case "variable_declarator":
			// 在顶层提取 const/let 变量或箭头函数。
			if depth == 0 {
				name := nodeText(n.ChildByFieldName("name"), text)
				val := n.ChildByFieldName("value")
				if name != "" {
					k := KindVariable
					label := name
					if val != nil && (val.Kind() == "arrow_function" || val.Kind() == "function_expression") {
						k = KindFunction
						label += "()"
					}
					off := int(n.StartByte())
					items = append(items, OutlineItem{
						ID:     fmt.Sprintf("ts-var:%d:%s", off, name),
						Name:   label,
						Kind:   k,
						Depth:  depth,
						Offset: off,
						Line:   lineOfByte(text, off),
					})
				}
			}
			return
		}
		count := n.NamedChildCount()
		for i := uint(0); i < count; i++ {
			walk(n.NamedChild(i), depth)
		}
	}
	walk(root, 0)
	return items
}

// --- Python 语言分析器 ---

// buildPythonAnalyzer 构造 Python 语言 Tree-sitter 分析器。
func buildPythonAnalyzer() *Analyzer {
	// Python 使用 # 作为单行注释前缀。
	return &Analyzer{
		ID:            LangPython,
		Title:         "Python",
		CommentPrefix: "#",
		Capabilities:  keymap.Capabilities{Comment: true, Outline: true, AST: true, Format: true},
		SampleCode:    pythonSampleCode,
		ExtractOutline: func(text string) []OutlineItem {
			_, items := cachedTSAnalysis(LangPython, tsPython.Language(), text, extractPythonOutline)
			return items
		},
		ASTScopes: func(text string, sel TextRange) []TextRange {
			return collectTSASTScopes(tsPython.Language(), text, sel)
		},
		NonCodeRanges: func(text string) []TextRange {
			nonCode, _ := cachedTSAnalysis(LangPython, tsPython.Language(), text, extractPythonOutline)
			return nonCode
		},
		FormatDocument: formatTrailingWhitespaceDocument,
	}
}

// extractPythonOutline 从 Python 语法树提取类、函数、方法与模块级变量。
func extractPythonOutline(root *ts.Node, text string) []OutlineItem {
	// 递归提取类与嵌套函数大纲。
	var items []OutlineItem
	var walk func(n *ts.Node, depth int, inClass bool)
	walk = func(n *ts.Node, depth int, inClass bool) {
		if n == nil {
			return
		}
		switch n.Kind() {
		case "class_definition":
			// 提取类定义并递增深度进入类体。
			name := nodeText(n.ChildByFieldName("name"), text)
			if name != "" {
				off := int(n.StartByte())
				items = append(items, OutlineItem{
					ID:     fmt.Sprintf("py-cls:%d:%s", off, name),
					Name:   name,
					Kind:   KindClass,
					Depth:  depth,
					Offset: off,
					Line:   lineOfByte(text, off),
				})
				if body := n.ChildByFieldName("body"); body != nil {
					walk(body, depth+1, true)
				}
				return
			}
		case "function_definition":
			// 根据是否位于类内部决定标注为 method 或 function。
			name := nodeText(n.ChildByFieldName("name"), text)
			if name != "" {
				off := int(n.StartByte())
				itemKind := KindFunction
				if inClass {
					itemKind = KindMethod
				}
				items = append(items, OutlineItem{
					ID:     fmt.Sprintf("py-fn:%d:%s", off, name),
					Name:   name + "()",
					Kind:   itemKind,
					Depth:  depth,
					Offset: off,
					Line:   lineOfByte(text, off),
				})
			}
			return
		case "assignment":
			// 仅提取顶层模块变量赋值。
			if depth == 0 {
				left := n.ChildByFieldName("left")
				if left != nil && left.Kind() == "identifier" {
					name := nodeText(left, text)
					off := int(n.StartByte())
					items = append(items, OutlineItem{
						ID:     fmt.Sprintf("py-var:%d:%s", off, name),
						Name:   name,
						Kind:   KindVariable,
						Depth:  depth,
						Offset: off,
						Line:   lineOfByte(text, off),
					})
				}
			}
			return
		}
		count := n.NamedChildCount()
		for i := uint(0); i < count; i++ {
			walk(n.NamedChild(i), depth, inClass)
		}
	}
	walk(root, 0, false)
	return items
}

// --- JSON 语言分析器 ---

// buildJSONAnalyzer 构造 JSON 语言 Tree-sitter 分析器（注意 JSON 无注释语法，自动关闭注释能力）。
func buildJSONAnalyzer() *Analyzer {
	// JSON 具备 AST、大纲与格式化能力，但 Comment 为 false，展示部分能力裁剪。
	return &Analyzer{
		ID:            LangJSON,
		Title:         "JSON",
		CommentPrefix: "",
		Capabilities:  keymap.Capabilities{Comment: false, Outline: true, AST: true, Format: true},
		SampleCode:    jsonSampleCode,
		ExtractOutline: func(text string) []OutlineItem {
			_, items := cachedTSAnalysis(LangJSON, tsJSON.Language(), text, extractJSONOutline)
			return items
		},
		ASTScopes: func(text string, sel TextRange) []TextRange {
			return collectTSASTScopes(tsJSON.Language(), text, sel)
		},
		NonCodeRanges: func(text string) []TextRange {
			nonCode, _ := cachedTSAnalysis(LangJSON, tsJSON.Language(), text, extractJSONOutline)
			return nonCode
		},
		FormatDocument: formatJSONDocument,
	}
}

// extractJSONOutline 从 JSON 语法树提取前两层对象键作为大纲。
func extractJSONOutline(root *ts.Node, text string) []OutlineItem {
	// 遍历 JSON pair 节点构造层级键大纲。
	var items []OutlineItem
	var walk func(n *ts.Node, depth int)
	walk = func(n *ts.Node, depth int) {
		if n == nil || depth > 2 {
			return
		}
		if n.Kind() == "pair" {
			keyNode := n.ChildByFieldName("key")
			valNode := n.ChildByFieldName("value")
			rawKey := nodeText(keyNode, text)
			name := strings.Trim(rawKey, "\"")
			if name != "" {
				off := int(n.StartByte())
				items = append(items, OutlineItem{
					ID:     fmt.Sprintf("json:%d:%s", off, name),
					Name:   name,
					Kind:   KindProperty,
					Depth:  depth,
					Offset: off,
					Line:   lineOfByte(text, off),
				})
				if valNode != nil {
					walk(valNode, depth+1)
				}
				return
			}
		}
		count := n.NamedChildCount()
		for i := uint(0); i < count; i++ {
			walk(n.NamedChild(i), depth)
		}
	}
	walk(root, 0)
	return items
}

// goSampleCode 为 Go 演示样本（包含中文注释、嵌套括号、方法与结构体）。
const goSampleCode = `package main

import (
	"fmt"
	"strings"
)

// KeymapMetrics 记录编辑器多光标与括号栈演示指标。
type KeymapMetrics struct {
	Label   string
	Cursors int
	Scopes  []string
}

// Summary 返回当前演示指标的格式化摘要。
func (m *KeymapMetrics) Summary() string {
	joined := strings.Join(m.Scopes, " -> ")
	// 注意括号跳转会自动跳过字符串和注释里的括号: "{ [ (ignore) ] }"
	return fmt.Sprintf("[%s] cursors=%d scopes=(%s)", m.Label, m.Cursors, joined)
}

func buildSamples(tags []string) []KeymapMetrics {
	items := make([]KeymapMetrics, 0, len(tags))
	for idx, tag := range tags {
		items = append(items, KeymapMetrics{
			Label:   tag,
			Cursors: idx + 1,
			Scopes:  []string{"word", "ast", "block"},
		})
	}
	return items
}

func main() {
	samples := buildSamples([]string{"导航", "多光标", "括号栈"})
	for _, sample := range samples {
		fmt.Println(sample.Summary())
	}
}
`

// tsSampleCode 为 TypeScript 演示样本。
const tsSampleCode = `// IDEA 风格编辑器 TypeScript 演示样本
export interface KeymapRule {
  readonly id: string;
  readonly shortcut: string;
  readonly group: string;
}

export class KeymapRegistry {
  private readonly items: KeymapRule[] = [];

  register(rule: KeymapRule): void {
    // 注释里的括号 (ignored) 与字符串 "[ignored]" 不会干扰 ⌘[ / ⌘]
    this.items.push(rule);
  }

  findByGroup(group: string): KeymapRule[] {
    return this.items.filter((item) => item.group === group);
  }
}

export function bootstrapRegistry(): KeymapRegistry {
  const registry = new KeymapRegistry();
  registry.register({ id: "expandSelection", shortcut: "⌘E", group: "AST 与括号" });
  registry.register({ id: "cloneCaretBelow", shortcut: "⌃⇧↓", group: "多光标" });
  return registry;
}
`

// pythonSampleCode 为 Python 演示样本。
const pythonSampleCode = `# IDEA 风格编辑器 Python 演示样本
from dataclasses import dataclass
from typing import List


@dataclass
class CursorRange:
    anchor: int
    active: int

    def span_length(self) -> int:
        # 跳过注释与字符串中的括号: "(not a bracket)"
        return abs(self.active - self.anchor)


class MultiCursorBuffer:
    def __init__(self, lines: List[str]) -> None:
        self.lines = lines

    def clone_below(self, line: int, col: int) -> CursorRange:
        clamped = min(col, len(self.lines[line]))
        return CursorRange(anchor=clamped, active=clamped)


def run_demo() -> None:
    buf = MultiCursorBuffer(["alpha", "beta", "gamma"])
    print(buf.clone_below(1, 3))
`

// jsonSampleCode 为 JSON 演示样本（展示无行注释能力的自动裁剪）。
const jsonSampleCode = `{
  "editor": "go-viva-idea-style-editor-demo",
  "capabilities": {
    "comment": false,
    "outline": true,
    "ast": true,
    "format": true
  },
  "shortcuts": {
    "expandSelection": "Cmd+E",
    "shrinkSelection": "Shift+Cmd+E",
    "showOutline": "Cmd+F12"
  },
  "samples": ["Go", "TypeScript", "Python", "JSON", "Markdown", "Plain Text"]
}
`

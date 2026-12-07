// Package lang 定义语言无关的语义端口、Tree-sitter AST 分析器、Chroma 高亮器与格式化插件。
package lang

import (
	"github.com/vivaui/viva/components"
	"go-viva-idea-style-editor-demo/internal/keymap"
)

// LanguageID 标识编辑器当前激活的语言模式。
type LanguageID string

const (
	// LangGo 表示 Go 语言模式（Tree-sitter AST + go/format + Chroma）。
	LangGo LanguageID = "go"
	// LangTypeScript 表示 TypeScript 语言模式（Tree-sitter AST + Chroma）。
	LangTypeScript LanguageID = "typescript"
	// LangPython 表示 Python 语言模式（Tree-sitter AST + Chroma）。
	LangPython LanguageID = "python"
	// LangJSON 表示 JSON 语言模式（无行注释能力，具备 AST/大纲/格式化）。
	LangJSON LanguageID = "json"
	// LangMarkdown 表示 Markdown 语言模式（标题大纲 + 结构扩选）。
	LangMarkdown LanguageID = "markdown"
	// LangPlainText 表示纯文本退化模式（关闭注释/大纲/格式化，扩选退化为词→行→段→全文）。
	LangPlainText LanguageID = "plain_text"
)

// AllLanguages 定义界面切换器中展示的语言顺序。
var AllLanguages = []LanguageID{
	LangGo,
	LangTypeScript,
	LangPython,
	LangJSON,
	LangMarkdown,
	LangPlainText,
}

// TextRange 表示左闭右开 UTF-8 字节偏移区间 [Start, End)。
type TextRange struct {
	// Start 为起始字节偏移。
	Start int
	// End 为结束字节偏移（不包含）。
	End int
}

// OutlineKind 表示大纲条目的符号分类。
type OutlineKind string

const (
	// KindInterface 表示接口或类型别名。
	KindInterface OutlineKind = "interface"
	// KindClass 表示类定义。
	KindClass OutlineKind = "class"
	// KindStruct 表示结构体定义。
	KindStruct OutlineKind = "struct"
	// KindFunction 表示顶层或嵌套函数。
	KindFunction OutlineKind = "function"
	// KindMethod 表示方法或成员函数。
	KindMethod OutlineKind = "method"
	// KindProperty 表示属性或字段键值。
	KindProperty OutlineKind = "property"
	// KindVariable 表示变量或常量声明。
	KindVariable OutlineKind = "variable"
	// KindHeading 表示 Markdown 标题条目。
	KindHeading OutlineKind = "heading"
)

// OutlineItem 表示大纲弹窗中的一条结构符号记录。
type OutlineItem struct {
	// ID 为稳定唯一条目键。
	ID string
	// Name 为展示给用户的符号名称。
	Name string
	// Kind 为符号类型标签（如 fn、struct、interface）。
	Kind OutlineKind
	// Depth 为缩进层级（0 为顶层）。
	Depth int
	// Offset 为该符号在文档中的 UTF-8 字节起始偏移。
	Offset int
	// Line 为 1-based 行号。
	Line int
}

// FormatResult 表示语言格式化后的新文本及映射后的主光标字节偏移。
type FormatResult struct {
	// Text 为格式化后的完整文档内容。
	Text string
	// Caret 为按行/列与语义锚点回算后的光标字节偏移。
	Caret int
}

// Analyzer 封装某种语言插件的语法分析、高亮、大纲与格式化能力。
type Analyzer struct {
	// ID 为语言标识。
	ID LanguageID
	// Title 为展示名称（如 Go、TypeScript、纯文本）。
	Title string
	// CommentPrefix 为单行注释前缀，空字符串表示该语言不支持行注释。
	CommentPrefix string
	// Capabilities 声明该语言开启的语义能力，用于裁剪可用快捷键。
	Capabilities keymap.Capabilities
	// SampleCode 为切换到该语言时默认载入的演示代码。
	SampleCode string
	// ExtractOutline 提取文件的结构大纲列表。
	ExtractOutline func(text string) []OutlineItem
	// ASTScopes 返回覆盖目标字节选区的语法树节点及内部内容候选区间。
	ASTScopes func(text string, sel TextRange) []TextRange
	// NonCodeRanges 返回注释、字符串与正则等非代码字节区间，供括号跳转屏蔽。
	NonCodeRanges func(text string) []TextRange
	// FormatDocument 格式化整篇文档并尽可能保留光标位置。
	FormatDocument func(text string, caret int) FormatResult
}

// Highlighter 封装按语言和明暗主题缓存的语法高亮器接口。
type Highlighter interface {
	// HighlightLine 返回指定 0-based 逻辑行的着色运行切片。
	HighlightLine(langID LanguageID, fullText string, lineIndex int, line string, dark bool, dst []components.CodeEditorRun) []components.CodeEditorRun
}

// registry 存储所有内置语言分析器实例。
var registry = map[LanguageID]*Analyzer{
	LangGo:         buildGoAnalyzer(),
	LangTypeScript: buildTypeScriptAnalyzer(),
	LangPython:     buildPythonAnalyzer(),
	LangJSON:       buildJSONAnalyzer(),
	LangMarkdown:   buildMarkdownAnalyzer(),
	LangPlainText:  buildPlainTextAnalyzer(),
}

// GetAnalyzer 根据语言 ID 返回对应的分析器；未知时退回纯文本分析器。
func GetAnalyzer(id LanguageID) *Analyzer {
	// 优先命中注册表中的语言实现。
	if a, ok := registry[id]; ok {
		return a
	}
	return registry[LangPlainText]
}

// TitleOf 返回语言 ID 对应的界面展示标题。
func TitleOf(id LanguageID) string {
	// 读取分析器标题供下拉菜单与状态栏展示。
	return GetAnalyzer(id).Title
}

// buildPlainTextAnalyzer 构造零扩展依赖的纯文本语义分析器。
func buildPlainTextAnalyzer() *Analyzer {
	// 纯文本不开启任何注释、大纲、AST 或格式化能力，用来演示能力驱动裁剪。
	return &Analyzer{
		ID:            LangPlainText,
		Title:         "Plain Text",
		CommentPrefix: "",
		Capabilities:  keymap.Capabilities{},
		SampleCode:    plainTextSample,
	}
}

// lineOfByte 计算字节偏移在文档中对应的 1-based 行号。
func lineOfByte(text string, offset int) int {
	// 将偏移夹紧到有效文本范围。
	if offset < 0 {
		offset = 0
	}
	if offset > len(text) {
		offset = len(text)
	}
	// 统计前缀中换行符数量即可得到 1-based 行号。
	line := 1
	for i := 0; i < offset; i++ {
		if text[i] == '\n' {
			line++
		}
	}
	return line
}

// plainTextSample 为纯文本模式预置包含中英文与段落的演示文本。
const plainTextSample = `IDEA Style Keymap Sandbox (Plain Text)

No AST, no outline, no formatter, and no line comment prefix here.
Notice how Cmd+/, Alt+Cmd+L, Cmd+F12, and Ctrl+Up/Down are disabled automatically!

Try these universal commands:
  - Cmd+Left / Cmd+Right: Smart Home & Line End
  - Alt+Left / Alt+Right: Word boundary jumps (中英文混合词边界)
  - Cmd+E / Shift+Cmd+E: Expand & Shrink (word -> line -> paragraph -> document)
  - Ctrl+Shift+Up / Down: Reversible column carets
  - Ctrl+G / Ctrl+Shift+G / Ctrl+Cmd+G: Multi-cursor occurrences
`

package lang

import (
	"fmt"
	"strings"

	"go-viva-idea-style-editor-demo/internal/keymap"
)

// buildMarkdownAnalyzer 构造 Markdown 语言分析器（提供标题大纲、结构扩选与排版整理）。
func buildMarkdownAnalyzer() *Analyzer {
	// Markdown 无行注释语法，因此 Comment 为 false，Outline/AST/Format 为 true。
	return &Analyzer{
		ID:             LangMarkdown,
		Title:          "Markdown",
		CommentPrefix:  "",
		Capabilities:   keymap.Capabilities{Comment: false, Outline: true, AST: true, Format: true},
		SampleCode:     markdownSampleCode,
		ExtractOutline: extractMarkdownOutline,
		ASTScopes:      collectMarkdownScopes,
		NonCodeRanges:  collectMarkdownNonCodeRanges,
		FormatDocument: formatMarkdownDocument,
	}
}

// extractMarkdownOutline 扫描 Markdown 标题行生成层级结构大纲，自动跳过围栏代码块内部内容。
func extractMarkdownOutline(text string) []OutlineItem {
	// 逐行扫描并追踪是否处于 ``` 围栏代码块内。
	var items []OutlineItem
	offset := 0
	inFence := false
	lineNum := 1
	for offset <= len(text) {
		// 查找当前行结束位置。
		relEnd := strings.IndexByte(text[offset:], '\n')
		var line string
		var nextOffset int
		if relEnd < 0 {
			line = text[offset:]
			nextOffset = len(text) + 1
		} else {
			line = text[offset : offset+relEnd]
			nextOffset = offset + relEnd + 1
		}
		trimmed := strings.TrimSpace(line)
		// 切换围栏代码块状态。
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
		} else if !inFence && strings.HasPrefix(trimmed, "#") {
			// 解析 ATX 标题井号个数与标题文本。
			level := 0
			for level < len(trimmed) && level < 6 && trimmed[level] == '#' {
				level++
			}
			if level > 0 && (level == len(trimmed) || trimmed[level] == ' ' || trimmed[level] == '\t') {
				title := strings.TrimSpace(trimmed[level:])
				if title != "" {
					items = append(items, OutlineItem{
						ID:     fmt.Sprintf("md:%d:%s", offset, title),
						Name:   title,
						Kind:   KindHeading,
						Depth:  level - 1,
						Offset: offset,
						Line:   lineNum,
					})
				}
			}
		}
		offset = nextOffset
		lineNum++
		if relEnd < 0 {
			break
		}
	}
	return items
}

// collectMarkdownNonCodeRanges 返回行内代码反引号区间，使括号跳转忽略行内代码片段。
func collectMarkdownNonCodeRanges(text string) []TextRange {
	// 扫描成对反引号行内代码片段。
	var ranges []TextRange
	i := 0
	for i < len(text) {
		if text[i] != '`' {
			i++
			continue
		}
		// 跳过三反引号围栏起始标记。
		if i+2 < len(text) && text[i+1] == '`' && text[i+2] == '`' {
			end := strings.Index(text[i+3:], "```")
			if end >= 0 {
				i = i + 3 + end + 3
				continue
			}
			break
		}
		// 查找同一行内的闭合反引号。
		lineEnd := strings.IndexByte(text[i+1:], '\n')
		searchLimit := len(text)
		if lineEnd >= 0 {
			searchLimit = i + 1 + lineEnd
		}
		closeIdx := strings.IndexByte(text[i+1:searchLimit], '`')
		if closeIdx >= 0 {
			ranges = append(ranges, TextRange{Start: i, End: i + 1 + closeIdx + 1})
			i = i + 1 + closeIdx + 1
			continue
		}
		i++
	}
	return ranges
}

// collectMarkdownScopes 为 Markdown 选区提供章节与代码块结构扩选区间。
func collectMarkdownScopes(text string, sel TextRange) []TextRange {
	// 收集包含当前选区的代码块范围与反引号行内范围。
	var scopes []TextRange
	for _, r := range collectMarkdownNonCodeRanges(text) {
		if r.Start <= sel.Start && r.End >= sel.End {
			scopes = append(scopes, r)
			if r.End-r.Start >= 2 {
				scopes = append(scopes, TextRange{Start: r.Start + 1, End: r.End - 1})
			}
		}
	}
	// 根据标题行拆分章节作用域（从当前标题到下一个同级或更高级标题之前）。
	headings := extractMarkdownOutline(text)
	for idx, h := range headings {
		if h.Offset > sel.Start {
			continue
		}
		secEnd := len(text)
		for nextIdx := idx + 1; nextIdx < len(headings); nextIdx++ {
			if headings[nextIdx].Depth <= h.Depth {
				secEnd = headings[nextIdx].Offset
				break
			}
		}
		if h.Offset <= sel.Start && secEnd >= sel.End {
			scopes = append(scopes, TextRange{Start: h.Offset, End: secEnd})
		}
	}
	return scopes
}

// markdownSampleCode 为 Markdown 演示样本。
const markdownSampleCode = `# IDEA Style Editor (Go + Viva)

原生 GPU 窗口与 **Tree-sitter + Chroma** 驱动的快捷键演示沙盒。

## 核心能力

- 智能行首 ` + "`Cmd+Left`" + ` 与词边界跳转 ` + "`Alt+Left/Right`" + `
- 可逆列光标 ` + "`Ctrl+Shift+Up/Down`" + ` 与多光标匹配 ` + "`Ctrl+G`" + `
- 结构大纲 ` + "`Cmd+F12`" + ` 与大纲条目跳转 ` + "`Ctrl+Up/Down`" + `

### 括号与选区栈

` + "```go" + `
func demo(items []string) {
    // 行内与围栏代码中的结构都能被选中
    println(len(items))
}
` + "```" + `

## 纯文本对比

切换到 **Plain Text** 模式后，注释、大纲与格式化命令会自动裁剪停用。
`

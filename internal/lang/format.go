package lang

import (
	"bytes"
	"encoding/json"
	"go/format"
	"strings"
)

// formatGoDocument 调用 Go 标准库 go/format.Source 格式化源码并回算光标位置。
func formatGoDocument(text string, caret int) FormatResult {
	// 先记录格式化前光标所在行列号以便回算。
	line, col := byteOffsetToLineCol(text, caret)
	formatted, err := format.Source([]byte(text))
	if err != nil {
		// 若存在未闭合语法导致 gofmt 报错，则退化为清理行尾空白。
		return formatTrailingWhitespaceDocument(text, caret)
	}
	out := string(formatted)
	return FormatResult{
		Text:  out,
		Caret: lineColToByteOffset(out, line, col),
	}
}

// formatJSONDocument 使用 encoding/json.Indent 对 JSON 文本进行规范化缩进。
func formatJSONDocument(text string, caret int) FormatResult {
	// 记录格式化前的行列坐标。
	line, col := byteOffsetToLineCol(text, caret)
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(text), "", "  "); err != nil {
		return formatTrailingWhitespaceDocument(text, caret)
	}
	// 保留末尾换行以对齐编辑器标准换行约定。
	out := buf.String() + "\n"
	return FormatResult{
		Text:  out,
		Caret: lineColToByteOffset(out, line, col),
	}
}

// formatBraceDocument 为 TypeScript 等花括号语言整理缩进与行尾空白。
func formatBraceDocument(text string, caret int) FormatResult {
	// 记录光标所在行列。
	line, col := byteOffsetToLineCol(text, caret)
	lines := strings.Split(text, "\n")
	indentLevel := 0
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			lines[i] = ""
			continue
		}
		// 若当前行以闭合括号开头，先减少一层缩进。
		if strings.HasPrefix(trimmed, "}") || strings.HasPrefix(trimmed, "]") || strings.HasPrefix(trimmed, ")") {
			if indentLevel > 0 {
				indentLevel--
			}
		}
		lines[i] = strings.Repeat("  ", indentLevel) + trimmed
		// 根据非注释部分的净开闭括号变化调整下一行缩进。
		delta := netBraceDelta(trimmed)
		indentLevel = max(0, indentLevel+delta)
	}
	out := strings.Join(lines, "\n")
	return FormatResult{
		Text:  out,
		Caret: lineColToByteOffset(out, line, col),
	}
}

// formatMarkdownDocument 整理 Markdown 文档中的行尾空白与多余空行。
func formatMarkdownDocument(text string, caret int) FormatResult {
	// 清理每行末尾多余空格，同时保留标题与代码块缩进。
	return formatTrailingWhitespaceDocument(text, caret)
}

// formatTrailingWhitespaceDocument 清理每行末尾多余空白字符并尽量保持光标行列。
func formatTrailingWhitespaceDocument(text string, caret int) FormatResult {
	// 记录格式化前行列号。
	line, col := byteOffsetToLineCol(text, caret)
	lines := strings.Split(text, "\n")
	for i, raw := range lines {
		lines[i] = strings.TrimRight(raw, " \t\r")
	}
	out := strings.Join(lines, "\n")
	return FormatResult{
		Text:  out,
		Caret: lineColToByteOffset(out, line, col),
	}
}

// netBraceDelta 粗略统计单行代码的净花括号增减（跳过引号内字符与行注释）。
func netBraceDelta(trimmed string) int {
	// 若是单行注释则不影响缩进层级。
	if strings.HasPrefix(trimmed, "//") {
		return 0
	}
	delta := 0
	var quote byte
	escaped := false
	for i := 0; i < len(trimmed); i++ {
		ch := trimmed[i]
		if escaped {
			escaped = false
			continue
		}
		if quote != 0 {
			if ch == '\\' {
				escaped = true
			} else if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '\'' || ch == '"' || ch == '`' {
			quote = ch
			continue
		}
		if ch == '/' && i+1 < len(trimmed) && trimmed[i+1] == '/' {
			break
		}
		if ch == '{' {
			delta++
		} else if ch == '}' {
			delta--
		}
	}
	return delta
}

// byteOffsetToLineCol 将字节偏移转换为 0-based 行号与行内字节列号。
func byteOffsetToLineCol(text string, offset int) (int, int) {
	// 边界夹紧。
	if offset < 0 {
		offset = 0
	}
	if offset > len(text) {
		offset = len(text)
	}
	line := 0
	lineStart := 0
	for i := 0; i < offset; i++ {
		if text[i] == '\n' {
			line++
			lineStart = i + 1
		}
	}
	return line, offset - lineStart
}

// lineColToByteOffset 根据 0-based 行号与行内字节列号回算夹紧后的有效 UTF-8 字节偏移。
func lineColToByteOffset(text string, targetLine, targetCol int) int {
	// 查找目标行的起始与结束字节边界。
	line := 0
	lineStart := 0
	for i := 0; i <= len(text); i++ {
		if i == len(text) || text[i] == '\n' {
			if line == targetLine {
				lineLen := i - lineStart
				col := min(max(0, targetCol), lineLen)
				pos := lineStart + col
				// 若落入多字节 UTF-8 字符中间，向左回退到合法符文边界。
				for pos > lineStart && (text[pos]&0xc0) == 0x80 {
					pos--
				}
				return pos
			}
			line++
			lineStart = i + 1
		}
	}
	return len(text)
}

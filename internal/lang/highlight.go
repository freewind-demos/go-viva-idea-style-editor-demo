package lang

import (
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
)

// ChromaHighlighter 基于 Chroma v2 词法分析器提供按文档缓存的行级语法高亮。
type ChromaHighlighter struct {
	// mu 保护缓存状态的并发访问安全。
	mu sync.Mutex
	// langID 记录当前缓存的语言。
	langID LanguageID
	// text 记录当前缓存的源码内容。
	text string
	// dark 记录当前缓存的明暗配色模式。
	dark bool
	// lineRuns 保存按 0-based 行号索引的有序高亮片段。
	lineRuns [][]components.CodeEditorRun
}

// NewChromaHighlighter 创建一个带缓存的 Chroma 语法高亮器。
func NewChromaHighlighter() *ChromaHighlighter {
	// 返回零值可用的实例。
	return &ChromaHighlighter{}
}

// HighlightLine 为 Viva CodeEditor 的单行回调提供有序且不重叠的高亮着色运行切片。
func (h *ChromaHighlighter) HighlightLine(
	langID LanguageID,
	fullText string,
	lineIndex int,
	line string,
	dark bool,
	dst []components.CodeEditorRun,
) []components.CodeEditorRun {
	// 纯文本模式无需词法着色。
	if langID == LangPlainText || len(line) == 0 {
		return dst
	}
	// 检查缓存是否仍与当前语言、完整文本和主题一致。
	h.mu.Lock()
	if h.langID != langID || h.text != fullText || h.dark != dark {
		h.rebuildLocked(langID, fullText, dark)
	}
	var cached []components.CodeEditorRun
	if lineIndex >= 0 && lineIndex < len(h.lineRuns) {
		cached = h.lineRuns[lineIndex]
	}
	h.mu.Unlock()
	// 将本行的运行片段拷贝至调用方复用切片中。
	return append(dst, cached...)
}

// rebuildLocked 对完整文档执行一次词法分析，并将跨行 Token 切分归档到各逻辑行。
func (h *ChromaHighlighter) rebuildLocked(langID LanguageID, fullText string, dark bool) {
	// 更新缓存键。
	h.langID = langID
	h.text = fullText
	h.dark = dark
	lineCount := strings.Count(fullText, "\n") + 1
	h.lineRuns = make([][]components.CodeEditorRun, lineCount)

	// 按语言选取对应的 Chroma 词法器。
	lexerName := chromaLexerName(langID)
	if lexerName == "" {
		return
	}
	lexer := lexers.Get(lexerName)
	if lexer == nil {
		return
	}
	lexer = chroma.Coalesce(lexer)
	iterator, err := lexer.Tokenise(nil, fullText)
	if err != nil {
		return
	}

	// 逐个消费 Token 并跟踪当前所在逻辑行号与行内字节列号。
	curLine := 0
	curCol := 0
	for token := iterator(); token != chroma.EOF; token = iterator() {
		color, italic, styled := styleForChromaToken(token.Type, dark)
		val := token.Value
		// 按换行符切分可能跨越多行的块注释或原始字符串。
		for len(val) > 0 {
			nl := strings.IndexByte(val, '\n')
			var seg string
			hasNL := false
			if nl < 0 {
				seg = val
				val = ""
			} else {
				seg = val[:nl]
				val = val[nl+1:]
				hasNL = true
			}
			if styled && len(seg) > 0 && curLine < len(h.lineRuns) {
				start := curCol
				end := curCol + len(seg)
				h.lineRuns[curLine] = append(h.lineRuns[curLine], components.CodeEditorRun{
					Start:  start,
					End:    end,
					Color:  color,
					Italic: italic,
				})
			}
			curCol += len(seg)
			if hasNL {
				curLine++
				curCol = 0
			}
		}
	}
}

// chromaLexerName 将内部语言 ID 映射到 Chroma 注册的词法器名称。
func chromaLexerName(id LanguageID) string {
	// 按语言返回对应 lexer 名称。
	switch id {
	case LangGo:
		return "go"
	case LangTypeScript:
		return "typescript"
	case LangPython:
		return "python"
	case LangJSON:
		return "json"
	case LangMarkdown:
		return "markdown"
	default:
		return ""
	}
}

// styleForChromaToken 根据明暗主题把 Chroma TokenType 映射为 JetBrains IDEA 风格配色。
func styleForChromaToken(tt chroma.TokenType, dark bool) (color gfx.Color, italic bool, ok bool) {
	// 先按最具体的子类别匹配，再回退到主类别。
	if dark {
		switch {
		case tt.InCategory(chroma.Comment):
			return gfx.RGB(122, 126, 133), true, true
		case tt == chroma.KeywordType || tt == chroma.NameClass:
			return gfx.RGB(106, 171, 115), false, true
		case tt.InCategory(chroma.Keyword):
			return gfx.RGB(207, 142, 109), false, true
		case tt == chroma.NameFunction || tt == chroma.NameFunctionMagic:
			return gfx.RGB(86, 168, 245), false, true
		case tt == chroma.NameBuiltin || tt == chroma.NameBuiltinPseudo:
			return gfx.RGB(199, 125, 187), false, true
		case tt == chroma.NameTag || tt == chroma.NameAttribute:
			return gfx.RGB(213, 183, 120), false, true
		case tt.InCategory(chroma.LiteralString):
			return gfx.RGB(106, 171, 115), false, true
		case tt.InCategory(chroma.LiteralNumber):
			return gfx.RGB(42, 172, 184), false, true
		case tt == chroma.GenericHeading || tt == chroma.GenericSubheading:
			return gfx.RGB(207, 142, 109), false, true
		case tt == chroma.GenericStrong:
			return gfx.RGB(213, 183, 120), false, true
		case tt == chroma.GenericEmph:
			return gfx.RGB(199, 125, 187), true, true
		case tt.InCategory(chroma.Operator):
			return gfx.RGB(188, 190, 196), false, true
		default:
			return gfx.Color{}, false, false
		}
	}
	// 亮色主题采用高对比度的 IDEA Light 语义配色。
	switch {
	case tt.InCategory(chroma.Comment):
		return gfx.RGB(124, 130, 140), true, true
	case tt == chroma.KeywordType || tt == chroma.NameClass:
		return gfx.RGB(0, 112, 112), false, true
	case tt.InCategory(chroma.Keyword):
		return gfx.RGB(0, 51, 179), false, true
	case tt == chroma.NameFunction || tt == chroma.NameFunctionMagic:
		return gfx.RGB(0, 98, 122), false, true
	case tt == chroma.NameBuiltin || tt == chroma.NameBuiltinPseudo:
		return gfx.RGB(135, 16, 148), false, true
	case tt == chroma.NameTag || tt == chroma.NameAttribute:
		return gfx.RGB(23, 80, 235), false, true
	case tt.InCategory(chroma.LiteralString):
		return gfx.RGB(6, 125, 23), false, true
	case tt.InCategory(chroma.LiteralNumber):
		return gfx.RGB(23, 80, 235), false, true
	case tt == chroma.GenericHeading || tt == chroma.GenericSubheading:
		return gfx.RGB(0, 51, 179), false, true
	case tt == chroma.GenericStrong:
		return gfx.RGB(158, 86, 0), false, true
	case tt == chroma.GenericEmph:
		return gfx.RGB(135, 16, 148), true, true
	case tt.InCategory(chroma.Operator):
		return gfx.RGB(60, 68, 80), false, true
	default:
		return gfx.Color{}, false, false
	}
}

// Package editor 实现纯函数式多光标文档演算与 IDEA 风格快捷键状态机。
package editor

import (
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"go-viva-idea-style-editor-demo/internal/lang"
)

// SelectionRange 表示带方向的选区（Anchor 为锚点，Active 为活动光标端，均为 UTF-8 字节偏移）。
type SelectionRange struct {
	// Anchor 为选区起始固定端。
	Anchor int
	// Active 为当前移动光标端；当 Anchor == Active 时表示折叠光标。
	Active int
}

// Collapsed 构造一个折叠在指定字节偏移处的单光标选区。
func Collapsed(offset int) SelectionRange {
	// 返回锚点与活动端重合的选区。
	return SelectionRange{Anchor: offset, Active: offset}
}

// Ordered 返回起止有序的闭开字节区间（Start <= End）。
func (s SelectionRange) Ordered(limit int) lang.TextRange {
	// 将锚点与活动端同时夹紧到文档长度并对齐 UTF-8 符文边界。
	a := clampByte(s.Anchor, limit)
	b := clampByte(s.Active, limit)
	if a <= b {
		return lang.TextRange{Start: a, End: b}
	}
	return lang.TextRange{Start: b, End: a}
}

// IsEmpty 判断当前选区是否已折叠为单点光标。
func (s SelectionRange) IsEmpty() bool {
	// 锚点与活动端相同即无选区内容。
	return s.Anchor == s.Active
}

// ColumnCaretAnchor 记录可逆列扩展光标的起始行、当前延伸头行与视觉列宽目标。
type ColumnCaretAnchor struct {
	// AnchorLine 为首次触发列扩展时主光标所在 0-based 行号。
	AnchorLine int
	// HeadLine 为当前列光标延伸到的头行 0-based 行号。
	HeadLine int
	// TargetCells 为起始光标的视觉单元格列宽（支持中文宽字符与 Tab 对齐）。
	TargetCells int
}

// TextEditResult 表示一次文本变更后的新内容及同步更新后的多光标集合。
type TextEditResult struct {
	// Text 为变更后的完整 UTF-8 文本。
	Text string
	// Selections 为变更后规范化且夹紧的新选区列表。
	Selections []SelectionRange
}

// clampByte 将字节偏移限制在 [0, limit] 范围内。
func clampByte(offset, limit int) int {
	// 下界夹紧到 0。
	if offset < 0 {
		return 0
	}
	// 上界夹紧到文档字节长度。
	if offset > limit {
		return limit
	}
	return offset
}

// snapRuneBoundary 确保偏移位于合法 UTF-8 符文边界（若落入续字节则向左回退）。
func snapRuneBoundary(text string, offset int) int {
	// 先夹紧到字符串总字节数内。
	pos := clampByte(offset, len(text))
	// UTF-8 续字节高两位恒为 10（0x80..0xBF），回退至首字节处。
	for pos > 0 && pos < len(text) && (text[pos]&0xc0) == 0x80 {
		pos--
	}
	return pos
}

// NormalizeSelections 对多光标选区做边界修正、按起止排序并合并相交或重复区间。
func NormalizeSelections(selections []SelectionRange, text string) []SelectionRange {
	// 选区为空时兜底返回文档开头的单光标。
	limit := len(text)
	if len(selections) == 0 {
		return []SelectionRange{Collapsed(0)}
	}
	// 对每个选区执行 UTF-8 符文边界对齐与长度夹紧。
	clamped := make([]SelectionRange, len(selections))
	for i, s := range selections {
		clamped[i] = SelectionRange{
			Anchor: snapRuneBoundary(text, s.Anchor),
			Active: snapRuneBoundary(text, s.Active),
		}
	}
	// 按有序区间起点升序排列，起点相同按终点升序。
	sort.SliceStable(clamped, func(i, j int) bool {
		ri := clamped[i].Ordered(limit)
		rj := clamped[j].Ordered(limit)
		if ri.Start != rj.Start {
			return ri.Start < rj.Start
		}
		return ri.End < rj.End
	})
	// 顺序扫描合并重叠或重合的光标与选区，并保持反向选区方向语义。
	merged := make([]SelectionRange, 0, len(clamped))
	for _, cur := range clamped {
		if len(merged) == 0 {
			merged = append(merged, cur)
			continue
		}
		last := merged[len(merged)-1]
		prevR := last.Ordered(limit)
		curR := cur.Ordered(limit)
		prevEmpty := prevR.Start == prevR.End
		curEmpty := curR.Start == curR.End
		var overlaps bool
		if prevEmpty && curEmpty {
			overlaps = prevR.Start == curR.Start
		} else if prevEmpty || curEmpty {
			overlaps = curR.Start >= prevR.Start && curR.End <= prevR.End
		} else {
			overlaps = curR.Start <= prevR.End
		}
		if !overlaps {
			merged = append(merged, cur)
			continue
		}
		start := min(prevR.Start, curR.Start)
		end := max(prevR.End, curR.End)
		backward := last.Active < last.Anchor || cur.Active < cur.Anchor
		if backward {
			merged[len(merged)-1] = SelectionRange{Anchor: end, Active: start}
		} else {
			merged[len(merged)-1] = SelectionRange{Anchor: start, Active: end}
		}
	}
	return merged
}

// ComputeLineBounds 计算文本中每一逻辑行的闭开字节偏移区间（不含换行符）。
func ComputeLineBounds(text string) []lang.TextRange {
	// 至少存在第 0 行。
	bounds := make([]lang.TextRange, 0, strings.Count(text, "\n")+1)
	lineStart := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			bounds = append(bounds, lang.TextRange{Start: lineStart, End: i})
			lineStart = i + 1
		}
	}
	bounds = append(bounds, lang.TextRange{Start: lineStart, End: len(text)})
	return bounds
}

// LineAndByteCol 返回指定字节偏移所在的 0-based 行号与行内字节列号。
func LineAndByteCol(offset int, text string) (line int, col int) {
	// 将偏移夹紧到有效符文边界。
	safe := snapRuneBoundary(text, offset)
	bounds := ComputeLineBounds(text)
	for idx, b := range bounds {
		if safe >= b.Start && safe <= b.End {
			return idx, safe - b.Start
		}
	}
	last := len(bounds) - 1
	return last, bounds[last].End - bounds[last].Start
}

// OffsetAtByteCol 将 0-based 行号与行内字节列号转换为夹紧后的合法 UTF-8 字节偏移。
func OffsetAtByteCol(line, col int, text string) int {
	// 获取全部分行边界。
	bounds := ComputeLineBounds(text)
	safeLine := max(0, min(line, len(bounds)-1))
	b := bounds[safeLine]
	target := clampByte(b.Start+max(0, col), b.End)
	return snapRuneBoundary(text, target)
}

// runeDisplayCells 计算单个符文在等宽网格中的视觉占位格数（对齐 Viva CodeEditor 宽字符规则）。
func runeDisplayCells(r rune, curCell, tabWidth int) int {
	// Tab 跳到下一个制表位边界。
	if r == '\t' {
		if tabWidth <= 0 {
			tabWidth = 4
		}
		return tabWidth - (curCell % tabWidth)
	}
	// 中日韩表意文字、全角符号及常见宽 Emoji 占 2 格。
	if isWideCellRune(r) {
		return 2
	}
	return 1
}

// isWideCellRune 判断符文是否按双格宽字符排版。
func isWideCellRune(r rune) bool {
	// 覆盖常用 CJK 统一汉字、全角 ASCII、日韩假名及常见 Emoji 区间。
	switch {
	case r >= 0x1100 && r <= 0x115f,
		r >= 0x2e80 && r <= 0xa4cf && r != 0x303f,
		r >= 0xac00 && r <= 0xd7a3,
		r >= 0xf900 && r <= 0xfaff,
		r >= 0xfe10 && r <= 0xfe6f,
		r >= 0xff00 && r <= 0xff60,
		r >= 0xffe0 && r <= 0xffe6,
		r >= 0x1f300 && r <= 0x1faff,
		r >= 0x20000 && r <= 0x2fffd:
		return true
	default:
		return false
	}
}

// cellsAtOffset 计算指定字节偏移处光标在当前行内的视觉单元格列宽。
func cellsAtOffset(text string, bound lang.TextRange, offset int) int {
	// 遍历行首至光标处的每个 UTF-8 符文并累计格数。
	end := clampByte(offset, bound.End)
	if end < bound.Start {
		end = bound.Start
	}
	cells := 0
	for i := bound.Start; i < end; {
		r, size := utf8.DecodeRuneInString(text[i:end])
		cells += runeDisplayCells(r, cells, 4)
		i += size
	}
	return cells
}

// offsetAtCells 在指定行中寻找最接近目标视觉单元格列宽的字符字节偏移。
func offsetAtCells(text string, bound lang.TextRange, targetCells int) int {
	// 若目标列宽为 0 则直接返回行首。
	if targetCells <= 0 {
		return bound.Start
	}
	cells := 0
	for i := bound.Start; i < bound.End; {
		r, size := utf8.DecodeRuneInString(text[i:bound.End])
		w := runeDisplayCells(r, cells, 4)
		if cells+w > targetCells {
			// 就近吸附到左边界或右边界。
			if targetCells-cells >= (cells+w)-targetCells {
				return i + size
			}
			return i
		}
		cells += w
		i += size
	}
	return bound.End
}

// leadingIndentBytes 计算行首连续空格与制表符的字节长度。
func leadingIndentBytes(text string, bound lang.TextRange) int {
	// 从行首向右扫描空格与 Tab。
	pos := bound.Start
	for pos < bound.End && (text[pos] == ' ' || text[pos] == '\t') {
		pos++
	}
	return pos - bound.Start
}

// uniqueSelectedLines 返回当前所有光标/选区触及的升序唯一 0-based 行号列表。
func uniqueSelectedLines(text string, selections []SelectionRange) []int {
	// 收集所有覆盖行号（若选区终点正好落在某行第 0 列，则不计入该末尾空跨越行）。
	bounds := ComputeLineBounds(text)
	seen := make(map[int]struct{})
	for _, sel := range NormalizeSelections(selections, text) {
		r := sel.Ordered(len(text))
		startLine, _ := LineAndByteCol(r.Start, text)
		endLine, _ := LineAndByteCol(r.End, text)
		if r.End > r.Start && endLine < len(bounds) && r.End == bounds[endLine].Start {
			endLine--
		}
		for l := startLine; l <= max(startLine, endLine); l++ {
			seen[l] = struct{}{}
		}
	}
	lines := make([]int, 0, len(seen))
	for l := range seen {
		lines = append(lines, l)
	}
	sort.Ints(lines)
	return lines
}

// runeCategory 定义词边界导航的字符类别。
type runeCategory uint8

const (
	catSpace runeCategory = iota
	catWord
	catPunct
)

// isWordRune 判断符文是否属于标识符或汉字词字符。
func isWordRune(r rune) bool {
	// 字母、数字、下划线、美元符与 CJK 汉字均归为词字符。
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$'
}

// classifyRune 返回符文的词边界分类（空白 / 词字符 / 标点符号）。
func classifyRune(r rune) runeCategory {
	// 按空白、词、标点三分法归类。
	if unicode.IsSpace(r) {
		return catSpace
	}
	if isWordRune(r) {
		return catWord
	}
	return catPunct
}

// WordRangeAt 返回指定字节偏移所处单词的字节范围；不在词上时返回 false。
func WordRangeAt(offset int, text string) (lang.TextRange, bool) {
	// 空文本无法提取单词。
	if len(text) == 0 {
		return lang.TextRange{}, false
	}
	safe := snapRuneBoundary(text, offset)
	// 若光标紧跟在单词末尾，回退前一个符文检查是否命中单词。
	anchor := safe
	if anchor >= len(text) {
		_, size := utf8.DecodeLastRuneInString(text)
		anchor = len(text) - size
	} else {
		r, _ := utf8.DecodeRuneInString(text[anchor:])
		if !isWordRune(r) && anchor > 0 {
			prevR, prevSize := utf8.DecodeLastRuneInString(text[:anchor])
			if isWordRune(prevR) {
				anchor -= prevSize
			}
		}
	}
	r, size := utf8.DecodeRuneInString(text[anchor:])
	if !isWordRune(r) {
		return lang.TextRange{}, false
	}
	start := anchor
	for start > 0 {
		prevR, prevSize := utf8.DecodeLastRuneInString(text[:start])
		if !isWordRune(prevR) {
			break
		}
		start -= prevSize
	}
	end := anchor + size
	for end < len(text) {
		nextR, nextSize := utf8.DecodeRuneInString(text[end:])
		if !isWordRune(nextR) {
			break
		}
		end += nextSize
	}
	return lang.TextRange{Start: start, End: end}, true
}

// SearchRanges 查找子串在文档中的全部不重叠字节区间。
func SearchRanges(query, text string) []lang.TextRange {
	// 空查询直接返回空。
	if query == "" {
		return nil
	}
	var results []lang.TextRange
	pos := 0
	for pos <= len(text)-len(query) {
		found := strings.Index(text[pos:], query)
		if found < 0 {
			break
		}
		absStart := pos + found
		results = append(results, lang.TextRange{Start: absStart, End: absStart + len(query)})
		pos = absStart + max(1, len(query))
	}
	return results
}

// --- 1. 光标与词导航 ---

// MoveToLineStart 执行 IDEA Smart Home：在首个非空白字符与第 0 列之间切换。
func MoveToLineStart(text string, selections []SelectionRange, extend bool) []SelectionRange {
	// 对每个选区分别计算 Smart Home 目标偏移。
	bounds := ComputeLineBounds(text)
	norm := NormalizeSelections(selections, text)
	out := make([]SelectionRange, len(norm))
	for i, sel := range norm {
		line, _ := LineAndByteCol(sel.Active, text)
		b := bounds[line]
		smart := b.Start + leadingIndentBytes(text, b)
		target := smart
		if sel.Active == smart {
			target = b.Start
		}
		if extend {
			out[i] = SelectionRange{Anchor: sel.Anchor, Active: target}
		} else {
			out[i] = Collapsed(target)
		}
	}
	return out
}

// MoveToLineEnd 将全部光标移动到各自所在行尾。
func MoveToLineEnd(text string, selections []SelectionRange, extend bool) []SelectionRange {
	// 对每个选区跳转到行尾边界。
	bounds := ComputeLineBounds(text)
	norm := NormalizeSelections(selections, text)
	out := make([]SelectionRange, len(norm))
	for i, sel := range norm {
		line, _ := LineAndByteCol(sel.Active, text)
		target := bounds[line].End
		if extend {
			out[i] = SelectionRange{Anchor: sel.Anchor, Active: target}
		} else {
			out[i] = Collapsed(target)
		}
	}
	return out
}

// MoveToFileStart 跳转到文件开头（延展选区时保留首个选区锚点）。
func MoveToFileStart(text string, selections []SelectionRange, extend bool) []SelectionRange {
	// 非延展直接折叠到偏移 0。
	if !extend {
		return []SelectionRange{Collapsed(0)}
	}
	norm := NormalizeSelections(selections, text)
	return []SelectionRange{{Anchor: norm[0].Anchor, Active: 0}}
}

// MoveToFileEnd 跳转到文件末尾（延展选区时保留末个选区锚点）。
func MoveToFileEnd(text string, selections []SelectionRange, extend bool) []SelectionRange {
	// 非延展直接折叠到文档末尾。
	if !extend {
		return []SelectionRange{Collapsed(len(text))}
	}
	norm := NormalizeSelections(selections, text)
	return []SelectionRange{{Anchor: norm[len(norm)-1].Anchor, Active: len(text)}}
}

// stepWordLeft 从给定偏移向左跨越空白与同一词类别的字符边界。
func stepWordLeft(text string, offset int) int {
	// 先跳过左侧空白，再跳过紧邻的同类别符文块。
	pos := snapRuneBoundary(text, offset)
	for pos > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:pos])
		if !unicode.IsSpace(r) {
			break
		}
		pos -= size
	}
	if pos > 0 {
		r, _ := utf8.DecodeLastRuneInString(text[:pos])
		cat := classifyRune(r)
		for pos > 0 {
			pr, psize := utf8.DecodeLastRuneInString(text[:pos])
			if classifyRune(pr) != cat {
				break
			}
			pos -= psize
		}
	}
	return pos
}

// stepWordRight 从给定偏移向右跨越空白与同一词类别的字符边界。
func stepWordRight(text string, offset int) int {
	// 先跳过右侧空白，再跳过同类别符文块。
	pos := snapRuneBoundary(text, offset)
	for pos < len(text) {
		r, size := utf8.DecodeRuneInString(text[pos:])
		if !unicode.IsSpace(r) {
			break
		}
		pos += size
	}
	if pos < len(text) {
		r, _ := utf8.DecodeRuneInString(text[pos:])
		cat := classifyRune(r)
		for pos < len(text) {
			nr, nsize := utf8.DecodeRuneInString(text[pos:])
			if classifyRune(nr) != cat {
				break
			}
			pos += nsize
		}
	}
	return pos
}

// MoveWordLeft 将所有光标向前跳一个词。
func MoveWordLeft(text string, selections []SelectionRange, extend bool) []SelectionRange {
	// 逐个选区计算向左词边界。
	norm := NormalizeSelections(selections, text)
	out := make([]SelectionRange, len(norm))
	for i, sel := range norm {
		next := stepWordLeft(text, sel.Active)
		if extend {
			out[i] = SelectionRange{Anchor: sel.Anchor, Active: next}
		} else {
			out[i] = Collapsed(next)
		}
	}
	return out
}

// MoveWordRight 将所有光标向后跳一个词。
func MoveWordRight(text string, selections []SelectionRange, extend bool) []SelectionRange {
	// 逐个选区计算向右词边界。
	norm := NormalizeSelections(selections, text)
	out := make([]SelectionRange, len(norm))
	for i, sel := range norm {
		next := stepWordRight(text, sel.Active)
		if extend {
			out[i] = SelectionRange{Anchor: sel.Anchor, Active: next}
		} else {
			out[i] = Collapsed(next)
		}
	}
	return out
}

// GotoLine 跳转到 1-based 指定行的首个非空白字符处。
func GotoLine(text string, line1Based int) []SelectionRange {
	// 将目标行号夹紧到总行数范围并落到前导缩进之后。
	bounds := ComputeLineBounds(text)
	idx := max(0, min(line1Based-1, len(bounds)-1))
	b := bounds[idx]
	return []SelectionRange{Collapsed(b.Start + leadingIndentBytes(text, b))}
}

// --- 2. 行编辑操作 ---

// DeleteLines 删除所有选区涉及的行，并把光标定位到后续同列位置。
func DeleteLines(text string, selections []SelectionRange) TextEditResult {
	// 拆分逻辑行并记录原主光标列号。
	lines := strings.Split(text, "\n")
	norm := NormalizeSelections(selections, text)
	targetLines := uniqueSelectedLines(text, norm)
	_, primaryCol := LineAndByteCol(norm[0].Active, text)

	// 从后往前删除目标行，避免行索引偏移失效。
	for i := len(targetLines) - 1; i >= 0; i-- {
		lineIdx := targetLines[i]
		if len(lines) == 1 {
			lines[0] = ""
		} else {
			lines = append(lines[:lineIdx], lines[lineIdx+1:]...)
		}
	}
	newText := strings.Join(lines, "\n")
	removed := 0
	nextSel := make([]SelectionRange, 0, len(targetLines))
	for _, origLine := range targetLines {
		adj := min(origLine-removed, len(lines)-1)
		removed++
		nextSel = append(nextSel, Collapsed(OffsetAtByteCol(adj, primaryCol, newText)))
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSel, newText),
	}
}

// ExtractClipboardText 按 IDEA 惯例提取剪贴板文本：有非空选区时拼接选区内容，全部折叠时复制去重后的整行并以换行结尾。
func ExtractClipboardText(text string, selections []SelectionRange) string {
	// 先规范化选区，保证顺序稳定且边界对齐 UTF-8 符文。
	norm := NormalizeSelections(selections, text)
	// 收集所有非空选区的文本片段，折叠光标不参与拼接。
	parts := make([]string, 0, len(norm))
	for _, sel := range norm {
		if sel.IsEmpty() {
			continue
		}
		r := sel.Ordered(len(text))
		parts = append(parts, text[r.Start:r.End])
	}
	// 存在非空选区时按选区顺序以换行拼接，保持原有的选区级复制行为。
	if len(parts) > 0 {
		return strings.Join(parts, "\n")
	}
	// 完全空文档没有任何行内容可复制，与 IDEA 一致地返回空字符串。
	if text == "" {
		return ""
	}
	// 无选区时按文档行号升序对光标所在行去重，复制整行内容并补末尾换行。
	bounds := ComputeLineBounds(text)
	rows := make([]string, 0, 1)
	for _, lineIdx := range uniqueSelectedLines(text, norm) {
		rows = append(rows, text[bounds[lineIdx].Start:bounds[lineIdx].End])
	}
	return strings.Join(rows, "\n") + "\n"
}

// CutSelections 删除被剪切的内容：全部折叠时按 deleteLines 语义删整行，否则只移除各非空选区。
func CutSelections(text string, selections []SelectionRange) TextEditResult {
	// 规范化后判断是否所有光标都已折叠。
	norm := NormalizeSelections(selections, text)
	hasRange := false
	for _, sel := range norm {
		if !sel.IsEmpty() {
			hasRange = true
			break
		}
	}
	// 无任何非空选区时复用整行删除，行内光标尽量保持原列。
	if !hasRange {
		return DeleteLines(text, norm)
	}
	// 有非空选区时顺序拼接保留片段，并为每个选区留一个折叠光标。
	var sb strings.Builder
	nextSel := make([]SelectionRange, 0, len(norm))
	cursor := 0
	for _, sel := range norm {
		r := sel.Ordered(len(text))
		// 跳过已被前一个选区覆盖的重叠部分。
		start := max(r.Start, cursor)
		sb.WriteString(text[cursor:start])
		nextSel = append(nextSel, Collapsed(sb.Len()))
		cursor = r.End
	}
	sb.WriteString(text[cursor:])
	newText := sb.String()
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSel, newText),
	}
}
// DuplicateLines 将光标/选区覆盖的行复制到紧邻下方，并移动光标到新复制行对应列。
func DuplicateLines(text string, selections []SelectionRange) TextEditResult {
	// 按行序逐一向下插入克隆行并追踪新增偏移量。
	lines := strings.Split(text, "\n")
	norm := NormalizeSelections(selections, text)
	targetLines := uniqueSelectedLines(text, norm)
	inserted := 0
	type caretPos struct{ line, col int }
	carets := make([]caretPos, 0, len(targetLines))

	for _, origLine := range targetLines {
		curIdx := origLine + inserted
		col := 0
		for _, sel := range norm {
			l, c := LineAndByteCol(sel.Active, text)
			if l == origLine {
				col = c
				break
			}
		}
		dup := lines[curIdx]
		lines = append(lines[:curIdx+1], append([]string{dup}, lines[curIdx+1:]...)...)
		inserted++
		carets = append(carets, caretPos{line: curIdx + 1, col: col})
	}
	newText := strings.Join(lines, "\n")
	nextSel := make([]SelectionRange, len(carets))
	for i, c := range carets {
		nextSel[i] = Collapsed(OffsetAtByteCol(c.line, c.col, newText))
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSel, newText),
	}
}

// SplitLines 在每个光标处换行并继承当前行缩进，同时保持光标留在折行前的原位置（IDEA Cmd+Enter）。
func SplitLines(text string, selections []SelectionRange) TextEditResult {
	// 顺序构造新文本并在插入换行符前记录各自的新光标偏移。
	norm := NormalizeSelections(selections, text)
	bounds := ComputeLineBounds(text)
	var sb strings.Builder
	cursor := 0
	newCarets := make([]int, 0, len(norm))
	for _, sel := range norm {
		r := sel.Ordered(len(text))
		line, _ := LineAndByteCol(r.Start, text)
		indent := text[bounds[line].Start : bounds[line].Start+leadingIndentBytes(text, bounds[line])]
		sb.WriteString(text[cursor:r.Start])
		newCarets = append(newCarets, sb.Len())
		sb.WriteByte('\n')
		sb.WriteString(indent)
		cursor = r.End
	}
	sb.WriteString(text[cursor:])
	newText := sb.String()
	nextSel := make([]SelectionRange, len(newCarets))
	for i, c := range newCarets {
		nextSel[i] = Collapsed(c)
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSel, newText),
	}
}

// JoinLines 将当前行与下一行合并（清理连接处空白），并把光标放在连接点处。
func JoinLines(text string, selections []SelectionRange) TextEditResult {
	// 依次合并各选中行与其下一行。
	lines := strings.Split(text, "\n")
	targetLines := uniqueSelectedLines(text, selections)
	type caretPos struct{ line, col int }
	carets := make([]caretPos, 0, len(targetLines))
	mergedCount := 0

	for _, origLine := range targetLines {
		idx := origLine - mergedCount
		if idx < 0 || idx >= len(lines)-1 {
			safeIdx := max(0, min(idx, len(lines)-1))
			carets = append(carets, caretPos{line: safeIdx, col: len(lines[safeIdx])})
			continue
		}
		first := strings.TrimRight(lines[idx], " \t\r")
		second := strings.TrimLeft(lines[idx+1], " \t")
		sep := ""
		if len(first) > 0 && len(second) > 0 {
			sep = " "
		}
		caretCol := len(first)
		mergedLine := first + sep + second
		lines = append(lines[:idx], append([]string{mergedLine}, lines[idx+2:]...)...)
		mergedCount++
		carets = append(carets, caretPos{line: idx, col: caretCol})
	}
	newText := strings.Join(lines, "\n")
	nextSel := make([]SelectionRange, len(carets))
	for i, c := range carets {
		nextSel[i] = Collapsed(OffsetAtByteCol(c.line, c.col, newText))
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSel, newText),
	}
}

// leadingIndentString 提取单行字符串开头由空格与制表符组成的缩进前缀。
func leadingIndentString(line string) string {
	// 向右扫描空白缩进。
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return line[:i]
}

// InsertLineBelow 在当前行下方插入继承缩进的空行，并把光标移到新行缩进末尾。
func InsertLineBelow(text string, selections []SelectionRange) TextEditResult {
	// 为每条选中行在下方插入新缩进行。
	lines := strings.Split(text, "\n")
	targetLines := uniqueSelectedLines(text, selections)
	inserted := 0
	type caretPos struct{ line, col int }
	carets := make([]caretPos, 0, len(targetLines))
	for _, origLine := range targetLines {
		idx := origLine + inserted
		indent := leadingIndentString(lines[idx])
		lines = append(lines[:idx+1], append([]string{indent}, lines[idx+1:]...)...)
		inserted++
		carets = append(carets, caretPos{line: idx + 1, col: len(indent)})
	}
	newText := strings.Join(lines, "\n")
	nextSel := make([]SelectionRange, len(carets))
	for i, c := range carets {
		nextSel[i] = Collapsed(OffsetAtByteCol(c.line, c.col, newText))
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSel, newText),
	}
}

// InsertLineAbove 在当前行上方插入继承缩进的空行，并把光标移到新行缩进末尾。
func InsertLineAbove(text string, selections []SelectionRange) TextEditResult {
	// 为每条选中行在上方插入新缩进行。
	lines := strings.Split(text, "\n")
	targetLines := uniqueSelectedLines(text, selections)
	inserted := 0
	type caretPos struct{ line, col int }
	carets := make([]caretPos, 0, len(targetLines))
	for _, origLine := range targetLines {
		idx := origLine + inserted
		indent := leadingIndentString(lines[idx])
		lines = append(lines[:idx], append([]string{indent}, lines[idx:]...)...)
		inserted++
		carets = append(carets, caretPos{line: idx, col: len(indent)})
	}
	newText := strings.Join(lines, "\n")
	nextSel := make([]SelectionRange, len(carets))
	for i, c := range carets {
		nextSel[i] = Collapsed(OffsetAtByteCol(c.line, c.col, newText))
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSel, newText),
	}
}

// MoveLines 向上或向下整体移动选区覆盖的行块，同时保持光标相对行列。
func MoveLines(up bool, text string, selections []SelectionRange) TextEditResult {
	// 单行文档无需移动。
	lines := strings.Split(text, "\n")
	norm := NormalizeSelections(selections, text)
	if len(lines) <= 1 {
		return TextEditResult{Text: text, Selections: norm}
	}
	selectedLines := uniqueSelectedLines(text, norm)
	startLine := selectedLines[0]
	endLine := selectedLines[len(selectedLines)-1]
	lineDelta := 0
	if up {
		if startLine <= 0 {
			return TextEditResult{Text: text, Selections: norm}
		}
		moving := slices.Clone(lines[startLine : endLine+1])
		lines = append(lines[:startLine], lines[endLine+1:]...)
		lines = append(lines[:startLine-1], append(moving, lines[startLine-1:]...)...)
		lineDelta = -1
	} else {
		if endLine >= len(lines)-1 {
			return TextEditResult{Text: text, Selections: norm}
		}
		moving := slices.Clone(lines[startLine : endLine+1])
		lines = append(lines[:startLine], lines[endLine+1:]...)
		insertAt := startLine + 1
		lines = append(lines[:insertAt], append(moving, lines[insertAt:]...)...)
		lineDelta = 1
	}
	newText := strings.Join(lines, "\n")
	nextSel := make([]SelectionRange, len(norm))
	for i, sel := range norm {
		aLine, aCol := LineAndByteCol(sel.Anchor, text)
		cLine, cCol := LineAndByteCol(sel.Active, text)
		nextSel[i] = SelectionRange{
			Anchor: OffsetAtByteCol(aLine+lineDelta, aCol, newText),
			Active: OffsetAtByteCol(cLine+lineDelta, cCol, newText),
		}
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSel, newText),
	}
}

// ToggleLineComments 按语言单行注释前缀批量切换注释/取消注释，并精准修正全部选区偏移。
func ToggleLineComments(text string, selections []SelectionRange, prefix string) TextEditResult {
	// 无注释前缀时直接原样返回。
	norm := NormalizeSelections(selections, text)
	if prefix == "" {
		return TextEditResult{Text: text, Selections: norm}
	}
	lines := strings.Split(text, "\n")
	targetLines := uniqueSelectedLines(text, norm)
	var nonEmpty []int
	for _, idx := range targetLines {
		if len(strings.TrimSpace(lines[idx])) > 0 {
			nonEmpty = append(nonEmpty, idx)
		}
	}
	checkLines := nonEmpty
	if len(checkLines) == 0 {
		checkLines = targetLines
	}
	markerWithSpace := prefix + " "
	// 仅当全部待检行均以注释前缀开头时才执行取消注释。
	allCommented := true
	for _, idx := range checkLines {
		if !strings.HasPrefix(strings.TrimLeft(lines[idx], " \t"), prefix) {
			allCommented = false
			break
		}
	}

	type lineAdj struct {
		threshold int
		delta     int
	}
	adjustments := make(map[int]lineAdj, len(targetLines))
	if allCommented {
		for _, idx := range checkLines {
			line := lines[idx]
			indentLen := len(line) - len(strings.TrimLeft(line, " \t"))
			removeLen := len(prefix)
			if strings.HasPrefix(line[indentLen:], markerWithSpace) {
				removeLen = len(markerWithSpace)
			}
			lines[idx] = line[:indentLen] + line[indentLen+removeLen:]
			adjustments[idx] = lineAdj{threshold: indentLen, delta: -removeLen}
		}
	} else {
		// 对齐目标行中的最小缩进列统一插入注释标记。
		minIndent := -1
		for _, idx := range checkLines {
			indentLen := len(lines[idx]) - len(strings.TrimLeft(lines[idx], " \t"))
			if minIndent < 0 || indentLen < minIndent {
				minIndent = indentLen
			}
		}
		if minIndent < 0 {
			minIndent = 0
		}
		for _, idx := range targetLines {
			line := lines[idx]
			pad := ""
			if len(line) < minIndent {
				pad = strings.Repeat(" ", minIndent-len(line))
			}
			insertAt := min(minIndent, len(line))
			lines[idx] = line[:insertAt] + pad + markerWithSpace + line[insertAt:]
			adjustments[idx] = lineAdj{threshold: minIndent, delta: len(pad) + len(markerWithSpace)}
		}
	}

	newText := strings.Join(lines, "\n")
	adjustOffset := func(off int) int {
		l, c := LineAndByteCol(off, text)
		adj, ok := adjustments[l]
		if !ok {
			return OffsetAtByteCol(l, c, newText)
		}
		nextCol := c
		if adj.delta > 0 {
			if c >= adj.threshold {
				nextCol = c + adj.delta
			}
		} else if c > adj.threshold {
			nextCol = max(adj.threshold, c+adj.delta)
		}
		return OffsetAtByteCol(l, nextCol, newText)
	}

	nextSel := make([]SelectionRange, len(norm))
	for i, sel := range norm {
		nextSel[i] = SelectionRange{
			Anchor: adjustOffset(sel.Anchor),
			Active: adjustOffset(sel.Active),
		}
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSel, newText),
	}
}

// --- 3. 多光标操作（可逆列扩展与匹配项） ---

// UpdateColumnCarets 执行 IDEA 风格可逆列光标扩展与回缩，保留起始视觉列宽。
func UpdateColumnCarets(down bool, text string, current []SelectionRange, anchorState *ColumnCaretAnchor) ([]SelectionRange, ColumnCaretAnchor) {
	// 获取每一行边界并初始化或沿用列光标锚点。
	bounds := ComputeLineBounds(text)
	primary := Collapsed(0)
	if len(current) > 0 {
		primary = current[0]
	}
	pLine, _ := LineAndByteCol(primary.Active, text)
	var base ColumnCaretAnchor
	if anchorState != nil {
		base = *anchorState
	} else {
		base = ColumnCaretAnchor{
			AnchorLine:  pLine,
			HeadLine:    pLine,
			TargetCells: cellsAtOffset(text, bounds[pLine], primary.Active),
		}
	}
	// 根据方向推进或收回 HeadLine。
	nextHead := base.HeadLine
	if down {
		nextHead = min(len(bounds)-1, base.HeadLine+1)
	} else {
		nextHead = max(0, base.HeadLine-1)
	}
	lower := min(base.AnchorLine, nextHead)
	upper := max(base.AnchorLine, nextHead)
	out := make([]SelectionRange, 0, upper-lower+1)
	for l := lower; l <= upper; l++ {
		off := offsetAtCells(text, bounds[l], base.TargetCells)
		out = append(out, Collapsed(off))
	}
	return out, ColumnCaretAnchor{
		AnchorLine:  base.AnchorLine,
		HeadLine:    nextHead,
		TargetCells: base.TargetCells,
	}
}

// SelectNextOccurrence 选中当前单词或追加下一个相同匹配项（环绕文档结尾）。
func SelectNextOccurrence(text string, selections []SelectionRange) []SelectionRange {
	// 单折叠光标首次触发时先选中当前单词。
	norm := NormalizeSelections(selections, text)
	first := norm[0]
	firstR := first.Ordered(len(text))
	if len(norm) == 1 && firstR.Start == firstR.End {
		if word, ok := WordRangeAt(firstR.Start, text); ok {
			return []SelectionRange{{Anchor: word.Start, Active: word.End}}
		}
		return norm
	}
	// 找到首个非空选区作为匹配模板。
	var needle string
	for _, sel := range norm {
		if !sel.IsEmpty() {
			r := sel.Ordered(len(text))
			needle = text[r.Start:r.End]
			break
		}
	}
	if needle == "" {
		return norm
	}
	matches := SearchRanges(needle, text)
	if len(matches) == 0 {
		return norm
	}
	type key struct{ s, e int }
	existing := make(map[key]struct{}, len(norm))
	for _, sel := range norm {
		r := sel.Ordered(len(text))
		existing[key{r.Start, r.End}] = struct{}{}
	}
	lastR := norm[len(norm)-1].Ordered(len(text))
	// 优先从最后一个选区之后查找，未命中则从文件头部环绕查找。
	candidates := make([]lang.TextRange, 0, len(matches))
	for _, m := range matches {
		if m.Start >= lastR.End {
			candidates = append(candidates, m)
		}
	}
	for _, m := range matches {
		if m.Start < lastR.End {
			candidates = append(candidates, m)
		}
	}
	for _, m := range candidates {
		if _, exists := existing[key{m.Start, m.End}]; !exists {
			next := append(slices.Clone(norm), SelectionRange{Anchor: m.Start, Active: m.End})
			return NormalizeSelections(next, text)
		}
	}
	return norm
}

// SelectAllOccurrences 选中文档中与当前选区或光标所在单词相同的全部匹配项。
func SelectAllOccurrences(text string, selections []SelectionRange) []SelectionRange {
	// 确定目标搜索词条。
	norm := NormalizeSelections(selections, text)
	primary := norm[0]
	ordered := primary.Ordered(len(text))
	needle := ""
	if ordered.End > ordered.Start {
		needle = text[ordered.Start:ordered.End]
	} else if word, ok := WordRangeAt(ordered.Start, text); ok {
		needle = text[word.Start:word.End]
	}
	if needle == "" {
		return norm
	}
	matches := SearchRanges(needle, text)
	if len(matches) == 0 {
		return norm
	}
	next := make([]SelectionRange, len(matches))
	for i, m := range matches {
		next[i] = SelectionRange{Anchor: m.Start, Active: m.End}
	}
	return NormalizeSelections(next, text)
}

// --- 4. 括号匹配与 AST 扩选 ---

// isNonCodeByte 判断给定字节索引是否落在任何非代码区间（注释/字符串/正则）内。
func isNonCodeByte(idx int, nonCode []lang.TextRange) bool {
	// 线性扫描非代码区间（数量通常很少且可快速命中）。
	for _, r := range nonCode {
		if idx >= r.Start && idx < r.End {
			return true
		}
	}
	return false
}

// matchingPartner 返回括号字符对应的配对符号及是否为左括号。
func matchingPartner(ch byte) (partner byte, isOpen bool, ok bool) {
	// 仅支持圆括号、方括号与花括号三种配对定界符。
	switch ch {
	case '(':
		return ')', true, true
	case '[':
		return ']', true, true
	case '{':
		return '}', true, true
	case ')':
		return '(', false, true
	case ']':
		return '[', false, true
	case '}':
		return '{', false, true
	default:
		return 0, false, false
	}
}

// FindEnclosingOpenBracket 向左跳过非代码区间并定位直接包裹当前光标的外层左括号字节偏移。
func FindEnclosingOpenBracket(offset int, source string, nonCode []lang.TextRange) (int, bool) {
	// 使用闭括号栈抵消已闭合的内层括号对。
	var closeStack []byte
	i := min(offset, len(source)) - 1
	for i >= 0 {
		if isNonCodeByte(i, nonCode) {
			i--
			continue
		}
		ch := source[i]
		partner, isOpen, ok := matchingPartner(ch)
		if ok {
			if !isOpen {
				closeStack = append(closeStack, ch)
			} else if len(closeStack) > 0 && closeStack[len(closeStack)-1] == partner {
				closeStack = closeStack[:len(closeStack)-1]
			} else {
				return i, true
			}
		}
		i--
	}
	return 0, false
}

// FindMatchingBracketOffset 查找光标当前位置或紧邻左侧括号的配对括号偏移。
func FindMatchingBracketOffset(offset int, source string, nonCode []lang.TextRange) (int, bool) {
	// 先检查光标右侧字符，再回退检查光标紧邻左侧字符。
	positions := [2]int{offset, offset - 1}
	for _, pos := range positions {
		if pos < 0 || pos >= len(source) || isNonCodeByte(pos, nonCode) {
			continue
		}
		ch := source[pos]
		targetChar, isOpen, ok := matchingPartner(ch)
		if !ok {
			continue
		}
		step := 1
		if !isOpen {
			step = -1
		}
		depth := 0
		idx := pos + step
		for idx >= 0 && idx < len(source) {
			if !isNonCodeByte(idx, nonCode) {
				cur := source[idx]
				if cur == ch {
					depth++
				} else if cur == targetChar {
					if depth == 0 {
						return idx, true
					}
					depth--
				}
			}
			idx += step
		}
	}
	return 0, false
}

// collectBracketPairRanges 收集全篇有效括号对的外层区间与去括号内部区间。
func collectBracketPairRanges(source string, nonCode []lang.TextRange) []lang.TextRange {
	// 维护左括号栈并产出内外部候选区间。
	type openEntry struct {
		ch    byte
		start int
	}
	var stack []openEntry
	var ranges []lang.TextRange
	for i := 0; i < len(source); i++ {
		if isNonCodeByte(i, nonCode) {
			continue
		}
		ch := source[i]
		if ch == '(' || ch == '[' || ch == '{' {
			stack = append(stack, openEntry{ch: ch, start: i})
		} else if expected, isOpen, ok := matchingPartner(ch); ok && !isOpen {
			for s := len(stack) - 1; s >= 0; s-- {
				if stack[s].ch == expected {
					openStart := stack[s].start
					stack = stack[:s]
					ranges = append(ranges, lang.TextRange{Start: openStart, End: i + 1})
					if i > openStart+1 {
						ranges = append(ranges, lang.TextRange{Start: openStart + 1, End: i})
					}
					break
				}
			}
		}
	}
	return ranges
}

// crossesStructuralBoundary 判断文本块范围（如单行或段落）是否与任意 AST 节点或括号区间发生跨边界部分重叠。
func crossesStructuralBoundary(line lang.TextRange, structural []lang.TextRange) bool {
	// 若区间 [s, e] 与 [line.Start, line.End) 首尾交叉，说明行/段截断了语法块边界。
	for _, r := range structural {
		if (r.Start >= line.Start && r.Start < line.End && r.End > line.End) ||
			(r.Start < line.Start && r.End > line.Start && r.End <= line.End) {
			return true
		}
	}
	return false
}

// collectTextHierarchyRanges 收集词、行、段落与全文通用扩选层级（自动过滤跨语法块边界的行/段候选）。
func collectTextHierarchyRanges(text string, sel SelectionRange, structural []lang.TextRange) []lang.TextRange {
	// 按 单词 -> 行内非空白 -> 整行 -> 空行分隔段落 -> 全文 顺序收集候选范围。
	var candidates []lang.TextRange
	ordered := sel.Ordered(len(text))
	if word, ok := WordRangeAt(ordered.Start, text); ok {
		candidates = append(candidates, word)
	}
	bounds := ComputeLineBounds(text)
	line, _ := LineAndByteCol(ordered.Start, text)
	lb := bounds[line]
	trimmedStart := lb.Start + leadingIndentBytes(text, lb)
	if trimmedStart < lb.End {
		trimmedRange := lang.TextRange{Start: trimmedStart, End: lb.End}
		if !crossesStructuralBoundary(trimmedRange, structural) {
			candidates = append(candidates, trimmedRange)
		}
	}
	if !crossesStructuralBoundary(lb, structural) {
		candidates = append(candidates, lb)
	}

	paraStart := line
	for paraStart > 0 && len(strings.TrimSpace(text[bounds[paraStart-1].Start:bounds[paraStart-1].End])) > 0 {
		paraStart--
	}
	paraEnd := line
	for paraEnd < len(bounds)-1 && len(strings.TrimSpace(text[bounds[paraEnd+1].Start:bounds[paraEnd+1].End])) > 0 {
		paraEnd++
	}
	if paraEnd >= paraStart {
		paraRange := lang.TextRange{Start: bounds[paraStart].Start, End: bounds[paraEnd].End}
		if !crossesStructuralBoundary(paraRange, structural) {
			candidates = append(candidates, paraRange)
		}
	}
	if len(text) > 0 {
		candidates = append(candidates, lang.TextRange{Start: 0, End: len(text)})
	}
	return candidates
}

// ComputeExpandedSelection 计算严格包含且大于当前选区的最小 AST/括号/文本层级范围。
func ComputeExpandedSelection(text string, sel SelectionRange, analyzer *lang.Analyzer) SelectionRange {
	// 汇总括号内外区间、语言 AST 作用域候选区间与通用文本层级。
	ordered := sel.Ordered(len(text))
	var nonCode []lang.TextRange
	if analyzer != nil && analyzer.NonCodeRanges != nil {
		nonCode = analyzer.NonCodeRanges(text)
	}
	structural := collectBracketPairRanges(text, nonCode)
	if analyzer != nil && analyzer.ASTScopes != nil {
		structural = append(structural, analyzer.ASTScopes(text, ordered)...)
	}
	candidates := collectTextHierarchyRanges(text, sel, structural)
	candidates = append(candidates, structural...)

	// 挑选严格包含并大于当前选区的最短候选区间。
	curLen := ordered.End - ordered.Start
	bestFound := false
	var best lang.TextRange
	for _, c := range candidates {
		if c.Start <= ordered.Start && c.End >= ordered.End && (c.End-c.Start) > curLen && (c.Start < ordered.Start || c.End > ordered.End) {
			if !bestFound || (c.End-c.Start) < (best.End-best.Start) {
				best = c
				bestFound = true
			}
		}
	}
	if !bestFound {
		return sel
	}
	// 保持原有选区方向（正向或反向）。
	if sel.Active < sel.Anchor {
		return SelectionRange{Anchor: best.End, Active: best.Start}
	}
	return SelectionRange{Anchor: best.Start, Active: best.End}
}

// ComputeActiveOutlineIndex 返回光标位置所属的最近前置大纲条目索引。
func ComputeActiveOutlineIndex(items []lang.OutlineItem, cursorOffset int) int {
	// 无大纲条目时返回 -1。
	if len(items) == 0 {
		return -1
	}
	active := -1
	for i, item := range items {
		if item.Offset <= cursorOffset {
			active = i
		} else {
			break
		}
	}
	return active
}

// --- 5. 多光标常规输入、退格、前删、回车与缩进 ---

// ReplaceSelectionsWithText 将所有选区同时替换为相同文本（用于多光标打字或粘贴）。
func ReplaceSelectionsWithText(text string, selections []SelectionRange, insert string) TextEditResult {
	// 按顺序扫描选区拼接新字符串，并记录每个光标落点。
	norm := NormalizeSelections(selections, text)
	var sb strings.Builder
	cursor := 0
	nextCarets := make([]SelectionRange, 0, len(norm))
	for _, sel := range norm {
		r := sel.Ordered(len(text))
		sb.WriteString(text[cursor:r.Start])
		sb.WriteString(insert)
		nextCarets = append(nextCarets, Collapsed(sb.Len()))
		cursor = r.End
	}
	sb.WriteString(text[cursor:])
	newText := sb.String()
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextCarets, newText),
	}
}

// InsertNewlineAutoIndent 在每个光标处换行并自动继承当前行前导缩进（若前字符为开括号则可顺滑保持）。
func InsertNewlineAutoIndent(text string, selections []SelectionRange) TextEditResult {
	// 逐选区计算所在行缩进并替换为换行加缩进。
	norm := NormalizeSelections(selections, text)
	bounds := ComputeLineBounds(text)
	var sb strings.Builder
	cursor := 0
	nextCarets := make([]SelectionRange, 0, len(norm))
	for _, sel := range norm {
		r := sel.Ordered(len(text))
		line, _ := LineAndByteCol(r.Start, text)
		indent := text[bounds[line].Start : bounds[line].Start+leadingIndentBytes(text, bounds[line])]
		sb.WriteString(text[cursor:r.Start])
		sb.WriteByte('\n')
		sb.WriteString(indent)
		nextCarets = append(nextCarets, Collapsed(sb.Len()))
		cursor = r.End
	}
	sb.WriteString(text[cursor:])
	newText := sb.String()
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextCarets, newText),
	}
}

// DeleteBackward 在所有选区上执行退格（有选区删选区，折叠光标删前一个 UTF-8 符文）。
func DeleteBackward(text string, selections []SelectionRange) TextEditResult {
	// 计算每个选区实际将被删除的闭开字节区间。
	norm := NormalizeSelections(selections, text)
	delRanges := make([]lang.TextRange, len(norm))
	for i, sel := range norm {
		r := sel.Ordered(len(text))
		if r.End > r.Start {
			delRanges[i] = r
		} else if r.Start > 0 {
			_, size := utf8.DecodeLastRuneInString(text[:r.Start])
			delRanges[i] = lang.TextRange{Start: r.Start - size, End: r.Start}
		} else {
			delRanges[i] = lang.TextRange{Start: 0, End: 0}
		}
	}
	return applyDeletions(text, delRanges)
}

// DeleteForward 在所有选区上执行前向删除（有选区删选区，折叠光标删后一个 UTF-8 符文）。
func DeleteForward(text string, selections []SelectionRange) TextEditResult {
	// 计算每个选区实际将被前删的字节区间。
	norm := NormalizeSelections(selections, text)
	delRanges := make([]lang.TextRange, len(norm))
	for i, sel := range norm {
		r := sel.Ordered(len(text))
		if r.End > r.Start {
			delRanges[i] = r
		} else if r.Start < len(text) {
			_, size := utf8.DecodeRuneInString(text[r.Start:])
			delRanges[i] = lang.TextRange{Start: r.Start, End: r.Start + size}
		} else {
			delRanges[i] = lang.TextRange{Start: len(text), End: len(text)}
		}
	}
	return applyDeletions(text, delRanges)
}

// applyDeletions 统一应用一组升序删除区间并返回更新后的文本与折叠光标。
func applyDeletions(text string, delRanges []lang.TextRange) TextEditResult {
	// 跳过被前一段删除覆盖的重叠尾部并拼接保留文本。
	var sb strings.Builder
	cursor := 0
	nextCarets := make([]SelectionRange, 0, len(delRanges))
	for _, r := range delRanges {
		s := max(cursor, r.Start)
		e := max(s, r.End)
		sb.WriteString(text[cursor:s])
		nextCarets = append(nextCarets, Collapsed(sb.Len()))
		cursor = e
	}
	sb.WriteString(text[cursor:])
	newText := sb.String()
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextCarets, newText),
	}
}

// IndentLines 针对 Tab 键执行智能缩进（有选区则整行缩进，否则插入 Tab 或 2/4 空格）。
func IndentLines(text string, selections []SelectionRange, tabStr string) TextEditResult {
	// 若全为折叠光标，直接按多光标插入缩进字符串。
	norm := NormalizeSelections(selections, text)
	hasSelection := false
	for _, sel := range norm {
		if !sel.IsEmpty() {
			hasSelection = true
			break
		}
	}
	if !hasSelection {
		return ReplaceSelectionsWithText(text, norm, tabStr)
	}
	lines := strings.Split(text, "\n")
	targetLines := uniqueSelectedLines(text, norm)
	shifted := make(map[int]int, len(targetLines))
	for _, l := range targetLines {
		lines[l] = tabStr + lines[l]
		shifted[l] = len(tabStr)
	}
	newText := strings.Join(lines, "\n")
	nextSel := make([]SelectionRange, len(norm))
	for i, sel := range norm {
		al, ac := LineAndByteCol(sel.Anchor, text)
		cl, cc := LineAndByteCol(sel.Active, text)
		nextSel[i] = SelectionRange{
			Anchor: OffsetAtByteCol(al, ac+shifted[al], newText),
			Active: OffsetAtByteCol(cl, cc+shifted[cl], newText),
		}
	}
	return TextEditResult{Text: newText, Selections: NormalizeSelections(nextSel, newText)}
}

// OutdentLines 针对 Shift+Tab 执行反向缩进，移除选中行首最多 4 个空格或 1 个制表符。
func OutdentLines(text string, selections []SelectionRange) TextEditResult {
	// 对涉及的每一行剥离一个缩进单位并同步修正列号。
	norm := NormalizeSelections(selections, text)
	lines := strings.Split(text, "\n")
	targetLines := uniqueSelectedLines(text, norm)
	removed := make(map[int]int, len(targetLines))
	for _, l := range targetLines {
		line := lines[l]
		cut := 0
		if strings.HasPrefix(line, "\t") {
			cut = 1
		} else {
			for cut < 4 && cut < len(line) && line[cut] == ' ' {
				cut++
			}
		}
		if cut > 0 {
			lines[l] = line[cut:]
			removed[l] = cut
		}
	}
	newText := strings.Join(lines, "\n")
	nextSel := make([]SelectionRange, len(norm))
	for i, sel := range norm {
		al, ac := LineAndByteCol(sel.Anchor, text)
		cl, cc := LineAndByteCol(sel.Active, text)
		nextSel[i] = SelectionRange{
			Anchor: OffsetAtByteCol(al, max(0, ac-removed[al]), newText),
			Active: OffsetAtByteCol(cl, max(0, cc-removed[cl]), newText),
		}
	}
	return TextEditResult{Text: newText, Selections: NormalizeSelections(nextSel, newText)}
}

// SameWordHighlights 计算当前光标所在词或单行选区在全篇中的其余匹配高亮区间（排除当前选区自身）。
func SameWordHighlights(text string, selections []SelectionRange) []lang.TextRange {
	// 仅在单光标/单选区时提供同词全局高亮。
	if len(selections) != 1 || len(text) == 0 {
		return nil
	}
	sel := selections[0]
	ordered := sel.Ordered(len(text))
	var target lang.TextRange
	var needle string
	if ordered.End > ordered.Start {
		// 选区过长或包含换行符时不做全篇匹配。
		seg := text[ordered.Start:ordered.End]
		if len(seg) > 64 || strings.ContainsRune(seg, '\n') || strings.TrimSpace(seg) == "" {
			return nil
		}
		target = ordered
		needle = seg
	} else {
		word, ok := WordRangeAt(ordered.Start, text)
		if !ok {
			return nil
		}
		target = word
		needle = text[word.Start:word.End]
	}
	all := SearchRanges(needle, text)
	if len(all) <= 1 {
		return nil
	}
	out := make([]lang.TextRange, 0, len(all)-1)
	for _, m := range all {
		if m.Start == target.Start && m.End == target.End {
			continue
		}
		out = append(out, m)
	}
	return out
}

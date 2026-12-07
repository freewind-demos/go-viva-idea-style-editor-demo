package editor

import (
	"slices"
	"strings"

	"go-viva-idea-style-editor-demo/internal/keymap"
	"go-viva-idea-style-editor-demo/internal/lang"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/text/find"
)

// ActiveOverlay 表示当前编辑器上方激活的浮层或内嵌工具栏上下文。
type ActiveOverlay string

const (
	// OverlayNone 表示无浮层打开，Esc 将作用于折叠选区与多光标。
	OverlayNone ActiveOverlay = "none"
	// OverlayFind 表示内嵌查找栏处于激活态。
	OverlayFind ActiveOverlay = "find"
	// OverlayReplace 表示内嵌查找替换栏处于激活态。
	OverlayReplace ActiveOverlay = "replace"
	// OverlayGotoLine 表示跳转到指定行输入条处于激活态。
	OverlayGotoLine ActiveOverlay = "gotoLine"
	// OverlayOutline 表示文件结构大纲弹窗处于激活态。
	OverlayOutline ActiveOverlay = "outline"
)

// HistoryEntry 保存单次可撤销编辑前的文本与多光标选区快照。
type HistoryEntry struct {
	// Text 为变更前的完整源码文本。
	Text string
	// Selections 为变更前的选区集合。
	Selections []SelectionRange
}

// OutlineState 保存当前文档结构大纲条目、打开状态及光标高亮索引。
type OutlineState struct {
	// Open 指示大纲弹窗当前是否显示。
	Open bool
	// Items 为当前语言解析出的大纲符号列表。
	Items []lang.OutlineItem
	// ActiveIndex 为当前光标所处的最近条目索引（-1 表示无）。
	ActiveIndex int
}

// State 持有整个 IDEA 风格编辑器的完整文档、多光标、历史栈、快捷键与浮层状态。
type State struct {
	// LanguageID 为当前选择的语言模式标识。
	LanguageID lang.LanguageID
	// Analyzer 为当前激活的语言语义分析器。
	Analyzer *lang.Analyzer
	// Text 为当前文档完整 UTF-8 内容。
	Text string
	// Selections 为当前规范化排序后的多光标/选区列表。
	Selections []SelectionRange
	// EditorFocused 指示主代码编辑区当前是否拥有键盘焦点。
	EditorFocused bool
	// ActiveOverlay 记录当前打开的交互浮层（决定 Esc 优先关浮层还是折叠光标）。
	ActiveOverlay ActiveOverlay
	// Outline 保存结构大纲列表与当前条目位置。
	Outline OutlineState

	// ColumnCaretAnchor 保存可逆列扩展多光标锚点。
	ColumnCaretAnchor *ColumnCaretAnchor
	// SelectionHistory 保存 AST 扩选历史栈（供 ⇧⌘E 逐层缩小）。
	SelectionHistory []SelectionRange
	// BracketHistory 保存外层括号跳转历史栈（供 ⇧⌘[ 逐层内收）。
	BracketHistory []SelectionRange
	// OccurrenceHistory 保存多光标匹配项扩展历史栈（供 ⌃⇧G 逐次回退）。
	OccurrenceHistory [][]SelectionRange
	// CursorHistory 保存光标跳转轨迹栈（支持 Cursor Undo 回退历史光标位置）。
	CursorHistory [][]SelectionRange

	// UndoStack 与 RedoStack 保存文本编辑的撤销/重做历史。
	UndoStack []HistoryEntry
	RedoStack []HistoryEntry

	// Bindings 为当前生效的 33 条快捷键配置映射。
	Bindings map[keymap.CommandID]keymap.Binding
	// SelectionModifier 为可配置的“跳转时同时选中”修饰符（默认 Shift）。
	SelectionModifier keymap.Modifier
	// KeymapConfigPath 为当前仓库根目录下 keymap.json 的持久化路径（空字符串表示纯内存测试模式）。
	KeymapConfigPath string
	// RecordingCommand 非空时表示右侧面板正处于录制该命令新快捷键的状态。
	RecordingCommand keymap.CommandID

	// LastCommand 记录最近一次执行的命令 ID（用于底部状态栏即时反馈）。
	LastCommand keymap.CommandID
	// LastExtend 记录最近一次命令是否触发了扩选修饰。
	LastExtend bool

	// FindSession 复用 Viva 的查找会话引擎管理匹配与替换。
	FindSession find.Session
	// FindMatchIndex 记录当前选中的查找命中序号（0-based，-1 表示无）。
	FindMatchIndex int
	// GotoLineText 保存 Goto Line 输入框中的文本。
	GotoLineText string

	// OnDocumentChanged 当文本或光标发生变化时可选回调（用于滚动跟随等视图同步）。
	OnCaretReveal func(offset int)
}

// NewState 创建一个带默认 Go 示例、默认 macOS 键位与语言分析器的编辑器状态实例。
func NewState(langID lang.LanguageID) *State {
	// 获取目标语言分析器并初始化初始文档和光标。
	analyzer := lang.GetAnalyzer(langID)
	s := &State{
		LanguageID:        analyzer.ID,
		Analyzer:          analyzer,
		Text:              analyzer.SampleCode,
		Selections:        []SelectionRange{Collapsed(0)},
		EditorFocused:     true,
		ActiveOverlay:     OverlayNone,
		Bindings:          keymap.DefaultMacBindings(),
		SelectionModifier: keymap.ModShift,
		FindMatchIndex:    -1,
	}
	// 默认把光标定位到一个有语义的演示位置（若有 main 函数或第 1 行末尾）。
	if idx := strings.Index(s.Text, "Summary()"); idx >= 0 {
		s.Selections = []SelectionRange{Collapsed(idx)}
	}
	s.syncOutline(false)
	return s
}

// Capabilities 返回当前语言分析器开启的语义能力集合。
func (s *State) Capabilities() keymap.Capabilities {
	// 分析器为空时退化为全关闭纯文本能力集。
	if s.Analyzer == nil {
		return keymap.Capabilities{}
	}
	return s.Analyzer.Capabilities
}

// SwitchLanguage 切换到新的语言模式并载入对应演示样例，自动裁剪不支持的命令与浮层。
func (s *State) SwitchLanguage(langID lang.LanguageID) {
	// 切换分析器并重置文档与可逆历史栈（保留用户自定义的快捷键配置）。
	analyzer := lang.GetAnalyzer(langID)
	s.LanguageID = analyzer.ID
	s.Analyzer = analyzer
	s.Text = analyzer.SampleCode
	s.Selections = []SelectionRange{Collapsed(0)}
	s.ActiveOverlay = OverlayNone
	s.clearAllStacks()
	s.UndoStack = nil
	s.RedoStack = nil
	s.CursorHistory = nil
	s.LastCommand = ""
	s.LastExtend = false
	// 若切到有代表性函数的示例，把默认光标放在函数体内部方便直接体验 ⌘E / ⌘[ / ⌃G。
	if idx := strings.Index(s.Text, "Summary()"); idx >= 0 {
		s.Selections = []SelectionRange{Collapsed(idx)}
	} else if idx := strings.Index(s.Text, "items.filter"); idx >= 0 {
		s.Selections = []SelectionRange{Collapsed(idx)}
	} else if idx := strings.Index(s.Text, "clone_below"); idx >= 0 {
		s.Selections = []SelectionRange{Collapsed(idx)}
	}
	s.syncOutline(false)
	s.SyncFind()
	s.revealPrimary()
}

// SetText 直接替换文档内容并归一化光标选区。
func (s *State) SetText(text string, recordUndo bool) {
	// 需要记录撤销时先保存旧快照。
	if recordUndo && text != s.Text {
		s.pushUndo()
	}
	s.Text = text
	s.Selections = NormalizeSelections(s.Selections, s.Text)
	s.clearAllStacks()
	s.syncOutline(s.ActiveOverlay == OverlayOutline)
	s.SyncFind()
}

// SetSelections 直接更新当前光标/选区集合并清理临时扩展栈。
func (s *State) SetSelections(selections []SelectionRange) {
	// 规范化后更新选区与大纲激活项。
	s.Selections = NormalizeSelections(selections, s.Text)
	s.clearAllStacks()
	s.syncOutline(s.ActiveOverlay == OverlayOutline)
}

// Primary 返回主光标/选区（始终保证非 nil 有效值）。
func (s *State) Primary() SelectionRange {
	// 列表为空时返回文档起点折叠光标。
	if len(s.Selections) == 0 {
		return Collapsed(0)
	}
	return s.Selections[0]
}

// clearAllStacks 清空四类临时可逆交互栈。
func (s *State) clearAllStacks() {
	// 在普通移动或文本编辑后重置列锚点、扩选栈、括号栈与匹配项栈。
	s.ColumnCaretAnchor = nil
	s.SelectionHistory = nil
	s.BracketHistory = nil
	s.OccurrenceHistory = nil
}

// clearStacksExcept 清空除指定栈以外的其余临时可逆栈。
func (s *State) clearStacksExcept(keep string) {
	// 仅保留本次连续操作所属的栈。
	if keep != "column" {
		s.ColumnCaretAnchor = nil
	}
	if keep != "selection" {
		s.SelectionHistory = nil
	}
	if keep != "bracket" {
		s.BracketHistory = nil
	}
	if keep != "occurrence" {
		s.OccurrenceHistory = nil
	}
}

// pushUndo 将当前文本与选区压入撤销栈，并清空重做栈。
func (s *State) pushUndo() {
	// 限制最大撤销步数为 200 步以控制内存占用。
	if len(s.UndoStack) >= 200 {
		s.UndoStack = s.UndoStack[1:]
	}
	s.UndoStack = append(s.UndoStack, HistoryEntry{
		Text:       s.Text,
		Selections: slices.Clone(s.Selections),
	})
	s.RedoStack = nil
}

// pushCursorHistory 记录跳转前的光标集合以支持 Cursor Undo。
func (s *State) pushCursorHistory(prev []SelectionRange) {
	// 与栈顶完全相同时不重复压栈。
	if len(s.CursorHistory) > 0 && slices.Equal(s.CursorHistory[len(s.CursorHistory)-1], prev) {
		return
	}
	if len(s.CursorHistory) >= 64 {
		s.CursorHistory = s.CursorHistory[1:]
	}
	s.CursorHistory = append(s.CursorHistory, slices.Clone(prev))
}

// CursorUndo 回退到上一次光标位置（不影响文本内容）。
func (s *State) CursorUndo() bool {
	// 若光标历史栈为空则无法回退。
	if len(s.CursorHistory) == 0 {
		return false
	}
	last := s.CursorHistory[len(s.CursorHistory)-1]
	s.CursorHistory = s.CursorHistory[:len(s.CursorHistory)-1]
	s.Selections = NormalizeSelections(last, s.Text)
	s.clearAllStacks()
	s.syncOutline(s.ActiveOverlay == OverlayOutline)
	s.revealPrimary()
	return true
}

// Undo 执行文本与多光标快照撤销。
func (s *State) Undo() bool {
	// 空栈时直接返回 false。
	if len(s.UndoStack) == 0 {
		return false
	}
	entry := s.UndoStack[len(s.UndoStack)-1]
	s.UndoStack = s.UndoStack[:len(s.UndoStack)-1]
	s.RedoStack = append(s.RedoStack, HistoryEntry{
		Text:       s.Text,
		Selections: slices.Clone(s.Selections),
	})
	s.Text = entry.Text
	s.Selections = NormalizeSelections(entry.Selections, s.Text)
	s.clearAllStacks()
	s.syncOutline(s.ActiveOverlay == OverlayOutline)
	s.SyncFind()
	s.revealPrimary()
	return true
}

// Redo 执行文本与多光标快照重做。
func (s *State) Redo() bool {
	// 空栈时直接返回 false。
	if len(s.RedoStack) == 0 {
		return false
	}
	entry := s.RedoStack[len(s.RedoStack)-1]
	s.RedoStack = s.RedoStack[:len(s.RedoStack)-1]
	s.UndoStack = append(s.UndoStack, HistoryEntry{
		Text:       s.Text,
		Selections: slices.Clone(s.Selections),
	})
	s.Text = entry.Text
	s.Selections = NormalizeSelections(entry.Selections, s.Text)
	s.clearAllStacks()
	s.syncOutline(s.ActiveOverlay == OverlayOutline)
	s.SyncFind()
	s.revealPrimary()
	return true
}

// syncOutline 根据当前语言、文本与主光标位置同步结构大纲条目与高亮项。
func (s *State) syncOutline(open bool) {
	// 若当前语言未实现大纲提取，则关闭大纲并清空条目。
	if s.Analyzer == nil || s.Analyzer.ExtractOutline == nil {
		s.Outline = OutlineState{Open: false, Items: nil, ActiveIndex: -1}
		return
	}
	items := s.Analyzer.ExtractOutline(s.Text)
	active := ComputeActiveOutlineIndex(items, s.Primary().Active)
	s.Outline = OutlineState{
		Open:        open && len(items) > 0,
		Items:       items,
		ActiveIndex: active,
	}
}

// revealPrimary 通知视图层滚动确保主光标可见。
func (s *State) revealPrimary() {
	// 回调存在时传递主光标活动字节偏移。
	if s.OnCaretReveal != nil {
		s.OnCaretReveal(s.Primary().Active)
	}
}

// applyEditResult 统一提交一次文本变更操作（压入撤销栈、同步大纲、清空临时栈）。
func (s *State) applyEditResult(res TextEditResult, cmd keymap.CommandID) {
	// 若文本与选区均未发生变化，仅记录最近命令。
	normSel := NormalizeSelections(res.Selections, res.Text)
	if res.Text != s.Text {
		s.pushUndo()
		s.Text = res.Text
	}
	s.Selections = normSel
	s.clearAllStacks()
	s.LastCommand = cmd
	s.LastExtend = false
	s.syncOutline(s.ActiveOverlay == OverlayOutline)
	s.SyncFind()
	s.revealPrimary()
}

// ExecuteCommand 执行 33 条 IDEA 风格快捷键命令之一，并返回状态是否实际变化。
func (s *State) ExecuteCommand(cmd keymap.CommandID, extend bool) bool {
	// 检查该命令在当前语言能力下是否启用。
	if !keymap.IsCommandEnabled(cmd, s.Capabilities()) {
		return false
	}
	norm := NormalizeSelections(s.Selections, s.Text)
	primary := norm[0]

	switch cmd {
	case keymap.CmdCollapseToSingleCursor:
		// 优先关闭激活的浮层上下文。
		if s.ActiveOverlay != OverlayNone {
			s.ActiveOverlay = OverlayNone
			s.Outline.Open = false
			s.LastCommand = cmd
			s.LastExtend = false
			return true
		}
		hasSelection := false
		for _, sel := range norm {
			if !sel.IsEmpty() {
				hasSelection = true
				break
			}
		}
		if !hasSelection && len(norm) <= 1 {
			return false
		}
		s.Selections = []SelectionRange{Collapsed(primary.Active)}
		s.clearAllStacks()
		s.LastCommand = cmd
		s.LastExtend = false
		s.syncOutline(false)
		return true

	case keymap.CmdOpenFind:
		// 若当前有单行非空选区，自动带入查找输入框。
		s.seedFindFromSelection()
		s.ActiveOverlay = OverlayFind
		s.Outline.Open = false
		s.LastCommand = cmd
		s.LastExtend = false
		s.SyncFind()
		return true

	case keymap.CmdOpenReplace:
		// 切换到查找与替换栏。
		s.seedFindFromSelection()
		s.ActiveOverlay = OverlayReplace
		s.Outline.Open = false
		s.LastCommand = cmd
		s.LastExtend = false
		s.SyncFind()
		return true

	case keymap.CmdGotoLine:
		// 打开跳转到行输入框并预填当前 1-based 行号。
		curLine, _ := LineAndByteCol(primary.Active, s.Text)
		s.GotoLineText = intToString(curLine + 1)
		s.ActiveOverlay = OverlayGotoLine
		s.Outline.Open = false
		s.LastCommand = cmd
		s.LastExtend = false
		return true

	case keymap.CmdShowOutline:
		// 切换大纲弹窗开关；无大纲条目时不打开空浮层。
		nextOpen := s.ActiveOverlay != OverlayOutline
		s.syncOutline(nextOpen)
		if s.Outline.Open {
			s.ActiveOverlay = OverlayOutline
		} else {
			s.ActiveOverlay = OverlayNone
		}
		s.LastCommand = cmd
		s.LastExtend = false
		return true

	// 光标与词导航（全部支持 Shift 扩选）
	case keymap.CmdMoveToLineStart:
		return s.applyNavResult(MoveToLineStart(s.Text, norm, extend), cmd, extend, false)
	case keymap.CmdMoveToLineEnd:
		return s.applyNavResult(MoveToLineEnd(s.Text, norm, extend), cmd, extend, false)
	case keymap.CmdMoveToFileStart:
		return s.applyNavResult(MoveToFileStart(s.Text, norm, extend), cmd, extend, true)
	case keymap.CmdMoveToFileEnd:
		return s.applyNavResult(MoveToFileEnd(s.Text, norm, extend), cmd, extend, true)
	case keymap.CmdMoveWordLeft:
		return s.applyNavResult(MoveWordLeft(s.Text, norm, extend), cmd, extend, false)
	case keymap.CmdMoveWordRight:
		return s.applyNavResult(MoveWordRight(s.Text, norm, extend), cmd, extend, false)

	// 行编辑
	case keymap.CmdDeleteLine:
		s.applyEditResult(DeleteLines(s.Text, norm), cmd)
		return true
	case keymap.CmdDuplicateLine:
		s.applyEditResult(DuplicateLines(s.Text, norm), cmd)
		return true
	case keymap.CmdSplitLine:
		s.applyEditResult(SplitLines(s.Text, norm), cmd)
		return true
	case keymap.CmdJoinLines:
		s.applyEditResult(JoinLines(s.Text, norm), cmd)
		return true
	case keymap.CmdInsertLineBelow:
		s.applyEditResult(InsertLineBelow(s.Text, norm), cmd)
		return true
	case keymap.CmdInsertLineAbove:
		s.applyEditResult(InsertLineAbove(s.Text, norm), cmd)
		return true
	case keymap.CmdMoveLineUp:
		s.applyEditResult(MoveLines(true, s.Text, norm), cmd)
		return true
	case keymap.CmdMoveLineDown:
		s.applyEditResult(MoveLines(false, s.Text, norm), cmd)
		return true
	case keymap.CmdToggleLineComment:
		prefix := ""
		if s.Analyzer != nil {
			prefix = s.Analyzer.CommentPrefix
		}
		s.applyEditResult(ToggleLineComments(s.Text, norm, prefix), cmd)
		return true
	case keymap.CmdFormatCode:
		if s.Analyzer == nil || s.Analyzer.FormatDocument == nil {
			return false
		}
		res := s.Analyzer.FormatDocument(s.Text, primary.Active)
		s.applyEditResult(TextEditResult{
			Text:       res.Text,
			Selections: []SelectionRange{Collapsed(res.Caret)},
		}, cmd)
		return true

	// 多光标
	case keymap.CmdCloneCaretBelow, keymap.CmdCloneCaretAbove:
		nextSel, nextAnchor := UpdateColumnCarets(cmd == keymap.CmdCloneCaretBelow, s.Text, norm, s.ColumnCaretAnchor)
		s.Selections = NormalizeSelections(nextSel, s.Text)
		s.clearStacksExcept("column")
		s.ColumnCaretAnchor = &nextAnchor
		s.LastCommand = cmd
		s.LastExtend = false
		s.syncOutline(s.ActiveOverlay == OverlayOutline)
		s.revealPrimary()
		return true

	case keymap.CmdSelectNextOccurrence:
		next := SelectNextOccurrence(s.Text, norm)
		if slices.Equal(next, norm) {
			s.clearStacksExcept("occurrence")
			s.LastCommand = cmd
			s.LastExtend = false
			return false
		}
		s.OccurrenceHistory = append(s.OccurrenceHistory, slices.Clone(norm))
		s.Selections = next
		s.clearStacksExcept("occurrence")
		s.LastCommand = cmd
		s.LastExtend = false
		s.syncOutline(s.ActiveOverlay == OverlayOutline)
		s.revealPrimary()
		return true

	case keymap.CmdUnselectOccurrence:
		var next []SelectionRange
		if len(s.OccurrenceHistory) > 0 {
			next = s.OccurrenceHistory[len(s.OccurrenceHistory)-1]
			s.OccurrenceHistory = s.OccurrenceHistory[:len(s.OccurrenceHistory)-1]
		} else if len(norm) > 1 {
			next = norm[:len(norm)-1]
		} else if !primary.IsEmpty() {
			next = []SelectionRange{Collapsed(primary.Active)}
		} else {
			return false
		}
		s.Selections = NormalizeSelections(next, s.Text)
		s.clearStacksExcept("occurrence")
		s.LastCommand = cmd
		s.LastExtend = false
		s.syncOutline(s.ActiveOverlay == OverlayOutline)
		s.revealPrimary()
		return true

	case keymap.CmdSelectAllOccurrences:
		next := SelectAllOccurrences(s.Text, norm)
		s.Selections = next
		s.clearAllStacks()
		s.LastCommand = cmd
		s.LastExtend = false
		s.syncOutline(s.ActiveOverlay == OverlayOutline)
		s.revealPrimary()
		return true

	// AST、括号与大纲跳转
	case keymap.CmdExpandSelection:
		expanded := ComputeExpandedSelection(s.Text, primary, s.Analyzer)
		if expanded == primary {
			s.clearStacksExcept("selection")
			s.LastCommand = cmd
			s.LastExtend = false
			return false
		}
		s.SelectionHistory = append(s.SelectionHistory, primary)
		s.Selections = []SelectionRange{expanded}
		s.clearStacksExcept("selection")
		s.LastCommand = cmd
		s.LastExtend = false
		s.syncOutline(s.ActiveOverlay == OverlayOutline)
		s.revealPrimary()
		return true

	case keymap.CmdShrinkSelection:
		if len(s.SelectionHistory) == 0 {
			s.clearStacksExcept("selection")
			s.LastCommand = cmd
			s.LastExtend = false
			return false
		}
		prev := s.SelectionHistory[len(s.SelectionHistory)-1]
		s.SelectionHistory = s.SelectionHistory[:len(s.SelectionHistory)-1]
		s.Selections = NormalizeSelections([]SelectionRange{prev}, s.Text)
		s.clearStacksExcept("selection")
		s.LastCommand = cmd
		s.LastExtend = false
		s.syncOutline(s.ActiveOverlay == OverlayOutline)
		s.revealPrimary()
		return true

	case keymap.CmdJumpToEnclosingOpenBracket:
		var nonCode []lang.TextRange
		if s.Analyzer != nil && s.Analyzer.NonCodeRanges != nil {
			nonCode = s.Analyzer.NonCodeRanges(s.Text)
		}
		openOff, ok := FindEnclosingOpenBracket(primary.Active, s.Text, nonCode)
		if !ok {
			s.LastCommand = cmd
			s.LastExtend = extend
			return false
		}
		s.pushCursorHistory(norm)
		s.BracketHistory = append(s.BracketHistory, primary)
		nextSel := Collapsed(openOff)
		if extend {
			nextSel = SelectionRange{Anchor: primary.Anchor, Active: openOff}
		}
		s.Selections = []SelectionRange{nextSel}
		s.clearStacksExcept("bracket")
		s.LastCommand = cmd
		s.LastExtend = extend
		s.syncOutline(s.ActiveOverlay == OverlayOutline)
		s.revealPrimary()
		return true

	case keymap.CmdJumpToInnerBracket:
		if len(s.BracketHistory) == 0 {
			s.LastCommand = cmd
			s.LastExtend = false
			return false
		}
		prev := s.BracketHistory[len(s.BracketHistory)-1]
		s.BracketHistory = s.BracketHistory[:len(s.BracketHistory)-1]
		s.Selections = NormalizeSelections([]SelectionRange{prev}, s.Text)
		s.clearStacksExcept("bracket")
		s.LastCommand = cmd
		s.LastExtend = false
		s.syncOutline(s.ActiveOverlay == OverlayOutline)
		s.revealPrimary()
		return true

	case keymap.CmdJumpToMatchingBracket:
		var nonCode []lang.TextRange
		if s.Analyzer != nil && s.Analyzer.NonCodeRanges != nil {
			nonCode = s.Analyzer.NonCodeRanges(s.Text)
		}
		matchOff, ok := FindMatchingBracketOffset(primary.Active, s.Text, nonCode)
		if !ok {
			s.LastCommand = cmd
			s.LastExtend = extend
			return false
		}
		s.pushCursorHistory(norm)
		nextSel := Collapsed(matchOff)
		if extend {
			nextSel = SelectionRange{Anchor: primary.Anchor, Active: matchOff}
		}
		s.Selections = []SelectionRange{nextSel}
		s.clearAllStacks()
		s.LastCommand = cmd
		s.LastExtend = extend
		s.syncOutline(s.ActiveOverlay == OverlayOutline)
		s.revealPrimary()
		return true

	case keymap.CmdPrevOutlineItem:
		s.syncOutline(s.ActiveOverlay == OverlayOutline)
		var target *lang.OutlineItem
		for i := len(s.Outline.Items) - 1; i >= 0; i-- {
			if s.Outline.Items[i].Offset < primary.Active {
				item := s.Outline.Items[i]
				target = &item
				break
			}
		}
		if target == nil {
			s.LastCommand = cmd
			s.LastExtend = false
			return false
		}
		s.pushCursorHistory(norm)
		s.Selections = []SelectionRange{Collapsed(target.Offset)}
		s.clearAllStacks()
		s.LastCommand = cmd
		s.LastExtend = false
		s.syncOutline(s.ActiveOverlay == OverlayOutline)
		s.revealPrimary()
		return true

	case keymap.CmdNextOutlineItem:
		s.syncOutline(s.ActiveOverlay == OverlayOutline)
		var target *lang.OutlineItem
		for i := 0; i < len(s.Outline.Items); i++ {
			if s.Outline.Items[i].Offset > primary.Active {
				item := s.Outline.Items[i]
				target = &item
				break
			}
		}
		if target == nil {
			s.LastCommand = cmd
			s.LastExtend = false
			return false
		}
		s.pushCursorHistory(norm)
		s.Selections = []SelectionRange{Collapsed(target.Offset)}
		s.clearAllStacks()
		s.LastCommand = cmd
		s.LastExtend = false
		s.syncOutline(s.ActiveOverlay == OverlayOutline)
		s.revealPrimary()
		return true
	}

	return false
}

// applyNavResult 提交一次导航结果并在需要时记录光标历史。
func (s *State) applyNavResult(next []SelectionRange, cmd keymap.CommandID, extend bool, recordCursorHistory bool) bool {
	// 仅在光标位置变化时记录跳转前轨迹。
	normNext := NormalizeSelections(next, s.Text)
	if recordCursorHistory && !slices.Equal(normNext, s.Selections) {
		s.pushCursorHistory(s.Selections)
	}
	s.Selections = normNext
	s.clearAllStacks()
	s.LastCommand = cmd
	s.LastExtend = extend
	s.syncOutline(s.ActiveOverlay == OverlayOutline)
	s.revealPrimary()
	return true
}

// JumpToLine 确认 Goto Line 跳转并关闭浮层。
func (s *State) JumpToLine(line1Based int) {
	// 记录跳转前光标以便 Cursor Undo 回退。
	s.pushCursorHistory(s.Selections)
	s.Selections = GotoLine(s.Text, line1Based)
	s.ActiveOverlay = OverlayNone
	s.clearAllStacks()
	s.LastCommand = keymap.CmdGotoLine
	s.LastExtend = false
	s.syncOutline(false)
	s.revealPrimary()
}

// JumpToOutlineIndex 点击或回车确认某条大纲符号后跳转到其声明位置并关闭弹窗。
func (s *State) JumpToOutlineIndex(index int) bool {
	// 索引越界检查。
	if index < 0 || index >= len(s.Outline.Items) {
		return false
	}
	item := s.Outline.Items[index]
	s.pushCursorHistory(s.Selections)
	s.Selections = []SelectionRange{Collapsed(item.Offset)}
	s.ActiveOverlay = OverlayNone
	s.clearAllStacks()
	s.LastCommand = keymap.CmdShowOutline
	s.LastExtend = false
	s.syncOutline(false)
	s.revealPrimary()
	return true
}

// HandleKeyInput 将标准化后的物理按键事件分发至录制器、浮层处理或 33 条快捷键状态机。
func (s *State) HandleKeyInput(input keymap.KeyInput) bool {
	// 1. 若正处于录制单个快捷键状态，优先捕获该按键组合。
	if s.RecordingCommand != "" {
		if input.IsComposing {
			return false
		}
		// 无修饰 Esc 取消本次录制而不改写原快捷键。
		if input.Code == "Escape" && len(input.Modifiers) == 0 {
			s.RecordingCommand = ""
			return true
		}
		if b, ok := keymap.BindingFromKeyInput(input); ok {
			s.Bindings[s.RecordingCommand] = b
			s.RecordingCommand = ""
			s.SaveKeymapConfig()
			return true
		}
		return false
	}

	// 2. 输入法组合态不劫持任何快捷键。
	if input.IsComposing {
		return false
	}

	// 3. 浮层开启时，无修饰 Escape 优先关闭浮层上下文。
	if s.ActiveOverlay != OverlayNone && input.Code == "Escape" && len(input.Modifiers) == 0 {
		s.ActiveOverlay = OverlayNone
		s.Outline.Open = false
		s.LastCommand = keymap.CmdCollapseToSingleCursor
		s.LastExtend = false
		return true
	}

	// 4. 在大纲弹窗打开时，再按一次 showOutline 直接切换关闭，上下方向键交由弹窗导航。
	matched, ok := keymap.MatchCommand(s.Bindings, s.SelectionModifier, input, s.Capabilities())
	if !ok {
		return false
	}
	if s.ActiveOverlay == OverlayOutline {
		if matched.CommandID == keymap.CmdShowOutline {
			s.ActiveOverlay = OverlayNone
			s.Outline.Open = false
			s.LastCommand = keymap.CmdShowOutline
			s.LastExtend = false
			return true
		}
		return false
	}

	// 5. 若命令要求主编辑器聚焦而当前未聚焦（如焦点在查找输入框），则不抢占。
	spec, exists := keymap.SpecOf(matched.CommandID)
	if !exists {
		return false
	}
	if spec.RequiresEditorFocus && !s.EditorFocused {
		return false
	}

	return s.ExecuteCommand(matched.CommandID, matched.ExtendSelection)
}

// --- 多光标文本输入与通用编辑动作 ---

// InsertText 在所有当前光标/选区同时插入文本。
func (s *State) InsertText(insert string) {
	// 复用纯函数替换全部选区并记录撤销快照。
	s.applyEditResult(ReplaceSelectionsWithText(s.Text, s.Selections, insert), "")
}

// Backspace 在所有光标/选区执行退格删除。
func (s *State) Backspace() {
	// 应用多光标退格并记录撤销。
	s.applyEditResult(DeleteBackward(s.Text, s.Selections), "")
}

// DeleteForward 在所有光标/选区执行前向删除。
func (s *State) DeleteForward() {
	// 应用多光标前向删除并记录撤销。
	s.applyEditResult(DeleteForward(s.Text, s.Selections), "")
}

// InsertNewline 在所有光标处插入带自动缩进的换行符。
func (s *State) InsertNewline() {
	// 应用自动缩进换行并记录撤销。
	s.applyEditResult(InsertNewlineAutoIndent(s.Text, s.Selections), "")
}

// Indent 在所有选区执行 Tab 缩进。
func (s *State) Indent() {
	// Go 使用制表符，其余语言使用 2 个空格。
	tabStr := "  "
	if s.LanguageID == lang.LangGo {
		tabStr = "\t"
	}
	s.applyEditResult(IndentLines(s.Text, s.Selections, tabStr), "")
}

// Outdent 在所有选区执行 Shift+Tab 反缩进。
func (s *State) Outdent() {
	// 剥离选中行首缩进。
	s.applyEditResult(OutdentLines(s.Text, s.Selections), "")
}

// ClipboardText 返回应写入系统剪贴板的文本（有选区时拼接选区，全部折叠时复制去重后的整行）。
func (s *State) ClipboardText() string {
	// 委托纯函数计算，保证 GUI 与单元测试使用同一套 IDEA 惯例。
	return ExtractClipboardText(s.Text, s.Selections)
}

// CutToLineOrSelection 删除剪切内容并压入一次撤销快照，光标定位与删除范围保持一致。
func (s *State) CutToLineOrSelection() {
	// 交给统一的编辑结果提交入口：压撤销栈、同步大纲、清空临时栈。
	s.applyEditResult(CutSelections(s.Text, s.Selections), "")
}

// SelectAll 选中整篇文档内容。
func (s *State) SelectAll() {
	// 从 0 选至文本末尾并清理临时栈。
	s.Selections = []SelectionRange{{Anchor: 0, Active: len(s.Text)}}
	s.clearAllStacks()
}

// --- 查找与替换逻辑 ---

// seedFindFromSelection 在打开查找栏时若当前有单行选区则预填为查询词。
func (s *State) seedFindFromSelection() {
	// 仅在单行非空选区下预填查询编辑器。
	p := s.Primary()
	if p.IsEmpty() {
		return
	}
	r := p.Ordered(len(s.Text))
	seg := s.Text[r.Start:r.End]
	if len(seg) > 0 && len(seg) <= 128 && !strings.ContainsRune(seg, '\n') {
		s.FindSession.Query.ReplaceRange(text.Range{Start: 0, End: s.FindSession.Query.RuneCount()}, seg)
	}
}

// SyncFind 同步更新查找会话的匹配结果列表与当前命中索引。
func (s *State) SyncFind() {
	// 驱动 Viva 的 find.Session 重算全部匹配区间。
	s.FindSession.Update(s.Text)
	matches := s.FindSession.Matches()
	if len(matches) == 0 {
		s.FindMatchIndex = -1
		return
	}
	// 根据主光标位置匹配或夹紧当前命中的索引。
	p := s.Primary().Ordered(len(s.Text))
	if idx := find.Index(matches, p.Start, p.End); idx >= 0 {
		s.FindMatchIndex = idx
		return
	}
	if s.FindMatchIndex < 0 || s.FindMatchIndex >= len(matches) {
		s.FindMatchIndex = 0
	}
}

// FindNext 跳转到下一个或上一个查找匹配项并选中该区间。
func (s *State) FindNext(forward bool) bool {
	// 先确保匹配集合与当前文本同步。
	s.SyncFind()
	matches := s.FindSession.Matches()
	if len(matches) == 0 {
		return false
	}
	p := s.Primary().Ordered(len(s.Text))
	var nextIdx int
	if forward {
		nextIdx = find.Next(matches, p.End)
	} else {
		nextIdx = find.Previous(matches, p.Start)
	}
	if nextIdx < 0 {
		return false
	}
	m := matches[nextIdx]
	s.FindMatchIndex = nextIdx
	s.Selections = []SelectionRange{{Anchor: m.Start, Active: m.End}}
	s.clearAllStacks()
	s.revealPrimary()
	return true
}

// ReplaceCurrent 替换当前选中的查找匹配并自动跳到下一个匹配。
func (s *State) ReplaceCurrent() bool {
	// 确保当前存在有效编译查询与匹配列表。
	s.SyncFind()
	matches := s.FindSession.Matches()
	if len(matches) == 0 {
		return false
	}
	p := s.Primary().Ordered(len(s.Text))
	idx := find.Index(matches, p.Start, p.End)
	if idx < 0 {
		return s.FindNext(true)
	}
	query, err := find.Compile(s.FindSession.Query.String(), s.FindSession.Options)
	if err != nil {
		return false
	}
	m := matches[idx]
	rep := query.Replacement(s.Text, m, s.FindSession.Replacement.String())
	s.pushUndo()
	s.Text = s.Text[:m.Start] + rep + s.Text[m.End:]
	newCaret := m.Start + len(rep)
	s.Selections = []SelectionRange{Collapsed(newCaret)}
	s.clearAllStacks()
	s.SyncFind()
	s.syncOutline(false)
	s.FindNext(true)
	return true
}

// ReplaceAll 一次性替换全篇所有查找匹配并作为单次撤销单元保存。
func (s *State) ReplaceAll() int {
	// 编译查找式并生成全篇替换区间。
	query, err := find.Compile(s.FindSession.Query.String(), s.FindSession.Options)
	if err != nil {
		return 0
	}
	edit, count := query.ReplaceAllEdit(s.Text, s.FindSession.Replacement.String())
	if count == 0 {
		return 0
	}
	s.pushUndo()
	s.Text = s.Text[:edit.Start] + edit.Text + s.Text[edit.End:]
	s.Selections = []SelectionRange{Collapsed(edit.Start + len(edit.Text))}
	s.clearAllStacks()
	s.SyncFind()
	s.syncOutline(false)
	s.revealPrimary()
	return count
}

// AttachKeymapConfig 绑定仓库根目录 keymap.json 路径：存在则加载，不存在则写出默认配置。
func (s *State) AttachKeymapConfig(path string) {
	// 保存持久化目标路径。
	s.KeymapConfigPath = path
	if path == "" {
		return
	}
	cfg, exists, err := keymap.LoadConfig(path)
	if err == nil && exists {
		s.SelectionModifier = cfg.SelectionModifier
		if cfg.Bindings != nil {
			s.Bindings = cfg.Bindings
		}
		return
	}
	// 文件尚不存在或损坏不可解析时，以当前默认键位初始化写入。
	s.SaveKeymapConfig()
}

// SaveKeymapConfig 将当前快捷键与跳转控制符配置持久化到 KeymapConfigPath。
func (s *State) SaveKeymapConfig() {
	// 仅在启用了配置文件路径时落盘。
	if s.KeymapConfigPath == "" {
		return
	}
	_ = keymap.SaveConfig(s.KeymapConfigPath, s.SelectionModifier, s.Bindings)
}

// SetSelectionModifier 更新“跳转时同时选中”修饰符并持久化到 keymap.json。
func (s *State) SetSelectionModifier(mod keymap.Modifier) {
	// 写入新修饰符并同步保存配置文件。
	s.SelectionModifier = mod
	s.SaveKeymapConfig()
}

// ResetBindings 恢复全部 33 条快捷键为默认 macOS 绑定并取消录制状态。
func (s *State) ResetBindings() {
	// 重建默认键位映射并恢复默认 Shift 扩选控制符，同时同步写回配置文件。
	s.Bindings = keymap.DefaultMacBindings()
	s.SelectionModifier = keymap.ModShift
	s.RecordingCommand = ""
	s.SaveKeymapConfig()
}

// ClearBinding 清除指定命令的快捷键绑定。
func (s *State) ClearBinding(id keymap.CommandID) {
	// 从映射中移除指定命令绑定并立即持久化。
	delete(s.Bindings, id)
	if s.RecordingCommand == id {
		s.RecordingCommand = ""
	}
	s.SaveKeymapConfig()
}

// intToString 将非负整数快速格式化为十进制字符串（避免小工具函数额外依赖）。
func intToString(n int) string {
	// 处理 0 与负数边界。
	if n == 0 {
		return "0"
	}
	neg := false
	if n < 0 {
		neg = true
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// Package keymap 定义 IDEA 风格编辑器的 33 条命令元数据、物理按键协议、匹配与冲突检测。
package keymap

import (
	"slices"
	"strings"

	"github.com/vivaui/viva/gfx"
)

// Modifier 表示规范化后的键盘修饰符。
type Modifier string

const (
	// ModNone 表示不启用修饰符（主要用于“跳转时同时选中”关闭状态）。
	ModNone Modifier = ""
	// ModCtrl 表示 Control 键。
	ModCtrl Modifier = "ctrl"
	// ModAlt 表示 macOS 上的 Option / Alt 键。
	ModAlt Modifier = "alt"
	// ModShift 表示 Shift 键。
	ModShift Modifier = "shift"
	// ModMeta 表示 macOS 上的 Command 键。
	ModMeta Modifier = "meta"
)

// modifierOrder 定义修饰符的固定排序权重，保证组合键比较与展示一致。
var modifierOrder = map[Modifier]int{
	ModCtrl:  0,
	ModAlt:   1,
	ModShift: 2,
	ModMeta:  3,
}

// modifierSymbol 定义 macOS 风格的修饰符键帽符号。
var modifierSymbol = map[Modifier]string{
	ModCtrl:  "⌃",
	ModAlt:   "⌥",
	ModShift: "⇧",
	ModMeta:  "⌘",
}

// LanguageFeature 表示命令依赖的语言语义能力标识。
type LanguageFeature string

const (
	// FeatureNone 表示命令不依赖特定语言能力，纯文本模式同样可用。
	FeatureNone LanguageFeature = ""
	// FeatureComment 表示依赖语言行注释前缀（如 // 或 #）。
	FeatureComment LanguageFeature = "comment"
	// FeatureOutline 表示依赖语言结构大纲提取。
	FeatureOutline LanguageFeature = "outline"
	// FeatureAST 表示依赖语言语法树或结构作用域。
	FeatureAST LanguageFeature = "ast"
	// FeatureFormat 表示依赖语言代码格式化能力。
	FeatureFormat LanguageFeature = "format"
)

// Capabilities 描述当前语言插件实际具备的语义能力集合。
type Capabilities struct {
	// Comment 指示是否支持行注释切换。
	Comment bool
	// Outline 指示是否支持文件结构大纲与条目跳转。
	Outline bool
	// AST 指示是否支持语法树扩选与非代码区间过滤。
	AST bool
	// Format 指示是否支持语言格式化。
	Format bool
}

// Supports 检查指定能力标识在当前语言下是否启用。
func (c Capabilities) Supports(f LanguageFeature) bool {
	// 按能力枚举逐项判断语言是否开启对应支持。
	switch f {
	case FeatureComment:
		return c.Comment
	case FeatureOutline:
		return c.Outline
	case FeatureAST:
		return c.AST
	case FeatureFormat:
		return c.Format
	default:
		return true
	}
}

// Binding 表示一条快捷键绑定，包含物理键码、展示键帽标签与修饰符列表。
type Binding struct {
	// Code 为跨端物理键码标识，例如 KeyG、ArrowLeft、BracketLeft、F12。
	Code string
	// KeyLabel 为展示在 UI 上的键帽文本，例如 G、←、[、F12。
	KeyLabel string
	// Modifiers 为排序去重后的修饰符切片。
	Modifiers []Modifier
}

// CommandGroup 表示快捷键面板中的功能分组。
type CommandGroup string

const (
	// GroupControl 表示通用控制命令组。
	GroupControl CommandGroup = "通用控制"
	// GroupNavigation 表示光标与词导航命令组。
	GroupNavigation CommandGroup = "光标与词导航"
	// GroupLineEdit 表示行级编辑命令组。
	GroupLineEdit CommandGroup = "行编辑"
	// GroupMultiCaret 表示多光标命令组。
	GroupMultiCaret CommandGroup = "多光标"
	// GroupASTBracket 表示 AST、括号与大纲命令组。
	GroupASTBracket CommandGroup = "AST 与括号"
	// GroupSearchReplace 表示查找与替换命令组。
	GroupSearchReplace CommandGroup = "查找与替换"
)

// GroupOrder 定义界面中各命令分组的固定显示顺序。
var GroupOrder = []CommandGroup{
	GroupControl,
	GroupNavigation,
	GroupLineEdit,
	GroupMultiCaret,
	GroupASTBracket,
	GroupSearchReplace,
}

// CommandID 唯一标识 33 条 IDEA 风格快捷键命令之一。
type CommandID string

const (
	// CmdCollapseToSingleCursor 关闭浮层或折叠选区与多光标（Esc）。
	CmdCollapseToSingleCursor CommandID = "collapseToSingleCursor"
	// CmdMoveToLineStart Smart Home：在首个非空白字符与第 0 列之间切换。
	CmdMoveToLineStart CommandID = "moveToLineStart"
	// CmdMoveToLineEnd 跳转到当前行尾。
	CmdMoveToLineEnd CommandID = "moveToLineEnd"
	// CmdMoveToFileStart 跳转到文件开头。
	CmdMoveToFileStart CommandID = "moveToFileStart"
	// CmdMoveToFileEnd 跳转到文件末尾。
	CmdMoveToFileEnd CommandID = "moveToFileEnd"
	// CmdMoveWordLeft 向前跳转一个词边界。
	CmdMoveWordLeft CommandID = "moveWordLeft"
	// CmdMoveWordRight 向后跳转一个词边界。
	CmdMoveWordRight CommandID = "moveWordRight"
	// CmdGotoLine 打开跳转到指定行浮层。
	CmdGotoLine CommandID = "gotoLine"
	// CmdDeleteLine 删除当前涉及的所有行。
	CmdDeleteLine CommandID = "deleteLine"
	// CmdDuplicateLine 复制当前行到下方。
	CmdDuplicateLine CommandID = "duplicateLine"
	// CmdSplitLine 在光标处折成两行但保持光标位置不变。
	CmdSplitLine CommandID = "splitLine"
	// CmdJoinLines 合并当前行与下一行。
	CmdJoinLines CommandID = "joinLines"
	// CmdInsertLineBelow 在下方插入带缩进的新行。
	CmdInsertLineBelow CommandID = "insertLineBelow"
	// CmdInsertLineAbove 在上方插入带缩进的新行。
	CmdInsertLineAbove CommandID = "insertLineAbove"
	// CmdMoveLineUp 向上移动选中行。
	CmdMoveLineUp CommandID = "moveLineUp"
	// CmdMoveLineDown 向下移动选中行。
	CmdMoveLineDown CommandID = "moveLineDown"
	// CmdToggleLineComment 切换行注释。
	CmdToggleLineComment CommandID = "toggleLineComment"
	// CmdFormatCode 格式化当前文档。
	CmdFormatCode CommandID = "formatCode"
	// CmdCloneCaretBelow 向下新增或收回列光标。
	CmdCloneCaretBelow CommandID = "cloneCaretBelow"
	// CmdCloneCaretAbove 向上新增或收回列光标。
	CmdCloneCaretAbove CommandID = "cloneCaretAbove"
	// CmdSelectNextOccurrence 选中当前词或下一个相同匹配项。
	CmdSelectNextOccurrence CommandID = "selectNextOccurrence"
	// CmdUnselectOccurrence 回退最近一次匹配项多光标扩展。
	CmdUnselectOccurrence CommandID = "unselectOccurrence"
	// CmdSelectAllOccurrences 选中全篇所有相同匹配项。
	CmdSelectAllOccurrences CommandID = "selectAllOccurrences"
	// CmdExpandSelection 逐层扩大选区（词 -> 括号/AST -> 行 -> 段 -> 全文）。
	CmdExpandSelection CommandID = "expandSelection"
	// CmdShrinkSelection 从选区历史栈出栈回退上一层选区。
	CmdShrinkSelection CommandID = "shrinkSelection"
	// CmdJumpToEnclosingOpenBracket 跳转到外层左括号并压栈原位置。
	CmdJumpToEnclosingOpenBracket CommandID = "jumpToEnclosingOpenBracket"
	// CmdJumpToInnerBracket 从括号历史栈内收回退。
	CmdJumpToInnerBracket CommandID = "jumpToInnerBracket"
	// CmdJumpToMatchingBracket 跳转到配对括号。
	CmdJumpToMatchingBracket CommandID = "jumpToMatchingBracket"
	// CmdShowOutline 打开或关闭文件结构大纲弹窗。
	CmdShowOutline CommandID = "showOutline"
	// CmdPrevOutlineItem 跳转到上一个大纲符号。
	CmdPrevOutlineItem CommandID = "prevOutlineItem"
	// CmdNextOutlineItem 跳转到下一个大纲符号。
	CmdNextOutlineItem CommandID = "nextOutlineItem"
	// CmdOpenFind 打开查找栏。
	CmdOpenFind CommandID = "openFind"
	// CmdOpenReplace 打开查找与替换栏。
	CmdOpenReplace CommandID = "openReplace"
)

// CommandSpec 描述单条命令的元数据与默认键位。
type CommandSpec struct {
	// ID 为命令唯一标识符。
	ID CommandID
	// Group 为所属命令分组。
	Group CommandGroup
	// Title 为展示给用户的简短中文命令名。
	Title string
	// DefaultBinding 为默认的 macOS IDEA 快捷键。
	DefaultBinding Binding
	// SupportsShiftSelection 指示是否支持叠加“跳转时同时选中”修饰符延展选区。
	SupportsShiftSelection bool
	// RequiresEditorFocus 指示是否仅在编辑器主体聚焦时生效。
	RequiresEditorFocus bool
	// RequiredFeature 为命令所需的语言能力，为空则全语言可用。
	RequiredFeature LanguageFeature
}

// kb 构造一条修饰符已排序去重的 Binding。
func kb(code, label string, mods ...Modifier) Binding {
	// 先返回规范化排序后的绑定对象。
	return Binding{
		Code:      code,
		KeyLabel:  label,
		Modifiers: SortModifiers(mods),
	}
}

// CommandSpecs 为 33 条 IDEA 风格命令的单一真实数据源（SSOT）。
var CommandSpecs = []CommandSpec{
	// 通用控制
	{ID: CmdCollapseToSingleCursor, Group: GroupControl, Title: "取消选区/多光标", DefaultBinding: kb("Escape", "⎋"), SupportsShiftSelection: false, RequiresEditorFocus: true},

	// 光标与词导航
	{ID: CmdMoveToLineStart, Group: GroupNavigation, Title: "跳到行首", DefaultBinding: kb("ArrowLeft", "←", ModMeta), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdMoveToLineEnd, Group: GroupNavigation, Title: "跳到行尾", DefaultBinding: kb("ArrowRight", "→", ModMeta), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdMoveToFileStart, Group: GroupNavigation, Title: "跳到文件头", DefaultBinding: kb("ArrowUp", "↑", ModMeta), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdMoveToFileEnd, Group: GroupNavigation, Title: "跳到文件尾", DefaultBinding: kb("ArrowDown", "↓", ModMeta), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdMoveWordLeft, Group: GroupNavigation, Title: "前跳一个词", DefaultBinding: kb("ArrowLeft", "←", ModAlt), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdMoveWordRight, Group: GroupNavigation, Title: "后跳一个词", DefaultBinding: kb("ArrowRight", "→", ModAlt), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdGotoLine, Group: GroupNavigation, Title: "跳转到指定行", DefaultBinding: kb("KeyG", "G", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: false},

	// 行编辑
	{ID: CmdDeleteLine, Group: GroupLineEdit, Title: "删除当前行", DefaultBinding: kb("KeyY", "Y", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdDuplicateLine, Group: GroupLineEdit, Title: "复制行到下方", DefaultBinding: kb("KeyD", "D", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdSplitLine, Group: GroupLineEdit, Title: "折成两行但光标不变", DefaultBinding: kb("Enter", "↩", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdJoinLines, Group: GroupLineEdit, Title: "合并相邻两行", DefaultBinding: kb("KeyJ", "J", ModShift, ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdInsertLineBelow, Group: GroupLineEdit, Title: "下方插入新行", DefaultBinding: kb("Enter", "↩", ModShift), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdInsertLineAbove, Group: GroupLineEdit, Title: "上方插入新行", DefaultBinding: kb("Enter", "↩", ModShift, ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdMoveLineUp, Group: GroupLineEdit, Title: "向上移动行", DefaultBinding: kb("ArrowUp", "↑", ModAlt), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdMoveLineDown, Group: GroupLineEdit, Title: "向下移动行", DefaultBinding: kb("ArrowDown", "↓", ModAlt), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdToggleLineComment, Group: GroupLineEdit, Title: "注释/取消注释", DefaultBinding: kb("Slash", "/", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true, RequiredFeature: FeatureComment},
	{ID: CmdFormatCode, Group: GroupLineEdit, Title: "格式化代码", DefaultBinding: kb("KeyL", "L", ModAlt, ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true, RequiredFeature: FeatureFormat},

	// 多光标
	{ID: CmdCloneCaretBelow, Group: GroupMultiCaret, Title: "向下增/收列光标", DefaultBinding: kb("ArrowDown", "↓", ModCtrl, ModShift), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdCloneCaretAbove, Group: GroupMultiCaret, Title: "向上增/收列光标", DefaultBinding: kb("ArrowUp", "↑", ModCtrl, ModShift), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdSelectNextOccurrence, Group: GroupMultiCaret, Title: "选中下一个匹配", DefaultBinding: kb("KeyG", "G", ModCtrl), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdUnselectOccurrence, Group: GroupMultiCaret, Title: "回退上一个匹配", DefaultBinding: kb("KeyG", "G", ModCtrl, ModShift), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdSelectAllOccurrences, Group: GroupMultiCaret, Title: "选中全部匹配", DefaultBinding: kb("KeyG", "G", ModCtrl, ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},

	// AST 与括号
	{ID: CmdExpandSelection, Group: GroupASTBracket, Title: "AST 扩大选区", DefaultBinding: kb("KeyE", "E", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdShrinkSelection, Group: GroupASTBracket, Title: "AST 缩小选区", DefaultBinding: kb("KeyE", "E", ModShift, ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdJumpToEnclosingOpenBracket, Group: GroupASTBracket, Title: "跳到外层左括号", DefaultBinding: kb("BracketLeft", "[", ModMeta), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdJumpToInnerBracket, Group: GroupASTBracket, Title: "内收左括号", DefaultBinding: kb("BracketLeft", "[", ModShift, ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdJumpToMatchingBracket, Group: GroupASTBracket, Title: "跳到匹配括号", DefaultBinding: kb("BracketRight", "]", ModMeta), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdShowOutline, Group: GroupASTBracket, Title: "显示大纲", DefaultBinding: kb("F12", "F12", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: false, RequiredFeature: FeatureOutline},
	{ID: CmdPrevOutlineItem, Group: GroupASTBracket, Title: "上一个大纲字段", DefaultBinding: kb("ArrowUp", "↑", ModCtrl), SupportsShiftSelection: false, RequiresEditorFocus: true, RequiredFeature: FeatureOutline},
	{ID: CmdNextOutlineItem, Group: GroupASTBracket, Title: "下一个大纲字段", DefaultBinding: kb("ArrowDown", "↓", ModCtrl), SupportsShiftSelection: false, RequiresEditorFocus: true, RequiredFeature: FeatureOutline},

	// 查找与替换
	{ID: CmdOpenFind, Group: GroupSearchReplace, Title: "查找", DefaultBinding: kb("KeyF", "F", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: false},
	{ID: CmdOpenReplace, Group: GroupSearchReplace, Title: "替换", DefaultBinding: kb("KeyR", "R", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: false},
}

// commandSpecIndex 缓存 CommandID 到 CommandSpec 的快速查找表。
var commandSpecIndex = func() map[CommandID]CommandSpec {
	// 初始化索引映射，容量与命令总数一致。
	m := make(map[CommandID]CommandSpec, len(CommandSpecs))
	// 遍历全部命令规范并写入索引表。
	for _, spec := range CommandSpecs {
		m[spec.ID] = spec
	}
	return m
}()

// SpecOf 根据命令 ID 返回对应的命令元数据及是否存在标志。
func SpecOf(id CommandID) (CommandSpec, bool) {
	// 从预构建映射中查找命令定义。
	spec, ok := commandSpecIndex[id]
	return spec, ok
}

// DefaultMacBindings 生成一份全新的默认 macOS 快捷键映射表。
func DefaultMacBindings() map[CommandID]Binding {
	// 为每条命令写入深拷贝后的默认绑定切片。
	out := make(map[CommandID]Binding, len(CommandSpecs))
	for _, spec := range CommandSpecs {
		out[spec.ID] = Binding{
			Code:      spec.DefaultBinding.Code,
			KeyLabel:  spec.DefaultBinding.KeyLabel,
			Modifiers: slices.Clone(spec.DefaultBinding.Modifiers),
		}
	}
	return out
}

// SortModifiers 对修饰符切片去重并按固定顺序排序。
func SortModifiers(mods []Modifier) []Modifier {
	// 使用定长数组记录四种修饰符出现情况，避免多余堆分配。
	var seen [4]bool
	for _, m := range mods {
		if idx, ok := modifierOrder[m]; ok {
			seen[idx] = true
		}
	}
	// 按 ctrl -> alt -> shift -> meta 顺序拼装结果。
	ordered := make([]Modifier, 0, 4)
	if seen[0] {
		ordered = append(ordered, ModCtrl)
	}
	if seen[1] {
		ordered = append(ordered, ModAlt)
	}
	if seen[2] {
		ordered = append(ordered, ModShift)
	}
	if seen[3] {
		ordered = append(ordered, ModMeta)
	}
	return ordered
}

// KeyInput 表示物理键盘事件标准化后的输入结构。
type KeyInput struct {
	// Code 为物理键码（如 KeyG、ArrowLeft、BracketLeft）。
	Code string
	// KeyLabel 为人类可读键帽字符。
	KeyLabel string
	// Modifiers 为本次按下的规范修饰符集合。
	Modifiers []Modifier
	// IsComposing 指示当前是否处于输入法组合态。
	IsComposing bool
}

// MatchedCommand 表示键盘事件命中一条快捷键命令后的结果。
type MatchedCommand struct {
	// CommandID 为命中的命令 ID。
	CommandID CommandID
	// ExtendSelection 表示本次命中是否通过剥离选区修饰符触发延展选区。
	ExtendSelection bool
}

// SameBinding 判断两个快捷键绑定是否在键码与修饰符集合上完全等价。
func SameBinding(a, b Binding) bool {
	// 空绑定或键码不同直接判定为不等价。
	if a.Code == "" || b.Code == "" || a.Code != b.Code {
		return false
	}
	// 先规范排序两边修饰符集合再逐项比对。
	ma := SortModifiers(a.Modifiers)
	mb := SortModifiers(b.Modifiers)
	return slices.Equal(ma, mb)
}

// matchesExact 判断物理按键输入是否与指定绑定精确匹配。
func matchesExact(b Binding, input KeyInput) bool {
	// 键码必须一致且绑定非空。
	if b.Code == "" || b.Code != input.Code {
		return false
	}
	// 比较规范排序后的修饰符切片是否完全一致。
	return slices.Equal(SortModifiers(b.Modifiers), SortModifiers(input.Modifiers))
}

// matchesWithSelectionModifier 判断剥离选区修饰符后是否匹配支持扩选的命令绑定。
func matchesWithSelectionModifier(b Binding, input KeyInput, selMod Modifier) bool {
	// 未配置选区修饰符或键码不同时直接跳过。
	if selMod == ModNone || b.Code == "" || b.Code != input.Code {
		return false
	}
	// 若原绑定本身已包含选区修饰符，则不可再通过剥离它来匹配。
	if slices.Contains(b.Modifiers, selMod) {
		return false
	}
	// 物理按键必须按下了该选区修饰符。
	if !slices.Contains(input.Modifiers, selMod) {
		return false
	}
	// 剥离选区修饰符后比较其余修饰符是否完全一致。
	stripped := make([]Modifier, 0, len(input.Modifiers))
	for _, m := range input.Modifiers {
		if m != selMod {
			stripped = append(stripped, m)
		}
	}
	return slices.Equal(SortModifiers(b.Modifiers), SortModifiers(stripped))
}

// IsCommandEnabled 判断命令在当前语言能力集下是否启用。
func IsCommandEnabled(id CommandID, caps Capabilities) bool {
	// 查找命令规范，若不存在则禁用。
	spec, ok := SpecOf(id)
	if !ok {
		return false
	}
	return caps.Supports(spec.RequiredFeature)
}

// MatchCommand 根据绑定表、选区修饰符与当前语言能力匹配物理按键事件。
func MatchCommand(bindings map[CommandID]Binding, selMod Modifier, input KeyInput, caps Capabilities) (MatchedCommand, bool) {
	// 输入法组合态不拦截任何快捷键。
	if input.IsComposing || input.Code == "" {
		return MatchedCommand{}, false
	}
	// 第一阶段：优先精确匹配，确保 ⇧⌘[ 先命中内收左括号而非拆成 ⌘[ + Shift。
	for _, spec := range CommandSpecs {
		if !IsCommandEnabled(spec.ID, caps) {
			continue
		}
		if b, ok := bindings[spec.ID]; ok && matchesExact(b, input) {
			return MatchedCommand{CommandID: spec.ID, ExtendSelection: false}, true
		}
	}
	// 第二阶段：若启用了选区修饰符，则剥离该修饰符后匹配光标跳转命令。
	if selMod != ModNone {
		for _, spec := range CommandSpecs {
			if !spec.SupportsShiftSelection || !IsCommandEnabled(spec.ID, caps) {
				continue
			}
			if b, ok := bindings[spec.ID]; ok && matchesWithSelectionModifier(b, input, selMod) {
				return MatchedCommand{CommandID: spec.ID, ExtendSelection: true}, true
			}
		}
	}
	return MatchedCommand{}, false
}

// FindConflicts 返回与目标命令绑定冲突的其他已启用命令 ID 列表。
func FindConflicts(bindings map[CommandID]Binding, targetID CommandID, caps Capabilities) []CommandID {
	// 若目标命令未启用或尚未设置绑定，则不存在冲突。
	if !IsCommandEnabled(targetID, caps) {
		return nil
	}
	target, ok := bindings[targetID]
	if !ok || target.Code == "" {
		return nil
	}
	// 收集所有键码和修饰符完全相同的其他可用命令。
	var conflicts []CommandID
	for _, spec := range CommandSpecs {
		if spec.ID == targetID || !IsCommandEnabled(spec.ID, caps) {
			continue
		}
		if other, exists := bindings[spec.ID]; exists && SameBinding(other, target) {
			conflicts = append(conflicts, spec.ID)
		}
	}
	return conflicts
}

// FormatBinding 将 Binding 格式化为紧凑的 macOS 键帽文本（如 ⇧⌘[ 或 ⌘F12）。
func FormatBinding(b Binding) string {
	// 无键码时显示未绑定占位符。
	if b.Code == "" {
		return "未绑定"
	}
	// 按固定修饰符顺序拼接符号与主键标签。
	var sb strings.Builder
	for _, m := range SortModifiers(b.Modifiers) {
		sb.WriteString(modifierSymbol[m])
	}
	sb.WriteString(b.KeyLabel)
	return sb.String()
}

// ModifiersFromViva 将 Viva 的 gfx.Modifiers 位掩码转换为规范化 Modifier 切片。
func ModifiersFromViva(mods gfx.Modifiers) []Modifier {
	// 预分配最多 4 个修饰符的切片。
	out := make([]Modifier, 0, 4)
	if mods&gfx.ModifierControl != 0 {
		out = append(out, ModCtrl)
	}
	if mods&gfx.ModifierAlt != 0 {
		out = append(out, ModAlt)
	}
	if mods&gfx.ModifierShift != 0 {
		out = append(out, ModShift)
	}
	if mods&gfx.ModifierMeta != 0 {
		out = append(out, ModMeta)
	}
	return SortModifiers(out)
}

// namedKeyTable 映射 Viva 的功能键/方向键到标准物理键码与显示标签。
var namedKeyTable = map[gfx.Key]struct {
	code  string
	label string
}{
	gfx.KeyEscape:    {"Escape", "⎋"},
	gfx.KeyEnter:     {"Enter", "↩"},
	gfx.KeyTab:       {"Tab", "⇥"},
	gfx.KeySpace:     {"Space", "Space"},
	gfx.KeyBackspace: {"Backspace", "⌫"},
	gfx.KeyDelete:    {"Delete", "⌦"},
	gfx.KeyLeft:      {"ArrowLeft", "←"},
	gfx.KeyRight:     {"ArrowRight", "→"},
	gfx.KeyUp:        {"ArrowUp", "↑"},
	gfx.KeyDown:      {"ArrowDown", "↓"},
	gfx.KeyHome:      {"Home", "Home"},
	gfx.KeyEnd:       {"End", "End"},
	gfx.KeyPageUp:    {"PageUp", "PgUp"},
	gfx.KeyPageDown:  {"PageDown", "PgDn"},
	gfx.KeyF1:        {"F1", "F1"},
	gfx.KeyF2:        {"F2", "F2"},
	gfx.KeyF3:        {"F3", "F3"},
	gfx.KeyF4:        {"F4", "F4"},
	gfx.KeyF5:        {"F5", "F5"},
	gfx.KeyF6:        {"F6", "F6"},
	gfx.KeyF7:        {"F7", "F7"},
	gfx.KeyF8:        {"F8", "F8"},
	gfx.KeyF9:        {"F9", "F9"},
	gfx.KeyF10:       {"F10", "F10"},
	gfx.KeyF11:       {"F11", "F11"},
	gfx.KeyF12:       {"F12", "F12"},
}

// shiftedSymbolMap 将 macOS Shift+标点产生的字符还原回物理主符号键码与基字符。
var shiftedSymbolMap = map[string]struct {
	code  string
	label string
}{
	"[":  {"BracketLeft", "["},
	"{":  {"BracketLeft", "["},
	"]":  {"BracketRight", "]"},
	"}":  {"BracketRight", "]"},
	"/":  {"Slash", "/"},
	"?":  {"Slash", "/"},
	"\\": {"Backslash", "\\"},
	"|":  {"Backslash", "\\"},
	";":  {"Semicolon", ";"},
	":":  {"Semicolon", ";"},
	"'":  {"Quote", "'"},
	"\"": {"Quote", "'"},
	",":  {"Comma", ","},
	"<":  {"Comma", ","},
	".":  {"Period", "."},
	">":  {"Period", "."},
	"-":  {"Minus", "-"},
	"_":  {"Minus", "-"},
	"=":  {"Equal", "="},
	"+":  {"Equal", "="},
	"`":  {"Backquote", "`"},
	"~":  {"Backquote", "`"},
	"!":  {"Digit1", "1"},
	"@":  {"Digit2", "2"},
	"#":  {"Digit3", "3"},
	"$":  {"Digit4", "4"},
	"%":  {"Digit5", "5"},
	"^":  {"Digit6", "6"},
	"&":  {"Digit7", "7"},
	"*":  {"Digit8", "8"},
	"(":  {"Digit9", "9"},
	")":  {"Digit0", "0"},
}

// InputFromVivaKeyEvent 将 Viva 的 gfx.KeyEvent 转换为标准化的 KeyInput。
func InputFromVivaKeyEvent(event gfx.KeyEvent, composing bool) (KeyInput, bool) {
	// 忽略按键抬起事件及单独的修饰键事件。
	if event.Release || event.Key.IsModifier() {
		return KeyInput{}, false
	}
	mods := ModifiersFromViva(event.Modifiers)
	// 先检查是否命中命名功能键或方向键。
	if info, ok := namedKeyTable[event.Key]; ok {
		return KeyInput{
			Code:        info.code,
			KeyLabel:    info.label,
			Modifiers:   mods,
			IsComposing: composing,
		}, true
	}
	// 若 Key 为未知，则从 event.Text 解析单字节 ASCII 键码。
	if len(event.Text) == 1 {
		ch := event.Text[0]
		if ch >= 'a' && ch <= 'z' {
			upper := string(ch - 'a' + 'A')
			return KeyInput{Code: "Key" + upper, KeyLabel: upper, Modifiers: mods, IsComposing: composing}, true
		}
		if ch >= 'A' && ch <= 'Z' {
			upper := string(ch)
			return KeyInput{Code: "Key" + upper, KeyLabel: upper, Modifiers: mods, IsComposing: composing}, true
		}
		if ch >= '0' && ch <= '9' {
			digit := string(ch)
			return KeyInput{Code: "Digit" + digit, KeyLabel: digit, Modifiers: mods, IsComposing: composing}, true
		}
		if ch == ' ' {
			return KeyInput{Code: "Space", KeyLabel: "Space", Modifiers: mods, IsComposing: composing}, true
		}
	}
	// 处理常见标点及 macOS Shift 变形符号（例如 Cmd+Shift+[ 报出的 '{'）。
	if info, ok := shiftedSymbolMap[event.Text]; ok {
		return KeyInput{
			Code:        info.code,
			KeyLabel:    info.label,
			Modifiers:   mods,
			IsComposing: composing,
		}, true
	}
	return KeyInput{}, false
}

// BindingFromKeyInput 根据录制到的 KeyInput 生成可存储的 Binding。
func BindingFromKeyInput(input KeyInput) (Binding, bool) {
	// 键码为空则无法构成有效绑定。
	if input.Code == "" {
		return Binding{}, false
	}
	// 返回键码、键帽和排序后的修饰符切片。
	return Binding{
		Code:      input.Code,
		KeyLabel:  input.KeyLabel,
		Modifiers: SortModifiers(input.Modifiers),
	}, true
}

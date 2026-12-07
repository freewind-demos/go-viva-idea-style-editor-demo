package editor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go-viva-idea-style-editor-demo/internal/keymap"
	"go-viva-idea-style-editor-demo/internal/lang"
)

// TestTypeScriptTraceSpec 对齐 keyshorts/spec/traces/editor-keymap.spec.json 完整交互轨迹。
func TestTypeScriptTraceSpec(t *testing.T) {
	// 构造与行为契约完全一致的 TypeScript 源码片段与初始光标位置。
	tsCode := "interface User {\n  id: number\n  name: string\n}\n\nfunction greet(user: User) {\n  const title = user.name\n  return title\n}"
	st := NewState(lang.LangTypeScript)
	st.SetText(tsCode, false)
	st.SetSelections([]SelectionRange{Collapsed(86)})

	// 验证初始大纲条目名称与激活索引。
	var names []string
	for _, item := range st.Outline.Items {
		names = append(names, item.Name)
	}
	wantNames := []string{"User", "id", "name", "greet()"}
	if !slices.Equal(names, wantNames) {
		t.Fatalf("大纲条目 = %v, 期望 %v", names, wantNames)
	}
	if st.Outline.ActiveIndex != 3 {
		t.Fatalf("初始激活大纲索引 = %d, 期望 3", st.Outline.ActiveIndex)
	}

	// 按 Ctrl+G 选中当前词 title。
	if !st.HandleKeyInput(keymap.KeyInput{Code: "KeyG", KeyLabel: "G", Modifiers: []keymap.Modifier{keymap.ModCtrl}}) {
		t.Fatal("第一次 Ctrl+G 应当命中 selectNextOccurrence")
	}
	if st.LastCommand != keymap.CmdSelectNextOccurrence || st.Text[st.Selections[0].Anchor:st.Selections[0].Active] != "title" {
		t.Fatalf("第一次 Ctrl+G 结果异常: cmd=%s sel=%v", st.LastCommand, st.Selections)
	}

	// 再按 Ctrl+G 追加第二个 title 选区。
	st.HandleKeyInput(keymap.KeyInput{Code: "KeyG", KeyLabel: "G", Modifiers: []keymap.Modifier{keymap.ModCtrl}})
	if len(st.Selections) != 2 {
		t.Fatalf("第二次 Ctrl+G 后光标数 = %d, 期望 2", len(st.Selections))
	}

	// 按 Ctrl+Shift+G 回退到仅选中第一个 title。
	st.HandleKeyInput(keymap.KeyInput{Code: "KeyG", KeyLabel: "G", Modifiers: []keymap.Modifier{keymap.ModCtrl, keymap.ModShift}})
	if st.LastCommand != keymap.CmdUnselectOccurrence || len(st.Selections) != 1 {
		t.Fatalf("Ctrl+Shift+G 回退异常: cmd=%s count=%d", st.LastCommand, len(st.Selections))
	}

	// 按 Cmd+/ 添加行注释并保持选区仍为 title。
	st.HandleKeyInput(keymap.KeyInput{Code: "Slash", KeyLabel: "/", Modifiers: []keymap.Modifier{keymap.ModMeta}})
	if !strings.Contains(st.Text, "  // const title = user.name") {
		t.Fatalf("Cmd+/ 未正确添加注释:\n%s", st.Text)
	}
	r := st.Primary().Ordered(len(st.Text))
	if st.Text[r.Start:r.End] != "title" {
		t.Fatalf("注释后选区偏移异常: %q", st.Text[r.Start:r.End])
	}

	// 再按 Cmd+/ 取消注释。
	st.HandleKeyInput(keymap.KeyInput{Code: "Slash", KeyLabel: "/", Modifiers: []keymap.Modifier{keymap.ModMeta}})
	if st.Text != tsCode {
		t.Fatalf("再次 Cmd+/ 未还原文本:\n%s", st.Text)
	}

	// 按 Cmd+E 沿真实 Tree-sitter AST 逐层扩选（title -> title = user.name -> const title = user.name），再按 Shift+Cmd+E 缩回 title。
	st.HandleKeyInput(keymap.KeyInput{Code: "KeyE", KeyLabel: "E", Modifiers: []keymap.Modifier{keymap.ModMeta}})
	r = st.Primary().Ordered(len(st.Text))
	if got := st.Text[r.Start:r.End]; got != "title = user.name" {
		t.Fatalf("第 1 次 Cmd+E 扩选 = %q, 期望 %q", got, "title = user.name")
	}
	st.HandleKeyInput(keymap.KeyInput{Code: "KeyE", KeyLabel: "E", Modifiers: []keymap.Modifier{keymap.ModMeta}})
	r = st.Primary().Ordered(len(st.Text))
	if got := st.Text[r.Start:r.End]; got != "const title = user.name" {
		t.Fatalf("第 2 次 Cmd+E 扩选 = %q, 期望 %q", got, "const title = user.name")
	}
	st.HandleKeyInput(keymap.KeyInput{Code: "KeyE", KeyLabel: "E", Modifiers: []keymap.Modifier{keymap.ModShift, keymap.ModMeta}})
	st.HandleKeyInput(keymap.KeyInput{Code: "KeyE", KeyLabel: "E", Modifiers: []keymap.Modifier{keymap.ModShift, keymap.ModMeta}})
	r = st.Primary().Ordered(len(st.Text))
	if got := st.Text[r.Start:r.End]; got != "title" {
		t.Fatalf("Shift+Cmd+E 缩选 = %q, 期望 %q", got, "title")
	}

	// 按 Esc 折叠为单光标。
	st.HandleKeyInput(keymap.KeyInput{Code: "Escape", KeyLabel: "⎋"})
	if !st.Primary().IsEmpty() || len(st.Selections) != 1 {
		t.Fatalf("Esc 后应当折叠为单光标: %v", st.Selections)
	}
	beforeBracket := st.Primary()

	// 按 Cmd+[ 跳到外层左花括号 '{'，再按 Shift+Cmd+[ 内收回到原位置。
	st.HandleKeyInput(keymap.KeyInput{Code: "BracketLeft", KeyLabel: "[", Modifiers: []keymap.Modifier{keymap.ModMeta}})
	if st.Text[st.Primary().Active] != '{' || len(st.BracketHistory) != 1 {
		t.Fatalf("Cmd+[ 未跳到左括号或未压栈: ch=%q stack=%d", st.Text[st.Primary().Active], len(st.BracketHistory))
	}
	st.HandleKeyInput(keymap.KeyInput{Code: "BracketLeft", KeyLabel: "[", Modifiers: []keymap.Modifier{keymap.ModShift, keymap.ModMeta}})
	if st.Primary() != beforeBracket || len(st.BracketHistory) != 0 {
		t.Fatalf("Shift+Cmd+[ 未内收还原光标: got=%v want=%v", st.Primary(), beforeBracket)
	}

	// 按 Cmd+F12 打开大纲，再按 Esc 仅关闭浮层而不丢失位置。
	st.HandleKeyInput(keymap.KeyInput{Code: "F12", KeyLabel: "F12", Modifiers: []keymap.Modifier{keymap.ModMeta}})
	if st.ActiveOverlay != OverlayOutline || !st.Outline.Open {
		t.Fatal("Cmd+F12 应当打开大纲浮层")
	}
	st.HandleKeyInput(keymap.KeyInput{Code: "Escape", KeyLabel: "⎋"})
	if st.ActiveOverlay != OverlayNone || st.Outline.Open {
		t.Fatal("大纲开启时按 Esc 应当关闭浮层")
	}

	// 连续两次 Ctrl+Up 跳转到上一个大纲字段。
	st.HandleKeyInput(keymap.KeyInput{Code: "ArrowUp", KeyLabel: "↑", Modifiers: []keymap.Modifier{keymap.ModCtrl}})
	if st.Outline.ActiveIndex != 3 {
		t.Fatalf("首次 Ctrl+Up activeIndex = %d, 期望 3", st.Outline.ActiveIndex)
	}
	st.HandleKeyInput(keymap.KeyInput{Code: "ArrowUp", KeyLabel: "↑", Modifiers: []keymap.Modifier{keymap.ModCtrl}})
	if st.Outline.ActiveIndex != 2 {
		t.Fatalf("第二次 Ctrl+Up activeIndex = %d, 期望 2", st.Outline.ActiveIndex)
	}

	// Cmd+G 跳转到第 2 行首个非空白字符（id 开头）。
	st.JumpToLine(2)
	if st.Primary().Active != 19 || st.Outline.ActiveIndex != 1 {
		t.Fatalf("JumpToLine(2) 结果异常: caret=%d activeIndex=%d", st.Primary().Active, st.Outline.ActiveIndex)
	}
}

// TestExpandSelectionAtOpenBraceNoHalfLine 验证光标位于开括号 '{' 后方时，扩选直接选中 {} 内部而非半截跨行标题行。
func TestExpandSelectionAtOpenBraceNoHalfLine(t *testing.T) {
	// TypeScript 场景：光标紧贴 "export class OrderRenderer {" 的 '{' 后方。
	src := "export class OrderRenderer {\n  render(): number {\n    return 1;\n  }\n}"
	st := NewState(lang.LangTypeScript)
	st.SetText(src, false)
	openBrace := strings.Index(src, "{")
	caret := openBrace + 1
	st.SetSelections([]SelectionRange{Collapsed(caret)})

	// 第 1 次 Cmd+E：必须直接选中 {} 内部内容，绝不可选中 "export class OrderRenderer {" 这一半截行。
	st.ExecuteCommand(keymap.CmdExpandSelection, false)
	r1 := st.Primary().Ordered(len(src))
	got1 := src[r1.Start:r1.End]
	if got1 == "export class OrderRenderer {" || !strings.Contains(got1, "render(): number") {
		t.Fatalf("第 1 次扩选不应选中半截标题行，实际得到 %q", got1)
	}
	wantInner := "\n  render(): number {\n    return 1;\n  }\n"
	if got1 != wantInner {
		t.Fatalf("第 1 次扩选 = %q, 期望 {} 内部 %q", got1, wantInner)
	}

	// 第 2 次 Cmd+E：扩选为完整 { ... } 块。
	st.ExecuteCommand(keymap.CmdExpandSelection, false)
	r2 := st.Primary().Ordered(len(src))
	got2 := src[r2.Start:r2.End]
	if !strings.HasPrefix(got2, "{") || !strings.HasSuffix(got2, "}") {
		t.Fatalf("第 2 次扩选 = %q, 期望 { ... } 块", got2)
	}

	// 第 3 次 Cmd+E：继续向外扩选到 class_declaration / export_statement。
	st.ExecuteCommand(keymap.CmdExpandSelection, false)
	r3 := st.Primary().Ordered(len(src))
	got3 := src[r3.Start:r3.End]
	if !strings.Contains(got3, "OrderRenderer") || !strings.HasSuffix(got3, "}") {
		t.Fatalf("第 3 次扩选 = %q, 期望外层声明", got3)
	}

	// Shift+Cmd+E 必须精确沿历史栈一步步缩回。
	st.ExecuteCommand(keymap.CmdShrinkSelection, false)
	rBack := st.Primary().Ordered(len(src))
	if src[rBack.Start:rBack.End] != got2 {
		t.Fatalf("缩选第 1 步未回到 { ... } 块")
	}
	st.ExecuteCommand(keymap.CmdShrinkSelection, false)
	rBack2 := st.Primary().Ordered(len(src))
	if src[rBack2.Start:rBack2.End] != wantInner {
		t.Fatalf("缩选第 2 步未回到 {} 内部")
	}

	// Go 语言同样验证：即使中间夹杂空行，半截行与半截段落均不可抢占 {} 内部。
	goSrc := "func demo() {\n  x := 1\n\n  y := 2\n}"
	stGo := NewState(lang.LangGo)
	stGo.SetText(goSrc, false)
	goOpen := strings.Index(goSrc, "{")
	stGo.SetSelections([]SelectionRange{Collapsed(goOpen + 1)})
	stGo.ExecuteCommand(keymap.CmdExpandSelection, false)
	rg := stGo.Primary().Ordered(len(goSrc))
	if got := goSrc[rg.Start:rg.End]; got != "\n  x := 1\n\n  y := 2\n" {
		t.Fatalf("Go 光标位于 {| 后第 1 次扩选 = %q, 期望 {} 内部", got)
	}
}

// TestNavigationAndLineEditingCommands 验证行首 Smart Home、行尾、词导航、拆行、并行、复制、删行与上下移行。
func TestNavigationAndLineEditingCommands(t *testing.T) {
	st := NewState(lang.LangPlainText)
	st.SetText("  hello 世界!\n  second line\nthird", false)
	st.SetSelections([]SelectionRange{Collapsed(5)})

	// Smart Home：先跳到第 2 列（首个非空白字符 'h'），再按一次跳到第 0 列。
	st.ExecuteCommand(keymap.CmdMoveToLineStart, false)
	if st.Primary().Active != 2 {
		t.Fatalf("首次 Smart Home = %d, 期望 2", st.Primary().Active)
	}
	st.ExecuteCommand(keymap.CmdMoveToLineStart, false)
	if st.Primary().Active != 0 {
		t.Fatalf("二次 Smart Home = %d, 期望 0", st.Primary().Active)
	}

	// 叠加 Shift 扩选到行尾。
	st.ExecuteCommand(keymap.CmdMoveToLineStart, false)
	st.ExecuteCommand(keymap.CmdMoveToLineEnd, true)
	r := st.Primary().Ordered(len(st.Text))
	if st.Text[r.Start:r.End] != "hello 世界!" {
		t.Fatalf("Shift+Cmd+Right 选区 = %q", st.Text[r.Start:r.End])
	}

	// 词跳转（含英文与中文混排）。
	st.SetSelections([]SelectionRange{Collapsed(2)})
	st.ExecuteCommand(keymap.CmdMoveWordRight, false)
	if st.Primary().Active != 7 {
		t.Fatalf("MoveWordRight 后偏移 = %d, 期望 7", st.Primary().Active)
	}
	st.ExecuteCommand(keymap.CmdMoveWordLeft, false)
	if st.Primary().Active != 2 {
		t.Fatalf("MoveWordLeft 后偏移 = %d, 期望 2", st.Primary().Active)
	}

	// SplitLine (Cmd+Enter) 折行但光标保持在换行符前。
	st.SetText("  alpha beta", false)
	st.SetSelections([]SelectionRange{Collapsed(7)})
	st.ExecuteCommand(keymap.CmdSplitLine, false)
	if st.Text != "  alpha\n   beta" || st.Primary().Active != 7 {
		t.Fatalf("SplitLine 异常: text=%q caret=%d", st.Text, st.Primary().Active)
	}

	// JoinLines (Shift+Cmd+J) 重新合并两行。
	st.ExecuteCommand(keymap.CmdJoinLines, false)
	if st.Text != "  alpha beta" {
		t.Fatalf("JoinLines 异常: text=%q", st.Text)
	}

	// InsertLineBelow / InsertLineAbove / DuplicateLine / MoveLineDown / DeleteLine。
	st.SetText("  one\n  two", false)
	st.SetSelections([]SelectionRange{Collapsed(3)})
	st.ExecuteCommand(keymap.CmdInsertLineBelow, false)
	if st.Text != "  one\n  \n  two" || st.Primary().Active != 8 {
		t.Fatalf("InsertLineBelow 异常: text=%q caret=%d", st.Text, st.Primary().Active)
	}
	st.ExecuteCommand(keymap.CmdDeleteLine, false)
	if st.Text != "  one\n  two" {
		t.Fatalf("DeleteLine 异常: text=%q", st.Text)
	}
	st.SetSelections([]SelectionRange{Collapsed(3)})
	st.ExecuteCommand(keymap.CmdDuplicateLine, false)
	if st.Text != "  one\n  one\n  two" {
		t.Fatalf("DuplicateLine 异常: text=%q", st.Text)
	}
	st.ExecuteCommand(keymap.CmdMoveLineDown, false)
	if st.Text != "  one\n  two\n  one" {
		t.Fatalf("MoveLineDown 异常: text=%q", st.Text)
	}
}

// TestReversibleColumnCaretsAndAllOccurrences 验证可逆列光标（含中文对齐）、全部匹配多光标与并发输入。
func TestReversibleColumnCaretsAndAllOccurrences(t *testing.T) {
	st := NewState(lang.LangPlainText)
	st.SetText("中文AB\nhi\n中文CD\nfoo bar\nbar baz", false)
	// 光标放到第 0 行 "中文A|B"（视觉列为 5 格）。
	pos0 := strings.Index(st.Text, "B")
	st.SetSelections([]SelectionRange{Collapsed(pos0)})

	// 向下扩展 2 次经过短行 "hi" 到第 2 行 "中文CD"，检查 TargetCells 记忆对齐。
	st.ExecuteCommand(keymap.CmdCloneCaretBelow, false)
	st.ExecuteCommand(keymap.CmdCloneCaretBelow, false)
	if len(st.Selections) != 3 {
		t.Fatalf("列光标数 = %d, 期望 3", len(st.Selections))
	}
	// 第 2 行光标应落在 'D' 前面，而不是被第 1 行短行截断。
	pos2 := st.Selections[2].Active
	if st.Text[pos2:pos2+1] != "D" {
		t.Fatalf("第 2 行列光标未保持视觉列对齐，落在了 %q", st.Text[pos2:])
	}

	// 可逆回退：按一次 CloneCaretAbove 应当从 3 行缩回 2 行，而不是向上扩到负数行。
	st.ExecuteCommand(keymap.CmdCloneCaretAbove, false)
	if len(st.Selections) != 2 {
		t.Fatalf("CloneCaretAbove 回缩后光标数 = %d, 期望 2", len(st.Selections))
	}

	// 全部匹配选择 + 多光标同时输入 + 撤销恢复。
	barIdx := strings.Index(st.Text, "bar")
	st.SetSelections([]SelectionRange{Collapsed(barIdx)})
	st.ExecuteCommand(keymap.CmdSelectAllOccurrences, false)
	if len(st.Selections) != 2 {
		t.Fatalf("SelectAllOccurrences 匹配数 = %d, 期望 2", len(st.Selections))
	}
	st.InsertText("qux")
	if !strings.Contains(st.Text, "foo qux\nqux baz") {
		t.Fatalf("多光标同时输入未生效:\n%s", st.Text)
	}
	if !st.Undo() || !strings.Contains(st.Text, "foo bar\nbar baz") {
		t.Fatalf("撤销多光标编辑失败:\n%s", st.Text)
	}
}

// TestBracketSkipNonCodeAndMatching 验证跳过注释与字符串的括号跳转及配对跳转。
func TestBracketSkipNonCodeAndMatching(t *testing.T) {
	goSrc := "package main\nfunc demo() {\n\ts := \"({ignored})\"\n\t// (also ignored)\n\tprintln(s)\n}\n"
	st := NewState(lang.LangGo)
	st.SetText(goSrc, false)
	// 将光标放到 println(s) 内部的 's' 处。
	sIdx := strings.LastIndex(goSrc, "(s)") + 1
	st.SetSelections([]SelectionRange{Collapsed(sIdx)})

	// 第一次 Cmd+[ 应跳到 println 的 '('。
	st.ExecuteCommand(keymap.CmdJumpToEnclosingOpenBracket, false)
	if st.Primary().Active != strings.LastIndex(goSrc, "(s)") {
		t.Fatalf("首次 Cmd+[ 未跳到 println 的左括号: %d", st.Primary().Active)
	}

	// 第二次 Cmd+[ 应跳过字符串与注释中的括号，直接跳到 func demo() { 的 '{'。
	st.ExecuteCommand(keymap.CmdJumpToEnclosingOpenBracket, false)
	if st.Text[st.Primary().Active] != '{' {
		t.Fatalf("第二次 Cmd+[ 未跳过非代码括号: ch=%q", st.Text[st.Primary().Active])
	}

	// Cmd+] 跳到配对右花括号 '}'，再 Shift 扩选跳回 '{'。
	st.ExecuteCommand(keymap.CmdJumpToMatchingBracket, false)
	if st.Text[st.Primary().Active] != '}' {
		t.Fatalf("Cmd+] 未跳到右花括号: ch=%q", st.Text[st.Primary().Active])
	}
	st.ExecuteCommand(keymap.CmdJumpToMatchingBracket, true)
	r := st.Primary().Ordered(len(goSrc))
	if !strings.HasPrefix(goSrc[r.Start:r.End], "{") {
		t.Fatalf("Shift+Cmd+] 扩选区间异常: %q", goSrc[r.Start:r.End])
	}
}

// TestCapabilitiesFormatConflictAndRecording 验证语言能力裁剪、Go/JSON 格式化、冲突检测与单条录制。
func TestCapabilitiesFormatConflictAndRecording(t *testing.T) {
	// 1. 纯文本模式自动停用注释、大纲与格式化。
	plain := NewState(lang.LangPlainText)
	if plain.ExecuteCommand(keymap.CmdToggleLineComment, false) {
		t.Fatal("纯文本模式不应执行行注释")
	}
	if plain.ExecuteCommand(keymap.CmdShowOutline, false) {
		t.Fatal("纯文本模式不应打开大纲")
	}
	if plain.ExecuteCommand(keymap.CmdFormatCode, false) {
		t.Fatal("纯文本模式不应执行格式化")
	}

	// 2. JSON 模式关闭注释但保留大纲、AST 与格式化。
	jsonSt := NewState(lang.LangJSON)
	jsonSt.SetText(`{"b":1,"a":2}`, false)
	if jsonSt.ExecuteCommand(keymap.CmdToggleLineComment, false) {
		t.Fatal("JSON 模式不应支持行注释")
	}
	if !jsonSt.ExecuteCommand(keymap.CmdFormatCode, false) || !strings.Contains(jsonSt.Text, "\n  \"b\": 1") {
		t.Fatalf("JSON 格式化失败:\n%s", jsonSt.Text)
	}

	// 3. Go 格式化（gofmt）。
	goSt := NewState(lang.LangGo)
	goSt.SetText("package main\nfunc main(){println(1)}\n", false)
	if !goSt.ExecuteCommand(keymap.CmdFormatCode, false) || !strings.Contains(goSt.Text, "func main() { println(1) }") && !strings.Contains(goSt.Text, "func main() {\n\tprintln(1)\n}") {
		t.Fatalf("Go gofmt 格式化异常:\n%s", goSt.Text)
	}

	// 4. 快捷键录制、冲突检测与重置。
	goSt.RecordingCommand = keymap.CmdDeleteLine
	// 将 deleteLine 改绑为 Cmd+D（与 duplicateLine 冲突）。
	goSt.HandleKeyInput(keymap.KeyInput{Code: "KeyD", KeyLabel: "D", Modifiers: []keymap.Modifier{keymap.ModMeta}})
	if goSt.RecordingCommand != "" {
		t.Fatal("录制完成后应当退出录制状态")
	}
	conflicts := keymap.FindConflicts(goSt.Bindings, keymap.CmdDeleteLine, goSt.Capabilities())
	if !slices.Contains(conflicts, keymap.CmdDuplicateLine) {
		t.Fatalf("冲突检测未发现 duplicateLine: %v", conflicts)
	}
	// 用新键位 Cmd+D 应能触发排在前面的 deleteLine。
	goSt.SetText("line1\nline2", false)
	goSt.SetSelections([]SelectionRange{Collapsed(0)})
	goSt.HandleKeyInput(keymap.KeyInput{Code: "KeyD", KeyLabel: "D", Modifiers: []keymap.Modifier{keymap.ModMeta}})
	if goSt.Text != "line2" {
		t.Fatalf("重绑后快捷键未触发 deleteLine: %q", goSt.Text)
	}
	goSt.ResetBindings()
	if len(keymap.FindConflicts(goSt.Bindings, keymap.CmdDeleteLine, goSt.Capabilities())) != 0 {
		t.Fatal("重置默认后不应存在冲突")
	}

	// 5. 测试自定义选区控制符（将 Shift 切换为 Alt 后，Alt+Cmd+Right 可延伸选区）。
	goSt.SelectionModifier = keymap.ModAlt
	goSt.SetText("alpha beta", false)
	goSt.SetSelections([]SelectionRange{Collapsed(0)})
	goSt.HandleKeyInput(keymap.KeyInput{Code: "ArrowRight", KeyLabel: "→", Modifiers: []keymap.Modifier{keymap.ModAlt, keymap.ModMeta}})
	if goSt.Primary().Anchor != 0 || goSt.Primary().Active != len("alpha beta") {
		t.Fatalf("自定义选区控制符 Alt 扩选失败: %v", goSt.Primary())
	}
}

// TestCursorUndoAndFindReplace 验证光标历史回退与查找替换全流程。
func TestCursorUndoAndFindReplace(t *testing.T) {
	st := NewState(lang.LangGo)
	st.SetText("package main\nfunc a() { return }\nfunc b() { return }\n", false)
	st.SetSelections([]SelectionRange{Collapsed(0)})

	// 跳到文件尾后执行 CursorUndo，应当回到 0。
	st.ExecuteCommand(keymap.CmdMoveToFileEnd, false)
	if st.Primary().Active == 0 {
		t.Fatal("MoveToFileEnd 未移动光标")
	}
	if !st.CursorUndo() || st.Primary().Active != 0 {
		t.Fatalf("CursorUndo 未恢复到位置 0: %v", st.Primary())
	}

	// 查找与全部替换。
	st.FindSession.Query.ReplaceRange(nilRange(), "return")
	st.FindSession.Replacement.ReplaceRange(nilRange(), "panic(0)")
	st.SyncFind()
	if len(st.FindSession.Matches()) != 2 {
		t.Fatalf("查找匹配数 = %d, 期望 2", len(st.FindSession.Matches()))
	}
	if replaced := st.ReplaceAll(); replaced != 2 {
		t.Fatalf("ReplaceAll 替换次数 = %d, 期望 2", replaced)
	}
	if strings.Contains(st.Text, "return") || strings.Count(st.Text, "panic(0)") != 2 {
		t.Fatalf("ReplaceAll 文本结果异常:\n%s", st.Text)
	}
}

// nilRange 返回位于偏移 0 的空 text.Range。
func nilRange() struct{ Start, End int } {
	// 返回起止为 0 的空范围。
	return struct{ Start, End int }{Start: 0, End: 0}
}

// TestRepoKeymapPersistence 验证快捷键、跳转控制符、清除与重置可持久化到仓库 keymap.json 并重新加载生效。
func TestRepoKeymapPersistence(t *testing.T) {
	// 验证默认探测路径指向当前仓库根目录下的 keymap.json，而非用户主目录全局配置。
	repoPath := keymap.ResolveRepoKeymapPath()
	if filepath.Base(repoPath) != "keymap.json" || !strings.Contains(repoPath, "go-viva-idea-style-editor-demo") {
		t.Fatalf("ResolveRepoKeymapPath = %q, 期望指向仓库根目录 keymap.json", repoPath)
	}

	// 使用临时目录隔离测试写入，模拟首次启动生成、改绑、清除与重启加载。
	cfgPath := filepath.Join(t.TempDir(), "keymap.json")
	st1 := NewState(lang.LangGo)
	st1.AttachKeymapConfig(cfgPath)
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("首次挂载应当写出默认 keymap.json: %v", err)
	}

	// 录制改绑、修改跳转控制符并清除一条命令。
	st1.RecordingCommand = keymap.CmdDeleteLine
	st1.HandleKeyInput(keymap.KeyInput{Code: "KeyK", KeyLabel: "K", Modifiers: []keymap.Modifier{keymap.ModShift, keymap.ModMeta}})
	st1.SetSelectionModifier(keymap.ModAlt)
	st1.ClearBinding(keymap.CmdJoinLines)

	// 重建新状态实例重新读取同一 keymap.json，验证配置持久化完整还原。
	st2 := NewState(lang.LangGo)
	st2.AttachKeymapConfig(cfgPath)
	if keymap.FormatBinding(st2.Bindings[keymap.CmdDeleteLine]) != "⇧⌘K" {
		t.Fatalf("重启后未恢复改绑快捷键: %v", st2.Bindings[keymap.CmdDeleteLine])
	}
	if st2.SelectionModifier != keymap.ModAlt {
		t.Fatalf("重启后跳转控制符 = %q, 期望 alt", st2.SelectionModifier)
	}
	if _, exists := st2.Bindings[keymap.CmdJoinLines]; exists {
		t.Fatal("重启后已清除的命令不应恢复默认绑定")
	}

	// 重置默认后，再次加载应当回到初始 33 条默认键位。
	st2.ResetBindings()
	st3 := NewState(lang.LangGo)
	st3.AttachKeymapConfig(cfgPath)
	if keymap.FormatBinding(st3.Bindings[keymap.CmdDeleteLine]) != "⌘Y" || st3.SelectionModifier != keymap.ModShift {
		t.Fatalf("重置后重新加载未恢复默认: binding=%v mod=%q", st3.Bindings[keymap.CmdDeleteLine], st3.SelectionModifier)
	}
}

// clipboardState 构造一个只关心文档与光标的编辑器状态（不加载语言样例）。
func clipboardState(text string, selections []SelectionRange) *State {
	// 使用 Go 分析器以获得真实的多光标与撤销栈行为。
	st := NewState(lang.LangGo)
	st.SetText(text, false)
	st.SetSelections(selections)
	return st
}

// TestIdeaLineCopyWithoutSelection 验证无选区 Copy 按行号升序去重后复制整行并补末尾换行。
func testIdeaLineCopyWithoutSelection(t *testing.T) {
	// 三行等长代码，方便按字节偏移定位行内列号。
	code := "const a = 1\nconst b = 2\nconst c = 3"

	t.Run("单光标复制当前行含末尾换行且不改动文本与光标", func(t *testing.T) {
		st := clipboardState(code, []SelectionRange{Collapsed(15)})
		if got := st.ClipboardText(); got != "const b = 2\n" {
			t.Fatalf("剪贴板文本 = %q, 期望 %q", got, "const b = 2\n")
		}
		if st.Text != code || st.Selections[0] != Collapsed(15) {
			t.Fatalf("复制后状态被改动: text=%q sel=%v", st.Text, st.Selections)
		}
	})

	t.Run("多光标落在同一行只复制一次", func(t *testing.T) {
		st := clipboardState(code, []SelectionRange{Collapsed(2), Collapsed(5)})
		if got := st.ClipboardText(); got != "const a = 1\n" {
			t.Fatalf("剪贴板文本 = %q, 期望 %q", got, "const a = 1\n")
		}
	})

	t.Run("多光标跨行按文档行号升序拼接", func(t *testing.T) {
		st := clipboardState(code, []SelectionRange{Collapsed(26), Collapsed(2), Collapsed(5)})
		if got := st.ClipboardText(); got != "const a = 1\nconst c = 3\n" {
			t.Fatalf("剪贴板文本 = %q, 期望 %q", got, "const a = 1\nconst c = 3\n")
		}
	})

	t.Run("完全空文档复制空字符串", func(t *testing.T) {
		st := clipboardState("", []SelectionRange{Collapsed(0)})
		if got := st.ClipboardText(); got != "" {
			t.Fatalf("剪贴板文本 = %q, 期望空字符串", got)
		}
	})
}

// TestIdeaLineCutWithoutSelection 验证无选区 Cut 先取整行剪贴板文本，再按行删除并可完整撤销。
func testIdeaLineCutWithoutSelection(t *testing.T) {
	// 三行等长代码，方便断言删除后的光标列号。
	code := "const a = 1\nconst b = 2\nconst c = 3"

	t.Run("单光标剪切删除当前行并保持原列", func(t *testing.T) {
		st := clipboardState(code, []SelectionRange{Collapsed(15)})
		clip := st.ClipboardText()
		st.CutToLineOrSelection()
		if clip != "const b = 2\n" {
			t.Fatalf("剪贴板文本 = %q, 期望 %q", clip, "const b = 2\n")
		}
		if st.Text != "const a = 1\nconst c = 3" {
			t.Fatalf("剪切后文本 = %q", st.Text)
		}
		if len(st.Selections) != 1 || st.Selections[0] != Collapsed(15) {
			t.Fatalf("剪切后光标 = %v, 期望折叠在原列 %d", st.Selections, 15)
		}
		// 撤销应完整恢复文本与光标。
		if !st.Undo() || st.Text != code || st.Selections[0] != Collapsed(15) {
			t.Fatalf("撤销未恢复: text=%q sel=%v", st.Text, st.Selections)
		}
	})

	t.Run("多光标跨行剪切去重并撤销恢复全部光标", func(t *testing.T) {
		st := clipboardState(code, []SelectionRange{Collapsed(2), Collapsed(5), Collapsed(26)})
		clip := st.ClipboardText()
		st.CutToLineOrSelection()
		if clip != "const a = 1\nconst c = 3\n" {
			t.Fatalf("剪贴板文本 = %q", clip)
		}
		if st.Text != "const b = 2" {
			t.Fatalf("剪切后文本 = %q, 期望 %q", st.Text, "const b = 2")
		}
		if !st.Undo() {
			t.Fatal("多光标剪切后应当可撤销")
		}
		if st.Text != code || len(st.Selections) != 3 || st.Selections[0] != Collapsed(2) || st.Selections[2] != Collapsed(26) {
			t.Fatalf("撤销未恢复多光标: text=%q sel=%v", st.Text, st.Selections)
		}
	})

	t.Run("单行文档剪切清空该行", func(t *testing.T) {
		st := clipboardState("only line", []SelectionRange{Collapsed(5)})
		clip := st.ClipboardText()
		st.CutToLineOrSelection()
		if clip != "only line\n" || st.Text != "" || st.Selections[0] != Collapsed(0) {
			t.Fatalf("单行剪切结果异常: clip=%q text=%q sel=%v", clip, st.Text, st.Selections)
		}
	})
}

// TestSelectionCopyCutKeepsSelectionSemantics 验证存在非空选区时仍然只按选区复制与删除。
func testSelectionCopyCutKeepsSelectionSemantics(t *testing.T) {
	// 与参考契约相同的三行代码片段。
	code := "const a = 1\nconst b = 2\nconst c = 3"

	t.Run("单选区只复制与删除选区内容", func(t *testing.T) {
		st := clipboardState(code, []SelectionRange{{Anchor: 6, Active: 7}})
		clip := st.ClipboardText()
		st.CutToLineOrSelection()
		if clip != "a" {
			t.Fatalf("剪贴板文本 = %q, 期望 %q", clip, "a")
		}
		if st.Text != "const  = 1\nconst b = 2\nconst c = 3" {
			t.Fatalf("剪切后文本 = %q", st.Text)
		}
		if len(st.Selections) != 1 || st.Selections[0] != Collapsed(6) {
			t.Fatalf("剪切后光标 = %v, 期望折叠在 %d", st.Selections, 6)
		}
		if !st.Undo() || st.Text != code {
			t.Fatalf("撤销未恢复: text=%q", st.Text)
		}
	})

	t.Run("多选区按顺序以换行拼接", func(t *testing.T) {
		st := clipboardState(code, []SelectionRange{{Anchor: 6, Active: 7}, {Anchor: 18, Active: 19}})
		if got := st.ClipboardText(); got != "a\nb" {
			t.Fatalf("剪贴板文本 = %q, 期望 %q", got, "a\nb")
		}
	})

	t.Run("选区与折叠光标混合时不对折叠光标多删一个字符", func(t *testing.T) {
		st := clipboardState(code, []SelectionRange{{Anchor: 6, Active: 7}, Collapsed(26)})
		st.CutToLineOrSelection()
		// 只移除选区里的 a，第二行末尾的折叠光标保持在原列 2 而不退格。
		want := "const  = 1\nconst b = 2\nconst c = 3"
		if st.Text != want {
			t.Fatalf("剪切后文本 = %q, 期望 %q", st.Text, want)
		}
		line, col := LineAndByteCol(st.Selections[len(st.Selections)-1].Active, st.Text)
		if line != 2 || col != 2 {
			t.Fatalf("折叠光标位置 = (%d, %d), 期望 (2, 2)", line, col)
		}
	})
}

// TestIdeaCopyCutClipboardContract 汇总无选区与有选区的 Copy/Cut 契约用例。
func TestIdeaCopyCutClipboardContract(t *testing.T) {
	// 分三组覆盖：无选区复制、无选区剪切、有选区保持原有行为。
	t.Run("无选区复制", testIdeaLineCopyWithoutSelection)
	t.Run("无选区剪切", testIdeaLineCutWithoutSelection)
	t.Run("有选区复制剪切", testSelectionCopyCutKeepsSelectionSemantics)
}

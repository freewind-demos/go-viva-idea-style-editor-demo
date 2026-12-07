package main

import (
	"path/filepath"
	"strings"
	"testing"

	"go-viva-idea-style-editor-demo/internal/editor"
	"go-viva-idea-style-editor-demo/internal/keymap"
	"go-viva-idea-style-editor-demo/internal/lang"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/window"
)

// openTestDriver 在无原生窗口的无头驱动中挂载真实 Page 与输入路由，用于端到端 UI 验证。
func openTestDriver(t *testing.T, m *model) *app.Driver {
	t.Helper()
	page := ui.NewPage(ui.PageConfig{
		View:  m.page,
		Theme: &m.theme,
	})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{
		Title:      "Test",
		Width:      1280,
		Height:     780,
		OnKey:      m.globalKey,
		OnShortcut: m.globalShortcut,
	}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	return driver
}

// clickControl 按控件标签点击其屏幕中心坐标。
func clickControl(t *testing.T, driver *app.Driver, label string) {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == label && !hit.IsLabel {
			b := hit.Bounds
			if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("界面中未找到可点击控件 %q", label)
}

// hasTextLabel 判断当前渲染快照中是否包含指定文本片段。
func hasTextLabel(driver *app.Driver, substr string) bool {
	for _, lbl := range driver.Snapshot().Labels {
		if strings.Contains(lbl.Value, substr) {
			return true
		}
	}
	return false
}

// TestHeadlessUIWorkflow 验证真实 Viva 页面在无头驱动下的快捷键、侧栏点击、大纲、查找与语言切换联动。
func TestHeadlessUIWorkflow(t *testing.T) {
	m := newModel()
	// 测试过程将配置文件定向到临时目录，避免污染仓库根目录 keymap.json。
	m.state.KeymapConfigPath = filepath.Join(t.TempDir(), "keymap.json")
	driver := openTestDriver(t, m)

	// 验证初始状态栏与标题可见。
	if !hasTextLabel(driver, "IDEA Keymap") || !hasTextLabel(driver, "光标数: 1") {
		t.Fatal("初始界面缺少标题或状态栏光标计数")
	}

	// 点击代码区聚焦，并按 Cmd+F12 打开结构大纲弹窗。
	clickControl(t, driver, "CodeEditor")
	if err := driver.Key(gfx.KeyF12, gfx.ModifierMeta); err != nil {
		t.Fatal(err)
	}
	if m.state.ActiveOverlay != editor.OverlayOutline || !hasTextLabel(driver, "文件结构大纲") {
		t.Fatal("Cmd+F12 未打开结构大纲浮层")
	}

	// 按 Esc 关闭大纲浮层。
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if m.state.ActiveOverlay != editor.OverlayNone {
		t.Fatal("Esc 未关闭大纲浮层")
	}

	// 点击侧栏命令按钮“复制行到下方”，验证文档真实复制并刷新。
	beforeLines := strings.Count(m.state.Text, "\n")
	clickControl(t, driver, "复制行到下方")
	afterLines := strings.Count(m.state.Text, "\n")
	if afterLines != beforeLines+1 {
		t.Fatalf("点击侧栏复制行前后行数 = %d -> %d, 期望增加 1 行", beforeLines, afterLines)
	}

	// 测试单条快捷键录制：点击默认快捷键 "⌘Y" 进入录制态，再按下 Cmd+Shift+K 完成改绑。
	clickControl(t, driver, "⌘Y")
	if m.state.RecordingCommand != keymap.CmdDeleteLine || !hasTextLabel(driver, "正在录制") {
		t.Fatal("点击键帽未进入录制状态")
	}
	if _, err := driver.ShortcutChord(gfx.ModifierMeta|gfx.ModifierShift, 'k'); err != nil {
		t.Fatal(err)
	}
	if m.state.RecordingCommand != "" || keymap.FormatBinding(m.state.Bindings[keymap.CmdDeleteLine]) != "⇧⌘K" {
		t.Fatalf("录制后绑定异常: rec=%q binding=%v", m.state.RecordingCommand, m.state.Bindings[keymap.CmdDeleteLine])
	}

	// 点击“重置默认”恢复全部键位。
	clickControl(t, driver, "重置默认")
	if keymap.FormatBinding(m.state.Bindings[keymap.CmdDeleteLine]) != "⌘Y" {
		t.Fatal("重置默认未恢复 ⌘Y")
	}

	// 点击工具栏“查找”按钮打开查找栏。
	clickControl(t, driver, "查找")
	if m.state.ActiveOverlay != editor.OverlayFind || !hasTextLabel(driver, "查找") {
		t.Fatal("点击查找按钮未打开查找栏")
	}

	// 切换到 Plain Text 验证能力裁剪。
	m.state.SwitchLanguage(lang.LangPlainText)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if m.state.Capabilities().Comment || m.state.Capabilities().Outline {
		t.Fatal("纯文本模式未正确关闭注释与大纲能力")
	}
}

// findFocusedTextInputHit 按 Viva internal/interaction/text.go 同款从前向后顺序查找聚焦文本框命中区。
func findFocusedTextInputHit(snap app.Snapshot) (gfx.Hit, gfx.HitText, bool) {
	// 顺序扫描 Hits，返回第一个匹配当前聚焦 ID 且为文本角色或 TypeAhead 的非禁用命中区。
	for i := range snap.Hits {
		hit := snap.Hits[i]
		if hit.ID != snap.Focused || hit.Disabled {
			continue
		}
		if hit.Role == gfx.RoleTextField || hit.Role == gfx.RoleTerminal || hit.TypeAhead {
			return hit, snap.HitTexts[i], true
		}
	}
	return gfx.Hit{}, gfx.HitText{}, false
}

// TestEditorTextInputHitNoNativeWhiteOverlay 验证启动即聚焦编辑器且选中多行透明Placed命中区，不再产生白色单行假文本叠加层。
func TestEditorTextInputHitNoNativeWhiteOverlay(t *testing.T) {
	m := newModel()
	m.state.KeymapConfigPath = filepath.Join(t.TempDir(), "keymap.json")
	driver := openTestDriver(t, m)

	// 不做任何鼠标点击，首帧即应自动聚焦主代码编辑区。
	snap := driver.Snapshot()
	if m.editorControlID.IsZero() || snap.Focused != m.editorControlID {
		t.Fatalf("启动后未自动聚焦编辑器: focused=%v editorID=%v", snap.Focused, m.editorControlID)
	}
	if !m.state.EditorFocused {
		t.Fatal("启动后 m.state.EditorFocused 应为 true")
	}

	// 验证 Viva TextInputHit 选中的是 CodeEditor.Paint 发出的多行透明已定位命中区。
	hit, hitText, ok := findFocusedTextInputHit(snap)
	if !ok {
		t.Fatal("未找到聚焦编辑器的 TextInputHit")
	}
	if !hit.Multiline {
		t.Fatal("TextInputHit.Multiline 必须为 true，否则 macOS 会按单行折叠渲染")
	}
	if !hit.HideNativeOverlays {
		t.Fatal("TextInputHit.HideNativeOverlays 必须为 true，否则 macOS 会绘制系统光标与选区")
	}
	if hitText.Placement == nil {
		t.Fatal("TextInputHit Placement 为 nil，会导致 macOS _textPlaced=NO 并阻断原始方向键/叠加白色文本")
	}
	if hitText.Color != (gfx.Color{}) {
		t.Fatalf("TextInputHit TextColor 必须全透明，实际为 %+v（否则会叠出白色单行文字）", hitText.Color)
	}

	// 验证 handleEditorText 返回配置同样显式关闭系统叠加并保持透明颜色。
	ti := m.handleEditorText(window.TextInputContext{ID: m.editorControlID})
	if !ti.HideNativeOverlays || ti.Color != (gfx.Color{}) {
		t.Fatalf("handleEditorText 配置异常: %+v", ti)
	}
}

// TestShortcutsWorkOnStartupAndAfterUIInteractions 验证启动即刻及按钮/浮层操作归还焦点后快捷键全链路生效。
func TestShortcutsWorkOnStartupAndAfterUIInteractions(t *testing.T) {
	m := newModel()
	m.state.KeymapConfigPath = filepath.Join(t.TempDir(), "keymap.json")
	driver := openTestDriver(t, m)

	// 1. 启动后未点击任何控件，直接验证代表性组合键与方向修饰键生效。
	startLines := strings.Count(m.state.Text, "\n")
	if handled, err := driver.ShortcutChord(gfx.ModifierMeta, 'd'); err != nil || !handled {
		t.Fatalf("启动直接按 ⌘D 失败: handled=%v err=%v", handled, err)
	}
	if got := strings.Count(m.state.Text, "\n"); got != startLines+1 {
		t.Fatalf("⌘D 复制行后行数=%d, 期望=%d", got, startLines+1)
	}
	if handled, err := driver.ShortcutChord(gfx.ModifierMeta, '/'); err != nil || !handled {
		t.Fatalf("启动直接按 ⌘/ 失败: handled=%v err=%v", handled, err)
	}
	if handled, err := driver.ShortcutChord(gfx.ModifierMeta, 'e'); err != nil || !handled {
		t.Fatalf("启动直接按 ⌘E 失败: handled=%v err=%v", handled, err)
	}
	if m.state.Primary().IsEmpty() {
		t.Fatal("⌘E 扩选后选区不应为空")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if !m.state.Primary().IsEmpty() {
		t.Fatal("Esc 应折叠当前选区")
	}

	// 2. 验证 Ctrl+Shift+Down 多光标新增与 Esc 折叠。
	if err := driver.Key(gfx.KeyDown, gfx.ModifierControl|gfx.ModifierShift); err != nil {
		t.Fatal(err)
	}
	if len(m.state.Selections) != 2 {
		t.Fatalf("⌃⇧↓ 后光标数=%d, 期望=2", len(m.state.Selections))
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if len(m.state.Selections) != 1 {
		t.Fatalf("Esc 后光标数=%d, 期望=1", len(m.state.Selections))
	}

	// 3. 点击侧栏按钮与“重置默认”按钮后，真实焦点必须回到编辑器且后续快捷键继续生效。
	clickControl(t, driver, "复制行到下方")
	if snap := driver.Snapshot(); snap.Focused != m.editorControlID {
		t.Fatalf("点击侧栏命令后焦点未回到编辑器: focused=%v editorID=%v", snap.Focused, m.editorControlID)
	}
	clickControl(t, driver, "重置默认")
	if snap := driver.Snapshot(); snap.Focused != m.editorControlID {
		t.Fatalf("点击重置默认后焦点未回到编辑器: focused=%v editorID=%v", snap.Focused, m.editorControlID)
	}
	beforeDup := strings.Count(m.state.Text, "\n")
	if handled, err := driver.ShortcutChord(gfx.ModifierMeta, 'd'); err != nil || !handled {
		t.Fatalf("点击重置默认后按 ⌘D 失败: handled=%v err=%v", handled, err)
	}
	if got := strings.Count(m.state.Text, "\n"); got != beforeDup+1 {
		t.Fatalf("点击重置默认后 ⌘D 复制行未生效: %d -> %d", beforeDup, got)
	}

	// 4. 打开查找浮层、输入查询并按 Esc 关闭后，焦点必须切回编辑器且快捷键可用。
	if handled, err := driver.ShortcutChord(gfx.ModifierMeta, 'f'); err != nil || !handled {
		t.Fatalf("按 ⌘F 打开查找栏失败: handled=%v err=%v", handled, err)
	}
	if m.state.ActiveOverlay != editor.OverlayFind {
		t.Fatalf("期望打开 OverlayFind，实际=%v", m.state.ActiveOverlay)
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if m.state.ActiveOverlay != editor.OverlayNone || driver.Snapshot().Focused != m.editorControlID {
		t.Fatalf("查找栏 Esc 后未关闭或未恢复编辑器焦点: overlay=%v focused=%v", m.state.ActiveOverlay, driver.Snapshot().Focused)
	}

	// 5. 测试 macOS NSTextInputClient 文本系统命令（Shift+Enter、Alt+Right、Cmd+Z、按词删除）。
	beforeText := m.state.Text
	if st, err := m.onEditorTextEvent(window.TextEvent{Kind: window.TextCommandEvent, Command: window.TextInsertLineBreak}); err != nil || !st.Redraw {
		t.Fatalf("TextInsertLineBreak 失败: st=%+v err=%v", st, err)
	}
	if m.state.Text == beforeText {
		t.Fatal("TextInsertLineBreak 未修改文本")
	}
	if _, err := m.onEditorTextEvent(window.TextEvent{Kind: window.TextCommandEvent, Command: window.TextUndo}); err != nil {
		t.Fatal(err)
	}
	if m.state.Text != beforeText {
		t.Fatal("TextUndo 未撤销刚刚的换行编辑")
	}
}

// TestClipboardLineRouting 验证 GUI 文本输入层在无选区时投影整行剪贴板文本，并把空文本粘贴路由为剪切。
func TestClipboardLineRouting(t *testing.T) {
	m := newModel()
	m.state.SetText("alpha\nbeta\ngamma", false)
	m.state.SetSelections([]editor.SelectionRange{editor.Collapsed(8)})

	input := m.handleEditorText(window.TextInputContext{})
	if input.CopyText == nil {
		t.Fatal("CopyText 回调缺失")
	}
	if got := input.CopyText(); got != "beta\n" {
		t.Fatalf("无选区 CopyText 应为所在整行，实际=%q", got)
	}
	if input.CanCut == nil || !input.CanCut() {
		t.Fatal("无选区时 CanCut 应为 true")
	}

	// 原生剪切成功后发出空文本粘贴事件，应触发整行删除。
	if _, err := m.onEditorTextEvent(window.TextEvent{Kind: window.TextPaste, Text: ""}); err != nil {
		t.Fatal(err)
	}
	if m.state.Text != "alpha\ngamma" {
		t.Fatalf("剪切后文本异常: %q", m.state.Text)
	}
	if !m.state.Undo() || m.state.Text != "alpha\nbeta\ngamma" {
		t.Fatalf("Cmd+Z 未恢复文本: %q", m.state.Text)
	}
	if len(m.state.Selections) != 1 || m.state.Selections[0].Active != 8 {
		t.Fatalf("Cmd+Z 未恢复光标: %+v", m.state.Selections)
	}

	// 空文档时剪贴板为空且禁止剪切。
	m.state.SetText("", false)
	m.state.SetSelections([]editor.SelectionRange{editor.Collapsed(0)})
	input = m.handleEditorText(window.TextInputContext{})
	if input.CopyText == nil || input.CopyText() != "" {
		t.Fatal("空文档 CopyText 应为空串")
	}
	if input.CanCut != nil && input.CanCut() {
		t.Fatal("空文档不应允许剪切")
	}
}

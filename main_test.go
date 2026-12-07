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

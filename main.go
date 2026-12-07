// Package main 实现基于 Go + Viva 原生 GPU 渲染与 Tree-sitter/Chroma 的 IDEA 风格快捷键编辑器桌面 Demo。
package main

import (
	"fmt"
	"log"
	"runtime"

	"go-viva-idea-style-editor-demo/internal/editor"
	"go-viva-idea-style-editor-demo/internal/keymap"
	"go-viva-idea-style-editor-demo/internal/lang"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

const (
	// focusEditor 标识主代码编辑区焦点值。
	focusEditor = "editor"
	// focusFindQuery 标识查找栏查询输入框焦点值。
	focusFindQuery = "find-query"
	// focusFindReplace 标识替换栏输入框焦点值。
	focusFindReplace = "find-replace"
	// focusGotoLine 标识跳转到行输入框焦点值。
	focusGotoLine = "goto-line"
)

// init 将主 goroutine 锁定到系统主线程，以满足 macOS AppKit 窗口事件循环要求。
func init() {
	// AppKit 要求所有窗口初始化与主循环都在操作系统主线程执行。
	runtime.LockOSThread()
}

// model 持有桌面窗口的全部 UI 状态与编辑器领域状态机。
type model struct {
	// state 为纯函数驱动的 IDEA 快捷键与多光标文档状态机。
	state *editor.State
	// codeView 为 Viva 提供的等宽字符网格代码视图组件。
	codeView components.CodeEditor
	// highlighter 为带缓存的 Chroma v2 语法高亮器。
	highlighter *lang.ChromaHighlighter
	// split 保存主编辑区与右侧快捷键配置栏的分隔条宽度状态。
	split ui.SplitterState
	// dark 控制当前界面处于 IDEA 深色主题还是浅色主题。
	dark bool
	// theme 保存当前生效的 Viva 语义调色板。
	theme gfx.Theme
	// focusTarget 与页面内多个可聚焦控件双向同步焦点状态。
	focusTarget string

	// findQuery 与 findReplace 绑定到查找替换条的两个单行文本框。
	findQuery   string
	findReplace string

	// editorHandlers 与 editorControlID 绑定自定义代码编辑区控制权。
	editorHandlers    ui.Handlers
	editorWired       bool
	editorControlID   gfx.ID
	draggingSelection bool
	// wantEditorFocus 与 wantOverlayRefocus 标记下一次绘制时强制归还真实画布焦点，解决按钮/下拉框夺焦后 FocusBind 未变更失效的问题。
	wantEditorFocus    bool
	wantOverlayRefocus bool

	// composing 与 imeShadow 用于对接 macOS 中文等输入法预编辑组合态。
	composing               bool
	imeShadow               *text.Editor
	imePreComposeText       string
	imePreComposeSelections []editor.SelectionRange
}

// newModel 初始化默认开启 Go 示例与 IDEA 深色主题的应用模型。
func newModel() *model {
	// 创建模型并默认加载 Go 演示样例，同时挂载仓库根目录 keymap.json 持久化。
	m := &model{
		state:           editor.NewState(lang.LangGo),
		highlighter:     lang.NewChromaHighlighter(),
		split:           ui.SplitterState{Pos: 930},
		dark:            true,
		focusTarget:     focusEditor,
		wantEditorFocus: true,
	}
	m.state.AttachKeymapConfig(keymap.ResolveRepoKeymapPath())
	// 当命令导致光标大幅跳转时，通知 CodeEditor 视图滚动跟随主光标。
	m.state.OnCaretReveal = func(offset int) {
		m.codeView.Reveal(offset)
	}
	initDefaultFindQuery(m.state)
	m.applyTheme()
	return m
}

// applyTheme 根据明暗开关重新生成 Viva 主题并调整代码选区对比度。
func (m *model) applyTheme() {
	// 在 Viva 默认主题基础上微调高亮与选区底色。
	theme := gfx.DarkTheme()
	if m.dark {
		theme.Primary = gfx.RGB(53, 116, 240)
		theme.PrimaryForeground = gfx.RGB(255, 255, 255)
		theme.Selection = gfx.RGBA(33, 66, 131, 215)
		theme.SelectionForeground = gfx.RGB(240, 244, 250)
	} else {
		theme = gfx.LightTheme()
		theme.Primary = gfx.RGB(36, 99, 235)
		theme.PrimaryForeground = gfx.RGB(255, 255, 255)
		theme.Selection = gfx.RGBA(166, 210, 255, 220)
		theme.SelectionForeground = gfx.RGB(15, 23, 42)
	}
	m.theme = theme
}

// requestEditorFocus 请求在本次及下一次绘制将真实键盘焦点归还给主代码编辑区。
func (m *model) requestEditorFocus() {
	// 同步目标值并设置一次性重聚焦标志，确保按钮或选择器夺焦后仍能重新聚焦编辑器。
	m.focusTarget = focusEditor
	m.wantEditorFocus = true
	m.wantOverlayRefocus = false
	m.state.EditorFocused = true
}

// isEditorTarget 判断给定画布控件 ID 是否属于主代码编辑区或其内置滚动条部件。
func (m *model) isEditorTarget(id gfx.ID) bool {
	// 主控件自身及其子部件域均视为编辑器焦点归属。
	if m.editorControlID.IsZero() || id.IsZero() {
		return false
	}
	return id == m.editorControlID || id.Scope() == m.editorHandlers.Parts()
}

// syncEditorFocusFromEvent 根据事件目标控件同步真实 EditorFocused 状态。
func (m *model) syncEditorFocusFromEvent(event gfx.KeyEvent) {
	// 若已知编辑器控件 ID，则以真实聚焦目标为准，否则回落到 focusTarget。
	if !m.editorControlID.IsZero() {
		m.state.EditorFocused = m.isEditorTarget(event.Target)
		return
	}
	m.state.EditorFocused = m.focusTarget == focusEditor
}

// page 声明主窗口的完整 UI 树（顶部工具条 + 主工作区/右侧键位栏 + 底部状态栏）。
func (m *model) page(c ui.C) {
	// 在绘制开始时按真实画布焦点同步编辑器聚焦标志，防止其它控件聚焦时误判。
	if m.wantEditorFocus {
		m.state.EditorFocused = true
	} else if !m.editorControlID.IsZero() {
		m.state.EditorFocused = m.isEditorTarget(c.Canvas().Focused())
	} else {
		m.state.EditorFocused = m.focusTarget == focusEditor
	}
	theme := c.Theme()

	ui.Column(c).Fill().Background(theme.Background).Children(func() {
		// 1. 顶部紧凑工具栏：语言切换、能力指示胶囊与常用触发按钮。
		m.declareToolbar(c)

		// 2. 中间可拖拽分栏主工作区：左侧代码编辑区（含查找/跳行/大纲浮层），右侧快捷键面板。
		ui.Row(c).FillWidth().Grow(1).Children(func() {
			ui.Column(c).Width(m.split.Pos).FillHeight().Children(func() {
				m.declareFindBar(c)
				m.declareGotoLineBar(c)
				ui.Stack(c).FillWidth().Grow(1).Children(func() {
					m.declareEditorControl(c)
					m.declareOutlineOverlay(c)
				})
			})
			ui.Splitter(c, &m.split).Mins(460, 300).Label("调整侧栏宽度")
			ui.Column(c).Grow(1).FillHeight().Children(func() {
				m.declareSidebar(c)
			})
		})

		// 3. 底部紧凑状态栏：展示行列坐标、多光标数量、可逆历史栈深度与最近执行命令。
		m.declareStatusBar(c)
	})
}

// declareToolbar 渲染顶部语言切换器、动态能力状态胶囊与快速操作按钮。
func (m *model) declareToolbar(c ui.C) {
	theme := c.Theme()
	caps := m.state.Capabilities()

	ui.Row(c).FillWidth().PadX(12).PadY(8).Gap(8).Items(ui.Center).Background(theme.Card).Border(1, theme.Border).Children(func() {
		ui.Text(c, "IDEA Keymap").FontSize(13).Bold()
		ui.Badge(c, languageSampleTag(m.state.LanguageID))

		// 语言下拉选择器：切换后自动载入示例并裁剪不可用快捷键。
		selectedLang := m.state.LanguageID
		langBox := ui.Select(c, &selectedLang, lang.AllLanguages, lang.TitleOf).Width(130)
		if langBox.Changed() {
			m.resetIME()
			m.state.SwitchLanguage(selectedLang)
			m.syncFindSessionToInputs()
			m.requestEditorFocus()
		}

		// 4 项语言语义能力实时状态徽章。
		m.capabilityPill(c, "注释", caps.Comment)
		m.capabilityPill(c, "大纲", caps.Outline)
		m.capabilityPill(c, "AST", caps.AST)
		m.capabilityPill(c, "格式化", caps.Format)

		ui.Spacer(c)

		// 常用浮层与动作快速按钮。
		if ui.Button(c, "查找").Outline().XSmall().Clicked() {
			m.triggerCommandFromUI(keymap.CmdOpenFind)
		}
		if ui.Button(c, "替换").Outline().XSmall().Clicked() {
			m.triggerCommandFromUI(keymap.CmdOpenReplace)
		}
		if ui.Button(c, "跳行").Outline().XSmall().Clicked() {
			m.triggerCommandFromUI(keymap.CmdGotoLine)
		}
		if ui.Button(c, "大纲").Outline().XSmall().Disabled(!caps.Outline).Clicked() {
			m.triggerCommandFromUI(keymap.CmdShowOutline)
		}
		if ui.Button(c, "格式化").Outline().XSmall().Disabled(!caps.Format).Clicked() {
			m.triggerCommandFromUI(keymap.CmdFormatCode)
		}
		if ui.Button(c, "光标回退").Outline().XSmall().Disabled(len(m.state.CursorHistory) == 0).Clicked() {
			m.state.CursorUndo()
			m.requestEditorFocus()
		}

		themeLabel := "浅色"
		if !m.dark {
			themeLabel = "深色"
		}
		if ui.Button(c, themeLabel).Ghost().XSmall().Clicked() {
			m.dark = !m.dark
			m.applyTheme()
			if m.state.ActiveOverlay == editor.OverlayNone {
				m.requestEditorFocus()
			}
		}
	})
}

// capabilityPill 渲染单个语言能力状态小徽章（开启时高亮，关闭时弱化提示已裁剪）。
func (m *model) capabilityPill(c ui.C, label string, enabled bool) {
	theme := c.Theme()
	bg := theme.Muted
	fg := theme.MutedForeground
	if enabled {
		bg = theme.Secondary
		fg = theme.SecondaryForeground
	}
	ui.Text(c, label).FontSize(11).PadX(7).PadY(2).Radius(4).Background(bg).Color(fg).Opacity(opacityIf(enabled))
}

// declareStatusBar 渲染底部状态栏，实时反映光标位置、多光标数量、可逆历史栈与最近命令。
func (m *model) declareStatusBar(c ui.C) {
	theme := c.Theme()
	p := m.state.Primary()
	line, colBytes := editor.LineAndByteCol(p.Active, m.state.Text)
	selCount := len(m.state.Selections)

	ui.Row(c).FillWidth().PadX(12).PadY(5).Gap(14).Items(ui.Center).Background(theme.Card).Border(1, theme.Border).Children(func() {
		ui.Text(c, fmt.Sprintf("行 %d, 列 %d", line+1, colBytes+1)).FontSize(11).Mono()
		ui.Text(c, fmt.Sprintf("光标数: %d", selCount)).FontSize(11).Mono()
		ui.Text(c, formatStatusStackSummary(m.state)).FontSize(11).Mono().Muted()
		ui.Spacer(c)
		if m.state.RecordingCommand != "" {
			if spec, ok := keymap.SpecOf(m.state.RecordingCommand); ok {
				ui.Text(c, fmt.Sprintf("正在录制 [%s]（Esc 取消）", spec.Title)).FontSize(11).Bold().Color(theme.Primary)
			}
		} else if m.state.LastCommand != "" {
			if spec, ok := keymap.SpecOf(m.state.LastCommand); ok {
				suffix := ""
				if m.state.LastExtend {
					suffix = " + 扩选"
				}
				ui.Text(c, fmt.Sprintf("最近: %s%s", spec.Title, suffix)).FontSize(11).Muted()
			}
		}
	})
}

// globalShortcut 拦截窗口级带修饰可打印组合键（如 ⌘F、⌘/、⌘[、⇧⌘[、⌥⌘L、⌃G）。
func (m *model) globalShortcut(event gfx.KeyEvent) gfx.EventResult {
	// 录制模式优先捕获任意按键作为新快捷键。
	if m.state.RecordingCommand != "" {
		return m.captureRecordingEvent(event)
	}
	m.syncEditorFocusFromEvent(event)
	input, ok := keymap.InputFromVivaKeyEvent(event, m.composing)
	if !ok {
		return gfx.EventResult{}
	}
	return m.dispatchMatchedInput(input)
}

// globalKey 拦截未由子控件消费的全局命名按键（如 ⌘F12、Esc、大纲方向导航）。
func (m *model) globalKey(event gfx.KeyEvent) gfx.EventResult {
	// 录制模式优先捕获任意按键作为新快捷键。
	if m.state.RecordingCommand != "" {
		return m.captureRecordingEvent(event)
	}
	m.syncEditorFocusFromEvent(event)
	if input, ok := keymap.InputFromVivaKeyEvent(event, m.composing); ok {
		if res := m.dispatchMatchedInput(input); res.Handled {
			return res
		}
	}
	// 当焦点不在编辑器内但大纲弹窗开启时，依然支持上下键与回车跳转。
	if m.state.ActiveOverlay == editor.OverlayOutline && !event.Release {
		switch event.Key {
		case gfx.KeyUp:
			m.moveOutlineCursor(-1)
			return gfx.EventResult{Handled: true, Repaint: true}
		case gfx.KeyDown:
			m.moveOutlineCursor(1)
			return gfx.EventResult{Handled: true, Repaint: true}
		case gfx.KeyEnter:
			if m.state.Outline.ActiveIndex >= 0 {
				m.state.JumpToOutlineIndex(m.state.Outline.ActiveIndex)
				m.requestEditorFocus()
			}
			return gfx.EventResult{Handled: true, Focus: m.editorControlID, Repaint: true}
		}
	}
	return gfx.EventResult{}
}

// dispatchMatchedInput 将标准化按键交给状态机处理并同步相关 UI 焦点与输入框状态。
func (m *model) dispatchMatchedInput(input keymap.KeyInput) gfx.EventResult {
	// 交由纯状态机判断并执行快捷键。
	if !m.state.HandleKeyInput(input) {
		return gfx.EventResult{}
	}
	res := gfx.EventResult{Handled: true, Repaint: true}
	// 根据命令切换对应输入框焦点或恢复编辑器焦点。
	switch m.state.LastCommand {
	case keymap.CmdOpenFind, keymap.CmdOpenReplace:
		m.syncFindSessionToInputs()
		m.focusTarget = focusFindQuery
		m.wantEditorFocus = false
		m.wantOverlayRefocus = true
		m.state.EditorFocused = false
	case keymap.CmdGotoLine:
		m.focusTarget = focusGotoLine
		m.wantEditorFocus = false
		m.wantOverlayRefocus = true
		m.state.EditorFocused = false
	case keymap.CmdCollapseToSingleCursor:
		if m.state.ActiveOverlay == editor.OverlayNone {
			m.requestEditorFocus()
			res.Focus = m.editorControlID
		}
	case keymap.CmdShowOutline:
		if m.state.ActiveOverlay == editor.OverlayNone {
			m.requestEditorFocus()
			res.Focus = m.editorControlID
		}
	}
	return res
}

// captureRecordingEvent 在快捷键录制状态下捕获下一次按键并写入绑定映射表。
func (m *model) captureRecordingEvent(event gfx.KeyEvent) gfx.EventResult {
	// 忽略抬起事件与单独的修饰键。
	if event.Release || event.Key.IsModifier() {
		return gfx.EventResult{Handled: true}
	}
	input, ok := keymap.InputFromVivaKeyEvent(event, false)
	if !ok {
		return gfx.EventResult{Handled: true}
	}
	if m.state.HandleKeyInput(input) {
		// 录制完成或取消后将焦点还给主代码编辑区，避免停留在侧栏按钮上。
		if m.state.RecordingCommand == "" {
			m.requestEditorFocus()
			return gfx.EventResult{Handled: true, Focus: m.editorControlID, Repaint: true}
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	return gfx.EventResult{Handled: true}
}

// newAppConfig 构建带有主题与全局快捷键钩子的 Viva 窗口配置。
func newAppConfig(m *model) app.Config {
	// 创建绑定模型视图的 Viva Page 并包装到 app.Config。
	page := ui.NewPage(ui.PageConfig{
		View:  m.page,
		Theme: &m.theme,
	})
	return ui.Configure(page, app.Config{
		Title:      "IDEA Style Keymap Editor · Go + Viva",
		Width:      1320,
		Height:     820,
		MinWidth:   960,
		MinHeight:  600,
		OnKey:      m.globalKey,
		OnShortcut: m.globalShortcut,
	})
}

// main 启动原生 Metal GPU 桌面应用窗口。
func main() {
	// 创建应用模型并通过 Canvas 启动窗口主循环。
	m := newModel()
	var canvas gfx.Canvas
	if err := app.RunCanvas(newAppConfig(m), &canvas); err != nil {
		log.Fatal(err)
	}
}

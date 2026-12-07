package main

import (
	"fmt"

	"go-viva-idea-style-editor-demo/internal/editor"
	"go-viva-idea-style-editor-demo/internal/keymap"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// selModOptions 定义“跳转时同时选中”控制符可选下拉项。
var selModOptions = []keymap.Modifier{
	keymap.ModShift,
	keymap.ModAlt,
	keymap.ModCtrl,
	keymap.ModNone,
}

// selModLabel 返回控制符枚举的中文可读显示文本。
func selModLabel(mod keymap.Modifier) string {
	// 映射四种修饰符选项。
	switch mod {
	case keymap.ModShift:
		return "Shift ⇧"
	case keymap.ModAlt:
		return "Alt ⌥"
	case keymap.ModCtrl:
		return "Ctrl ⌃"
	default:
		return "关闭"
	}
}

// declareSidebar 渲染右侧快捷键实时控制面板（包含扩选修饰符选择、单条录制、冲突检测与一键重置）。
func (m *model) declareSidebar(c ui.C) {
	theme := c.Theme()
	caps := m.state.Capabilities()

	ui.Column(c).Fill().Background(theme.Card).Children(func() {
		// 顶部控制栏：扩选控制符选择 + 重置默认按钮。
		ui.Column(c).FillWidth().Pad(10).Gap(8).Border(1, theme.Border).Children(func() {
			ui.Row(c).FillWidth().Items(ui.Center).Gap(6).Children(func() {
				ui.Text(c, "快捷键映射").FontSize(13).Bold()
				ui.Spacer(c)
				if ui.Button(c, "重置默认").Outline().XSmall().Clicked() {
					m.state.ResetBindings()
					m.requestEditorFocus()
				}
			})
			ui.Row(c).FillWidth().Items(ui.Center).Gap(6).Children(func() {
				ui.Text(c, "跳转选中").FontSize(11).Muted()
				selMod := m.state.SelectionModifier
				selBox := ui.Select(c, &selMod, selModOptions, selModLabel).Grow(1)
				if selBox.Changed() {
					m.state.SetSelectionModifier(selMod)
					m.requestEditorFocus()
				}
			})
		})

		// 分组滚动展示 33 条 IDEA 风格快捷键命令。
		ui.Scroll(c).FillWidth().Grow(1).Pad(8).Gap(10).Children(func() {
			for _, group := range keymap.GroupOrder {
				ui.Column(c.Key("grp:" + string(group))).FillWidth().Gap(4).Children(func() {
					ui.Text(c, string(group)).FontSize(11).Bold().Muted().PadX(4)
					for _, spec := range keymap.CommandSpecs {
						if spec.Group != group {
							continue
						}
						m.declareCommandRow(c, spec, caps)
					}
				})
			}
		})
	})
}

// declareCommandRow 渲染单条快捷键命令行（支持点击命令立即执行、点击键帽就地录制及冲突告警）。
func (m *model) declareCommandRow(c ui.C, spec keymap.CommandSpec, caps keymap.Capabilities) {
	theme := c.Theme()
	enabled := keymap.IsCommandEnabled(spec.ID, caps)
	recording := m.state.RecordingCommand == spec.ID
	binding, hasBinding := m.state.Bindings[spec.ID]
	conflicts := keymap.FindConflicts(m.state.Bindings, spec.ID, caps)

	rowBg := gfx.Color{}
	if recording {
		rowBg = theme.Hover
	}
	ui.Row(c.Key("cmd:" + string(spec.ID))).FillWidth().PadX(6).PadY(3).Gap(4).Items(ui.Center).
		Radius(5).Background(rowBg).Opacity(opacityIf(enabled)).Children(func() {
		// 左侧命令标题按钮：点击即可在编辑器上直接触发该命令。
		titleBtn := ui.Button(c, spec.Title).Ghost().XSmall().Grow(1).Disabled(!enabled)
		if titleBtn.Clicked() {
			c.After(func() {
				m.triggerCommandFromUI(spec.ID)
			})
		}

		// 若存在冲突，显示醒目的红色冲突标记。
		if len(conflicts) > 0 && enabled {
			ui.Text(c, "冲突").FontSize(10).Bold().Color(theme.Danger)
		}

		// 右侧键帽按钮：显示当前绑定文本，点击进入单条快捷键录制态。
		keyText := "未绑定"
		if recording {
			keyText = "按键..."
		} else if hasBinding {
			keyText = keymap.FormatBinding(binding)
		}
		var keyBtn ui.Box
		if recording {
			keyBtn = ui.Button(c, keyText).XSmall().Disabled(!enabled)
		} else {
			keyBtn = ui.Button(c, keyText).Outline().XSmall().Disabled(!enabled)
		}
		if keyBtn.Clicked() {
			c.After(func() {
				if m.state.RecordingCommand == spec.ID {
					m.state.RecordingCommand = ""
				} else {
					m.state.RecordingCommand = spec.ID
					m.state.EditorFocused = false
				}
			})
		}

		// 当有绑定且非录制态时提供小巧的清除按钮。
		if hasBinding && !recording && enabled {
			if ui.Button(c, "×").Ghost().XSmall().Clicked() {
				c.After(func() {
					m.state.ClearBinding(spec.ID)
					m.requestEditorFocus()
				})
			}
		}
	})
}

// triggerCommandFromUI 通过界面点击执行某条命令，并自动同步浮层与编辑器焦点。
func (m *model) triggerCommandFromUI(id keymap.CommandID) {
	// 执行对应状态机命令。
	m.state.RecordingCommand = ""
	m.state.EditorFocused = true
	if id == keymap.CmdOpenFind || id == keymap.CmdOpenReplace {
		m.state.ExecuteCommand(id, false)
		m.syncFindSessionToInputs()
		m.focusTarget = focusFindQuery
		m.wantEditorFocus = false
		m.wantOverlayRefocus = true
		m.state.EditorFocused = false
		return
	}
	if id == keymap.CmdGotoLine {
		m.state.ExecuteCommand(id, false)
		m.focusTarget = focusGotoLine
		m.wantEditorFocus = false
		m.wantOverlayRefocus = true
		m.state.EditorFocused = false
		return
	}
	m.state.ExecuteCommand(id, false)
	if m.state.ActiveOverlay == editor.OverlayNone {
		m.requestEditorFocus()
	}
}

// opacityIf 根据能力是否可用返回 1.0 或弱化后的 0.42 不透明度。
func opacityIf(enabled bool) float32 {
	// 停用能力以半透明提示已自动裁剪。
	if enabled {
		return 1.0
	}
	return 0.42
}

// formatStatusStackSummary 格式化底部状态栏的可逆栈深度指示信息。
func formatStatusStackSummary(s *editor.State) string {
	// 汇总选区栈、括号栈、匹配栈与光标历史栈长度。
	return fmt.Sprintf("选区栈:%d  括号栈:%d  匹配栈:%d  光标栈:%d",
		len(s.SelectionHistory),
		len(s.BracketHistory),
		len(s.OccurrenceHistory),
		len(s.CursorHistory),
	)
}

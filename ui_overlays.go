package main

import (
	"fmt"
	"strconv"
	"strings"

	"go-viva-idea-style-editor-demo/internal/editor"
	"go-viva-idea-style-editor-demo/internal/lang"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// declareFindBar 在编辑区顶部渲染内嵌查找与替换工具条。
func (m *model) declareFindBar(c ui.C) {
	// 仅在激活 Find 或 Replace 上下文时渲染。
	if m.state.ActiveOverlay != editor.OverlayFind && m.state.ActiveOverlay != editor.OverlayReplace {
		return
	}
	theme := c.Theme()
	replacing := m.state.ActiveOverlay == editor.OverlayReplace

	// 使用浅浮层卡片容器承载查找/替换输入框与选项按钮。
	ui.Column(c).FillWidth().PadX(12).PadY(8).Gap(6).Background(theme.Card).Border(1, theme.Border).Children(func() {
		// 第一行：查找输入框、命中计数、选项开关与上一/下一个导航。
		ui.Row(c).FillWidth().Gap(6).Items(ui.Center).Children(func() {
			ui.Text(c, "查找").FontSize(12).Bold().Width(32)
			qField := ui.TextField(c, &m.findQuery, "查找内容", "输入查找关键词...").Grow(1).AutoFocus().
				OnKey(func(ev gfx.KeyEvent) gfx.EventResult {
					// 在查找输入框内按下无修饰 Esc 直接关闭浮层并归还焦点给编辑器。
					if !ev.Release && ev.Key == gfx.KeyEscape && ev.Modifiers == 0 {
						m.closeOverlayToEditor()
						return gfx.EventResult{Handled: true, Focus: m.editorControlID, Repaint: true}
					}
					return gfx.EventResult{}
				})
			ui.FocusBind(qField, &m.focusTarget, focusFindQuery)
			// 当热键或工具栏按钮再次唤起查找栏时强制把焦点拉回查询框。
			if m.wantOverlayRefocus && m.focusTarget == focusFindQuery {
				qField.RequestFocus()
				m.wantOverlayRefocus = false
			}
			if qField.Changed() {
				m.syncFindInputsToSession()
				m.state.SyncFind()
				if len(m.state.FindSession.Matches()) > 0 {
					m.state.FindNext(true)
				}
			}
			if qField.Submitted() {
				m.syncFindInputsToSession()
				m.state.FindNext(true)
			}

			// 计算当前命中计数显示文本（例如 "2 / 5" 或 "0 / 0"）。
			matches := m.state.FindSession.Matches()
			status := "0 / 0"
			if len(matches) > 0 {
				cur := m.state.FindMatchIndex + 1
				if cur <= 0 {
					cur = 1
				}
				status = fmt.Sprintf("%d / %d", cur, len(matches))
			}
			ui.Text(c, status).FontSize(12).Mono().Muted().Width(56).TextCenter()

			// 区分大小写、全字匹配与正则表达式切换开关；点击后保持焦点在查找输入框内。
			if m.optionToggleButton(c, "Aa", m.state.FindSession.Options.CaseSensitive).Clicked() {
				m.state.FindSession.Options.CaseSensitive = !m.state.FindSession.Options.CaseSensitive
				m.state.SyncFind()
				qField.RequestFocus()
			}
			if m.optionToggleButton(c, "\\b", m.state.FindSession.Options.WholeWord).Clicked() {
				m.state.FindSession.Options.WholeWord = !m.state.FindSession.Options.WholeWord
				m.state.SyncFind()
				qField.RequestFocus()
			}
			if m.optionToggleButton(c, ".*", m.state.FindSession.Options.Regexp).Clicked() {
				m.state.FindSession.Options.Regexp = !m.state.FindSession.Options.Regexp
				m.state.SyncFind()
				qField.RequestFocus()
			}

			if ui.Button(c, "↑").Outline().XSmall().Clicked() {
				m.state.FindNext(false)
				qField.RequestFocus()
			}
			if ui.Button(c, "↓").Outline().XSmall().Clicked() {
				m.state.FindNext(true)
				qField.RequestFocus()
			}
			if ui.Button(c, "×").Ghost().XSmall().Clicked() {
				m.closeOverlayToEditor()
			}
		})

		// 第二行（仅 Replace 模式显示）：替换输入框与单次/全部替换按钮。
		if replacing {
			ui.Row(c).FillWidth().Gap(6).Items(ui.Center).Children(func() {
				ui.Text(c, "替换").FontSize(12).Bold().Width(32)
				rField := ui.TextField(c, &m.findReplace, "替换为", "输入替换文本...").Grow(1).
					OnKey(func(ev gfx.KeyEvent) gfx.EventResult {
						// 在替换输入框内按下无修饰 Esc 关闭浮层并归还焦点给编辑器。
						if !ev.Release && ev.Key == gfx.KeyEscape && ev.Modifiers == 0 {
							m.closeOverlayToEditor()
							return gfx.EventResult{Handled: true, Focus: m.editorControlID, Repaint: true}
						}
						return gfx.EventResult{}
					})
				ui.FocusBind(rField, &m.focusTarget, focusFindReplace)
				if rField.Changed() {
					m.syncFindInputsToSession()
				}
				if rField.Submitted() {
					m.syncFindInputsToSession()
					m.state.ReplaceCurrent()
				}
				if ui.Button(c, "替换").Outline().XSmall().Clicked() {
					m.syncFindInputsToSession()
					m.state.ReplaceCurrent()
					rField.RequestFocus()
				}
				if ui.Button(c, "全部替换").Outline().XSmall().Clicked() {
					m.syncFindInputsToSession()
					m.state.ReplaceAll()
					rField.RequestFocus()
				}
			})
		}
	})
}

// optionToggleButton 绘制查找选项（Aa / \b / .*）状态切换小按钮。
func (m *model) optionToggleButton(c ui.C, label string, active bool) ui.Box {
	// 激活态使用 Secondary 强调，未激活态使用 Ghost。
	if active {
		return ui.Button(c, label).Secondary().XSmall()
	}
	return ui.Button(c, label).Ghost().XSmall()
}

// syncFindInputsToSession 把绑定在 UI 输入框的字符串同步写入 Viva find.Session。
func (m *model) syncFindInputsToSession() {
	// 同步查询词与替换词编辑器缓冲。
	q := &m.state.FindSession.Query
	if q.String() != m.findQuery {
		q.ReplaceRange(text.Range{Start: 0, End: q.RuneCount()}, m.findQuery)
	}
	r := &m.state.FindSession.Replacement
	if r.String() != m.findReplace {
		r.ReplaceRange(text.Range{Start: 0, End: r.RuneCount()}, m.findReplace)
	}
}

// syncFindSessionToInputs 在打开查找栏时把自动带入的选区词条回填到 UI 字符串。
func (m *model) syncFindSessionToInputs() {
	// 同步 Query 到文本框绑定值。
	m.findQuery = m.state.FindSession.Query.String()
	m.findReplace = m.state.FindSession.Replacement.String()
}

// declareGotoLineBar 在编辑区顶部渲染紧凑的“跳转到指定行”输入条。
func (m *model) declareGotoLineBar(c ui.C) {
	// 仅在 GotoLine 上下文激活时显示。
	if m.state.ActiveOverlay != editor.OverlayGotoLine {
		return
	}
	theme := c.Theme()
	lineCount := strings.Count(m.state.Text, "\n") + 1

	ui.Row(c).FillWidth().PadX(12).PadY(8).Gap(8).Items(ui.Center).Background(theme.Card).Border(1, theme.Border).Children(func() {
		ui.Text(c, "跳到行").FontSize(12).Bold()
		field := ui.TextField(c, &m.state.GotoLineText, "行号", fmt.Sprintf("1 ~ %d", lineCount)).Width(140).AutoFocus().
			OnKey(func(ev gfx.KeyEvent) gfx.EventResult {
				// 跳行输入框内按无修饰 Esc 取消跳行并聚焦编辑器。
				if !ev.Release && ev.Key == gfx.KeyEscape && ev.Modifiers == 0 {
					m.closeOverlayToEditor()
					return gfx.EventResult{Handled: true, Focus: m.editorControlID, Repaint: true}
				}
				return gfx.EventResult{}
			})
		ui.FocusBind(field, &m.focusTarget, focusGotoLine)
		if m.wantOverlayRefocus && m.focusTarget == focusGotoLine {
			field.RequestFocus()
			m.wantOverlayRefocus = false
		}
		if field.Submitted() {
			m.commitGotoLine()
		}
		if ui.Button(c, "跳转").XSmall().Clicked() {
			m.commitGotoLine()
		}
		if ui.Button(c, "取消").Ghost().XSmall().Clicked() {
			m.closeOverlayToEditor()
		}
		ui.Spacer(c)
		ui.Text(c, fmt.Sprintf("共 %d 行", lineCount)).FontSize(12).Muted()
	})
}

// commitGotoLine 解析用户输入的行号并执行跳转、关浮层与恢复编辑器焦点。
func (m *model) commitGotoLine() {
	// 解析 1-based 行号，非法输入时直接关闭浮层。
	if lineNum, err := strconv.Atoi(strings.TrimSpace(m.state.GotoLineText)); err == nil && lineNum >= 1 {
		m.state.JumpToLine(lineNum)
	} else {
		m.state.ActiveOverlay = editor.OverlayNone
	}
	m.requestEditorFocus()
}

// closeOverlayToEditor 关闭所有浮层并把键盘焦点切回主代码编辑区。
func (m *model) closeOverlayToEditor() {
	// 复位浮层状态并请求聚焦编辑器。
	m.state.ActiveOverlay = editor.OverlayNone
	m.state.Outline.Open = false
	m.requestEditorFocus()
}

// declareOutlineOverlay 在主编辑区 Stack 顶层悬浮绘制 IDEA 风格文件结构大纲弹窗（无搜索框直显全部符号）。
func (m *model) declareOutlineOverlay(c ui.C) {
	// 仅在大纲弹窗开启且存在条目时渲染。
	if m.state.ActiveOverlay != editor.OverlayOutline || !m.state.Outline.Open {
		return
	}
	theme := c.Theme()

	// 顶部居中偏右悬浮显示大纲列表卡片。
	ui.Row(c).Fill().Justify(ui.Center).Items(ui.Start).PadTop(20).Children(func() {
		ui.Column(c).Width(420).MaxHeight(360).Background(theme.Popover).Border(1, theme.Border).Radius(8).Shadow(gfx.ShadowMD).Clip().Children(func() {
			// 大纲卡片标题栏。
			ui.Row(c).FillWidth().PadX(12).PadY(8).Items(ui.Center).Background(theme.Card).Border(1, theme.Border).Children(func() {
				ui.Text(c, fmt.Sprintf("文件结构大纲 · %s", m.state.Analyzer.Title)).FontSize(12).Bold()
				ui.Spacer(c)
				ui.Text(c, fmt.Sprintf("%d 项", len(m.state.Outline.Items))).FontSize(11).Muted()
				if ui.Button(c, "×").Ghost().XSmall().Clicked() {
					m.closeOverlayToEditor()
				}
			})
			// 滚动展示全部结构条目（保持源码声明顺序与层级缩进）。
			ui.Scroll(c).FillWidth().MaxHeight(310).Pad(6).Gap(2).Children(func() {
				for idx, item := range m.state.Outline.Items {
					rowIndex := idx
					active := rowIndex == m.state.Outline.ActiveIndex
					rowBg := gfx.Color{}
					if active {
						rowBg = theme.Hover
					}
					row := ui.Row(c.Key(item.ID)).FillWidth().PadX(8).PadY(5).Gap(8).Items(ui.Center).
						Radius(5).Background(rowBg).Hover(ui.Look{}.Background(theme.Hover)).
						Hit(ui.ID(c), item.Name)
					row.Children(func() {
						// 根据符号深度缩进空白占位。
						if item.Depth > 0 {
							ui.Spacer(c).Width(float32(item.Depth * 14))
						}
						// 类型短标签徽章。
						ui.Text(c, outlineKindLabel(item.Kind)).FontSize(10).Mono().Bold().
							Color(outlineKindColor(item.Kind, m.dark)).Width(40)
						// 符号名称。
						ui.Text(c, item.Name).FontSize(12).Mono().Ellipsis().Grow(1)
						// 1-based 行号。
						ui.Text(c, fmt.Sprintf(":%d", item.Line)).FontSize(11).Mono().Muted()
					})
					if row.Clicked() {
						c.After(func() {
							m.state.JumpToOutlineIndex(rowIndex)
							m.requestEditorFocus()
						})
					}
				}
			})
		})
	})
}

// outlineKindLabel 将大纲条目类别映射为紧凑的短标识文本。
func outlineKindLabel(kind lang.OutlineKind) string {
	// 返回紧凑图标代号。
	switch kind {
	case lang.KindInterface:
		return "iface"
	case lang.KindClass:
		return "class"
	case lang.KindStruct:
		return "struct"
	case lang.KindFunction:
		return "func"
	case lang.KindMethod:
		return "method"
	case lang.KindProperty:
		return "prop"
	case lang.KindVariable:
		return "var"
	case lang.KindHeading:
		return "head"
	default:
		return "sym"
	}
}

// outlineKindColor 根据明暗主题返回大纲符号类型徽章颜色。
func outlineKindColor(kind lang.OutlineKind, dark bool) gfx.Color {
	// 按不同语言角色区分语义色彩。
	switch kind {
	case lang.KindInterface:
		if dark {
			return gfx.RGB(106, 171, 115)
		}
		return gfx.RGB(0, 128, 128)
	case lang.KindClass, lang.KindStruct:
		if dark {
			return gfx.RGB(213, 183, 120)
		}
		return gfx.RGB(158, 86, 0)
	case lang.KindFunction, lang.KindMethod:
		if dark {
			return gfx.RGB(86, 168, 245)
		}
		return gfx.RGB(0, 98, 204)
	case lang.KindHeading:
		if dark {
			return gfx.RGB(207, 142, 109)
		}
		return gfx.RGB(0, 51, 179)
	default:
		if dark {
			return gfx.RGB(199, 125, 187)
		}
		return gfx.RGB(135, 16, 148)
	}
}

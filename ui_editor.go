package main

import (
	"sort"
	"strings"
	"unicode/utf8"

	"go-viva-idea-style-editor-demo/internal/editor"
	"go-viva-idea-style-editor-demo/internal/keymap"
	"go-viva-idea-style-editor-demo/internal/lang"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/window"
)

// declareEditorControl 在当前容器内声明自绘多光标代码编辑区控件。
func (m *model) declareEditorControl(c ui.C) ui.Box {
	// 确保编辑区回调表与绘图闭包仅初始化一次。
	m.prepareEditorHandlers()
	// 声明占满剩余区域的自定义控件并绑定绘图闭包、自动聚焦与焦点同步。
	box := ui.Control(c, "CodeEditor", &m.editorHandlers).Fill().Draw(m.drawEditorControl).AutoFocus()
	ui.FocusBind(box, &m.focusTarget, focusEditor)
	return box
}

// prepareEditorHandlers 初始化主代码编辑器的 Role 与输入事件路由回调。
func (m *model) prepareEditorHandlers() {
	// 避免重复绑定。
	if m.editorWired {
		return
	}
	m.editorWired = true
	// 外层 Control 保持 RoleGroup，避免抢占 CodeEditor.Paint 发出的多行透明文本命中区（防止 macOS 叠加白色单行假文本）。
	m.editorHandlers.Role = gfx.RoleGroup
	m.editorHandlers.Cursor = gfx.PointerCursorText
	m.editorHandlers.Key = m.handleEditorKey
	m.editorHandlers.Pointer = m.handleEditorPointer
	m.editorHandlers.Scroll = m.handleEditorScroll
	m.editorHandlers.Text = m.handleEditorText
}

// drawEditorControl 构造每一帧的 CodeEditorSnapshot 并交由 Viva GPU 网格组件绘制。
func (m *model) drawEditorControl(d *ui.DrawContext) {
	// 记录控件节点 ID 供点击聚焦与快照刷新使用。
	m.editorControlID = d.Node.ID
	// 若此前按钮或浮层要求把真实焦点还给编辑器，在此立即发出一次性聚焦请求。
	if m.wantEditorFocus {
		d.Canvas.RequestFocusOnce(d.Node.ID)
		m.wantEditorFocus = false
	}
	// 以画布当前实际聚焦节点判定编辑器是否拥有焦点。
	focused := d.Canvas.Focused() == d.Node.ID || d.Canvas.FocusOnce() == d.Node.ID
	m.state.EditorFocused = focused
	parts := m.editorHandlers.Parts()
	norm := editor.NormalizeSelections(m.state.Selections, m.state.Text)
	primary := norm[0]

	// 当只剩一个折叠光标且无查找栏高亮时启用当前行底色提示。
	showCurrentLine := len(norm) == 1 && primary.IsEmpty()
	// 若存在选区，收集非空选区切片传入 SelectionRanges。
	var selectionSpans []text.Span
	var extraCarets []components.CodeEditorCaret
	for i, sel := range norm {
		if !sel.IsEmpty() {
			r := sel.Ordered(len(m.state.Text))
			selectionSpans = append(selectionSpans, text.Span{Start: r.Start, End: r.End})
		}
		if i > 0 {
			extraCarets = append(extraCarets, components.CodeEditorCaret{Offset: sel.Active})
		}
	}
	// ExtraCarets 要求按字节偏移升序排列。
	sort.Slice(extraCarets, func(i, j int) bool {
		return extraCarets[i].Offset < extraCarets[j].Offset
	})

	// 构建全篇同词/同选区背景高亮图层。
	var markLayers []components.CodeEditorMarkLayer
	if sameWords := editor.SameWordHighlights(m.state.Text, norm); len(sameWords) > 0 {
		spans := make([]text.Span, len(sameWords))
		for i, w := range sameWords {
			spans[i] = text.Span{Start: w.Start, End: w.End}
		}
		wordTint := d.Theme.Primary
		wordTint.Alpha = 0.16
		markLayers = append(markLayers, components.CodeEditorMarkLayer{
			Spans: spans,
			Color: wordTint,
		})
	}

	// 读取查找栏命中标记。
	var findMarks []text.Span
	var currentMark text.Span
	if m.state.ActiveOverlay == editor.OverlayFind || m.state.ActiveOverlay == editor.OverlayReplace {
		m.state.SyncFind()
		findMarks = m.state.FindSession.Matches()
		if m.state.FindMatchIndex >= 0 && m.state.FindMatchIndex < len(findMarks) {
			currentMark = findMarks[m.state.FindMatchIndex]
		}
	}

	// 若正在使用输入法组合，传入 marked 区间以绘制下划线。
	compStart, compEnd := 0, 0
	if m.composing && m.imeShadow != nil {
		if comp, ok := m.imeShadow.Composition(); ok {
			compStart = m.imeShadow.ByteOffset(comp.Start)
			compEnd = m.imeShadow.ByteOffset(comp.End)
		}
	}

	// 组装完整快照并由 CodeEditor 渲染。
	caretColor := gfx.RGB(86, 168, 245)
	if !m.dark {
		caretColor = gfx.RGB(0, 98, 204)
	}
	snapshot := components.CodeEditorSnapshot{
		ID:                    d.Node.ID,
		Label:                 d.Label,
		Value:                 m.state.Text,
		Focused:               focused,
		ShowCaret:             true,
		Caret:                 primary.Active,
		ExtraCarets:           extraCarets,
		SelectionRanges:       selectionSpans,
		CompositionStart:      compStart,
		CompositionEnd:        compEnd,
		CaretWidth:            2,
		CaretColor:            caretColor,
		FontSize:              14,
		TabWidth:              4,
		LineNumbers:           true,
		CurrentLine:           showCurrentLine,
		MatchBrackets:         true,
		ShowIndentGuides:      true,
		Language:              string(m.state.LanguageID),
		Marks:                 findMarks,
		CurrentMark:           currentMark,
		MarkLayers:            markLayers,
		ScrollbarID:           parts.At(0),
		HorizontalScrollbarID: parts.At(1),
		HighlightLine: func(_ string, lineIndex int, line string, dst []components.CodeEditorRun) []components.CodeEditorRun {
			return m.highlighter.HighlightLine(m.state.LanguageID, m.state.Text, lineIndex, line, m.dark, dst)
		},
	}
	m.codeView.Paint(d.Canvas, *d.Theme, d.Rect, snapshot)
}

// handleEditorPointer 处理代码区滚动条拖拽、点击定位、双击选词、拖选以及 Alt+点击多光标增删。
func (m *model) handleEditorPointer(event gfx.PointerEvent) gfx.EventResult {
	// 优先把滚动条拖拽交给 CodeEditor 内置处理。
	if res := m.codeView.Pointer(event); res.Handled {
		// 点击滚动条时保持焦点留在主代码编辑器，防止文本输入和快捷键失焦。
		if event.Kind == gfx.PointerDown && !m.editorControlID.IsZero() && res.Focus.IsZero() {
			res.Focus = m.editorControlID
			m.requestEditorFocus()
		}
		return res
	}
	switch event.Kind {
	case gfx.PointerDown:
		if event.Button != gfx.PointerButtonPrimary {
			return gfx.EventResult{}
		}
		// 结束可能残留的输入法组合状态。
		m.resetIME()
		offset, ok := m.codeView.OffsetAt(gfx.Point{X: event.X, Y: event.Y})
		if !ok {
			m.requestEditorFocus()
			return gfx.EventResult{Handled: true, Focus: m.editorControlID, Repaint: true}
		}
		offset = snapRuneOffset(m.state.Text, offset)
		m.requestEditorFocus()

		// Alt+Click 在点击处新增光标，或若已存在则移除该光标（至少保留 1 个光标）。
		if event.Modifiers&gfx.ModifierAlt != 0 {
			m.toggleCursorAtOffset(offset)
			return gfx.EventResult{Handled: true, Focus: m.editorControlID, Repaint: true}
		}
		// 双击选中当前单词。
		if event.DoubleClick() {
			if word, found := editor.WordRangeAt(offset, m.state.Text); found {
				m.state.SetSelections([]editor.SelectionRange{{Anchor: word.Start, Active: word.End}})
			} else {
				m.state.SetSelections([]editor.SelectionRange{editor.Collapsed(offset)})
			}
			m.draggingSelection = false
			return gfx.EventResult{Handled: true, Focus: m.editorControlID, Repaint: true}
		}
		// Shift+Click 从当前主锚点延展选区。
		if event.Modifiers&gfx.ModifierShift != 0 {
			p := m.state.Primary()
			m.state.SetSelections([]editor.SelectionRange{{Anchor: p.Anchor, Active: offset}})
			m.draggingSelection = true
			return gfx.EventResult{Handled: true, Focus: m.editorControlID, Repaint: true}
		}
		// 普通单击落点并进入拖选状态。
		m.state.SetSelections([]editor.SelectionRange{editor.Collapsed(offset)})
		m.draggingSelection = true
		return gfx.EventResult{Handled: true, Focus: m.editorControlID, Repaint: true}

	case gfx.PointerMove:
		if !m.draggingSelection {
			return gfx.EventResult{}
		}
		if offset, ok := m.codeView.OffsetAt(gfx.Point{X: event.X, Y: event.Y}); ok {
			offset = snapRuneOffset(m.state.Text, offset)
			p := m.state.Primary()
			m.state.SetSelections([]editor.SelectionRange{{Anchor: p.Anchor, Active: offset}})
			m.codeView.Reveal(offset)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return gfx.EventResult{Handled: true}

	case gfx.PointerUp, gfx.PointerExit:
		if m.draggingSelection {
			m.draggingSelection = false
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	return gfx.EventResult{}
}

// toggleCursorAtOffset 处理 Alt+点击在指定字节偏移处新增或移除多光标。
func (m *model) toggleCursorAtOffset(offset int) {
	// 若当前已有超过一个光标且某光标正好落在该位置，则移除它；否则追加一个折叠光标。
	norm := editor.NormalizeSelections(m.state.Selections, m.state.Text)
	if len(norm) > 1 {
		filtered := make([]editor.SelectionRange, 0, len(norm))
		removed := false
		for _, sel := range norm {
			if sel.IsEmpty() && sel.Active == offset {
				removed = true
				continue
			}
			filtered = append(filtered, sel)
		}
		if removed && len(filtered) > 0 {
			m.state.SetSelections(filtered)
			return
		}
	}
	next := append(norm, editor.Collapsed(offset))
	m.state.SetSelections(next)
}

// handleEditorScroll 转发滚轮滚动事件给 CodeEditor 字符网格视图。
func (m *model) handleEditorScroll(event gfx.ScrollEvent) gfx.EventResult {
	// 交给内置代码视图计算横向与纵向滚动偏移。
	return m.codeView.Scroll(event)
}

// handleEditorKey 处理编辑器聚焦时由 Viva 投递的命名按键与未走文本系统的快捷键。
func (m *model) handleEditorKey(event gfx.KeyEvent) gfx.EventResult {
	// 录制快捷键期间优先由全局快捷键录制器截获。
	if m.state.RecordingCommand != "" {
		return m.captureRecordingEvent(event)
	}
	// 编辑器接收按键时确保聚焦标志为真。
	m.state.EditorFocused = true

	// 先交由 33 条 IDEA 风格快捷键状态机匹配并同步对应浮层或焦点状态。
	if input, ok := keymap.InputFromVivaKeyEvent(event, m.composing); ok {
		if res := m.dispatchMatchedInput(input); res.Handled {
			return res
		}
	}

	// 若大纲弹窗开启且未由快捷键关闭，则支持上下键移动大纲选项与回车确认跳转。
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

	if event.Release {
		return gfx.EventResult{}
	}

	shift := event.Modifiers&gfx.ModifierShift != 0
	alt := event.Modifiers&gfx.ModifierAlt != 0
	primaryMod := event.Modifiers&(gfx.ModifierControl|gfx.ModifierMeta) != 0

	// 通用 Tab / Shift+Tab 缩进与常规方向键、回车、退格、前删处理。
	switch event.Key {
	case gfx.KeyTab:
		if !primaryMod && !alt {
			if shift {
				m.state.Outdent()
			} else {
				m.state.Indent()
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	case gfx.KeyEnter:
		if !primaryMod && !alt && !shift {
			m.state.InsertNewline()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	case gfx.KeyBackspace:
		if !primaryMod && !alt {
			m.state.Backspace()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	case gfx.KeyDelete:
		if !primaryMod && !alt {
			m.state.DeleteForward()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	case gfx.KeyUp:
		if !primaryMod && !alt {
			m.moveCaretsVisual(components.TextareaMoveUp, shift)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	case gfx.KeyDown:
		if !primaryMod && !alt {
			m.moveCaretsVisual(components.TextareaMoveDown, shift)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	case gfx.KeyPageUp:
		if !primaryMod && !alt {
			m.moveCaretsVisual(components.TextareaMovePageUp, shift)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	case gfx.KeyPageDown:
		if !primaryMod && !alt {
			m.moveCaretsVisual(components.TextareaMovePageDown, shift)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	case gfx.KeyHome:
		if !primaryMod && !alt {
			m.state.ExecuteCommand(keymap.CmdMoveToLineStart, shift)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	case gfx.KeyEnd:
		if !primaryMod && !alt {
			m.state.ExecuteCommand(keymap.CmdMoveToLineEnd, shift)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	case gfx.KeyLeft:
		if !primaryMod && !alt {
			m.moveCaretsHorizontal(-1, shift)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	case gfx.KeyRight:
		if !primaryMod && !alt {
			m.moveCaretsHorizontal(1, shift)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	return gfx.EventResult{}
}

// moveCaretsVisual 驱动多光标按屏幕视觉行上下翻页移动（保留水平列记忆）。
func (m *model) moveCaretsVisual(movement components.TextareaMovement, extend bool) {
	// 对每个选区分别调用 CodeEditor.Move 获取目标字节偏移。
	norm := editor.NormalizeSelections(m.state.Selections, m.state.Text)
	next := make([]editor.SelectionRange, len(norm))
	for i, sel := range norm {
		target := m.codeView.Move(m.state.Text, sel.Active, movement)
		target = snapRuneOffset(m.state.Text, target)
		if extend {
			next[i] = editor.SelectionRange{Anchor: sel.Anchor, Active: target}
		} else {
			next[i] = editor.Collapsed(target)
		}
	}
	m.state.SetSelections(next)
	m.codeView.Reveal(m.state.Primary().Active)
}

// moveCaretsHorizontal 驱动多光标按 UTF-8 字符左右单步移动。
func (m *model) moveCaretsHorizontal(dir int, extend bool) {
	// 左右步进跳过完整 UTF-8 符文；无延展且有选区时折叠到对应边界。
	norm := editor.NormalizeSelections(m.state.Selections, m.state.Text)
	next := make([]editor.SelectionRange, len(norm))
	for i, sel := range norm {
		if !extend && !sel.IsEmpty() {
			r := sel.Ordered(len(m.state.Text))
			if dir < 0 {
				next[i] = editor.Collapsed(r.Start)
			} else {
				next[i] = editor.Collapsed(r.End)
			}
			continue
		}
		pos := sel.Active
		if dir < 0 {
			if pos > 0 {
				_, size := utf8.DecodeLastRuneInString(m.state.Text[:pos])
				pos -= size
			}
		} else {
			if pos < len(m.state.Text) {
				_, size := utf8.DecodeRuneInString(m.state.Text[pos:])
				pos += size
			}
		}
		if extend {
			next[i] = editor.SelectionRange{Anchor: sel.Anchor, Active: pos}
		} else {
			next[i] = editor.Collapsed(pos)
		}
	}
	m.state.SetSelections(next)
	m.codeView.Reveal(m.state.Primary().Active)
}

// handleEditorText 对接 macOS NSTextInputClient，实现中文输入法组合、剪贴板与文本系统命令路由。
func (m *model) handleEditorText(ctx window.TextInputContext) *window.TextInput {
	// 把当前编辑器多选区文本状态投影为单主选区供系统输入法定位候选窗，并保持透明无系统叠加。
	return &window.TextInput{
		HideNativeOverlays: true,
		CopyOverride:       true,
		CopyText:           m.state.ClipboardText,
		// 无选区时也是可剪切状态：剪贴板文本为整行内容加换行，只有空文档才禁剪切。
		CanCut: func() bool { return m.state.ClipboardText() != "" },
		Color:              gfx.Color{},
		State:              m.currentWindowTextState(),
		OnEvent:            m.onEditorTextEvent,
	}
}

// currentWindowTextState 将编辑器 UTF-8 字节选区转换为 Viva TextState（符文索引）。
func (m *model) currentWindowTextState() window.TextState {
	// 组合态中直接透出影子编辑器状态。
	if m.composing && m.imeShadow != nil {
		sel := m.imeShadow.Selection()
		comp, composing := m.imeShadow.Composition()
		return window.TextState{
			Value:             m.imeShadow.String(),
			Selection:         window.TextRange{Start: sel.Start, End: sel.End},
			SelectionReversed: m.imeShadow.Caret() < sel.End && sel.Start != sel.End,
			Composition:       window.TextRange{Start: comp.Start, End: comp.End},
			Composing:         composing,
		}
	}
	p := m.state.Primary()
	r := p.Ordered(len(m.state.Text))
	runeStart := utf8.RuneCountInString(m.state.Text[:r.Start])
	runeEnd := utf8.RuneCountInString(m.state.Text[:r.End])
	return window.TextState{
		Value:             m.state.Text,
		Selection:         window.TextRange{Start: runeStart, End: runeEnd},
		SelectionReversed: p.Active < p.Anchor,
	}
}

// onEditorTextEvent 处理来自平台输入法与 NSTextInputClient 的插入、组合与系统命令事件。
func (m *model) onEditorTextEvent(ev window.TextEvent) (window.TextState, error) {
	// 根据事件类型分派至输入法影子缓冲或多光标状态机。
	switch ev.Kind {
	case window.TextSetMarked:
		// 进入或更新中文/日文输入法预编辑组合态。
		m.ensureIMEShadow()
		ev.Apply(m.imeShadow)
		m.syncFromIMEShadow()
		m.composing = m.imeShadow.CompositionActive()
		return m.currentWindowTextState(), nil

	case window.TextUnmark, window.TextCancelComposition:
		// 结束或取消输入法组合。
		if m.composing && m.imeShadow != nil {
			ev.Apply(m.imeShadow)
			m.syncFromIMEShadow()
		}
		m.resetIME()
		return m.currentWindowTextState(), nil

	case window.TextInsert, window.TextPaste:
		// 若此前处于输入法组合态，让影子编辑器提交最终中文词条并保留撤销记录。
		if m.composing && m.imeShadow != nil {
			prevText := m.imePreComposeText
			prevSel := m.imePreComposeSelections
			ev.Apply(m.imeShadow)
			committed := m.imeShadow.String()
			newCaret := m.imeShadow.ByteOffset(m.imeShadow.Caret())
			m.resetIME()
			m.state.Text = prevText
			m.state.Selections = prevSel
			if committed != prevText {
				m.state.SetText(committed, true)
				m.state.Selections = []editor.SelectionRange{editor.Collapsed(newCaret)}
				m.codeView.Reveal(newCaret)
			}
			return m.currentWindowTextState(), nil
		}
		// 非组合态：系统剪切命令会先复制成功再发送空文本粘贴事件，据此删除整行或选区。
		if ev.Kind == window.TextPaste && ev.Text == "" {
			m.state.CutToLineOrSelection()
			return m.currentWindowTextState(), nil
		}
		// 其余情况下对所有多光标同时插入或粘贴文本。
		if ev.Text != "" {
			m.state.InsertText(ev.Text)
		}
		return m.currentWindowTextState(), nil

	case window.TextSetSelection:
		// 同步系统请求的选区变化（例如拼写检查或系统编辑）。
		m.resetIME()
		startByte := runeToByteOffset(m.state.Text, ev.Selection.Start)
		endByte := runeToByteOffset(m.state.Text, ev.Selection.End)
		m.state.SetSelections([]editor.SelectionRange{{Anchor: startByte, Active: endByte}})
		return m.currentWindowTextState(), nil

	case window.TextCommandEvent:
		// 分发 macOS NSTextInputClient 转换后的编辑与导航命令，并强制请求重绘以刷新多光标与状态栏。
		m.state.EditorFocused = true
		m.handleTextSystemCommand(ev.Command)
		next := m.currentWindowTextState()
		next.Redraw = true
		return next, nil
	}
	return m.currentWindowTextState(), nil
}

// handleTextSystemCommand 将 macOS 文本系统命令（如 Shift+Enter、Alt+Left/Right、Cmd+Z）路由至快捷键状态机。
func (m *model) handleTextSystemCommand(cmd window.TextCommand) {
	// 优先把可通过快捷键重绑定的命令转为标准 KeyInput 送入状态机；若被用户改绑则保留原生编辑回退。
	switch cmd {
	case window.TextInsertLineBreak:
		if !m.state.HandleKeyInput(keymap.KeyInput{Code: "Enter", KeyLabel: "↩", Modifiers: []keymap.Modifier{keymap.ModShift}}) {
			m.state.InsertNewline()
		}
	case window.TextMoveWordLeft:
		if !m.state.HandleKeyInput(keymap.KeyInput{Code: "ArrowLeft", KeyLabel: "←", Modifiers: []keymap.Modifier{keymap.ModAlt}}) {
			m.state.ExecuteCommand(keymap.CmdMoveWordLeft, false)
		}
	case window.TextMoveWordLeftAndModifySelection:
		if !m.state.HandleKeyInput(keymap.KeyInput{Code: "ArrowLeft", KeyLabel: "←", Modifiers: []keymap.Modifier{keymap.ModAlt, keymap.ModShift}}) {
			m.state.ExecuteCommand(keymap.CmdMoveWordLeft, true)
		}
	case window.TextMoveWordRight:
		if !m.state.HandleKeyInput(keymap.KeyInput{Code: "ArrowRight", KeyLabel: "→", Modifiers: []keymap.Modifier{keymap.ModAlt}}) {
			m.state.ExecuteCommand(keymap.CmdMoveWordRight, false)
		}
	case window.TextMoveWordRightAndModifySelection:
		if !m.state.HandleKeyInput(keymap.KeyInput{Code: "ArrowRight", KeyLabel: "→", Modifiers: []keymap.Modifier{keymap.ModAlt, keymap.ModShift}}) {
			m.state.ExecuteCommand(keymap.CmdMoveWordRight, true)
		}
	case window.TextMoveLineStart:
		if !m.state.HandleKeyInput(keymap.KeyInput{Code: "ArrowLeft", KeyLabel: "←", Modifiers: []keymap.Modifier{keymap.ModMeta}}) {
			m.state.ExecuteCommand(keymap.CmdMoveToLineStart, false)
		}
	case window.TextMoveLineStartAndModifySelection:
		if !m.state.HandleKeyInput(keymap.KeyInput{Code: "ArrowLeft", KeyLabel: "←", Modifiers: []keymap.Modifier{keymap.ModMeta, keymap.ModShift}}) {
			m.state.ExecuteCommand(keymap.CmdMoveToLineStart, true)
		}
	case window.TextMoveLineEnd:
		if !m.state.HandleKeyInput(keymap.KeyInput{Code: "ArrowRight", KeyLabel: "→", Modifiers: []keymap.Modifier{keymap.ModMeta}}) {
			m.state.ExecuteCommand(keymap.CmdMoveToLineEnd, false)
		}
	case window.TextMoveLineEndAndModifySelection:
		if !m.state.HandleKeyInput(keymap.KeyInput{Code: "ArrowRight", KeyLabel: "→", Modifiers: []keymap.Modifier{keymap.ModMeta, keymap.ModShift}}) {
			m.state.ExecuteCommand(keymap.CmdMoveToLineEnd, true)
		}
	case window.TextMoveDocumentStart:
		if !m.state.HandleKeyInput(keymap.KeyInput{Code: "ArrowUp", KeyLabel: "↑", Modifiers: []keymap.Modifier{keymap.ModMeta}}) {
			m.state.ExecuteCommand(keymap.CmdMoveToFileStart, false)
		}
	case window.TextMoveDocumentStartAndModifySelection:
		if !m.state.HandleKeyInput(keymap.KeyInput{Code: "ArrowUp", KeyLabel: "↑", Modifiers: []keymap.Modifier{keymap.ModMeta, keymap.ModShift}}) {
			m.state.ExecuteCommand(keymap.CmdMoveToFileStart, true)
		}
	case window.TextMoveDocumentEnd:
		if !m.state.HandleKeyInput(keymap.KeyInput{Code: "ArrowDown", KeyLabel: "↓", Modifiers: []keymap.Modifier{keymap.ModMeta}}) {
			m.state.ExecuteCommand(keymap.CmdMoveToFileEnd, false)
		}
	case window.TextMoveDocumentEndAndModifySelection:
		if !m.state.HandleKeyInput(keymap.KeyInput{Code: "ArrowDown", KeyLabel: "↓", Modifiers: []keymap.Modifier{keymap.ModMeta, keymap.ModShift}}) {
			m.state.ExecuteCommand(keymap.CmdMoveToFileEnd, true)
		}
	case window.TextDeleteWordBackward:
		// 按词向前删除（Option+Backspace）：无选区时先向词首扩选，再执行退格。
		if m.state.Primary().IsEmpty() {
			m.state.ExecuteCommand(keymap.CmdMoveWordLeft, true)
		}
		m.state.Backspace()
	case window.TextDeleteWordForward:
		// 按词向后删除（Option+Delete）：无选区时先向词尾扩选，再执行前删。
		if m.state.Primary().IsEmpty() {
			m.state.ExecuteCommand(keymap.CmdMoveWordRight, true)
		}
		m.state.DeleteForward()
	case window.TextMoveLeft:
		m.moveCaretsHorizontal(-1, false)
	case window.TextMoveLeftAndModifySelection:
		m.moveCaretsHorizontal(-1, true)
	case window.TextMoveRight:
		m.moveCaretsHorizontal(1, false)
	case window.TextMoveRightAndModifySelection:
		m.moveCaretsHorizontal(1, true)
	case window.TextDeleteBackward:
		m.state.Backspace()
	case window.TextDeleteForward:
		m.state.DeleteForward()
	case window.TextInsertNewline:
		m.state.InsertNewline()
	case window.TextInsertTab:
		m.state.Indent()
	case window.TextUndo:
		m.state.Undo()
	case window.TextRedo:
		m.state.Redo()
	case window.TextSelectAll:
		m.state.SelectAll()
	case window.TextDeleteToLineStart:
		// 删除到行首：从光标删至当前行起点。
		p := m.state.Primary()
		bounds := editor.ComputeLineBounds(m.state.Text)
		line, _ := editor.LineAndByteCol(p.Active, m.state.Text)
		if p.Active > bounds[line].Start {
			m.state.SetSelections([]editor.SelectionRange{{Anchor: bounds[line].Start, Active: p.Active}})
			m.state.Backspace()
		}
	case window.TextDeleteToLineEnd:
		// 删除到行尾：从光标删至当前行终点。
		p := m.state.Primary()
		bounds := editor.ComputeLineBounds(m.state.Text)
		line, _ := editor.LineAndByteCol(p.Active, m.state.Text)
		if p.Active < bounds[line].End {
			m.state.SetSelections([]editor.SelectionRange{{Anchor: p.Active, Active: bounds[line].End}})
			m.state.DeleteForward()
		}
	}
}

// ensureIMEShadow 在输入法刚开始组合时建立影子 text.Editor 并备份原始状态。
func (m *model) ensureIMEShadow() {
	// 仅首次进入组合态时初始化影子缓冲。
	if m.composing && m.imeShadow != nil {
		return
	}
	m.imePreComposeText = m.state.Text
	m.imePreComposeSelections = append([]editor.SelectionRange(nil), m.state.Selections...)
	m.imeShadow = text.NewEditor(m.state.Text)
	p := m.state.Primary()
	r := p.Ordered(len(m.state.Text))
	m.imeShadow.SetSelection(text.Range{
		Start: m.imeShadow.RuneIndex(r.Start),
		End:   m.imeShadow.RuneIndex(r.End),
	})
}

// syncFromIMEShadow 把影子编辑器中的组合预编辑文本实时同步到主画布。
func (m *model) syncFromIMEShadow() {
	// 读取影子编辑器最新内容与光标偏移。
	if m.imeShadow == nil {
		return
	}
	m.state.Text = m.imeShadow.String()
	caret := m.imeShadow.ByteOffset(m.imeShadow.Caret())
	m.state.Selections = []editor.SelectionRange{editor.Collapsed(caret)}
	m.codeView.Reveal(caret)
}

// resetIME 清理输入法组合态标志与影子缓冲。
func (m *model) resetIME() {
	// 清空组合上下文标志。
	m.composing = false
	m.imeShadow = nil
	m.imePreComposeText = ""
	m.imePreComposeSelections = nil
}

// moveOutlineCursor 在大纲弹窗打开时上下移动高亮条目索引。
func (m *model) moveOutlineCursor(delta int) {
	// 夹紧索引到有效条目列表范围。
	n := len(m.state.Outline.Items)
	if n == 0 {
		return
	}
	cur := m.state.Outline.ActiveIndex
	if cur < 0 {
		cur = 0
	} else {
		cur = (cur + delta + n) % n
	}
	m.state.Outline.ActiveIndex = cur
}

// snapRuneOffset 确保字节偏移处于合法 UTF-8 字符起点。
func snapRuneOffset(s string, off int) int {
	// 边界裁剪后向左吸附至 UTF-8 首字节。
	if off < 0 {
		return 0
	}
	if off > len(s) {
		return len(s)
	}
	for off > 0 && off < len(s) && (s[off]&0xc0) == 0x80 {
		off--
	}
	return off
}

// runeToByteOffset 将符文索引转换为 UTF-8 字节偏移。
func runeToByteOffset(s string, runeIdx int) int {
	// 顺序跳过 runeIdx 个完整 UTF-8 符文。
	if runeIdx <= 0 {
		return 0
	}
	count := 0
	for i := range s {
		if count == runeIdx {
			return i
		}
		count++
	}
	return len(s)
}

// languageSampleTag 返回不同语言用于界面徽章展示的短代码标签。
func languageSampleTag(id lang.LanguageID) string {
	// 返回简短扩展名徽标。
	switch id {
	case lang.LangGo:
		return "GO"
	case lang.LangTypeScript:
		return "TS"
	case lang.LangPython:
		return "PY"
	case lang.LangJSON:
		return "JSON"
	case lang.LangMarkdown:
		return "MD"
	default:
		return "TXT"
	}
}

// initDefaultFindQuery 初始化默认查找会话文本避免 nil 检查。
func initDefaultFindQuery(s *editor.State) {
	// 确保空字符串状态下匹配数正确同步。
	s.SyncFind()
	_ = strings.Builder{}
}

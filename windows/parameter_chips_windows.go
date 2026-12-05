package main

import (
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
	"net.neomenia/clipclean/core"
)

const (
	chipRowHeight   = 34
	chipHeight      = 28
	chipGap         = 6
	chipMinWidth    = 52
	chipScrollWidth = 18
	chipAreaWidth   = rulesWidth - chipScrollWidth - chipGap
	chipMaxRows     = (settingsHeight - 54 - pageMargin) / chipRowHeight

	wmVScroll    = 0x0115
	wmMouseWheel = 0x020a
)

type parameterChip struct {
	index        int // -1 represents unlisted parameters.
	name, detail string
	removed      bool
}

type chipRow struct {
	label string
	chips []positionedChip
}

type positionedChip struct {
	parameterChip
	x, width int32
}

type chipButton struct {
	window uintptr
	chip   parameterChip
	tip    []uint16
}

type chipPanel struct {
	buttons      []chipButton
	labels       [chipMaxRows]uintptr
	scroll, tips uintptr
	rows         []chipRow
	offset, page int
	top          int32
}

type chipScrollInfo struct {
	size, mask     uint32
	minimum, max   int32
	page           uint32
	position, drag int32
}

type chipTooltipInfo struct {
	size, flags uint32
	owner, id   uintptr
	bounds      rect
	instance    uintptr
	text        *uint16
	data        uintptr
}

func (app *application) buildChipPanel() {
	panel := &app.ui.chips
	const columns = (chipAreaWidth + chipGap) / (chipMinWidth + chipGap)
	for i := 0; i < chipMaxRows*columns; i++ {
		window := app.control("BUTTON", "", 0x1000b, firstChip+i, rulesLeft, 54, chipMinWidth, chipHeight, false) // WS_TABSTOP | BS_OWNERDRAW
		panel.buttons = append(panel.buttons, chipButton{window: window})
	}
	for i := range panel.labels {
		panel.labels[i] = app.control("STATIC", "", staticNoPrefix, 0, rulesLeft, 54, chipAreaWidth, chipHeight, true)
	}
	panel.scroll = app.control("SCROLLBAR", "", 0x10001, idChipScroll, rulesLeft+rulesWidth-chipScrollWidth, 54,
		chipScrollWidth, chipRowHeight, false) // WS_TABSTOP | SBS_VERT
	panel.tips, _, _ = createWindow.Call(0x8, uintptr(unsafe.Pointer(wide("tooltips_class32"))), 0,
		0x80000003, 0, 0, 0, 0, app.window, 0, app.instance, 0) // WS_EX_TOPMOST | WS_POPUP | TTS_ALWAYSTIP | TTS_NOPREFIX
	sendMessage.Call(panel.tips, 0x0418, 0, app.ui.scale(360)) // TTM_SETMAXTIPWIDTH
}

func (panel *chipPanel) owns(window uintptr) bool {
	return window == panel.scroll || slices.Contains(panel.labels[:], window) ||
		slices.ContainsFunc(panel.buttons, func(button chipButton) bool { return button.window == window })
}

func (ui *settingsUI) showsChips() bool {
	return !ui.preferences && !ui.showingRegexHelp && !ui.editingCustom
}

func (app *application) settingsChips() []parameterChip {
	ui := &app.ui
	var chips []parameterChip
	unknown := parameterChip{index: -1, name: "他のパラメータ", detail: "リストにないパラメータ"}
	if ui.customIndex >= 0 {
		service := app.settings.CustomService(ui.customIndex)
		for i, name := range service.ParameterEntries() {
			chips = append(chips, parameterChip{i, name, name, service.ParameterRemoved(i)})
		}
		unknown.removed = service.RemoveUnknown
	} else {
		for i, rule := range ui.site.Rules() {
			chips = append(chips, parameterChip{i, rule.ID, rule.Label, app.settings.Removes(ui.site, rule)})
		}
		unknown.removed = app.settings.RemovesUnknown(ui.site)
	}
	return append(chips, unknown)
}

func (app *application) refreshChipPanel() {
	ui := &app.ui
	panel := &ui.chips
	if !ui.showsChips() {
		panel.hide(app.window)
		return
	}
	panel.top = 54
	panel.page = chipMaxRows
	if ui.customIndex >= 0 {
		panel.top = 140
		panel.page = (344 - 140) / chipRowHeight
	} else if ui.site == core.YouTube {
		panel.page = (356 - 54) / chipRowHeight
	}
	dc, _, _ := user32.NewProc("GetDC").Call(app.window)
	defer user32.NewProc("ReleaseDC").Call(app.window, dc)
	font := ui.font
	if font == 0 {
		font = stockGUIFont()
	}
	previous, _, _ := selectGDIFont.Call(dc, font)
	defer selectGDIFont.Call(dc, previous)
	maxWidth := int32(ui.scale(chipAreaWidth))
	gap := int32(ui.scale(chipGap))
	chips := app.settingsChips()
	panel.rows = panel.rows[:0]
	for _, removed := range []bool{true, false} {
		heading := "削除しないパラメータ"
		if removed {
			heading = "削除するパラメータ"
		}
		panel.rows = append(panel.rows, chipRow{label: heading})
		var row chipRow
		var x int32
		for _, chip := range chips {
			if chip.removed != removed {
				continue
			}
			text := windows.StringToUTF16(chip.name)
			var size point
			gdi32.NewProc("GetTextExtentPoint32W").Call(dc, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), uintptr(unsafe.Pointer(&size)))
			width := min(maxWidth, max(int32(ui.scale(chipMinWidth)), size.x+int32(ui.scale(22))))
			if x+width > maxWidth {
				panel.rows = append(panel.rows, row)
				row, x = chipRow{}, 0
			}
			row.chips = append(row.chips, positionedChip{chip, x, width})
			x += width + gap
		}
		if len(row.chips) == 0 {
			row.label = "なし"
		}
		panel.rows = append(panel.rows, row)
	}
	app.renderChipPanel()
}

func (panel *chipPanel) setTooltip(owner uintptr, button *chipButton, detail string) {
	if len(button.tip) != 0 && windows.UTF16ToString(button.tip) == detail {
		return
	}
	info := chipTooltipInfo{flags: 0x11, owner: owner, id: button.window} // TTF_IDISHWND | TTF_SUBCLASS
	info.size = uint32(unsafe.Sizeof(info))
	if len(button.tip) != 0 {
		sendMessage.Call(panel.tips, 0x0433, 0, uintptr(unsafe.Pointer(&info))) // TTM_DELTOOLW
		button.tip = nil
	}
	if detail != "" {
		button.tip = windows.StringToUTF16(detail)
		info.text = &button.tip[0]
		sendMessage.Call(panel.tips, 0x0432, 0, uintptr(unsafe.Pointer(&info))) // TTM_ADDTOOLW
	}
}

func (panel *chipPanel) hide(owner uintptr) {
	for i := range panel.buttons {
		panel.setTooltip(owner, &panel.buttons[i], "")
		showWindow.Call(panel.buttons[i].window, 0)
	}
	for _, label := range panel.labels {
		showWindow.Call(label, 0)
	}
	showWindow.Call(panel.scroll, 0)
}

func (app *application) renderChipPanel() {
	ui := &app.ui
	panel := &ui.chips
	panel.offset = min(max(0, panel.offset), max(0, len(panel.rows)-panel.page))
	nextButton := 0
	move := user32.NewProc("MoveWindow")
	setText := user32.NewProc("SetWindowTextW")
	for i, label := range panel.labels {
		rowIndex := i + panel.offset
		if i >= panel.page || rowIndex >= len(panel.rows) {
			showWindow.Call(label, 0)
			continue
		}
		row := panel.rows[rowIndex]
		y := ui.vertical(panel.top + int32(i)*chipRowHeight)
		showWindow.Call(label, 0)
		if row.label != "" {
			setText.Call(label, uintptr(unsafe.Pointer(wide(row.label))))
			font := ui.boldFont
			if row.label == "なし" {
				font = ui.font
			}
			if font == 0 {
				font = stockGUIFont()
			}
			sendMessage.Call(label, 0x0030, font, 0) // WM_SETFONT
			move.Call(label, ui.scale(rulesLeft), y+ui.vertical(4), ui.scale(chipAreaWidth), ui.vertical(chipHeight), 1)
			showWindow.Call(label, 5)
		}
		for _, chip := range row.chips {
			button := &panel.buttons[nextButton]
			nextButton++
			button.chip = chip.parameterChip
			setText.Call(button.window, uintptr(unsafe.Pointer(wide(chip.name))))
			panel.setTooltip(app.window, button, chip.detail)
			move.Call(button.window, ui.scale(rulesLeft)+uintptr(chip.x), y, uintptr(chip.width), ui.vertical(chipHeight), 1)
			showWindow.Call(button.window, 5)
			user32.NewProc("InvalidateRect").Call(button.window, 0, 0)
		}
	}
	for i := nextButton; i < len(panel.buttons); i++ {
		panel.setTooltip(app.window, &panel.buttons[i], "")
		showWindow.Call(panel.buttons[i].window, 0)
	}

	info := chipScrollInfo{mask: 7, max: int32(len(panel.rows) - 1), page: uint32(panel.page), position: int32(panel.offset)}
	info.size = uint32(unsafe.Sizeof(info))
	user32.NewProc("SetScrollInfo").Call(panel.scroll, 2, uintptr(unsafe.Pointer(&info)), 1) // SB_CTL
	move.Call(panel.scroll, ui.scale(rulesLeft+rulesWidth-chipScrollWidth), ui.vertical(panel.top),
		ui.scale(chipScrollWidth), ui.vertical(int32(panel.page)*chipRowHeight), 1)
	showWindow.Call(panel.scroll, 5*boolArg(len(panel.rows) > panel.page))
}

func (app *application) toggleChip(buttonIndex int) {
	ui := &app.ui
	panel := &ui.chips
	if visible, _, _ := user32.NewProc("IsWindowVisible").Call(panel.buttons[buttonIndex].window); visible == 0 {
		return
	}
	chip := panel.buttons[buttonIndex].chip
	next := app.settings
	var err error
	switch {
	case ui.customIndex >= 0 && chip.index < 0:
		next, err = next.WithCustomServiceRemovedUnknown(ui.customIndex, !chip.removed)
	case ui.customIndex >= 0:
		next, err = next.WithCustomServiceParameterRemoved(ui.customIndex, chip.index, !chip.removed)
	case chip.index < 0:
		next = next.WithRemovedUnknown(ui.site, !chip.removed)
	default:
		next = next.WithRemoved(ui.site, ui.site.Rules()[chip.index], !chip.removed)
	}
	if err == nil {
		err = app.saveSettings(next)
	}
	if err != nil {
		errorBox(app.window, "設定を保存できませんでした。", err)
		return
	}
	app.refreshChipPanel()
	row := slices.IndexFunc(panel.rows, func(row chipRow) bool {
		return slices.ContainsFunc(row.chips, func(item positionedChip) bool { return item.index == chip.index })
	})
	if row < panel.offset || row >= panel.offset+panel.page {
		panel.offset = max(row-panel.page+1, min(panel.offset, row))
		app.renderChipPanel()
	}
	for _, button := range panel.buttons {
		if visible, _, _ := user32.NewProc("IsWindowVisible").Call(button.window); visible != 0 && button.chip.index == chip.index {
			user32.NewProc("SetFocus").Call(button.window)
			break
		}
	}
}

func (app *application) scrollChips(command int) {
	panel := &app.ui.chips
	if !app.ui.showsChips() || len(panel.rows) <= panel.page {
		return
	}
	switch command {
	case 0: // SB_LINEUP
		panel.offset--
	case 1: // SB_LINEDOWN
		panel.offset++
	case 2: // SB_PAGEUP
		panel.offset -= panel.page
	case 3: // SB_PAGEDOWN
		panel.offset += panel.page
	case 4, 5: // SB_THUMBPOSITION, SB_THUMBTRACK
		info := chipScrollInfo{mask: 0x10} // SIF_TRACKPOS
		info.size = uint32(unsafe.Sizeof(info))
		user32.NewProc("GetScrollInfo").Call(panel.scroll, 2, uintptr(unsafe.Pointer(&info)))
		panel.offset = int(info.drag)
	case 6: // SB_TOP
		panel.offset = 0
	case 7: // SB_BOTTOM
		panel.offset = len(panel.rows) - panel.page
	default:
		return
	}
	app.renderChipPanel()
}

func (app *application) wheelChips(wparam, lparam uintptr) bool {
	ui := &app.ui
	panel := &ui.chips
	if !ui.showsChips() || len(panel.rows) <= panel.page {
		return false
	}
	position := point{int32(int16(lparam)), int32(int16(lparam >> 16))}
	user32.NewProc("ScreenToClient").Call(app.window, uintptr(unsafe.Pointer(&position)))
	if position.x < int32(ui.scale(rulesLeft)) || position.x >= int32(ui.scale(rulesLeft+rulesWidth)) ||
		position.y < int32(ui.vertical(panel.top)) || position.y >= int32(ui.vertical(panel.top+int32(panel.page)*chipRowHeight)) {
		return false
	}
	panel.offset -= int(int16(wparam>>16)) / 120
	app.renderChipPanel()
	return true
}

func (app *application) drawChip(address uintptr, buttonIndex int) {
	button := app.ui.chips.buttons[buttonIndex]
	var item siteListDrawItem
	readDrawItem.Call(uintptr(unsafe.Pointer(&item)), address, unsafe.Sizeof(item))
	saved, _, _ := saveDC.Call(item.dc)
	if saved == 0 {
		return
	}
	defer restoreDC.Call(item.dc, saved)

	const pressed, focused, hot, noFocus = 0x1, 0x10, 0x40, 0x200
	const windowTextColor, highlight, highlightText = 8, 13, 14
	fillIndex, lineIndex, textIndex := uintptr(colorWindow), uintptr(16), uintptr(windowTextColor)
	if button.chip.removed || item.state&(pressed|hot) != 0 {
		fillIndex, lineIndex, textIndex = highlight, highlight, highlightText
	}
	brush, _, _ := getSystemColorBrush.Call(colorWindow)
	fill, _, _ := getSystemColor.Call(fillIndex)
	line, _, _ := getSystemColor.Call(lineIndex)
	ink, _, _ := getSystemColor.Call(textIndex)
	if app.ui.dark {
		brush = darkThemeBrush
		if fillIndex == colorWindow {
			fill, line, ink = darkInputColor, 0x00707070, darkTextColor
		}
	}
	fillRect.Call(item.dc, uintptr(unsafe.Pointer(&item.bounds)), brush)
	shapeBrush, _, _ := gdi32.NewProc("CreateSolidBrush").Call(fill)
	pen, _, _ := gdi32.NewProc("CreatePen").Call(0, 1, line)
	previousBrush, _, _ := selectGDIFont.Call(item.dc, shapeBrush)
	previousPen, _, _ := selectGDIFont.Call(item.dc, pen)
	radius := app.ui.scale(20)
	b := item.bounds
	gdi32.NewProc("RoundRect").Call(item.dc, uintptr(b.left), uintptr(b.top), uintptr(b.right), uintptr(b.bottom), radius, radius)
	selectGDIFont.Call(item.dc, previousBrush)
	selectGDIFont.Call(item.dc, previousPen)
	gdi32.NewProc("DeleteObject").Call(shapeBrush)
	gdi32.NewProc("DeleteObject").Call(pen)

	font := app.ui.font
	if font == 0 {
		font = stockGUIFont()
	}
	selectGDIFont.Call(item.dc, font)
	setTextColor.Call(item.dc, ink)
	setBkMode.Call(item.dc, 1) // TRANSPARENT
	b.left += int32(app.ui.scale(9))
	b.right -= int32(app.ui.scale(9))
	drawText.Call(item.dc, uintptr(unsafe.Pointer(wide(button.chip.name))), ^uintptr(0), uintptr(unsafe.Pointer(&b)),
		0x8825) // DT_END_ELLIPSIS | DT_NOPREFIX | DT_SINGLELINE | DT_VCENTER | DT_CENTER
	if item.state&(focused|noFocus) == focused {
		b.top += int32(app.ui.scale(3))
		b.bottom -= int32(app.ui.scale(3))
		drawFocusRect.Call(item.dc, uintptr(unsafe.Pointer(&b)))
	}
}

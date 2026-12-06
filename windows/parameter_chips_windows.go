package main

import (
	"slices"
	"time"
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
	chipTop         = 146
	chipMaxRows     = 6

	wmVScroll    = 0x0115
	wmMouseWheel = 0x020a

	chipAnimationTimer    = 2
	chipAnimationInterval = 10

	chipMoveWithZOrder = 0x11                      // SWP_NOSIZE | SWP_NOACTIVATE
	chipMoveFlags      = chipMoveWithZOrder | 0x04 // SWP_NOZORDER
)

var (
	invalidateChip      = user32.NewProc("InvalidateRect")
	beginDeferWindowPos = user32.NewProc("BeginDeferWindowPos")
	deferWindowPos      = user32.NewProc("DeferWindowPos")
	endDeferWindowPos   = user32.NewProc("EndDeferWindowPos")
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
	window   uintptr
	chip     parameterChip
	tip      []uint16
	position point
}

type chipMoveStage int

const (
	chipClearDestination chipMoveStage = iota
	chipTravel
	chipCloseSourceGap
	chipMoveStageCount
)

type chipMove struct {
	window            uintptr
	index             int
	from, to, current point
	stage             chipMoveStage
	delay, duration   time.Duration
}

type chipWindowPosition struct {
	window, after, flags uintptr
	position             point
}

type chipAnimation struct {
	moves                         []chipMove
	frame                         []chipWindowPosition
	started                       time.Time
	duration                      time.Duration
	raisedWindow, previousSibling uintptr
}

type chipPanel struct {
	buttons      []chipButton
	labels       [chipMaxRows]uintptr
	scroll, tips uintptr
	rows         []chipRow
	offset       int
	visibleCount int
	animation    chipAnimation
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
	const clipSiblings = 0x04000000 // WS_CLIPSIBLINGS
	for i := 0; i < chipMaxRows*columns; i++ {
		window := app.control("BUTTON", "", clipSiblings|0x1000b, firstChip+i, rulesLeft, chipTop, chipMinWidth, chipHeight, false) // WS_TABSTOP | BS_OWNERDRAW
		panel.buttons = append(panel.buttons, chipButton{window: window})
	}
	for i := range panel.labels {
		panel.labels[i] = app.control("STATIC", "", clipSiblings|staticNoPrefix, 0, rulesLeft, chipTop, chipAreaWidth, chipHeight, true)
	}
	panel.scroll = app.control("SCROLLBAR", "", 0x10001, idChipScroll, rulesLeft+rulesWidth-chipScrollWidth, chipTop,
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
	return !ui.preferences && !ui.showingRegexHelp && !ui.editingService &&
		(ui.commonSelected || ui.site != noDefaultSite || ui.customIndex >= 0)
}

func (app *application) settingsChips() []parameterChip {
	if app.ui.commonSelected {
		service := app.settings.CommonService()
		entries := service.ParameterEntries()
		chips := make([]parameterChip, 0, len(entries)+1)
		for i, name := range entries {
			chips = append(chips, parameterChip{i, name, app.settings.CommonServiceParameterDetail(i), service.ParameterRemoved(i)})
		}
		return append(chips, parameterChip{-1, "他のパラメータ", "リストにないパラメータ", service.RemoveUnknown})
	}
	service, selected := app.selectedService()
	if !selected {
		return nil
	}
	entries := service.ParameterEntries()
	chips := make([]parameterChip, 0, len(entries)+1)
	for i, name := range entries {
		detail := name
		if explanation := app.parameterDescription(service, i, name); explanation != "" {
			detail = explanation
		}
		chips = append(chips, parameterChip{i, name, detail, service.ParameterRemoved(i)})
	}
	return append(chips, parameterChip{-1, "他のパラメータ", "リストにないパラメータ", service.RemoveUnknown})
}

func (app *application) parameterDescription(service core.CustomService, index int, entry string) string {
	if app.ui.site != noDefaultSite {
		return app.settings.DefaultServiceParameterDetail(app.ui.site, index)
	}
	if app.ui.commonSelected {
		return app.settings.CommonServiceParameterDetail(index)
	}
	return service.ParameterDescriptions[entry]
}

func (app *application) refreshChipPanel() {
	ui := &app.ui
	panel := &ui.chips
	if !ui.showsChips() {
		app.stopChipAnimation()
		panel.hide(app.window)
		return
	}

	dc, _, _ := user32.NewProc("GetDC").Call(app.window)
	font := ui.font
	if font == 0 {
		font = stockGUIFont()
	}
	previous, _, _ := selectGDIFont.Call(dc, font)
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
	selectGDIFont.Call(dc, previous)
	user32.NewProc("ReleaseDC").Call(app.window, dc)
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
	panel.visibleCount = 0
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
	// Reflow reuses button windows for different parameters.
	app.stopChipAnimation()
	ui := &app.ui
	panel := &ui.chips
	panel.offset = min(max(0, panel.offset), max(0, len(panel.rows)-chipMaxRows))
	nextButton := 0
	// Let the message loop repaint after the entire panel has been positioned.
	const positionFlags = 0x14 // SWP_NOZORDER | SWP_NOACTIVATE
	setText := user32.NewProc("SetWindowTextW")
	for i, label := range panel.labels {
		rowIndex := i + panel.offset
		if i >= chipMaxRows || rowIndex >= len(panel.rows) {
			showWindow.Call(label, 0)
			continue
		}
		row := panel.rows[rowIndex]
		y := ui.vertical(chipTop + int32(i)*chipRowHeight)
		if row.label != "" {
			font := ui.boldFont
			if row.label == "なし" {
				font = ui.font
			}
			if font == 0 {
				font = stockGUIFont()
			}
			sendMessage.Call(label, 0x0030, font, 0) // WM_SETFONT
			setText.Call(label, uintptr(unsafe.Pointer(wide(row.label))))
			setWindowPos.Call(label, 0, ui.scale(rulesLeft), y+ui.vertical(4), ui.scale(chipAreaWidth), ui.vertical(chipHeight), positionFlags)
			showWindow.Call(label, 5)
		} else {
			showWindow.Call(label, 0)
		}
		for _, chip := range row.chips {
			button := &panel.buttons[nextButton]
			nextButton++
			button.chip = chip.parameterChip
			button.position = point{int32(ui.scale(rulesLeft)) + chip.x, int32(y)}
			setText.Call(button.window, uintptr(unsafe.Pointer(wide(chip.name))))
			panel.setTooltip(app.window, button, chip.detail)
			setWindowPos.Call(button.window, 0, uintptr(button.position.x), uintptr(button.position.y), uintptr(chip.width), ui.vertical(chipHeight), positionFlags)
			showWindow.Call(button.window, 5)
			invalidateChip.Call(button.window, 0, 0)
		}
	}
	panel.visibleCount = nextButton
	for i := nextButton; i < len(panel.buttons); i++ {
		panel.setTooltip(app.window, &panel.buttons[i], "")
		showWindow.Call(panel.buttons[i].window, 0)
	}

	info := chipScrollInfo{mask: 7, max: int32(len(panel.rows) - 1), page: uint32(chipMaxRows), position: int32(panel.offset)}
	info.size = uint32(unsafe.Sizeof(info))
	user32.NewProc("SetScrollInfo").Call(panel.scroll, 2, uintptr(unsafe.Pointer(&info)), 1) // SB_CTL
	setWindowPos.Call(panel.scroll, 0, ui.scale(rulesLeft+rulesWidth-chipScrollWidth), ui.vertical(chipTop),
		ui.scale(chipScrollWidth), ui.vertical(int32(chipMaxRows)*chipRowHeight), positionFlags)
	showWindow.Call(panel.scroll, 5*boolArg(len(panel.rows) > chipMaxRows))
}

func (app *application) toggleChip(buttonIndex int) {
	ui := &app.ui
	panel := &ui.chips
	button := panel.buttons[buttonIndex]
	if visible, _, _ := user32.NewProc("IsWindowVisible").Call(button.window); visible == 0 {
		return
	}
	chip := button.chip
	var previousPositions map[int]point
	if app.chipAnimationEnabled() {
		// Reflow reassigns the button windows. Match positions by parameter instead.
		previousPositions = make(map[int]point, panel.visibleCount)
		for _, visible := range panel.buttons[:panel.visibleCount] {
			previousPositions[visible.chip.index] = visible.position
		}
		for _, move := range panel.animation.moves {
			previousPositions[move.index] = move.current
		}
	}
	next := app.settings
	var err error
	switch {
	case ui.commonSelected && chip.index < 0:
		next, err = next.WithCommonServiceRemovedUnknown(!chip.removed)
	case ui.commonSelected:
		next, err = next.WithCommonServiceParameterRemoved(chip.index, !chip.removed)
	case ui.customIndex >= 0 && chip.index < 0:
		next, err = next.WithCustomServiceRemovedUnknown(ui.customIndex, !chip.removed)
	case ui.customIndex >= 0:
		next, err = next.WithCustomServiceParameterRemoved(ui.customIndex, chip.index, !chip.removed)
	case chip.index < 0:
		next, err = next.WithDefaultServiceRemovedUnknown(ui.site, !chip.removed)
	default:
		next, err = next.WithDefaultServiceParameterRemoved(ui.site, chip.index, !chip.removed)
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
	if row < panel.offset || row >= panel.offset+chipMaxRows {
		panel.offset = max(row-chipMaxRows+1, min(panel.offset, row))
		app.renderChipPanel()
	}
	for _, button := range panel.buttons[:panel.visibleCount] {
		if button.chip.index == chip.index {
			user32.NewProc("SetFocus").Call(button.window)
			break
		}
	}
	app.startChipAnimation(chip.index, !chip.removed, previousPositions)
}

func (app *application) chipAnimationEnabled() bool {
	if app.ui.appearance.DisableParameterAnimation {
		return false
	}
	const spiGetClientAreaAnimation = 0x1042
	var enabled int32
	ok, _, _ := user32.NewProc("SystemParametersInfoW").Call(spiGetClientAreaAnimation, 0, uintptr(unsafe.Pointer(&enabled)), 0)
	return ok != 0 && enabled != 0 && !highContrastEnabled()
}

func (app *application) startChipAnimation(clickedIndex int, destinationRemoved bool, previousPositions map[int]point) {
	if len(previousPositions) == 0 {
		return
	}
	ui := &app.ui
	panel := &ui.chips
	animation := chipAnimation{moves: make([]chipMove, 0, panel.visibleCount)}
	var durations [chipMoveStageCount]time.Duration
	for _, button := range panel.buttons[:panel.visibleCount] {
		from, wasVisible := previousPositions[button.chip.index]
		if !wasVisible {
			continue
		}
		to := button.position
		clicked := button.chip.index == clickedIndex
		if clicked {
			// Auto-scrolling can put the destination in the same visible row.
			rowHeight := int32(ui.vertical(chipRowHeight))
			if button.chip.removed && from.y <= to.y {
				from.y = min(to.y+rowHeight, int32(ui.vertical(chipTop+(chipMaxRows-1)*chipRowHeight)))
			} else if !button.chip.removed && from.y >= to.y {
				from.y = max(to.y-rowHeight, int32(ui.vertical(chipTop)))
			}
		}
		if from == to {
			continue
		}
		stage := chipCloseSourceGap
		switch {
		case clicked:
			stage = chipTravel
			durations[stage] = 130 * time.Millisecond
			animation.raisedWindow = button.window
			animation.previousSibling, _, _ = user32.NewProc("GetWindow").Call(button.window, 3) // GW_HWNDPREV
		case button.chip.removed == destinationRemoved:
			stage = chipClearDestination
			durations[stage] = 75 * time.Millisecond
		default:
			durations[stage] = 80 * time.Millisecond
		}
		animation.moves = append(animation.moves, chipMove{
			window: button.window, index: button.chip.index, from: from, to: to, current: from, stage: stage,
		})
	}
	if len(animation.moves) == 0 {
		return
	}
	if timer, _, _ := setTimer.Call(app.window, chipAnimationTimer, chipAnimationInterval, 0); timer != 0 {
		var delays [chipMoveStageCount]time.Duration
		for stage, duration := range durations {
			delays[stage] = animation.duration
			animation.duration += duration
		}
		animation.frame = make([]chipWindowPosition, 0, len(animation.moves))
		for i := range animation.moves {
			move := &animation.moves[i]
			move.delay, move.duration = delays[move.stage], durations[move.stage]
			flags := uintptr(chipMoveFlags)
			if move.window == animation.raisedWindow {
				flags = chipMoveWithZOrder // HWND_TOP
			}
			animation.frame = append(animation.frame, chipWindowPosition{window: move.window, flags: flags, position: move.from})
		}
		applyChipPositions(animation.frame)
		animation.started = time.Now()
		panel.animation = animation
	}
}

func (app *application) advanceChipAnimation() {
	animation := &app.ui.chips.animation
	if len(animation.moves) == 0 {
		return
	}
	elapsed := time.Since(animation.started)
	if elapsed >= animation.duration {
		app.stopChipAnimation()
		return
	}
	animation.frame = animation.frame[:0]
	for i := range animation.moves {
		move := &animation.moves[i]
		if elapsed <= move.delay || move.current == move.to {
			continue
		}
		progress := min(1, float64(elapsed-move.delay)/float64(move.duration))
		eased := progress * progress * (3 - 2*progress)
		next := point{
			move.from.x + int32(float64(move.to.x-move.from.x)*eased),
			move.from.y + int32(float64(move.to.y-move.from.y)*eased),
		}
		if next != move.current {
			animation.frame = append(animation.frame, chipWindowPosition{window: move.window, flags: chipMoveFlags, position: next})
			move.current = next
		}
	}
	applyChipPositions(animation.frame)
}

func (app *application) stopChipAnimation() {
	panel := &app.ui.chips
	animation := panel.animation
	if len(animation.moves) == 0 {
		return
	}
	killTimer.Call(app.window, chipAnimationTimer)
	panel.animation = chipAnimation{}
	animation.frame = animation.frame[:0]
	for _, move := range animation.moves {
		after, flags := uintptr(0), uintptr(chipMoveFlags)
		if move.window == animation.raisedWindow {
			after, flags = animation.previousSibling, chipMoveWithZOrder // Restore the original tab order.
		} else if move.current == move.to {
			continue
		}
		animation.frame = append(animation.frame, chipWindowPosition{move.window, after, flags, move.to})
	}
	applyChipPositions(animation.frame)
}

func applyChipPositions(frame []chipWindowPosition) {
	if len(frame) > 1 {
		batch, _, _ := beginDeferWindowPos.Call(uintptr(len(frame)))
		for _, item := range frame {
			if batch == 0 {
				break
			}
			batch, _, _ = deferWindowPos.Call(batch, item.window, item.after,
				uintptr(item.position.x), uintptr(item.position.y), 0, 0, item.flags)
		}
		if batch != 0 {
			if ok, _, _ := endDeferWindowPos.Call(batch); ok != 0 {
				return
			}
		}
	}
	for _, item := range frame {
		setWindowPos.Call(item.window, item.after, uintptr(item.position.x), uintptr(item.position.y), 0, 0, item.flags)
	}
}

func (app *application) scrollChips(command int) {
	panel := &app.ui.chips
	if !app.ui.showsChips() || len(panel.rows) <= chipMaxRows {
		return
	}
	switch command {
	case 0: // SB_LINEUP
		panel.offset--
	case 1: // SB_LINEDOWN
		panel.offset++
	case 2: // SB_PAGEUP
		panel.offset -= chipMaxRows
	case 3: // SB_PAGEDOWN
		panel.offset += chipMaxRows
	case 4, 5: // SB_THUMBPOSITION, SB_THUMBTRACK
		info := chipScrollInfo{mask: 0x10} // SIF_TRACKPOS
		info.size = uint32(unsafe.Sizeof(info))
		user32.NewProc("GetScrollInfo").Call(panel.scroll, 2, uintptr(unsafe.Pointer(&info)))
		panel.offset = int(info.drag)
	case 6: // SB_TOP
		panel.offset = 0
	case 7: // SB_BOTTOM
		panel.offset = len(panel.rows) - chipMaxRows
	default:
		return
	}
	app.renderChipPanel()
}

func (app *application) wheelChips(wparam, lparam uintptr) bool {
	ui := &app.ui
	panel := &ui.chips
	if !ui.showsChips() || len(panel.rows) <= chipMaxRows {
		return false
	}
	position := point{int32(int16(lparam)), int32(int16(lparam >> 16))}
	user32.NewProc("ScreenToClient").Call(app.window, uintptr(unsafe.Pointer(&position)))
	if position.x < int32(ui.scale(rulesLeft)) || position.x >= int32(ui.scale(rulesLeft+rulesWidth)) ||
		position.y < int32(ui.vertical(chipTop)) || position.y >= int32(ui.vertical(chipTop+int32(chipMaxRows)*chipRowHeight)) {
		return false
	}
	panel.offset -= int(int16(wparam>>16)) / 120
	app.renderChipPanel()
	return true
}

func (app *application) drawChip(address uintptr, buttonIndex int) {
	ui := &app.ui
	panel := &ui.chips
	button := panel.buttons[buttonIndex]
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
	if button.chip.removed {
		fillIndex, lineIndex, textIndex = highlight, highlight, highlightText
	}
	brush, _, _ := getSystemColorBrush.Call(colorWindow)
	fill, _, _ := getSystemColor.Call(fillIndex)
	line, _, _ := getSystemColor.Call(lineIndex)
	ink, _, _ := getSystemColor.Call(textIndex)
	if ui.dark {
		brush = darkThemeBrush
		if fillIndex == colorWindow {
			fill, line, ink = darkInputColor, darkOutlineColor, darkTextColor
		}
	}
	penWidth := uintptr(1)
	if item.state&(pressed|hot) != 0 {
		penWidth = ui.scale(2)
		if !button.chip.removed {
			line, _, _ = getSystemColor.Call(highlight)
		}
	}
	fillRect.Call(item.dc, uintptr(unsafe.Pointer(&item.bounds)), brush)
	shapeBrush, _, _ := gdi32.NewProc("CreateSolidBrush").Call(fill)
	pen, _, _ := gdi32.NewProc("CreatePen").Call(0, penWidth, line)
	previousBrush, _, _ := selectGDIFont.Call(item.dc, shapeBrush)
	previousPen, _, _ := selectGDIFont.Call(item.dc, pen)
	radius := ui.scale(20)
	b := item.bounds
	gdi32.NewProc("RoundRect").Call(item.dc, uintptr(b.left), uintptr(b.top), uintptr(b.right), uintptr(b.bottom), radius, radius)
	selectGDIFont.Call(item.dc, previousBrush)
	selectGDIFont.Call(item.dc, previousPen)
	gdi32.NewProc("DeleteObject").Call(shapeBrush)
	gdi32.NewProc("DeleteObject").Call(pen)

	font := ui.font
	if font == 0 {
		font = stockGUIFont()
	}
	selectGDIFont.Call(item.dc, font)
	setTextColor.Call(item.dc, ink)
	setBkMode.Call(item.dc, 1) // TRANSPARENT
	b.left += int32(ui.scale(9))
	b.right -= int32(ui.scale(9))
	drawText.Call(item.dc, uintptr(unsafe.Pointer(wide(button.chip.name))), ^uintptr(0), uintptr(unsafe.Pointer(&b)),
		0x8825) // DT_END_ELLIPSIS | DT_NOPREFIX | DT_SINGLELINE | DT_VCENTER | DT_CENTER
	if item.state&(focused|noFocus) == focused {
		b.top += int32(ui.scale(3))
		b.bottom -= int32(ui.scale(3))
		drawFocusRect.Call(item.dc, uintptr(unsafe.Pointer(&b)))
	}
}

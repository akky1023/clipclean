package main

import (
	"cmp"
	"slices"
	"strings"
	"unsafe"

	"net.neomenia/clipclean/core"
)

const (
	siteRowHeight      = 34
	lbAddString        = 0x0180
	lbResetContent     = 0x0184
	lbSetCurSel        = 0x0186
	lbGetCurSel        = 0x0188
	lbSetItemHeight    = 0x01a0
	lbnSelectionChange = 1
)

type siteListEntry struct {
	label       string
	site        core.Site
	customIndex int // -1 for a built-in service.
}

var (
	readDrawItem  = kernel32.NewProc("RtlMoveMemory")
	saveDC        = gdi32.NewProc("SaveDC")
	restoreDC     = gdi32.NewProc("RestoreDC")
	setTextColor  = gdi32.NewProc("SetTextColor")
	setBkMode     = gdi32.NewProc("SetBkMode")
	selectGDIFont = gdi32.NewProc("SelectObject")
	fillRect      = user32.NewProc("FillRect")
	drawText      = user32.NewProc("DrawTextW")
	drawFocusRect = user32.NewProc("DrawFocusRect")
)

type siteListDrawItem struct {
	controlType, controlID, itemID, action, state uint32
	window, dc                                    uintptr
	bounds                                        rect
	data                                          uintptr
}

func (app *application) buildSiteList() {
	ui := &app.ui
	const width = 158
	const listStyle = 0x210151 // WS_VSCROLL | WS_TABSTOP | LBS_NOINTEGRALHEIGHT | LBS_HASSTRINGS | LBS_OWNERDRAWFIXED | LBS_NOTIFY
	app.control("STATIC", "サービス", 0, 0, pageMargin, 24, width, 24, true)
	ui.siteList = app.control("LISTBOX", "", listStyle, idSiteSelector, pageMargin, 60,
		width, 282, false)
	app.refreshSiteList()
}

func (app *application) refreshSiteList() {
	ui := &app.ui
	ui.siteEntries = ui.siteEntries[:0]
	for i := 0; i < core.SiteCount(); i++ {
		site := core.Site(i)
		ui.siteEntries = append(ui.siteEntries, siteListEntry{label: site.Label(), site: site, customIndex: -1})
	}
	for i := 0; i < app.settings.CustomServiceCount(); i++ {
		service := app.settings.CustomService(i)
		ui.siteEntries = append(ui.siteEntries, siteListEntry{label: service.Name, customIndex: i})
	}
	slices.SortStableFunc(ui.siteEntries, func(a, b siteListEntry) int {
		return cmp.Compare(strings.ToLower(a.label), strings.ToLower(b.label))
	})
	sendMessage.Call(ui.siteList, lbResetContent, 0, 0)
	for _, entry := range ui.siteEntries {
		sendMessage.Call(ui.siteList, lbAddString, 0, uintptr(unsafe.Pointer(wide(entry.label))))
	}
	if ui.customIndex >= 0 && ui.customIndex < app.settings.CustomServiceCount() {
		ui.selectCustomListRow(ui.customIndex)
	} else {
		ui.selectSiteListRow(ui.site)
	}
}

func (ui *settingsUI) selectSiteListRow(site core.Site) {
	row := slices.IndexFunc(ui.siteEntries, func(entry siteListEntry) bool {
		return entry.customIndex < 0 && entry.site == site
	})
	ui.selectListRow(row)
}

func (ui *settingsUI) selectCustomListRow(index int) {
	row := slices.IndexFunc(ui.siteEntries, func(entry siteListEntry) bool {
		return entry.customIndex == index
	})
	ui.selectListRow(row)
}

func (ui *settingsUI) selectListRow(row int) {
	if row < 0 {
		return
	}
	current, _, _ := sendMessage.Call(ui.siteList, lbGetCurSel, 0, 0)
	if current != uintptr(row) {
		sendMessage.Call(ui.siteList, lbSetCurSel, uintptr(row), 0)
	}
}

func (app *application) selectSiteFromList() {
	ui := &app.ui
	row, _, _ := sendMessage.Call(ui.siteList, lbGetCurSel, 0, 0)
	if row < uintptr(len(ui.siteEntries)) {
		entry := ui.siteEntries[row]
		if entry.customIndex >= 0 {
			app.showCustomService(entry.customIndex)
		} else {
			app.showSite(entry.site)
		}
	}
}

func (app *application) drawSiteListRow(address uintptr) {
	var item siteListDrawItem
	// Windows supplies a DRAWITEMSTRUCT valid until this message returns.
	readDrawItem.Call(uintptr(unsafe.Pointer(&item)), address, unsafe.Sizeof(item))
	savedDC, _, _ := saveDC.Call(item.dc)
	if savedDC != 0 {
		defer restoreDC.Call(item.dc, savedDC)
	}

	const selected, focus, noFocusRect = 0x0001, 0x0010, 0x0200
	const colorWindowText, colorHighlight, colorHighlightText = 8, 13, 14
	brushIndex, textIndex := uintptr(colorWindow), uintptr(colorWindowText)
	if item.state&selected != 0 {
		brushIndex, textIndex = colorHighlight, colorHighlightText
	}
	brush, _, _ := getSystemColorBrush.Call(brushIndex)
	color, _, _ := getSystemColor.Call(textIndex)
	setTextColor.Call(item.dc, color)
	if app.ui.dark && item.state&selected == 0 {
		brush = colorDarkInput(item.dc, item.window)
	}
	fillRect.Call(item.dc, uintptr(unsafe.Pointer(&item.bounds)), brush)

	if item.itemID < uint32(len(app.ui.siteEntries)) {
		font := app.ui.font
		if font == 0 {
			font = stockGUIFont()
		}
		selectGDIFont.Call(item.dc, font)
		setBkMode.Call(item.dc, 1) // TRANSPARENT
		textBounds := item.bounds
		textBounds.left += int32(app.ui.scale(10))
		textBounds.right -= int32(app.ui.scale(8))
		label := app.ui.siteEntries[item.itemID].label
		const textFlags = 0x8824 // DT_END_ELLIPSIS | DT_NOPREFIX | DT_SINGLELINE | DT_VCENTER
		drawText.Call(item.dc, uintptr(unsafe.Pointer(wide(label))), ^uintptr(0),
			uintptr(unsafe.Pointer(&textBounds)), textFlags)
	}
	if item.state&(focus|noFocusRect) == focus {
		drawFocusRect.Call(item.dc, uintptr(unsafe.Pointer(&item.bounds)))
	}
}

package main

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"net.neomenia/clipclean/core"
)

const (
	serviceEditStyle = 0x810000                    // WS_TABSTOP | WS_BORDER
	serviceTextStyle = serviceEditStyle | 0x0080   // ES_AUTOHSCROLL
	serviceKeysStyle = serviceEditStyle | 0x200044 // WS_VSCROLL | ES_AUTOVSCROLL | ES_MULTILINE
	serviceViewStyle = serviceEditStyle | 0x200804 // WS_VSCROLL | ES_READONLY | ES_MULTILINE
	editLimitText    = 0x00c5
	staticNoPrefix   = 0x0080                  // SS_NOPREFIX
	staticEllipsis   = staticNoPrefix | 0x4000 // SS_ENDELLIPSIS
)

func (app *application) buildCustomServiceControls() {
	ui := &app.ui
	ui.addService = app.control("BUTTON", "サービスを追加", push, idAddService, pageMargin, 350, 158, 32, false)

	ui.customTitle = app.control("STATIC", "", staticEllipsis, 0, rulesLeft, 24, 288, 28, true)
	ui.customHostText = app.control("STATIC", "", staticEllipsis, 0, rulesLeft, 93, rulesWidth, 32, false)
	ui.customKeysText = app.control("EDIT", "", serviceViewStyle, 0, rulesLeft, 161, rulesWidth, 122, false)
	ui.customView = []uintptr{
		ui.customTitle,
		app.control("STATIC", "ホスト", 0, 0, rulesLeft, 65, rulesWidth, 24, true),
		ui.customHostText,
		app.control("STATIC", "削除するパラメータ", 0, 0, rulesLeft, 133, rulesWidth, 24, true),
		ui.customKeysText,
		app.control("BUTTON", "編集", push, idEditService, rulesLeft, 308, 108, 32, false),
		app.control("BUTTON", "削除", push, idDropService, rulesLeft+120, 308, 108, 32, false),
	}

	ui.customEditor = []uintptr{
		app.control("STATIC", "サービスを追加", 0, 0, rulesLeft, 24, 288, 28, true),
		app.control("STATIC", "サービス名", 0, 0, rulesLeft, 58, rulesWidth, 24, false),
	}
	ui.customName = app.control("EDIT", "", serviceTextStyle, idServiceName, rulesLeft, 83, rulesWidth, 27, false)
	ui.customEditor = append(ui.customEditor, ui.customName,
		app.control("STATIC", "ホスト名", 0, 0, rulesLeft, 121, rulesWidth, 24, false))
	ui.customHost = app.control("EDIT", "", serviceTextStyle, idServiceHost, rulesLeft, 146, rulesWidth, 27, false)
	ui.customEditor = append(ui.customEditor, ui.customHost,
		app.control("STATIC", "例: example.com / www も対象", 0, 0, rulesLeft, 177, rulesWidth, 22, false),
		app.control("STATIC", "削除するパラメータ名", 0, 0, rulesLeft, 202, rulesWidth, 24, false))
	ui.customKeys = app.control("EDIT", "", serviceKeysStyle, idServiceKeys, rulesLeft, 227, rulesWidth, 62, false)
	ui.customEditor = append(ui.customEditor, ui.customKeys,
		app.control("STATIC", "カンマ・空白で区切る\r\n末尾 * は前方一致", 0, 0, rulesLeft, 294, rulesWidth, 38, false),
		app.control("BUTTON", "保存", push, idSaveService, rulesLeft, 338, 108, 32, false),
		app.control("BUTTON", "キャンセル", push, idCancelEdit, rulesLeft+120, 338, 108, 32, false))
	for _, field := range []uintptr{ui.customName, ui.customHost, ui.customKeys} {
		sendMessage.Call(field, editLimitText, core.MaxSettingsBytes, 0)
	}
}

func (app *application) showCustomServiceControls(custom bool) {
	ui := &app.ui
	visible := !ui.preferences
	showWindow.Call(ui.addService, boolArg(visible && !ui.editingCustom)*5)
	for _, control := range ui.customView {
		showWindow.Call(control, boolArg(visible && custom && !ui.editingCustom)*5)
	}
	for _, control := range ui.customEditor {
		showWindow.Call(control, boolArg(visible && ui.editingCustom)*5)
	}
}

func (app *application) showCustomService(index int) {
	if index < 0 || index >= app.settings.CustomServiceCount() {
		app.showSite(app.ui.site)
		return
	}
	ui := &app.ui
	ui.customIndex = index
	ui.selectCustomListRow(index)
	showWindow.Call(ui.rulesTitle, 0)
	service := app.settings.CustomService(index)
	setText := user32.NewProc("SetWindowTextW")
	setText.Call(ui.customTitle, uintptr(unsafe.Pointer(wide(service.Name))))
	setText.Call(ui.customHostText, uintptr(unsafe.Pointer(wide(service.Host))))
	setText.Call(ui.customKeysText, uintptr(unsafe.Pointer(wide(strings.Join(service.Parameters, "\r\n")))))
	for _, button := range ui.ruleButtons {
		showWindow.Call(button, 0)
	}
	app.showUnknownOption(service.RemoveUnknown)
	showWindow.Call(ui.note, 0)
	app.showCustomServiceControls(true)
}

func (app *application) beginCustomServiceEdit(index int) {
	ui := &app.ui
	ui.editingCustom = true
	ui.editingIndex = index
	name, host, keys := "", "", ""
	if index >= 0 {
		service := app.settings.CustomService(index)
		name, host, keys = service.Name, service.Host, strings.Join(service.Parameters, ", ")
	}
	setText := user32.NewProc("SetWindowTextW")
	title := "サービスを編集"
	if index < 0 {
		title = "サービスを追加"
	}
	setText.Call(ui.customEditor[0], uintptr(unsafe.Pointer(wide(title))))
	setText.Call(ui.customName, uintptr(unsafe.Pointer(wide(name))))
	setText.Call(ui.customHost, uintptr(unsafe.Pointer(wide(host))))
	setText.Call(ui.customKeys, uintptr(unsafe.Pointer(wide(keys))))
	user32.NewProc("EnableWindow").Call(ui.siteList, 0)
	for _, button := range ui.ruleButtons {
		showWindow.Call(button, 0)
	}
	app.showUnknownOption(false)
	showWindow.Call(ui.note, 0)
	showWindow.Call(ui.rulesTitle, 0)
	app.showCustomServiceControls(ui.customIndex >= 0)
	user32.NewProc("SetFocus").Call(ui.customName)
}

func (app *application) finishCustomServiceEdit() {
	ui := &app.ui
	ui.editingCustom = false
	user32.NewProc("EnableWindow").Call(ui.siteList, 1)
	app.refreshSettings()
	user32.NewProc("SetFocus").Call(ui.siteList)
}

func windowText(control uintptr) string {
	length, _, _ := user32.NewProc("GetWindowTextLengthW").Call(control)
	data := make([]uint16, length+1)
	user32.NewProc("GetWindowTextW").Call(control, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	return windows.UTF16ToString(data)
}

func (app *application) customServiceCommand(id int) bool {
	ui := &app.ui
	switch id {
	case idAddService:
		app.beginCustomServiceEdit(-1)
	case idEditService:
		if ui.customIndex < 0 {
			return true
		}
		app.beginCustomServiceEdit(ui.customIndex)
	case idCancelEdit:
		app.finishCustomServiceEdit()
	case idSaveService:
		if !ui.editingCustom {
			return true
		}
		next, err := app.settings.WithCustomService(ui.editingIndex,
			windowText(ui.customName), windowText(ui.customHost), windowText(ui.customKeys))
		if err != nil {
			errorBox(app.window, "サービスを保存できませんでした。入力内容を確認してください。", err)
			return true
		}
		if err = app.saveSettings(next); err != nil {
			errorBox(app.window, "サービスを保存できませんでした。", err)
			return true
		}
		if ui.editingIndex < 0 {
			ui.customIndex = next.CustomServiceCount() - 1
		} else {
			ui.customIndex = ui.editingIndex
		}
		app.refreshSiteList()
		app.finishCustomServiceEdit()
	case idDropService:
		if ui.customIndex < 0 {
			return true
		}
		service := app.settings.CustomService(ui.customIndex)
		if messageBox(app.window, "サービスを削除", "「"+service.Name+"」を削除しますか？", 0x124) != 6 {
			return true
		}
		next := app.settings.WithoutCustomService(ui.customIndex)
		if err := app.saveSettings(next); err != nil {
			errorBox(app.window, "サービスを削除できませんでした。", err)
			return true
		}
		ui.customIndex = -1
		app.refreshSiteList()
		app.showSite(ui.site)
		user32.NewProc("SetFocus").Call(ui.siteList)
	default:
		return false
	}
	return true
}

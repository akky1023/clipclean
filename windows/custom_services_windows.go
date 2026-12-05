package main

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"net.neomenia/clipclean/core"
)

const (
	serviceEditStyle  = 0x810000                    // WS_TABSTOP | WS_BORDER
	serviceTextStyle  = serviceEditStyle | 0x0080   // ES_AUTOHSCROLL
	serviceLinesStyle = serviceEditStyle | 0x201044 // WS_VSCROLL | ES_WANTRETURN | ES_AUTOVSCROLL | ES_MULTILINE
	serviceViewStyle  = serviceEditStyle | 0x200804 // WS_VSCROLL | ES_READONLY | ES_MULTILINE
	editLimitText     = 0x00c5
	staticNoPrefix    = 0x0080                  // SS_NOPREFIX
	staticEllipsis    = staticNoPrefix | 0x4000 // SS_ENDELLIPSIS
)

func (app *application) buildCustomServiceControls() {
	ui := &app.ui
	ui.addService = app.control("BUTTON", "サービスを追加", push, idAddService, pageMargin, 350, 158, 32, false)

	ui.customTitle = app.control("STATIC", "", staticEllipsis, 0, rulesLeft, 24, 288, 28, true)
	ui.customHostText = app.control("EDIT", "", serviceViewStyle, 0, rulesLeft, 93, rulesWidth, 63, false)
	ui.customKeysText = app.control("EDIT", "", serviceViewStyle, 0, rulesLeft, 193, rulesWidth, 90, false)
	ui.customView = []uintptr{
		ui.customTitle,
		app.control("STATIC", "対象のホスト", 0, 0, rulesLeft, 65, rulesWidth, 24, true),
		ui.customHostText,
		app.control("STATIC", "削除するパラメータ", 0, 0, rulesLeft, 165, rulesWidth, 24, true),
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
		app.control("STATIC", "対象のホスト名・URL", 0, 0, rulesLeft, 115, rulesWidth, 24, false))
	ui.customHost = app.control("EDIT", "", serviceLinesStyle, idServiceHost, rulesLeft, 140, rulesWidth, 53, false)
	ui.customEditor = append(ui.customEditor, ui.customHost,
		app.control("STATIC", "改行で区切る。URLはホスト名として登録。", 0, 0, rulesLeft, 197, rulesWidth, 23, false),
		app.control("STATIC", "削除するパラメータ名", 0, 0, rulesLeft, 227, rulesWidth-158, 24, false))
	ui.customKeys = app.control("EDIT", "", serviceLinesStyle, idServiceKeys, rulesLeft, 253, rulesWidth, 58, false)
	ui.regexHelpButton = app.control("BUTTON", "正規表現のヘルプ", push, idRegexHelp,
		rulesLeft+rulesWidth-148, 219, 148, 30, false)
	ui.customEditor = append(ui.customEditor, ui.customKeys,
		ui.regexHelpButton,
		app.control("STATIC", "名前は改行やカンマで区切る。末尾の * は前方一致。", 0, 0, rulesLeft, 315, rulesWidth, 24, false),
		app.control("BUTTON", "保存", push, idSaveService, rulesLeft, 352, 108, 32, false),
		app.control("BUTTON", "キャンセル", push, idCancelEdit, rulesLeft+120, 352, 108, 32, false))
	for _, field := range []uintptr{ui.customName, ui.customHost, ui.customKeys} {
		sendMessage.Call(field, editLimitText, core.MaxSettingsBytes, 0)
	}
}

func (app *application) buildRegexHelpPage() {
	ui := &app.ui
	const left, width = pageMargin, mainWidth - 2*pageMargin
	app.control("STATIC", "正規表現のヘルプ", 0, 0, left, 24, 288, 28, true)
	ui.regexHelpBack = app.control("BUTTON", "戻る", push, idRegexHelpBack, mainWidth-pageMargin-88, 16, 88, 32, false)
	app.control("STATIC", "正規表現は 1 行に 1 つずつ入力します。", 0, 0, left, 70, width, 24, false)
	app.control("STATIC", "行の先頭に「regex: 」を付けます（コロンの後ろに半角スペース）。", 0, 0, left, 99, width, 24, false)
	app.control("STATIC", "パラメータ名全体が一致すると削除されます。", 0, 0, left, 128, width, 24, false)
	app.control("STATIC", "入力例", 0, 0, left, 177, width, 24, true)
	app.control("STATIC", "regex: (utm|pk)_[a-z]+", staticNoPrefix, 0, left, 208, width, 24, false)
	app.control("STATIC", "utm_source や pk_campaign に一致します。", 0, 0, left, 236, width, 24, false)
	app.control("STATIC", "regex: track_[0-9]{2,4}", staticNoPrefix, 0, left, 281, width, 24, false)
	app.control("STATIC", "track_ に続く数字が 2〜4 桁の名前に一致します。", 0, 0, left, 309, width, 24, false)
}

func (app *application) showRegexHelp(show bool) {
	ui := &app.ui
	ui.showingRegexHelp = show
	app.showPreferences(false)
	target := ui.regexHelpButton
	if show {
		target = ui.regexHelpBack
	}
	user32.NewProc("SetFocus").Call(target)
}

func (app *application) showCustomServiceControls(custom bool) {
	ui := &app.ui
	visible := !ui.preferences && !ui.showingRegexHelp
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
	setText.Call(ui.customHostText, uintptr(unsafe.Pointer(wide(strings.Join(service.HostList(), "\r\n")))))
	setText.Call(ui.customKeysText, uintptr(unsafe.Pointer(wide(strings.Join(service.ParameterEntries(), "\r\n")))))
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
		name = service.Name
		host = strings.Join(service.HostList(), "\r\n")
		keys = strings.Join(service.ParameterEntries(), "\r\n")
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
	case idRegexHelp:
		app.showRegexHelp(true)
	case idRegexHelpBack:
		app.showRegexHelp(false)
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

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

func (app *application) buildServiceControls() {
	ui := &app.ui
	ui.addService = app.control("BUTTON", "サービスを追加", push, idAddService, pageMargin, 350, 158, 32, false)
	ui.noServices = app.control("STATIC", "サービスを追加してください。", 0, 0, rulesLeft, 63, rulesWidth, 24, false)

	ui.serviceTitle = app.control("STATIC", "", staticEllipsis, 0, rulesLeft, 24, 288, 28, true)
	ui.serviceHostsText = app.control("EDIT", "", serviceViewStyle, 0, rulesLeft, 83, rulesWidth, 47, false)
	ui.serviceView = []uintptr{
		ui.serviceTitle,
		app.control("STATIC", "対象のホスト", 0, 0, rulesLeft, 58, rulesWidth, 24, true),
		ui.serviceHostsText,
		app.control("BUTTON", "編集", push, idEditService, rulesLeft, 367, 108, 30, false),
		app.control("BUTTON", "削除", push, idDropService, rulesLeft+120, 367, 108, 30, false),
	}

	ui.serviceEditor = []uintptr{
		app.control("STATIC", "サービスを追加", 0, 0, rulesLeft, 24, 288, 28, true),
		app.control("STATIC", "サービス名", 0, 0, rulesLeft, 58, rulesWidth, 24, false),
	}
	ui.serviceName = app.control("EDIT", "", serviceTextStyle, idServiceName, rulesLeft, 83, rulesWidth, 27, false)
	ui.serviceEditor = append(ui.serviceEditor, ui.serviceName,
		app.control("STATIC", "対象のホスト名・URL", 0, 0, rulesLeft, 115, rulesWidth, 24, false))
	ui.serviceHosts = app.control("EDIT", "", serviceLinesStyle, idServiceHost, rulesLeft, 140, rulesWidth, 53, false)
	ui.serviceEditor = append(ui.serviceEditor, ui.serviceHosts,
		app.control("STATIC", "改行で区切る。URLはホスト名として登録。", 0, 0, rulesLeft, 197, rulesWidth, 23, false),
		app.control("STATIC", "パラメータ名", 0, 0, rulesLeft, 227, rulesWidth-158, 24, false))
	ui.serviceParameters = app.control("EDIT", "", serviceLinesStyle, idServiceKeys, rulesLeft, 253, rulesWidth, 58, false)
	ui.regexHelpButton = app.control("BUTTON", "正規表現のヘルプ", push, idRegexHelp,
		rulesLeft+rulesWidth-148, 219, 148, 30, false)
	ui.serviceEditor = append(ui.serviceEditor, ui.serviceParameters,
		ui.regexHelpButton,
		app.control("STATIC", "名前は改行やカンマで区切る。末尾の * は前方一致。", 0, 0, rulesLeft, 315, rulesWidth, 24, false),
		app.control("BUTTON", "保存", push, idSaveService, rulesLeft, 352, 108, 32, false),
		app.control("BUTTON", "キャンセル", push, idCancelEdit, rulesLeft+120, 352, 108, 32, false))
	for _, field := range []uintptr{ui.serviceName, ui.serviceHosts, ui.serviceParameters} {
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

func (app *application) showServiceControls(selected bool) {
	ui := &app.ui
	visible := !ui.preferences && !ui.showingRegexHelp
	showWindow.Call(ui.addService, boolArg(visible && !ui.editingService)*5)
	showWindow.Call(ui.noServices, boolArg(visible && !selected && !ui.editingService)*5)
	for _, control := range ui.serviceView {
		showWindow.Call(control, boolArg(visible && selected && !ui.editingService)*5)
	}
	for _, control := range ui.serviceEditor {
		showWindow.Call(control, boolArg(visible && ui.editingService)*5)
	}
}

func (app *application) selectedService() (core.CustomService, bool) {
	ui := &app.ui
	if ui.customIndex >= 0 && ui.customIndex < app.settings.CustomServiceCount() {
		return app.settings.CustomService(ui.customIndex), true
	}
	if ui.site != noDefaultSite && app.settings.HasDefaultService(ui.site) {
		return app.settings.DefaultService(ui.site), true
	}
	return core.CustomService{}, false
}

func (app *application) showSelectedService() {
	ui := &app.ui
	service, selected := app.selectedService()
	if selected {
		setText := user32.NewProc("SetWindowTextW")
		setText.Call(ui.serviceTitle, uintptr(unsafe.Pointer(wide(service.Name))))
		setText.Call(ui.serviceHostsText, uintptr(unsafe.Pointer(wide(strings.Join(service.HostList(), "\r\n")))))
	}
	showWindow.Call(ui.note, 5*boolArg(selected && ui.site == core.YouTube && ui.showsChips()))
	app.showServiceControls(selected)
	app.refreshChipPanel()
}

func (app *application) beginServiceEdit(add bool) {
	ui := &app.ui
	service, selected := app.selectedService()
	if !add && !selected {
		return
	}
	ui.editingService = true
	ui.editingIndex = -1
	ui.editingDefault = !add && ui.site != noDefaultSite
	name, host, keys := "", "", ""
	if !add {
		ui.editingIndex = ui.customIndex
		name = service.Name
		host = strings.Join(service.HostList(), "\r\n")
		keys = strings.Join(service.ParameterEntries(), "\r\n")
	}
	setText := user32.NewProc("SetWindowTextW")
	title := "サービスを編集"
	if add {
		title = "サービスを追加"
	}
	setText.Call(ui.serviceEditor[0], uintptr(unsafe.Pointer(wide(title))))
	setText.Call(ui.serviceName, uintptr(unsafe.Pointer(wide(name))))
	setText.Call(ui.serviceHosts, uintptr(unsafe.Pointer(wide(host))))
	setText.Call(ui.serviceParameters, uintptr(unsafe.Pointer(wide(keys))))
	user32.NewProc("EnableWindow").Call(ui.siteList, 0)
	showWindow.Call(ui.note, 0)
	app.refreshChipPanel()
	app.showServiceControls(selected)
	user32.NewProc("SetFocus").Call(ui.serviceName)
}

func (app *application) finishServiceEdit() {
	ui := &app.ui
	ui.editingService = false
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

func (app *application) serviceCommand(id int) bool {
	ui := &app.ui
	switch id {
	case idAddService:
		app.beginServiceEdit(true)
	case idEditService:
		app.beginServiceEdit(false)
	case idCancelEdit:
		app.finishServiceEdit()
	case idRegexHelp:
		app.showRegexHelp(true)
	case idRegexHelpBack:
		app.showRegexHelp(false)
	case idSaveService:
		if !ui.editingService {
			return true
		}
		name, hosts, parameters := windowText(ui.serviceName), windowText(ui.serviceHosts), windowText(ui.serviceParameters)
		var next core.Settings
		var err error
		if ui.editingDefault {
			next, err = app.settings.WithDefaultService(ui.site, name, hosts, parameters)
		} else {
			next, err = app.settings.WithCustomService(ui.editingIndex, name, hosts, parameters)
		}
		if err != nil {
			errorBox(app.window, "サービスを保存できませんでした。入力内容を確認してください。", err)
			return true
		}
		if err = app.saveSettings(next); err != nil {
			errorBox(app.window, "サービスを保存できませんでした。", err)
			return true
		}
		if !ui.editingDefault {
			ui.site = noDefaultSite
			ui.customIndex = ui.editingIndex
			if ui.customIndex < 0 {
				ui.customIndex = next.CustomServiceCount() - 1
				ui.chips.offset = 0
			}
		}
		app.refreshSiteList()
		app.finishServiceEdit()
	case idDropService:
		service, selected := app.selectedService()
		if !selected {
			return true
		}
		if messageBox(app.window, "サービスを削除", "「"+service.Name+"」を削除しますか？", 0x124) != 6 {
			return true
		}
		var next core.Settings
		if ui.site == noDefaultSite {
			next = app.settings.WithoutCustomService(ui.customIndex)
		} else {
			next = app.settings.WithoutDefaultService(ui.site)
		}
		if err := app.saveSettings(next); err != nil {
			errorBox(app.window, "サービスを削除できませんでした。", err)
			return true
		}
		ui.site, ui.customIndex = noDefaultSite, -1
		app.refreshSiteList()
		app.refreshSettings()
		target := ui.siteList
		if len(ui.siteEntries) == 0 {
			target = ui.addService
		}
		user32.NewProc("SetFocus").Call(target)
	default:
		return false
	}
	return true
}

func (app *application) resetDefaultServices() {
	const title = "デフォルトのサービスを初期化"
	const prompt = "デフォルトのサービスを初期状態に戻しますか？\n編集した内容やパラメータ設定が初期化され、削除したサービスが復元されます。"
	if messageBox(app.window, title, prompt, 0x124) != 6 {
		return
	}
	if err := app.saveSettings(app.settings.ResetDefaultServices()); err != nil {
		errorBox(app.window, "デフォルトのサービスを初期化できませんでした。", err)
		return
	}
	if app.ui.editingService && app.ui.editingDefault {
		app.ui.editingService = false
		user32.NewProc("EnableWindow").Call(app.ui.siteList, 1)
	}
	app.refreshSiteList()
	app.refreshSettings()
}

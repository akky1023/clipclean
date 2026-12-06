package main

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"net.neomenia/clipclean/core"
)

const (
	serviceEditStyle  = 0x810000                    // WS_TABSTOP | WS_BORDER
	serviceTextStyle  = serviceEditStyle | 0x0080   // ES_AUTOHSCROLL
	serviceLinesStyle = serviceEditStyle | 0x201044 // WS_VSCROLL | ES_WANTRETURN | ES_AUTOVSCROLL | ES_MULTILINE
	editLimitText     = 0x00c5
	staticNoPrefix    = 0x0080                  // SS_NOPREFIX
	staticEllipsis    = staticNoPrefix | 0x4000 // SS_ENDELLIPSIS
)

func (app *application) buildServiceControls() {
	ui := &app.ui
	const actionsTop = siteListTop + siteListHeight + 8
	const actionWidth = (siteListWidth - 8) / 2
	edit := app.control("BUTTON", "編集", push, idEditService, pageMargin, actionsTop, actionWidth, 30, false)
	drop := app.control("BUTTON", "削除", push, idDropService, pageMargin+actionWidth+8, actionsTop, actionWidth, 30, false)
	ui.addService = app.control("BUTTON", "サービスを追加", push, idAddService, pageMargin, actionsTop+38, siteListWidth, 32, false)
	ui.noServices = app.control("STATIC", "サービスを追加してください。", 0, 0, rulesLeft, 63, rulesWidth, 24, false)

	ui.serviceTitle = app.control("STATIC", "", staticEllipsis, 0, rulesLeft, 24, 288, 28, true)
	ui.serviceHostsText = app.control("STATIC", "", 0x000d, idHostsSummary, rulesLeft, 81, rulesWidth, 24, false) // SS_OWNERDRAW
	ui.finalURLCheck = app.control("BUTTON", "削除前に最終遷移先を確認する", checkbox, idFinalURLCheck,
		rulesLeft, 108, rulesWidth, 28, false)
	ui.serviceView = []uintptr{
		edit, drop,
		ui.serviceTitle,
		app.control("STATIC", "対象のホスト", 0, 0, rulesLeft, 58, rulesWidth, 24, true),
		ui.serviceHostsText,
		ui.finalURLCheck,
	}

	const editorWidth = serviceEditorWidth - rulesLeft - pageMargin
	ui.serviceEditor = []uintptr{
		app.control("STATIC", "サービスを追加", 0, 0, rulesLeft, 24, 288, 28, true),
	}
	ui.serviceNameLabel = app.control("STATIC", "サービス名", 0, 0, rulesLeft, 58, editorWidth, 24, false)
	ui.serviceEditor = append(ui.serviceEditor, ui.serviceNameLabel)
	ui.serviceName = app.control("EDIT", "", serviceTextStyle, idServiceName, rulesLeft, 83, editorWidth, 27, false)
	ui.serviceEditor = append(ui.serviceEditor, ui.serviceName)
	ui.serviceHostLabel = app.control("STATIC", "対象のホスト名・URL", 0, 0, rulesLeft, 115, editorWidth, 24, false)
	ui.serviceEditor = append(ui.serviceEditor, ui.serviceHostLabel)
	ui.serviceHosts = app.control("EDIT", "", serviceLinesStyle, idServiceHost, rulesLeft, 140, editorWidth, 73, false)
	ui.serviceEditor = append(ui.serviceEditor, ui.serviceHosts)
	ui.serviceHostsHelp = app.control("STATIC", "*.example.com は本体・全階層に一致。正規表現は /.../。", 0, 0, rulesLeft, 217, editorWidth, 23, false)
	ui.serviceEditor = append(ui.serviceEditor, ui.serviceHostsHelp)
	ui.serviceParameterLabel = app.control("STATIC", "パラメータ名", 0, 0, rulesLeft, 247, editorWidth-158, 24, false)
	ui.serviceEditor = append(ui.serviceEditor, ui.serviceParameterLabel)
	ui.serviceParameters = app.control("EDIT", "", serviceLinesStyle, idServiceKeys, rulesLeft, 273, editorWidth, 90, false)
	ui.regexHelpButton = app.control("BUTTON", "正規表現のヘルプ", push, idRegexHelp,
		rulesLeft+editorWidth-148, 239, 148, 30, false)
	ui.serviceEditor = append(ui.serviceEditor, ui.serviceParameters,
		ui.regexHelpButton,
		app.control("STATIC", "1 行に 1 件。説明を付ける場合は 名前:説明 と入力。", 0, 0, rulesLeft, 367, editorWidth, 24, false),
		app.control("BUTTON", "保存", push, idSaveService, rulesLeft, 404, 108, 32, false),
		app.control("BUTTON", "キャンセル", push, idCancelEdit, rulesLeft+120, 404, 108, 32, false))
	for _, field := range []uintptr{ui.serviceName, ui.serviceHosts, ui.serviceParameters} {
		sendMessage.Call(field, editLimitText, core.MaxSettingsBytes, 0)
	}
	ui.serviceParameterHelp = ui.serviceEditor[9]
}

func (app *application) buildRegexHelpPage() {
	ui := &app.ui
	const left, width = pageMargin, mainWidth - 2*pageMargin
	app.control("STATIC", "正規表現のヘルプ", 0, 0, left, 24, 288, 28, true)
	ui.regexHelpBack = app.control("BUTTON", "戻る", push, idRegexHelpBack, mainWidth-pageMargin-88, 16, 88, 32, false)
	app.control("STATIC", "正規表現は 1 行に 1 つずつ入力します。", 0, 0, left, 70, width, 24, false)
	app.control("STATIC", "正規表現の前後を / で囲みます。", 0, 0, left, 99, width, 24, false)
	app.control("STATIC", "パラメータ名全体が一致すると削除されます。", 0, 0, left, 128, width, 24, false)
	app.control("STATIC", "入力例", 0, 0, left, 177, width, 24, true)
	app.control("STATIC", "/(utm|pk)_[a-z]+/", staticNoPrefix, 0, left, 208, width, 24, false)
	app.control("STATIC", "utm_source や pk_campaign に一致します。", 0, 0, left, 236, width, 24, false)
	app.control("STATIC", "/track_[0-9]{2,4}/", staticNoPrefix, 0, left, 281, width, 24, false)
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
	showWindow.Call(ui.serviceView[1], boolArg(visible && selected && !ui.editingService && !ui.commonSelected)*5)
	for _, control := range ui.serviceView[3:6] {
		showWindow.Call(control, boolArg(visible && selected && !ui.editingService && !ui.commonSelected)*5)
	}
	for _, control := range ui.serviceEditor {
		showWindow.Call(control, boolArg(visible && ui.editingService)*5)
	}
	if ui.editingCommon {
		for _, control := range []uintptr{ui.serviceNameLabel, ui.serviceName, ui.serviceHostLabel, ui.serviceHosts, ui.serviceHostsHelp} {
			showWindow.Call(control, 0)
		}
	}
}

func (app *application) selectedService() (core.CustomService, bool) {
	ui := &app.ui
	if ui.commonSelected {
		return app.settings.CommonService(), true
	}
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
		name := service.Name
		if ui.commonSelected {
			name = "共通設定"
		}
		setText.Call(ui.serviceTitle, uintptr(unsafe.Pointer(wide(name))))
		if !ui.commonSelected {
			host, suffix := serviceHostSummary(ui.site, service)
			setText.Call(ui.serviceHostsText, uintptr(unsafe.Pointer(wide(host+suffix))))
			check(ui.finalURLCheck, service.ChecksFinalURL())
		}
	}
	showWindow.Call(ui.note, 5*boolArg(selected && !ui.commonSelected && ui.site == core.YouTube && ui.showsChips()))
	app.showServiceControls(selected)
	app.refreshChipPanel()
}

func serviceHostSummary(site core.Site, service core.CustomService) (host, suffix string) {
	host = core.DefaultHostLabel(site, service.Host)
	if count := len(service.AdditionalHosts); count > 0 {
		suffix = fmt.Sprintf(" 他%d個", count)
	}
	return host, suffix
}

func (app *application) drawServiceHosts(address uintptr) {
	if app.ui.commonSelected {
		return
	}
	service, selected := app.selectedService()
	if !selected {
		return
	}
	var item siteListDrawItem
	readDrawItem.Call(uintptr(unsafe.Pointer(&item)), address, unsafe.Sizeof(item))
	saved, _, _ := saveDC.Call(item.dc)
	if saved == 0 {
		return
	}
	defer restoreDC.Call(item.dc, saved)

	brush, _, _ := getSystemColorBrush.Call(colorWindow)
	ink, _, _ := getSystemColor.Call(8) // COLOR_WINDOWTEXT
	if app.ui.dark {
		brush, ink = darkThemeBrush, darkTextColor
	}
	fillRect.Call(item.dc, uintptr(unsafe.Pointer(&item.bounds)), brush)
	setTextColor.Call(item.dc, ink)
	setBkMode.Call(item.dc, 1) // TRANSPARENT
	font := app.ui.font
	if font == 0 {
		font = stockGUIFont()
	}
	selectGDIFont.Call(item.dc, font)

	const textFlags = 0x0824 // DT_NOPREFIX | DT_SINGLELINE | DT_VCENTER
	hostLabel, suffix := serviceHostSummary(app.ui.site, service)
	host := wide(hostLabel)
	bounds := item.bounds
	if suffix != "" {
		var hostBounds, suffixBounds rect
		suffixText := wide(suffix)
		drawText.Call(item.dc, uintptr(unsafe.Pointer(host)), ^uintptr(0), uintptr(unsafe.Pointer(&hostBounds)), textFlags|0x400) // DT_CALCRECT
		drawText.Call(item.dc, uintptr(unsafe.Pointer(suffixText)), ^uintptr(0), uintptr(unsafe.Pointer(&suffixBounds)), textFlags|0x400)
		suffixStart := min(bounds.left+hostBounds.right, bounds.right-suffixBounds.right)
		suffixArea := bounds
		suffixArea.left = suffixStart
		drawText.Call(item.dc, uintptr(unsafe.Pointer(suffixText)), ^uintptr(0), uintptr(unsafe.Pointer(&suffixArea)), textFlags)
		bounds.right = suffixStart
	}
	drawText.Call(item.dc, uintptr(unsafe.Pointer(host)), ^uintptr(0), uintptr(unsafe.Pointer(&bounds)), textFlags|0x8000) // DT_END_ELLIPSIS
}

func (app *application) beginServiceEdit(add bool) {
	ui := &app.ui
	service, selected := app.selectedService()
	if !add && !selected {
		return
	}
	ui.editingService = true
	ui.editingCommon = !add && ui.commonSelected
	ui.editingIndex = -1
	ui.editingDefault = !add && !ui.commonSelected && ui.site != noDefaultSite
	app.resizeSettingsWindow()
	name, host, keys := "", "", ""
	if !add {
		ui.editingIndex = ui.customIndex
		name = service.Name
		host = strings.Join(service.HostList(), "\r\n")
		entries := service.ParameterEntries()
		for i, entry := range entries {
			entries[i] = core.ParameterEditorLine(entry, app.parameterDescription(service, i, entry))
		}
		keys = strings.Join(entries, "\r\n")
	}
	setText := user32.NewProc("SetWindowTextW")
	title := "サービスを編集"
	if ui.editingCommon {
		title = "共通設定を編集"
	}
	if add {
		title = "サービスを追加"
	}
	setText.Call(ui.serviceEditor[0], uintptr(unsafe.Pointer(wide(title))))
	setText.Call(ui.serviceName, uintptr(unsafe.Pointer(wide(name))))
	setText.Call(ui.serviceHosts, uintptr(unsafe.Pointer(wide(host))))
	setText.Call(ui.serviceParameters, uintptr(unsafe.Pointer(wide(keys))))
	user32.NewProc("EnableWindow").Call(ui.siteList, 0)
	showWindow.Call(ui.note, 0)
	app.layoutServiceEditor()
	app.refreshChipPanel()
	app.showServiceControls(selected)
	focus := ui.serviceName
	if ui.editingCommon {
		focus = ui.serviceParameters
	}
	user32.NewProc("SetFocus").Call(focus)
}

func (app *application) layoutServiceEditor() {
	ui := &app.ui
	moveWindow := user32.NewProc("MoveWindow")
	for _, item := range []struct {
		control               uintptr
		normalY, normalHeight int32
		commonY, commonHeight int32
	}{
		{ui.serviceParameterLabel, 247, 24, 58, 24},
		{ui.serviceParameters, 273, 90, 83, 280},
		{ui.regexHelpButton, 239, 30, 50, 30},
	} {
		for _, existing := range ui.controls {
			if existing.handle == item.control {
				y, height := item.normalY, item.normalHeight
				if ui.editingCommon {
					y, height = item.commonY, item.commonHeight
				}
				moveWindow.Call(item.control, ui.scale(existing.x), ui.vertical(y), ui.scale(existing.width), ui.vertical(height), 1)
				break
			}
		}
	}
}

func (app *application) finishServiceEdit() {
	ui := &app.ui
	ui.editingService = false
	ui.editingCommon = false
	app.layoutServiceEditor()
	app.resizeSettingsWindow()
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
	case idFinalURLCheck:
		selected, exists := app.selectedService()
		if !exists {
			return true
		}
		var next core.Settings
		var err error
		if ui.site == noDefaultSite {
			next, err = app.settings.WithCustomServiceFinalURLCheck(ui.customIndex, finalURLCheckEnabled(ui))
		} else {
			next, err = app.settings.WithDefaultServiceFinalURLCheck(ui.site, finalURLCheckEnabled(ui))
		}
		if err == nil {
			err = app.saveSettings(next)
		}
		if err != nil {
			check(ui.finalURLCheck, selected.ChecksFinalURL())
			errorBox(app.window, "サービス設定を保存できませんでした。", err)
		}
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
		if ui.editingCommon {
			next, err = app.settings.WithCommonServiceEditor(parameters)
		} else if ui.editingDefault {
			next, err = app.settings.WithDefaultServiceEditor(ui.site, name, hosts, parameters)
		} else {
			next, err = app.settings.WithCustomServiceEditor(ui.editingIndex, name, hosts, parameters)
		}
		if err != nil {
			errorBox(app.window, "サービスを保存できませんでした。入力内容を確認してください。", err)
			return true
		}
		if err = app.saveSettings(next); err != nil {
			errorBox(app.window, "サービスを保存できませんでした。", err)
			return true
		}
		if !ui.editingDefault && !ui.editingCommon {
			ui.site = noDefaultSite
			ui.customIndex = ui.editingIndex
			ui.commonSelected = false
			if ui.customIndex < 0 {
				ui.customIndex = next.CustomServiceCount() - 1
				ui.chips.offset = 0
			}
		}
		app.refreshSiteList()
		app.finishServiceEdit()
	case idDropService:
		service, selected := app.selectedService()
		if !selected || ui.commonSelected {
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

func finalURLCheckEnabled(ui *settingsUI) bool {
	checked, _, _ := sendMessage.Call(ui.finalURLCheck, 0x00f0, 0, 0) // BM_GETCHECK
	return checked == 1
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

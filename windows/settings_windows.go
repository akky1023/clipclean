package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"net.neomenia/clipclean/core"
)

const (
	settingsStyle    = 0x00ca0000 // Caption, system menu and minimize button.
	mainWidth        = 640
	preferencesWidth = 442
	settingsHeight   = 404
	pageMargin       = 20
	rulesLeft        = 202
	rulesWidth       = mainWidth - rulesLeft - pageMargin
	rulesTop         = 61
	ruleHeight       = 23
	unknownTop       = settingsHeight - pageMargin - ruleHeight

	cbAddString       = 0x0143
	cbGetCurSel       = 0x0147
	cbSetCurSel       = 0x014e
	cbSetDroppedWidth = 0x0160

	idEmbedded      = 200
	idStartup       = 201
	idExport        = 202
	idImport        = 203
	idUnknown       = 204
	idFont          = 205
	idFontSize      = 206
	idPreferences   = 207
	idBackToRules   = 208
	idSiteSelector  = 209
	idAddService    = 210
	idEditService   = 211
	idDropService   = 212
	idSaveService   = 213
	idCancelEdit    = 214
	idServiceName   = 215
	idServiceHost   = 216
	idServiceKeys   = 217
	idRegexHelp     = 218
	idRegexHelpBack = 219
	firstRule       = 220
	wmStartupDone   = 0x8002
	wmDropdownDone  = 0x8003
)

type rect struct{ left, top, right, bottom int32 }

type settingsControl struct {
	handle              uintptr
	x, y, width, height int32
	heading             bool
}

type dropdownState struct {
	open, accepted bool
}

type settingsUI struct {
	dpi                           int32
	ready                         bool
	dark                          bool
	preferences                   bool
	preferencesStart              int
	regexHelpStart                int
	showingRegexHelp              bool
	preferencesButton, backButton uintptr
	regexHelpButton               uintptr
	regexHelpBack                 uintptr
	appearanceFile                string
	appearance                    appearanceSettings
	font, boldFont                uintptr
	fontChoices                   []string
	fontBox, sizeBox              uintptr
	dropdowns                     [2]dropdownState
	controls                      []settingsControl
	site                          core.Site
	customIndex                   int
	editingCustom                 bool
	editingIndex                  int
	siteList                      uintptr
	siteEntries                   []siteListEntry
	addService                    uintptr
	customView, customEditor      []uintptr
	customName, customHost        uintptr
	customKeys                    uintptr
	customTitle, customHostText   uintptr
	customKeysText                uintptr
	ruleButtons                   []uintptr
	rulesTitle                    uintptr
	unknown, unknownDivider, note uintptr
	embedded, login               uintptr
	startupResult                 chan error
}

func (ui *settingsUI) scale(px int32) uintptr { return uintptr((px*ui.dpi + 48) / 96) }

func (ui *settingsUI) vertical(px int32) uintptr {
	return ui.scale(px + px*int32(ui.appearance.Size-defaultAppearanceSize)/20)
}

func (ui *settingsUI) measureDPI() {
	dc, _, _ := user32.NewProc("GetDC").Call(0)
	dpi, _, _ := gdi32.NewProc("GetDeviceCaps").Call(dc, 88) // LOGPIXELSX
	user32.NewProc("ReleaseDC").Call(0, dc)
	ui.dpi = int32(dpi)
	if ui.dpi <= 0 {
		ui.dpi = 96
	}
}

func (ui *settingsUI) windowSize() (uintptr, uintptr) {
	width := int32(mainWidth)
	if ui.preferences {
		width = preferencesWidth
	}
	bounds := rect{right: int32(ui.scale(width)), bottom: int32(ui.vertical(settingsHeight))}
	user32.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&bounds)), settingsStyle, 0, 0)
	return uintptr(bounds.right - bounds.left), uintptr(bounds.bottom - bounds.top)
}

func (app *application) showWindowPage(preferences bool) {
	if !app.ui.ready {
		app.buildSettings()
		app.ui.ready = true
	}
	minimized, _, _ := user32.NewProc("IsIconic").Call(app.window)
	app.showPreferences(preferences)
	showWindow.Call(app.window, 9) // SW_RESTORE
	if minimized != 0 {
		// Restoring reapplies the previous window size.
		app.resizeSettingsWindow()
	}
	setForegroundWindow.Call(app.window)
	app.focusPageNavigation()
}

func (app *application) control(class, label string, style uintptr, id int, x, y, width, height int32, heading bool) uintptr {
	ui := &app.ui
	child, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(wide(label))),
		0x40000000|style, ui.scale(x), ui.vertical(y), ui.scale(width), ui.vertical(height), app.window, uintptr(id), app.instance, 0) // WS_CHILD
	ui.controls = append(ui.controls, settingsControl{child, x, y, width, height, heading})
	return child
}

const (
	checkbox  = 0x10003  // WS_TABSTOP | BS_AUTOCHECKBOX
	combo     = 0x210203 // WS_VSCROLL | WS_TABSTOP | CBS_HASSTRINGS | CBS_DROPDOWNLIST
	push      = 0x10000  // WS_TABSTOP | BS_PUSHBUTTON
	multiline = 0x2000   // BS_MULTILINE
	separator = 0x10     // SS_ETCHEDHORZ
)

func (app *application) buildSettings() {
	ui := &app.ui
	ui.customIndex = -1
	app.buildRulesPage()
	ui.preferencesStart = len(ui.controls)
	app.buildPreferencesPage()
	ui.regexHelpStart = len(ui.controls)
	app.buildRegexHelpPage()
	app.buildAppearanceChoices()
	app.applyAppearance()
	app.refreshTheme()
	app.refreshSettings()
}

func (app *application) buildRulesPage() {
	ui := &app.ui
	ui.rulesTitle = app.control("STATIC", "削除するパラメータ", 0, 0, rulesLeft, 24, 288, 24, true)
	ui.preferencesButton = app.control("BUTTON", "設定", push, idPreferences, mainWidth-pageMargin-88, 16, 88, 32, false)
	app.buildSiteList()
	maxRules := 0
	for i := 0; i < core.SiteCount(); i++ {
		site := core.Site(i)
		maxRules = max(maxRules, len(site.Rules()))
	}
	for i := 0; i < maxRules; i++ {
		ui.ruleButtons = append(ui.ruleButtons, app.control("BUTTON", "", checkbox,
			firstRule+i, rulesLeft, rulesTop+int32(i)*ruleHeight, rulesWidth, ruleHeight, false))
	}
	noteTop := rulesTop + int32(len(core.YouTube.Rules()))*ruleHeight + 8
	ui.note = app.control("STATIC", "動画IDとプレイリスト自体のIDは常に保持", 0, 0,
		rulesLeft, noteTop, rulesWidth, 26, false)
	app.buildCustomServiceControls()
	ui.unknownDivider = app.control("STATIC", "", separator, 0, rulesLeft, unknownTop-12, rulesWidth, 2, false)
	ui.unknown = app.control("BUTTON", "リストにないパラメータも削除する", checkbox, idUnknown,
		rulesLeft, unknownTop, rulesWidth, ruleHeight, false)
}

func (app *application) buildPreferencesPage() {
	ui := &app.ui
	const left, width = pageMargin, preferencesWidth - 2*pageMargin
	app.control("STATIC", "設定", 0, 0, left, 24, 288, 24, true)
	ui.backButton = app.control("BUTTON", "戻る", push, idBackToRules, preferencesWidth-pageMargin-88, 16, 88, 32, false)

	app.control("STATIC", "動作", 0, 0, left, 66, width, 24, true)
	ui.embedded = app.control("BUTTON", "文章や複数行に含まれるURLも整理する", checkbox|multiline,
		idEmbedded, left, 94, width, 40, false)
	ui.login = app.control("BUTTON", "Windows ログイン時に自動起動", checkbox|multiline,
		idStartup, left, 137, width, 32, false)

	app.control("STATIC", "表示", 0, 0, left, 192, width, 24, true)
	app.control("STATIC", "フォント", 0, 0, left, 227, 118, 24, false)
	ui.fontBox = app.control("COMBOBOX", "", combo, idFont, 144, 223, 278, 180, false)
	app.control("STATIC", "文字サイズ", 0, 0, left, 264, 118, 24, false)
	ui.sizeBox = app.control("COMBOBOX", "", combo, idFontSize, 144, 260, 110, 180, false)

	app.control("STATIC", "設定ファイル", 0, 0, left, 314, width, 24, true)
	app.control("BUTTON", "インポート", push, idImport, left, 349, 128, 32, false)
	app.control("BUTTON", "エクスポート", push, idExport, left+140, 349, 128, 32, false)
}

func (app *application) showPreferences(preferences bool) {
	ui := &app.ui
	resize := ui.preferences != preferences
	ui.preferences = preferences
	if preferences {
		ui.showingRegexHelp = false
	}
	title := "ClipClean"
	start, end := 0, ui.preferencesStart
	if preferences {
		title = "ClipClean の設定"
		start, end = ui.preferencesStart, ui.regexHelpStart
	} else if ui.showingRegexHelp {
		title = "正規表現のヘルプ"
		start, end = ui.regexHelpStart, len(ui.controls)
	}
	for i, control := range ui.controls {
		if i < start || i >= end {
			showWindow.Call(control.handle, 0)
		}
	}
	if resize {
		app.resizeSettingsWindow()
	}
	for _, control := range ui.controls[start:end] {
		// Site-specific visibility is managed by showSite.
		if control.handle != ui.note && control.handle != ui.unknown && control.handle != ui.unknownDivider &&
			control.handle != ui.rulesTitle &&
			!slices.Contains(ui.ruleButtons, control.handle) &&
			!slices.Contains(ui.customView, control.handle) &&
			!slices.Contains(ui.customEditor, control.handle) {
			showWindow.Call(control.handle, 5)
		}
	}
	user32.NewProc("SetWindowTextW").Call(app.window, uintptr(unsafe.Pointer(wide(title))))
	app.refreshSettings()
}

func (app *application) focusPageNavigation() {
	target := app.ui.preferencesButton
	if app.ui.preferences {
		target = app.ui.backButton
	} else if app.ui.showingRegexHelp {
		target = app.ui.regexHelpBack
	} else if app.ui.editingCustom {
		target = app.ui.customName
	}
	user32.NewProc("SetFocus").Call(target)
}

func (app *application) refreshTheme() {
	app.setDarkMode(systemDarkMode())
}

func (app *application) setDarkMode(dark bool) {
	ui := &app.ui
	if ui.dark == dark {
		return
	}
	ui.dark = dark
	controls := make([]uintptr, 0, len(ui.controls))
	for _, control := range ui.controls {
		controls = append(controls, control.handle)
	}
	applyDarkTheme(app.window, controls, dark)
}

func (app *application) buildAppearanceChoices() {
	ui := &app.ui
	sendMessage.Call(ui.fontBox, cbSetDroppedWidth, ui.scale(preferencesWidth-2*pageMargin), 0)
	ui.fontChoices = append([]string{""}, availableFonts(app.window)...)
	for _, font := range ui.fontChoices {
		label := font
		if label == "" {
			label = "Windows 標準"
		}
		addChoice(ui.fontBox, label)
	}
	for _, size := range appearanceSizes {
		addChoice(ui.sizeBox, strconv.Itoa(size)+" pt")
	}
	index := ui.fontIndex()
	ui.appearance.Font = ui.fontChoices[index]
	app.restoreAppearanceChoice(idFont)
	app.restoreAppearanceChoice(idFontSize)
}

func addChoice(combo uintptr, label string) {
	sendMessage.Call(combo, cbAddString, 0, uintptr(unsafe.Pointer(wide(label))))
}

func (app *application) applyAppearance() {
	ui := &app.ui
	font := ui.appearance.createFont(ui.dpi, false)
	bold := ui.appearance.createFont(ui.dpi, true)
	stock := stockGUIFont()
	for _, control := range ui.controls {
		selected := font
		if control.heading && bold != 0 {
			selected = bold
		}
		if selected == 0 {
			selected = stock
		}
		sendMessage.Call(control.handle, 0x0030, selected, 1) // WM_SETFONT
	}
	ui.releaseFonts()
	ui.font, ui.boldFont = font, bold
	sendMessage.Call(ui.siteList, lbSetItemHeight, 0, ui.vertical(siteRowHeight))
}

func (ui *settingsUI) releaseFonts() {
	deleteFont(ui.font)
	deleteFont(ui.boldFont)
}

func (app *application) resizeSettingsWindow() {
	if minimized, _, _ := user32.NewProc("IsIconic").Call(app.window); minimized != 0 {
		return
	}
	width, height := app.ui.windowSize()
	setPosition := user32.NewProc("SetWindowPos")
	setPosition.Call(app.window, 0, 0, 0, width, height, 0x16) // SWP_NOMOVE | SWP_NOZORDER | SWP_NOACTIVATE
}

func (app *application) layoutSettings() {
	ui := &app.ui
	app.resizeSettingsWindow()
	moveWindow := user32.NewProc("MoveWindow")
	for _, control := range ui.controls {
		moveWindow.Call(control.handle, ui.scale(control.x), ui.vertical(control.y),
			ui.scale(control.width), ui.vertical(control.height), 1)
	}
}

func (app *application) refreshSettings() {
	check(app.ui.embedded, app.settings.EmbeddedURLs)
	app.refreshStartupCheckbox()
	if app.ui.showingRegexHelp {
		return
	}
	if app.ui.customIndex >= 0 && app.ui.customIndex < app.settings.CustomServiceCount() {
		app.showCustomService(app.ui.customIndex)
	} else {
		app.showSite(app.ui.site)
	}
}

func (app *application) showSite(site core.Site) {
	ui := &app.ui
	ui.site = site
	ui.customIndex = -1
	ui.selectSiteListRow(site)
	if !ui.preferences && !ui.editingCustom {
		showWindow.Call(ui.rulesTitle, 5)
	} else {
		showWindow.Call(ui.rulesTitle, 0)
	}
	app.showCustomServiceControls(false)
	setText := user32.NewProc("SetWindowTextW")
	rules := site.Rules()
	for i, button := range ui.ruleButtons {
		if i >= len(rules) {
			showWindow.Call(button, 0)
			continue
		}
		setText.Call(button, uintptr(unsafe.Pointer(wide(rules[i].Label))))
		check(button, app.settings.Removes(site, rules[i]))
		if !ui.preferences && !ui.editingCustom {
			showWindow.Call(button, 5)
		}
	}
	app.showUnknownOption(app.settings.RemovesUnknown(site))
	var noteVisibility uintptr
	if site == core.YouTube && !ui.preferences && !ui.editingCustom {
		noteVisibility = 5 // SW_SHOW
	}
	showWindow.Call(ui.note, noteVisibility)
}

func (app *application) showUnknownOption(checked bool) {
	ui := &app.ui
	check(ui.unknown, checked)
	visibility := boolArg(!ui.preferences && !ui.editingCustom) * 5 // SW_SHOW
	showWindow.Call(ui.unknownDivider, visibility)
	showWindow.Call(ui.unknown, visibility)
}

func check(button uintptr, checked bool) {
	sendMessage.Call(button, 0x00f1, boolArg(checked), 0) // BM_SETCHECK
}

func boolArg(value bool) uintptr {
	if value {
		return 1
	}
	return 0
}

func (app *application) settingsCommand(id, notification int, control uintptr) {
	if id == idSiteSelector && control == app.ui.siteList && control != 0 {
		if notification == lbnSelectionChange {
			app.selectSiteFromList()
		}
		return
	}
	if isDropdownID(id) && control != 0 {
		app.dropdownCommand(id, notification)
		return
	}
	if notification != 0 || control == 0 {
		return
	}
	if app.customServiceCommand(id) {
		return
	}
	selected, _, _ := sendMessage.Call(control, 0x00f0, 0, 0) // BM_GETCHECK
	enabled := selected == 1
	site := app.ui.site
	next := app.settings
	var err error
	switch {
	case id == idPreferences || id == idBackToRules:
		app.showPreferences(id == idPreferences)
		app.focusPageNavigation()
		return
	case id == idEmbedded:
		next.EmbeddedURLs = enabled
	case id == idStartup:
		app.changeStartup(enabled)
		return
	case id == idImport || id == idExport:
		app.transferSettings(id == idExport)
		return
	case id == idUnknown && app.ui.customIndex >= 0:
		next, err = next.WithCustomServiceRemovedUnknown(app.ui.customIndex, enabled)
	case id == idUnknown:
		next = next.WithRemovedUnknown(site, enabled)
	case app.ui.customIndex < 0 && id >= firstRule && id < firstRule+len(site.Rules()):
		next = next.WithRemoved(site, site.Rules()[id-firstRule], enabled)
	default:
		return
	}
	if err == nil {
		err = app.saveSettings(next)
	}
	if err != nil {
		check(control, !enabled)
		errorBox(app.window, "設定を保存できませんでした。", err)
	}
}

func (app *application) dropdownCommand(id, notification int) {
	dropdown := &app.ui.dropdowns[dropdownIndex(id)]
	switch notification {
	case 1: // CBN_SELCHANGE
		if !dropdown.open {
			app.saveAppearanceSelection(id)
		}
	case 7: // CBN_DROPDOWN
		*dropdown = dropdownState{open: true}
	case 8: // CBN_CLOSEUP
		// Wait until the combo box has finished sending selection notifications.
		postMessage.Call(app.window, wmDropdownDone, uintptr(id), 0)
	case 9: // CBN_SELENDOK
		dropdown.accepted = true
	case 10: // CBN_SELENDCANCEL
		dropdown.accepted = false
	}
}

func (app *application) finishDropdown(id int) {
	if !isDropdownID(id) {
		return
	}
	dropdown := &app.ui.dropdowns[dropdownIndex(id)]
	dropdown.open = false
	if dropdown.accepted {
		app.saveAppearanceSelection(id)
	} else {
		app.restoreAppearanceChoice(id)
	}
}

func isDropdownID(id int) bool {
	return id == idFont || id == idFontSize
}

func dropdownIndex(id int) int {
	return id - idFont
}

func (app *application) saveAppearanceSelection(id int) {
	ui := &app.ui
	next := ui.appearance
	if id == idFont {
		index, _, _ := sendMessage.Call(ui.fontBox, cbGetCurSel, 0, 0)
		if index >= uintptr(len(ui.fontChoices)) {
			return
		}
		next.Font = ui.fontChoices[index]
	} else {
		index, _, _ := sendMessage.Call(ui.sizeBox, cbGetCurSel, 0, 0)
		if index >= uintptr(len(appearanceSizes)) {
			return
		}
		next.Size = appearanceSizes[index]
	}
	if next == ui.appearance {
		return
	}
	if err := writeAppearance(ui.appearanceFile, next); err != nil {
		app.restoreAppearanceChoice(id)
		errorBox(app.window, "表示設定を保存できませんでした。", err)
		return
	}
	sizeChanged := next.Size != ui.appearance.Size
	ui.appearance = next
	app.applyAppearance()
	if sizeChanged {
		app.layoutSettings()
	}
}

func (app *application) restoreAppearanceChoice(id int) {
	ui := &app.ui
	if id == idFont {
		sendMessage.Call(ui.fontBox, cbSetCurSel, uintptr(ui.fontIndex()), 0)
	} else {
		sendMessage.Call(ui.sizeBox, cbSetCurSel, uintptr(slices.Index(appearanceSizes[:], ui.appearance.Size)), 0)
	}
}

func (ui *settingsUI) fontIndex() int {
	return max(0, slices.IndexFunc(ui.fontChoices, func(name string) bool {
		return strings.EqualFold(name, ui.appearance.Font)
	}))
}

func (app *application) saveSettings(next core.Settings) error {
	if err := writeSettings(app.settingsFile, next); err != nil {
		return err
	}
	app.settings = next
	return nil
}

func readSettings(path string) (core.Settings, error) {
	file, err := os.Open(path)
	if err != nil {
		return core.Settings{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, core.MaxSettingsBytes+1))
	if err != nil {
		return core.Settings{}, err
	}
	return core.DecodeSettings(data)
}

func writeSettings(path string, settings core.Settings) error {
	return writeSettingsData(path, core.EncodeSettings(settings))
}

func writeSettingsData(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".clipclean-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return windows.MoveFileEx(wide(file.Name()), wide(path), windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

type openFileName struct {
	size                         uint32
	owner, instance              uintptr
	filter, customFilter         *uint16
	maxCustomFilter, filterIndex uint32
	file                         *uint16
	maxFile                      uint32
	fileTitle                    *uint16
	maxFileTitle                 uint32
	initialDir, title            *uint16
	flags                        uint32
	fileOffset, fileExtension    uint16
	defaultExt                   *uint16
	customData, hook             uintptr
	templateName                 *uint16
	reserved                     uintptr
	reservedFlags, flagsEx       uint32
}

func chooseJSON(window uintptr, export bool) (string, error) {
	dialog := windows.NewLazySystemDLL("comdlg32.dll")
	filter := utf16Filter
	filename := make([]uint16, 32768)
	options := openFileName{
		owner: window, filter: &filter[0], file: &filename[0], maxFile: uint32(len(filename)),
		flags:      0x080808, // OFN_EXPLORER | OFN_PATHMUSTEXIST | OFN_NOCHANGEDIR
		defaultExt: wide("json"),
	}
	options.size = uint32(unsafe.Sizeof(options))
	method := "GetOpenFileNameW"
	if export {
		copy(filename, windows.StringToUTF16("clipclean-settings.json"))
		method = "GetSaveFileNameW"
		options.flags |= 2 // OFN_OVERWRITEPROMPT
	} else {
		options.flags |= 0x1000 // OFN_FILEMUSTEXIST
	}
	result, _, _ := dialog.NewProc(method).Call(uintptr(unsafe.Pointer(&options)))
	if result != 0 {
		return windows.UTF16ToString(filename), nil
	}
	if code, _, _ := dialog.NewProc("CommDlgExtendedError").Call(); code != 0 {
		return "", fmt.Errorf("ファイル選択エラー (0x%x)", code)
	}
	return "", nil // The dialog was cancelled.
}

var utf16Filter = windows.StringToUTF16("JSON 設定ファイル|*.json|すべてのファイル|*.*|")

func init() {
	for i := range utf16Filter {
		if utf16Filter[i] == '|' {
			utf16Filter[i] = 0
		}
	}
}

func (app *application) transferSettings(export bool) {
	path, err := chooseJSON(app.window, export)
	if err == nil && path == "" {
		return
	}
	switch {
	case export:
		if err == nil {
			err = writeSettings(path, app.settings)
		}
		if err != nil {
			errorBox(app.window, "設定をエクスポートできませんでした。", err)
		}
	default:
		var next core.Settings
		selectedHost := ""
		if app.ui.customIndex >= 0 && app.ui.customIndex < app.settings.CustomServiceCount() {
			selectedHost = strings.TrimPrefix(app.settings.CustomService(app.ui.customIndex).Host, "www.")
		}
		if err == nil {
			next, err = readSettings(path)
		}
		if err == nil && messageBox(app.window, "設定をインポート",
			"現在のURL整理設定を置き換えますか？", 0x124) == 6 {
			err = app.saveSettings(next)
			if err == nil {
				app.ui.customIndex = -1
				for i := 0; selectedHost != "" && i < next.CustomServiceCount(); i++ {
					if slices.ContainsFunc(next.CustomService(i).HostList(), func(host string) bool {
						return strings.TrimPrefix(host, "www.") == selectedHost
					}) {
						app.ui.customIndex = i
						break
					}
				}
				app.ui.editingCustom = false
				user32.NewProc("EnableWindow").Call(app.ui.siteList, 1)
				app.refreshSiteList()
				app.refreshSettings()
			}
		}
		if err != nil {
			errorBox(app.window, "設定をインポートできませんでした。", err)
		}
	}
}

type startup struct {
	executable, shortcut string
}

func findStartup() startup {
	executable, _ := os.Executable()
	directory, _ := windows.KnownFolderPath(windows.FOLDERID_Startup, 0)
	if directory == "" {
		return startup{}
	}
	return startup{executable, filepath.Join(directory, "ClipClean.lnk")}
}

func (s startup) available() bool {
	return s.shortcut != "" && strings.EqualFold(filepath.Base(s.executable), "ClipClean.exe")
}

func (s startup) registered() bool {
	info, err := os.Stat(s.shortcut)
	return err == nil && info.Mode().IsRegular()
}

func (s startup) set(enabled bool) error {
	if !enabled {
		if err := os.Remove(s.shortcut); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}

	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	const createLink = `
$ErrorActionPreference = 'Stop'
$shortcut = (New-Object -ComObject WScript.Shell).CreateShortcut($env:CLIPCLEAN_LINK)
$shortcut.TargetPath = $env:CLIPCLEAN_EXE
$shortcut.WorkingDirectory = [System.IO.Path]::GetDirectoryName($env:CLIPCLEAN_EXE)
$shortcut.Description = 'ClipClean'
$shortcut.Save()
`
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"),
		"-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", createLink)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Env = append(os.Environ(), "CLIPCLEAN_LINK="+s.shortcut, "CLIPCLEAN_EXE="+s.executable)
	return cmd.Run()
}

func (app *application) changeStartup(enabled bool) {
	if !app.startup.available() || app.ui.startupResult != nil {
		return
	}
	done := make(chan error, 1)
	app.ui.startupResult = done
	app.refreshStartupCheckbox()
	go func() {
		done <- app.startup.set(enabled)
		postMessage.Call(app.window, wmStartupDone, 0, 0)
	}()
}

func (app *application) finishStartup() {
	var err error
	select {
	case err = <-app.ui.startupResult:
	default:
		return
	}
	app.ui.startupResult = nil
	app.refreshStartupCheckbox()
	if err != nil {
		errorBox(app.window, "ログイン時の自動起動を設定できませんでした。", err)
	}
}

func (app *application) refreshStartupCheckbox() {
	if app.ui.login != 0 {
		check(app.ui.login, app.startup.registered())
		user32.NewProc("EnableWindow").Call(app.ui.login, boolArg(app.startup.available() && app.ui.startupResult == nil))
	}
}

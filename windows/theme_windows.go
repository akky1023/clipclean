package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	personalizeKey       = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	appsUseLightTheme    = "AppsUseLightTheme"
	spiGetHighContrast   = 0x0042
	hcfHighContrastOn    = 0x00000001
	dwmDarkModeAttribute = 20
	dwmDarkModeLegacy    = 19
	darkWindowColor      = 0x00202020
	darkInputColor       = 0x00303030
	darkOutlineColor     = 0x00707070
	darkTextColor        = 0x00f2f2f2
	darkDisabledText     = 0x00909090
)

type highContrast struct {
	size          uint32
	flags         uint32
	defaultScheme *uint16
}

type comboBoxInfo struct {
	size                    uint32
	item, button            rect
	buttonState             uint32
	combo, itemWindow, list uintptr
}

var darkThemeEnabled bool

func systemDarkMode() bool {
	if highContrastEnabled() {
		return false
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, personalizeKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()

	value, valueType, err := key.GetIntegerValue(appsUseLightTheme)
	if err != nil || valueType != registry.DWORD {
		return false
	}
	return value == 0
}

func highContrastEnabled() bool {
	value := highContrast{size: uint32(unsafe.Sizeof(highContrast{}))}
	result, _, _ := user32.NewProc("SystemParametersInfoW").Call(
		spiGetHighContrast,
		uintptr(value.size),
		uintptr(unsafe.Pointer(&value)),
		0,
	)
	return result != 0 && value.flags&hcfHighContrastOn != 0
}

func applyDarkTheme(window uintptr, controls []uintptr, dark bool) {
	dark = dark && !highContrastEnabled()
	darkThemeEnabled = dark
	if dark {
		ensureDarkBrush()
	}

	setDarkTitleBar(window, dark)
	setWindowTheme := windows.NewLazySystemDLL("uxtheme.dll").NewProc("SetWindowTheme")
	for _, control := range controls {
		if control == 0 {
			continue
		}
		comboBox := isComboBox(control)
		if dark {
			theme := "DarkMode_Explorer"
			if comboBox {
				theme = "DarkMode_CFD"
			}
			setThemeName(setWindowTheme, control, theme)
		} else {
			setThemeName(setWindowTheme, control, "")
		}
		if comboBox {
			applyComboListTheme(control, setWindowTheme, dark)
		}
	}
	user32.NewProc("RedrawWindow").Call(window, 0, 0, 0x0004|0x0101|0x0080|0x0400) // ERASE | INVALIDATE | FRAME | ALLCHILDREN
}

func isComboBox(control uintptr) bool {
	var className [32]uint16
	length, _, _ := user32.NewProc("GetClassNameW").Call(
		control,
		uintptr(unsafe.Pointer(&className[0])),
		uintptr(len(className)),
	)
	return windows.UTF16ToString(className[:length]) == "ComboBox"
}

func setThemeName(proc *windows.LazyProc, control uintptr, name string) {
	if name == "" {
		proc.Call(control, 0, 0)
		return
	}
	proc.Call(control, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(name))), 0)
}

func applyComboListTheme(control uintptr, setWindowTheme *windows.LazyProc, dark bool) {
	info := comboBoxInfo{size: uint32(unsafe.Sizeof(comboBoxInfo{}))}
	result, _, _ := user32.NewProc("GetComboBoxInfo").Call(
		control,
		uintptr(unsafe.Pointer(&info)),
	)
	if result == 0 || info.list == 0 {
		return
	}
	if dark {
		setThemeName(setWindowTheme, info.list, "DarkMode_Explorer")
		return
	}
	setThemeName(setWindowTheme, info.list, "")
}

func setDarkTitleBar(window uintptr, dark bool) {
	dwmapi := windows.NewLazySystemDLL("dwmapi.dll")
	value := int32(0)
	if dark {
		value = 1
	}
	for _, attribute := range [...]uintptr{dwmDarkModeAttribute, dwmDarkModeLegacy} {
		result, _, _ := dwmapi.NewProc("DwmSetWindowAttribute").Call(
			window,
			attribute,
			uintptr(unsafe.Pointer(&value)),
			unsafe.Sizeof(value),
		)
		if result == 0 {
			return
		}
	}
}

func paintDarkBackground(dc uintptr, bounds *rect) {
	if !darkThemeEnabled || dc == 0 || bounds == nil {
		return
	}
	ensureDarkBrush()
	if darkThemeBrush != 0 {
		user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(bounds)), darkThemeBrush)
	}
}

func (app *application) drawDarkPushButton(address uintptr) {
	var item siteListDrawItem
	readDrawItem.Call(uintptr(unsafe.Pointer(&item)), address, unsafe.Sizeof(item))
	saved, _, _ := saveDC.Call(item.dc)
	if saved == 0 {
		return
	}
	defer restoreDC.Call(item.dc, saved)

	const pressed, disabled, focused, hot, noFocusRect = 0x01, 0x04, 0x10, 0x40, 0x200
	fill, ink := uintptr(darkInputColor), uintptr(darkTextColor)
	switch {
	case item.state&disabled != 0:
		ink = darkDisabledText
	case item.state&pressed != 0:
		fill = 0x00484848
	case item.state&hot != 0:
		fill = 0x003c3c3c
	}

	bounds := item.bounds
	paintDarkBackground(item.dc, &bounds)
	brush, _, _ := gdi32.NewProc("CreateSolidBrush").Call(fill)
	pen, _, _ := gdi32.NewProc("CreatePen").Call(0, 1, darkOutlineColor)
	previousBrush, _, _ := selectGDIFont.Call(item.dc, brush)
	previousPen, _, _ := selectGDIFont.Call(item.dc, pen)
	radius := app.ui.scale(8)
	gdi32.NewProc("RoundRect").Call(item.dc, uintptr(bounds.left), uintptr(bounds.top),
		uintptr(bounds.right), uintptr(bounds.bottom), radius, radius)
	selectGDIFont.Call(item.dc, previousPen)
	selectGDIFont.Call(item.dc, previousBrush)
	gdi32.NewProc("DeleteObject").Call(pen)
	gdi32.NewProc("DeleteObject").Call(brush)

	font := app.ui.font
	if font == 0 {
		font = stockGUIFont()
	}
	selectGDIFont.Call(item.dc, font)
	setTextColor.Call(item.dc, ink)
	setBkMode.Call(item.dc, 1) // TRANSPARENT
	drawText.Call(item.dc, uintptr(unsafe.Pointer(wide(windowText(item.window)))), ^uintptr(0),
		uintptr(unsafe.Pointer(&bounds)), 0x0825) // DT_NOPREFIX | DT_SINGLELINE | DT_VCENTER | DT_CENTER
	if item.state&(focused|noFocusRect) == focused {
		inset := int32(app.ui.scale(4))
		bounds.left += inset
		bounds.top += inset
		bounds.right -= inset
		bounds.bottom -= inset
		drawFocusRect.Call(item.dc, uintptr(unsafe.Pointer(&bounds)))
	}
}

func colorDarkControl(dc, child uintptr) uintptr {
	if !darkThemeEnabled || dc == 0 {
		return 0
	}
	ensureDarkBrush()
	if darkThemeBrush == 0 {
		return 0
	}
	setDarkControlColors(dc, child, darkWindowColor)
	return darkThemeBrush
}

var darkThemeBrush uintptr
var darkInputBrush uintptr

func ensureDarkBrush() {
	if darkThemeBrush == 0 {
		darkThemeBrush, _, _ = gdi32.NewProc("CreateSolidBrush").Call(darkWindowColor)
	}
}

func colorDarkInput(dc, child uintptr) uintptr {
	if !darkThemeEnabled || dc == 0 {
		return 0
	}
	if darkInputBrush == 0 {
		darkInputBrush, _, _ = gdi32.NewProc("CreateSolidBrush").Call(darkInputColor)
	}
	if darkInputBrush == 0 {
		return colorDarkControl(dc, child)
	}
	setDarkControlColors(dc, child, darkInputColor)
	return darkInputBrush
}

func setDarkControlColors(dc, child uintptr, background uintptr) {
	textColor := uintptr(darkTextColor)
	if enabled, _, _ := user32.NewProc("IsWindowEnabled").Call(child); enabled == 0 {
		textColor = darkDisabledText
	}
	gdi32.NewProc("SetTextColor").Call(dc, textColor)
	gdi32.NewProc("SetBkColor").Call(dc, background)
}

func releaseDarkTheme() {
	if darkThemeBrush != 0 {
		gdi32.NewProc("DeleteObject").Call(darkThemeBrush)
		darkThemeBrush = 0
	}
	if darkInputBrush != 0 {
		gdi32.NewProc("DeleteObject").Call(darkInputBrush)
		darkInputBrush = 0
	}
	darkThemeEnabled = false
}

package main

import (
	"encoding/json"
	"io"
	"os"
	"slices"
	"sort"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const defaultAppearanceSize = 10

var appearanceSizes = [...]int{9, 10, 11, 12, 13, 14}

var (
	gdi32            = windows.NewLazySystemDLL("gdi32.dll")
	enumFontCallback = syscall.NewCallback(collectFont)
)

type appearanceSettings struct {
	Font                      string `json:"font"`
	Size                      int    `json:"size"`
	DisableParameterAnimation bool   `json:"disableParameterAnimation,omitempty"`
}

type appearanceFile struct {
	Version int                `json:"version"`
	Value   appearanceSettings `json:"appearance"`
}

type logFont struct {
	Height, Width, Escapement, Orientation, Weight int32
	Italic, Underline, StrikeOut, CharSet          byte
	OutPrecision, ClipPrecision, Quality           byte
	PitchAndFamily                                 byte
	FaceName                                       [32]uint16
}

type nonClientMetrics struct {
	Size                                                                uint32
	BorderWidth, ScrollWidth, ScrollHeight, CaptionWidth, CaptionHeight int32
	CaptionFont                                                         logFont
	SmallCaptionWidth, SmallCaptionHeight                               int32
	SmallCaptionFont                                                    logFont
	MenuWidth, MenuHeight                                               int32
	MenuFont, StatusFont, MessageFont                                   logFont
	PaddedBorderWidth                                                   int32
}

func readAppearance(path string) appearanceSettings {
	defaults := appearanceSettings{Size: defaultAppearanceSize}
	file, err := os.Open(path)
	if err != nil {
		return defaults
	}
	defer file.Close()
	const maxBytes = 4096
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil || len(data) > maxBytes {
		return defaults
	}
	var saved appearanceFile
	if json.Unmarshal(data, &saved) != nil || saved.Version != 1 || !validAppearance(saved.Value) {
		return defaults
	}
	return saved.Value
}

func validAppearance(value appearanceSettings) bool {
	return slices.Contains(appearanceSizes[:], value.Size) &&
		!strings.ContainsRune(value.Font, '\x00') && !strings.HasPrefix(value.Font, "@") &&
		len(utf16.Encode([]rune(value.Font))) <= 31
}

func writeAppearance(path string, value appearanceSettings) error {
	if !validAppearance(value) {
		return syscall.EINVAL
	}
	data, err := json.MarshalIndent(appearanceFile{Version: 1, Value: value}, "", "  ")
	if err != nil {
		return err
	}
	return writeSettingsData(path, append(data, '\n'))
}

func availableFonts(window uintptr) []string {
	dc, _, _ := user32.NewProc("GetDC").Call(window)
	if dc == 0 {
		return nil
	}
	defer user32.NewProc("ReleaseDC").Call(window, dc)

	fonts := make(map[string]string)
	var query logFont
	query.CharSet = 1 // DEFAULT_CHARSET
	gdi32.NewProc("EnumFontFamiliesExW").Call(dc, uintptr(unsafe.Pointer(&query)), enumFontCallback,
		uintptr(unsafe.Pointer(&fonts)), 0)

	result := make([]string, 0, len(fonts))
	for _, name := range fonts {
		result = append(result, name)
	}
	sort.Slice(result, func(i, j int) bool {
		return strings.ToLower(result[i]) < strings.ToLower(result[j])
	})
	return result
}

func collectFont(font *logFont, _ uintptr, kind uint32, output *map[string]string) uintptr {
	const rasterFont, symbolCharset = 1, 2
	name := windows.UTF16ToString(font.FaceName[:])
	if kind&rasterFont == 0 && font.CharSet != symbolCharset && name != "" && !strings.HasPrefix(name, "@") {
		key := strings.ToLower(name)
		if _, exists := (*output)[key]; !exists {
			(*output)[key] = name
		}
	}
	return 1
}

func (value appearanceSettings) createFont(dpi int32, bold bool) uintptr {
	if dpi <= 0 {
		dpi = 96
	}
	size := value.Size
	if size <= 0 {
		size = defaultAppearanceSize
	}
	height := max(1, (int32(size)*dpi+36)/72)
	weight := int32(400)
	if bold {
		weight = 700
	}

	var face [32]uint16
	if value.Font != "" && len(utf16.Encode([]rune(value.Font))) <= len(face)-1 {
		copy(face[:], windows.StringToUTF16(value.Font))
	} else {
		var metrics nonClientMetrics
		metrics.Size = uint32(unsafe.Sizeof(metrics))
		result, _, _ := user32.NewProc("SystemParametersInfoW").Call(
			0x0029, uintptr(metrics.Size), uintptr(unsafe.Pointer(&metrics)), 0,
		)
		if result != 0 {
			copy(face[:], metrics.MessageFont.FaceName[:])
		} else {
			stock := stockGUIFont()
			var stockFont logFont
			gdi32.NewProc("GetObjectW").Call(stock, unsafe.Sizeof(stockFont), uintptr(unsafe.Pointer(&stockFont)))
			copy(face[:], stockFont.FaceName[:])
		}
	}
	font, _, _ := gdi32.NewProc("CreateFontW").Call(
		uintptr(uint32(-height)), 0, 0, 0, uintptr(weight), 0, 0, 0,
		1, 0, 0, 0, 0, uintptr(unsafe.Pointer(&face[0])),
	)
	return font
}

func stockGUIFont() uintptr {
	font, _, _ := gdi32.NewProc("GetStockObject").Call(17) // DEFAULT_GUI_FONT
	return font
}

func deleteFont(font uintptr) {
	if font != 0 {
		gdi32.NewProc("DeleteObject").Call(font)
	}
}

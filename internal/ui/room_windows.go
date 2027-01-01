package ui

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// roomFor makes a height fit a small screen: without the taskbar, the title bar
// and with everything as large as the user set it.
func roomFor(height float32) float32 {
	user32 := windows.NewLazySystemDLL("user32.dll")
	var area struct{ left, top, right, bottom int32 }
	if ok, _, _ := user32.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&area)), 0); ok == 0 { // SPI_GETWORKAREA
		return height
	}
	scale := float32(1)
	if p := user32.NewProc("GetDpiForSystem"); p.Find() == nil {
		if dpi, _, _ := p.Call(); dpi > 0 {
			scale = float32(dpi) / 96
		}
	}
	return max(480, min(height, float32(area.bottom-area.top)/scale-48))
}

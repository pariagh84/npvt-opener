package ui

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// opened receives files that the app is asked to open.
var opened = make(chan string, 8)

var (
	getOpenFileName     = windows.NewLazySystemDLL("comdlg32.dll").NewProc("GetOpenFileNameW")
	getForegroundWindow = windows.NewLazySystemDLL("user32.dll").NewProc("GetForegroundWindow")
)

type openFileName struct {
	size                   uint32
	owner, instance        uintptr
	filter, customFilter   *uint16
	maxCustom, filterIndex uint32
	file                   *uint16
	maxFile                uint32
	fileTitle              *uint16
	maxTitle               uint32
	dir, title             *uint16
	flags                  uint32
	offset, extension      uint16
	defExt                 *uint16
	custData, hook         uintptr
	template               *uint16
	reserved               uintptr
	reserved2, flagsEx     uint32
}

// chooseFile shows the Windows file window; "" means cancelled.
func chooseFile() (string, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var filter []uint16
	for _, s := range []string{"NPV Tunnel files", "*.npvt", "All files", "*.*"} {
		u, _ := syscall.UTF16FromString(s)
		filter = append(filter, u...)
	}
	filter = append(filter, 0)
	buf := make([]uint16, 32768)
	owner, _, _ := getForegroundWindow.Call()
	o := openFileName{owner: owner, filter: &filter[0], file: &buf[0], maxFile: uint32(len(buf)), flags: 0x80000 | 0x1000 | 8} // the new look, must exist, keep the working folder
	o.size = uint32(unsafe.Sizeof(o))
	if ok, _, _ := getOpenFileName.Call(uintptr(unsafe.Pointer(&o))); ok == 0 {
		return "", true
	}
	return syscall.UTF16ToString(buf), true
}

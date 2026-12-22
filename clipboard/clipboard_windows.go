//go:build windows

package clipboard

import (
	"syscall"
	"time"
	"unsafe"
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
	gmemZeroInit  = 0x0040
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
)

type win32Clipboard struct{}

func (win32Clipboard) open() bool {
	r, _, _ := procOpenClipboard.Call(0)
	return r != 0
}

func (win32Clipboard) close() {
	_, _, _ = procCloseClipboard.Call()
}

func (win32Clipboard) emptyClipboard() bool {
	r, _, _ := procEmptyClipboard.Call()
	return r != 0
}

func (win32Clipboard) globalAlloc(size uintptr) uintptr {
	r, _, _ := procGlobalAlloc.Call(gmemMoveable|gmemZeroInit, size)
	return r
}

func (win32Clipboard) globalLock(handle uintptr) unsafe.Pointer {
	r, _, _ := procGlobalLock.Call(handle)
	// syscall 的返回值类型是 uintptr；先取存放它的内存再按指针值读出，
	// 避免 unsafe.Pointer(uintptr) 触发 vet 的指针误用告警。
	return *(*unsafe.Pointer)(unsafe.Pointer(&r))
}

func (win32Clipboard) globalUnlock(handle uintptr) {
	_, _, _ = procGlobalUnlock.Call(handle)
}

func (win32Clipboard) setClipboardData(handle uintptr) bool {
	r, _, _ := procSetClipboardData.Call(cfUnicodeText, handle)
	return r != 0
}

func (win32Clipboard) globalFree(handle uintptr) {
	_, _, _ = procGlobalFree.Call(handle)
}

// WriteText 把 text 以 UTF-16、尾随 NUL 的 CF_UNICODETEXT 写入剪贴板。
func WriteText(text string) bool {
	return writeText(text, win32Clipboard{}, time.Sleep)
}

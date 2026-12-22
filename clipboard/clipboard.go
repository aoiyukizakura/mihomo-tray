// Package clipboard 把纯文本以 CF_UNICODETEXT 写入 Windows 剪贴板。
//
// 写入失败只返回 false，不把 Win32 原始错误或剪贴板内容带出边界。
package clipboard

import (
	"runtime"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	openAttempts   = 5
	openRetryDelay = 40 * time.Millisecond
)

// clipboardAPI 是写入流程需要的 Win32 原语，测试用内存 fake 注入。
type clipboardAPI interface {
	open() bool
	close()
	emptyClipboard() bool
	globalAlloc(size uintptr) uintptr
	globalLock(handle uintptr) unsafe.Pointer
	globalUnlock(handle uintptr)
	setClipboardData(handle uintptr) bool
	globalFree(handle uintptr)
}

// writeText 执行空剪贴板 → 分配全局内存 → 复制 UTF-16 文本 → 移交所有权。
//
// 打开可能因其他程序占用而失败，次数与等待总时长固定有界（4 次 40ms）。
// 只有 SetClipboardData 成功才不释放内存：此时所有权归系统。
func writeText(text string, api clipboardAPI, sleep func(time.Duration)) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	opened := false
	for attempt := 0; attempt < openAttempts; attempt++ {
		if api.open() {
			opened = true
			break
		}
		if attempt+1 < openAttempts {
			sleep(openRetryDelay)
		}
	}
	if !opened {
		return false
	}
	defer api.close()

	if !api.emptyClipboard() {
		return false
	}

	units := utf16.Encode([]rune(text))
	handle := api.globalAlloc(uintptr(len(units)+1) * 2)
	if handle == 0 {
		return false
	}
	memory := api.globalLock(handle)
	if memory == nil {
		api.globalFree(handle)
		return false
	}
	dst := unsafe.Slice((*uint16)(memory), len(units)+1)
	copy(dst, units)
	dst[len(units)] = 0
	api.globalUnlock(handle)

	if !api.setClipboardData(handle) {
		api.globalFree(handle)
		return false
	}
	return true
}

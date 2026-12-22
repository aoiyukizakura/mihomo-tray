package clipboard

import (
	"reflect"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"
)

type fakeClipboard struct {
	t *testing.T

	openPattern []bool
	emptyFail   bool
	allocFail   bool
	lockFail    bool
	setFail     bool

	events     []string
	opens      int
	closes     int
	empties    int
	allocSizes []uintptr
	frees      int
	nextHandle uintptr
	memory     map[uintptr]*[]uint16
	handedOff  map[uintptr][]uint16
	lastText   []uint16
}

func newFakeClipboard(t *testing.T) *fakeClipboard {
	t.Helper()
	return &fakeClipboard{
		t:           t,
		openPattern: []bool{true},
		nextHandle:  0x1000,
		memory:      make(map[uintptr]*[]uint16),
		handedOff:   make(map[uintptr][]uint16),
	}
}

func (f *fakeClipboard) open() bool {
	f.events = append(f.events, "open")
	result := f.openPattern[min(f.opens, len(f.openPattern)-1)]
	f.opens++
	return result
}

func (f *fakeClipboard) close() {
	f.events = append(f.events, "close")
	f.closes++
}

func (f *fakeClipboard) emptyClipboard() bool {
	f.events = append(f.events, "empty")
	f.empties++
	return !f.emptyFail
}

func (f *fakeClipboard) globalAlloc(size uintptr) uintptr {
	f.events = append(f.events, "alloc")
	f.allocSizes = append(f.allocSizes, size)
	if f.allocFail {
		return 0
	}
	handle := f.nextHandle
	f.nextHandle += 0x10
	units := (size + 1) / 2
	buf := make([]uint16, units)
	f.memory[handle] = &buf
	return handle
}

func (f *fakeClipboard) globalLock(handle uintptr) unsafe.Pointer {
	f.events = append(f.events, "lock")
	if f.lockFail {
		return nil
	}
	buf, ok := f.memory[handle]
	if !ok || len(*buf) == 0 {
		return nil
	}
	return unsafe.Pointer(&(*buf)[0])
}

func (f *fakeClipboard) globalUnlock(handle uintptr) {
	f.events = append(f.events, "unlock")
}

func (f *fakeClipboard) setClipboardData(handle uintptr) bool {
	f.events = append(f.events, "set")
	if f.setFail {
		return false
	}
	buf, ok := f.memory[handle]
	if !ok {
		f.t.Errorf("SetClipboardData 收到未分配 handle %#x", handle)
		return false
	}
	owned := append([]uint16(nil), (*buf)...)
	f.handedOff[handle] = owned
	f.lastText = owned
	return true
}

func (f *fakeClipboard) globalFree(handle uintptr) {
	f.events = append(f.events, "free")
	f.frees++
	if _, transferred := f.handedOff[handle]; transferred {
		f.t.Errorf("系统已接管的内存被 GlobalFree: %#x", handle)
	}
	delete(f.memory, handle)
}

func TestWriteTextHandsOffUnicodeMemory(t *testing.T) {
	f := newFakeClipboard(t)
	text := "告\r\n😀\x00end"
	want := append(utf16.Encode([]rune(text)), 0)

	if !writeText(text, f, func(time.Duration) {}) {
		t.Fatal("writeText 应成功")
	}

	if !reflect.DeepEqual(f.lastText, want) {
		t.Fatalf("剪贴板 UTF-16 = %#v，期望 %#v", f.lastText, want)
	}
	if got, want := f.allocSizes, []uintptr{uintptr(len(want)) * 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("分配字节数 = %v，期望 %v", got, want)
	}
	if got, want := f.events, []string{"open", "empty", "alloc", "lock", "unlock", "set", "close"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("调用顺序 = %v，期望 %v", got, want)
	}
	if f.frees != 0 {
		t.Fatalf("成功后不应 GlobalFree，实际 %d 次", f.frees)
	}
	if len(f.handedOff) != 1 || len(f.memory) != 1 {
		t.Fatalf("应恰好移交一个句柄，handedOff=%d memory=%d", len(f.handedOff), len(f.memory))
	}
	if f.opens != 1 || f.closes != 1 {
		t.Fatalf("open/close = %d/%d，期望 1/1", f.opens, f.closes)
	}
}

func TestWriteTextEmptyAndSingleCharacter(t *testing.T) {
	for _, tt := range []struct{ name, text string }{
		{"empty", ""},
		{"ascii", "A"},
		{"crlf", "\r\n"},
		{"chinese", "中"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			text := tt.text
			f := newFakeClipboard(t)
			if !writeText(text, f, func(time.Duration) {}) {
				t.Fatal("writeText 应成功")
			}
			want := append(utf16.Encode([]rune(text)), 0)
			if !reflect.DeepEqual(f.lastText, want) {
				t.Fatalf("剪贴板内容 = %#v，期望 %#v", f.lastText, want)
			}
			if len(f.lastText) == 0 || f.lastText[len(f.lastText)-1] != 0 {
				t.Fatal("剪贴板文本必须以 NUL 结尾")
			}
		})
	}
}

func TestWriteTextRetriesOpenWithinBound(t *testing.T) {
	f := newFakeClipboard(t)
	f.openPattern = []bool{false, false, true}
	var sleeps []time.Duration
	if !writeText("ok", f, func(d time.Duration) { sleeps = append(sleeps, d) }) {
		t.Fatal("第三次 open 应成功")
	}
	if f.opens != 3 {
		t.Fatalf("open 次数 = %d，期望 3", f.opens)
	}
	wantSleeps := []time.Duration{openRetryDelay, openRetryDelay}
	if !reflect.DeepEqual(sleeps, wantSleeps) {
		t.Fatalf("重试等待 = %v，期望 %v", sleeps, wantSleeps)
	}
	if got, want := f.events[:3], []string{"open", "open", "open"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("重试调用顺序 = %v，期望 %v", got, want)
	}
	if len(f.handedOff) != 1 || f.closes != 1 {
		t.Fatalf("重试成功应移交并 close，handedOff=%d closes=%d", len(f.handedOff), f.closes)
	}
}

func TestWriteTextOpenFailureIsBounded(t *testing.T) {
	f := newFakeClipboard(t)
	f.openPattern = []bool{false}
	var sleeps []time.Duration
	if writeText("never", f, func(d time.Duration) { sleeps = append(sleeps, d) }) {
		t.Fatal("OpenClipboard 持续失败应返回 false")
	}
	if f.opens != openAttempts {
		t.Fatalf("open 次数 = %d，期望上限 %d", f.opens, openAttempts)
	}
	if len(sleeps) != openAttempts-1 {
		t.Fatalf("等待次数 = %d，期望 %d", len(sleeps), openAttempts-1)
	}
	for _, d := range sleeps {
		if d != openRetryDelay {
			t.Fatalf("单次等待 = %s，期望 %s", d, openRetryDelay)
		}
	}
	if total := time.Duration(len(sleeps)) * openRetryDelay; total > 200*time.Millisecond {
		t.Fatalf("总等待 %s 超出有界预算", total)
	}
	if f.closes != 0 || f.empties != 0 || len(f.allocSizes) != 0 || f.frees != 0 {
		t.Fatalf("未打开剪贴板时不应执行后续操作: %v", f.events)
	}
	if got, want := f.events, []string{"open", "open", "open", "open", "open"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("调用顺序 = %v，期望 %v", got, want)
	}
}

func TestWriteTextFailureBoundaries(t *testing.T) {
	tests := []struct {
		name       string
		configure  func(*fakeClipboard)
		wantEvents []string
		wantFrees  int
	}{
		{
			name:       "empty_clipboard_fails",
			configure:  func(f *fakeClipboard) { f.emptyFail = true },
			wantEvents: []string{"open", "empty", "close"},
			wantFrees:  0,
		},
		{
			name:       "global_alloc_fails",
			configure:  func(f *fakeClipboard) { f.allocFail = true },
			wantEvents: []string{"open", "empty", "alloc", "close"},
			wantFrees:  0,
		},
		{
			name:       "global_lock_fails",
			configure:  func(f *fakeClipboard) { f.lockFail = true },
			wantEvents: []string{"open", "empty", "alloc", "lock", "free", "close"},
			wantFrees:  1,
		},
		{
			name:       "set_clipboard_data_fails",
			configure:  func(f *fakeClipboard) { f.setFail = true },
			wantEvents: []string{"open", "empty", "alloc", "lock", "unlock", "set", "free", "close"},
			wantFrees:  1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeClipboard(t)
			tt.configure(f)
			if writeText("保留我", f, func(time.Duration) {}) {
				t.Fatal("失败点必须返回 false")
			}
			if got := f.events; !reflect.DeepEqual(got, tt.wantEvents) {
				t.Fatalf("调用顺序 = %v，期望 %v", got, tt.wantEvents)
			}
			if f.frees != tt.wantFrees {
				t.Fatalf("GlobalFree 次数 = %d，期望 %d", f.frees, tt.wantFrees)
			}
			if f.closes != 1 {
				t.Fatalf("CloseClipboard 次数 = %d，期望 1", f.closes)
			}
			if len(f.handedOff) != 0 {
				t.Fatal("失败时不应有被系统接管的内存")
			}
		})
	}
}

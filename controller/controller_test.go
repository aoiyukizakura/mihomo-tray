package controller

import (
	"errors"
	"strings"
	"testing"

	"mihomo-tray/state"
)

type fakeKernel struct {
	alive, running bool
	mode           string
	tun            bool

	startErr, stopErr, setModeErr, setTunErr, reloadErr error

	started     bool
	stopped     bool
	reloaded    bool
	lastMode    string
	lastTun     bool
	shutdownSeq *[]string
}

func (f *fakeKernel) Start() error {
	f.started = true
	if f.startErr != nil {
		return f.startErr
	}
	f.alive, f.running = true, true
	return nil
}

func (f *fakeKernel) Stop() error {
	f.stopped = true
	if f.shutdownSeq != nil {
		*f.shutdownSeq = append(*f.shutdownSeq, "kernel")
	}
	return f.stopErr
}

func (f *fakeKernel) Running() bool { return f.running }

func (f *fakeKernel) Snapshot() (bool, string, bool) { return f.alive, f.mode, f.tun }

func (f *fakeKernel) SetMode(mode string) error {
	f.lastMode = mode
	return f.setModeErr
}

func (f *fakeKernel) SetTUN(enable bool) error {
	f.lastTun = enable
	return f.setTunErr
}

func (f *fakeKernel) Reload() error {
	f.reloaded = true
	return f.reloadErr
}

type fakeProxy struct {
	enabled bool
	err     error

	enableCalls  int
	disableCalls int
	lastPort     int
	lastBypass   []string
	shutdownSeq  *[]string
}

func (f *fakeProxy) Enabled() bool { return f.enabled }

func (f *fakeProxy) Enable(port int, bypass []string) error {
	f.enableCalls++
	f.lastPort = port
	f.lastBypass = bypass
	if f.err != nil {
		return f.err
	}
	f.enabled = true
	return nil
}

func (f *fakeProxy) Disable() error {
	f.disableCalls++
	if f.shutdownSeq != nil {
		*f.shutdownSeq = append(*f.shutdownSeq, "proxy")
	}
	if f.err != nil {
		return f.err
	}
	f.enabled = false
	return nil
}

type fakeAutoStart struct {
	enabled bool
	err     error
	lastVal bool
}

func (f *fakeAutoStart) Enabled() bool { return f.enabled }

func (f *fakeAutoStart) Set(enabled bool, exePath string) error {
	f.lastVal = enabled
	if f.err != nil {
		return f.err
	}
	f.enabled = enabled
	return nil
}

type fakeNotifier struct {
	msgs []string
	errs []bool
}

func (f *fakeNotifier) Notify(msg string, isError bool) {
	f.msgs = append(f.msgs, msg)
	f.errs = append(f.errs, isError)
}

func (f *fakeNotifier) last() (string, bool) {
	if len(f.msgs) == 0 {
		return "", false
	}
	return f.msgs[len(f.msgs)-1], f.errs[len(f.errs)-1]
}

func newTestController(kernel *fakeKernel, proxy *fakeProxy, auto *fakeAutoStart, notifier *fakeNotifier) *Controller {
	return New(Options{
		Kernel:      kernel,
		SystemProxy: proxy,
		AutoStart:   auto,
		Notifier:    notifier,
		Poll:        state.NewPoller(nil, nil),
		Bypass:      []string{"*.example.com"},
		MixedPort:   7890,
		ExePath:     `C:\mihomo-tray.exe`,
	})
}

func TestToggleProxyEnablesWhenKernelAlive(t *testing.T) {
	kernel := &fakeKernel{alive: true, mode: "rule"}
	proxy := &fakeProxy{}
	notifier := &fakeNotifier{}
	c := newTestController(kernel, proxy, &fakeAutoStart{}, notifier)

	c.ToggleProxy()

	if proxy.enableCalls != 1 {
		t.Fatalf("Enable 调用次数 = %d", proxy.enableCalls)
	}
	if proxy.lastPort != 7890 {
		t.Errorf("port = %d", proxy.lastPort)
	}
	if msg, isErr := notifier.last(); isErr || !strings.Contains(msg, "已开启") {
		t.Errorf("通知 = %q err=%v", msg, isErr)
	}
}

func TestToggleProxyStartsKernelWhenDown(t *testing.T) {
	kernel := &fakeKernel{alive: false}
	proxy := &fakeProxy{}
	notifier := &fakeNotifier{}
	c := newTestController(kernel, proxy, &fakeAutoStart{}, notifier)

	c.ToggleProxy()

	if !kernel.started {
		t.Error("内核未启动")
	}
	if proxy.enableCalls != 1 {
		t.Errorf("Enable 调用次数 = %d", proxy.enableCalls)
	}
}

func TestToggleProxyReportsStartFailure(t *testing.T) {
	kernel := &fakeKernel{startErr: errors.New("找不到 mihomo")}
	proxy := &fakeProxy{}
	notifier := &fakeNotifier{}
	c := newTestController(kernel, proxy, &fakeAutoStart{}, notifier)

	c.ToggleProxy()

	if proxy.enableCalls != 0 {
		t.Error("内核启动失败时不应开启系统代理")
	}
	if _, isErr := notifier.last(); !isErr {
		t.Error("应通知错误")
	}
}

func TestToggleProxyDisables(t *testing.T) {
	kernel := &fakeKernel{alive: true}
	proxy := &fakeProxy{enabled: true}
	notifier := &fakeNotifier{}
	c := newTestController(kernel, proxy, &fakeAutoStart{}, notifier)

	c.ToggleProxy()

	if proxy.disableCalls != 1 {
		t.Errorf("Disable 调用次数 = %d", proxy.disableCalls)
	}
	if msg, isErr := notifier.last(); isErr || !strings.Contains(msg, "已关闭") {
		t.Errorf("通知 = %q err=%v", msg, isErr)
	}
}

func TestSetModeRequiresAliveKernel(t *testing.T) {
	kernel := &fakeKernel{alive: false}
	notifier := &fakeNotifier{}
	c := newTestController(kernel, &fakeProxy{}, &fakeAutoStart{}, notifier)

	c.SetMode("global")

	if kernel.lastMode != "" {
		t.Errorf("内核不可用时不应调用 SetMode, 实际 %q", kernel.lastMode)
	}
	if _, isErr := notifier.last(); !isErr {
		t.Error("应通知错误")
	}
}

func TestSetModeForwards(t *testing.T) {
	kernel := &fakeKernel{alive: true}
	c := newTestController(kernel, &fakeProxy{}, &fakeAutoStart{}, &fakeNotifier{})

	c.SetMode("global")

	if kernel.lastMode != "global" {
		t.Errorf("lastMode = %q", kernel.lastMode)
	}
}

func TestToggleTUNForwardsOppositeValue(t *testing.T) {
	kernel := &fakeKernel{alive: true, tun: false}
	c := newTestController(kernel, &fakeProxy{}, &fakeAutoStart{}, &fakeNotifier{})

	c.ToggleTUN()

	if !kernel.lastTun {
		t.Error("TUN 应从 false 切到 true")
	}
}

func TestShutdownDisablesProxyBeforeStoppingKernel(t *testing.T) {
	var seq []string
	kernel := &fakeKernel{alive: true, shutdownSeq: &seq}
	proxy := &fakeProxy{enabled: true, shutdownSeq: &seq}
	c := newTestController(kernel, proxy, &fakeAutoStart{}, &fakeNotifier{})

	c.Shutdown()

	if len(seq) != 2 || seq[0] != "proxy" || seq[1] != "kernel" {
		t.Errorf("清理顺序 = %v, 期望先 proxy 后 kernel", seq)
	}
}

func TestToggleAutoStart(t *testing.T) {
	auto := &fakeAutoStart{enabled: false}
	notifier := &fakeNotifier{}
	c := newTestController(&fakeKernel{}, &fakeProxy{}, auto, notifier)

	c.ToggleAutoStart()

	if !auto.enabled || !auto.lastVal {
		t.Error("应开启开机自启动")
	}
	if msg, isErr := notifier.last(); isErr || !strings.Contains(msg, "开启") {
		t.Errorf("通知 = %q err=%v", msg, isErr)
	}
}

func TestReportErrorPrefixesMessage(t *testing.T) {
	notifier := &fakeNotifier{}
	c := newTestController(&fakeKernel{}, &fakeProxy{}, &fakeAutoStart{}, notifier)

	c.ReportError(errors.New("坏掉了"))

	msg, isErr := notifier.last()
	if !isErr || !strings.Contains(msg, "坏掉了") {
		t.Errorf("通知 = %q err=%v", msg, isErr)
	}
}

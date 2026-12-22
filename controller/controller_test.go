package controller

import (
	"sync"
	"testing"
	"time"

	"mihomo-tray/clocktest"
	"mihomo-tray/domain"
	"mihomo-tray/notice"
	"mihomo-tray/state"
)

type fakeKernel struct {
	mu sync.Mutex

	obs domain.KernelObservation

	startNotice     notice.Notice
	stopNotice      notice.Notice
	setModeNotice   notice.Notice
	setTunNotice    notice.Notice
	reloadNotice    notice.Notice
	startReady      bool
	readyAfterViews int
	observeCalls    int
	startCalls      int
	stopCalls       int
	reloadCalls     int
	started         bool
	stopped         bool
	reloaded        bool
	lastMode        string
	lastTun         bool
	beforeObserve   func()

	reloadStarted chan struct{}
	releaseReload chan struct{}
	reloadFnDone  chan struct{}
	shutdownSeq   *[]string
}

func (f *fakeKernel) Start() notice.Notice {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = true
	f.startCalls++
	if f.startNotice.Valid() {
		return f.startNotice
	}
	f.obs.Process = domain.ProcessObservation{State: domain.ProcessPresentManaged, PID: 4242}
	f.obs.API = domain.APIObservation{Health: domain.APIUnresponsive, Mode: notice.ModeUnknown, Problem: notice.New(notice.APITimeout)}
	f.observeCalls = 0
	if f.startReady {
		f.obs.API = domain.APIObservation{Health: domain.APIUsable, Mode: notice.ModeRule}
	}
	return notice.Notice{}
}

func (f *fakeKernel) Stop() notice.Notice {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = true
	f.stopCalls++
	if f.shutdownSeq != nil {
		*f.shutdownSeq = append(*f.shutdownSeq, "kernel")
	}
	if f.stopNotice.Valid() {
		return f.stopNotice
	}
	f.obs = domain.KernelObservation{
		Process: domain.ProcessObservation{State: domain.ProcessAbsent},
		API:     domain.APIObservation{Health: domain.APIUnresponsive, Mode: notice.ModeUnknown},
	}
	return notice.Notice{}
}

func (f *fakeKernel) Observe() domain.KernelObservation {
	f.mu.Lock()
	hook := f.beforeObserve
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.observeCalls++
	if f.readyAfterViews > 0 && f.observeCalls >= f.readyAfterViews &&
		f.obs.Process.State == domain.ProcessPresentManaged &&
		f.obs.API.Health == domain.APIUnresponsive {
		f.obs.API = domain.APIObservation{Health: domain.APIUsable, Mode: notice.ModeRule}
	}
	out := f.obs
	if out.Managed != nil {
		identity := *out.Managed
		out.Managed = &identity
	}
	return out
}

func (f *fakeKernel) SetMode(mode string) notice.Notice {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastMode = mode
	return f.setModeNotice
}

func (f *fakeKernel) SetTUN(enable bool) notice.Notice {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastTun = enable
	return f.setTunNotice
}

func (f *fakeKernel) Reload() notice.Notice {
	f.mu.Lock()
	f.reloaded = true
	f.reloadCalls++
	started, release := f.reloadStarted, f.releaseReload
	failure := f.reloadNotice
	f.mu.Unlock()
	if started != nil {
		close(started)
	}
	if release != nil {
		<-release
	}
	if f.reloadFnDone != nil {
		close(f.reloadFnDone)
	}
	return failure
}

func (f *fakeKernel) observeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.observeCalls
}

func (f *fakeKernel) callCounts() (starts, stops, reloads int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.startCalls, f.stopCalls, f.reloadCalls
}

func (f *fakeKernel) flags() (started, stopped, reloaded bool, lastMode string, lastTun bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.started, f.stopped, f.reloaded, f.lastMode, f.lastTun
}

type fakeProxy struct {
	mu sync.Mutex

	enabled       bool
	enableNotice  notice.Notice
	disableNotice notice.Notice
	enableCalls   int
	disableCalls  int
	lastPort      int
	lastBypass    []string
	shutdownSeq   *[]string
}

func (f *fakeProxy) Enabled() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.enabled
}

func (f *fakeProxy) Enable(port int, bypass []string) notice.Notice {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enableCalls++
	f.lastPort = port
	f.lastBypass = append([]string(nil), bypass...)
	if f.enableNotice.Valid() {
		return f.enableNotice
	}
	f.enabled = true
	return notice.Notice{}
}

func (f *fakeProxy) Disable() notice.Notice {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disableCalls++
	if f.shutdownSeq != nil {
		*f.shutdownSeq = append(*f.shutdownSeq, "proxy")
	}
	if f.disableNotice.Valid() {
		return f.disableNotice
	}
	f.enabled = false
	return notice.Notice{}
}

func (f *fakeProxy) state() (enabled bool, enableCalls, disableCalls, port int, bypass []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.enabled, f.enableCalls, f.disableCalls, f.lastPort, append([]string(nil), f.lastBypass...)
}

type fakeAutoStart struct {
	mu sync.Mutex

	enabled bool
	notice  notice.Notice
	lastVal bool
	calls   int
}

func (f *fakeAutoStart) Enabled() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.enabled
}

func (f *fakeAutoStart) Set(enabled bool, exePath string) notice.Notice {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.lastVal = enabled
	if f.notice.Valid() {
		return f.notice
	}
	f.enabled = enabled
	return notice.Notice{}
}

func (f *fakeAutoStart) state() (enabled, lastVal bool, calls int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.enabled, f.lastVal, f.calls
}

type testController struct {
	c     *Controller
	poll  *state.Poller
	k     *fakeKernel
	proxy *fakeProxy
	auto  *fakeAutoStart
	clip  *fakeClipboard
	fake  *clocktest.Fake
}

func newTestController(t *testing.T, kernel *fakeKernel, proxy *fakeProxy, auto *fakeAutoStart) *testController {
	t.Helper()
	if kernel.obs.Process.State == "" {
		kernel.obs = domain.KernelObservation{
			Process: domain.ProcessObservation{State: domain.ProcessAbsent},
			API:     domain.APIObservation{Health: domain.APIUnresponsive, Mode: notice.ModeUnknown},
		}
	}
	fakeClock := clocktest.New(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
	poll := state.NewPoller(nil, nil)
	poll.SetClock(fakeClock)
	clip := newFakeClipboard()
	c := New(Options{
		Kernel:       kernel,
		SystemProxy:  proxy,
		AutoStart:    auto,
		Clipboard:    clip,
		Poll:         poll,
		Clock:        fakeClock,
		Bypass:       []string{"*.example.com"},
		MixedPort:    7890,
		ExePath:      `C:\mihomo-tray.exe`,
		TrayElevated: true,
		AppVersion:   "v1.2.3-test",
		ConfigPath:   `C:\Users\example\config.yaml`,
		KernelPath:   `C:\Apps\mihomo.exe`,
	})
	t.Cleanup(poll.Stop)
	return &testController{c: c, poll: poll, k: kernel, proxy: proxy, auto: auto, clip: clip, fake: fakeClock}
}

func waitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待超时: %s", what)
}

func advanceUntil(t *testing.T, tc *testController, what string, condition func(state.ViewModel) bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tc.fake.Advance(kernelPollInterval)
		if condition(tc.poll.Snapshot()) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待超时: %s; view=%+v", what, tc.poll.Snapshot())
}

func readyKernel() *fakeKernel {
	return &fakeKernel{obs: domain.KernelObservation{
		Process: domain.ProcessObservation{State: domain.ProcessPresentManaged, PID: 4242},
		API:     domain.APIObservation{Health: domain.APIUsable, Mode: notice.ModeRule},
	}}
}

func TestToggleProxyEnablesWhenKernelReady(t *testing.T) {
	tc := newTestController(t, readyKernel(), &fakeProxy{}, &fakeAutoStart{})
	tc.c.ToggleProxy()
	waitUntil(t, "代理开启成功", func() bool {
		return tc.poll.Snapshot().Success.Code() == notice.ProxyEnabled
	})
	_, enableCalls, _, port, bypass := tc.proxy.state()
	if enableCalls != 1 || port != 7890 || len(bypass) != 1 || bypass[0] != "*.example.com" {
		t.Fatalf("enableCalls=%d port=%d bypass=%v", enableCalls, port, bypass)
	}
	v := tc.poll.Snapshot()
	if len(v.Issues) != 0 || v.Operation != domain.OpIdle || v.Success.Text() != "系统代理已开启（端口 7890）" {
		t.Fatalf("view=%+v", v)
	}
	started, _, _, _, _ := tc.k.flags()
	if started {
		t.Fatal("已有受管内核时不应重新启动")
	}
}

func TestToggleProxyFailureIsPersistentControlledNotice(t *testing.T) {
	proxy := &fakeProxy{enableNotice: notice.New(notice.ProxyEnableFailed)}
	tc := newTestController(t, readyKernel(), proxy, &fakeAutoStart{})
	tc.c.ToggleProxy()
	waitUntil(t, "代理开启失败", func() bool { return len(tc.poll.Snapshot().Issues) == 1 })
	v := tc.poll.Snapshot()
	if v.Issues[0].Key != state.IssueProxyEnable || v.Issues[0].Notice.Code() != notice.ProxyEnableFailed {
		t.Fatalf("issue=%+v", v.Issues[0])
	}
	if !v.LastError.Valid() || v.Operation != domain.OpIdle || v.Facts.SystemProxy {
		t.Fatalf("view=%+v", v)
	}
}

func TestToggleProxyDisables(t *testing.T) {
	proxy := &fakeProxy{enabled: true}
	tc := newTestController(t, &fakeKernel{}, proxy, &fakeAutoStart{})
	tc.c.ToggleProxy()
	waitUntil(t, "代理关闭成功", func() bool {
		return tc.poll.Snapshot().Success.Code() == notice.ProxyDisabled
	})
	_, enableCalls, disableCalls, _, _ := tc.proxy.state()
	if enableCalls != 0 || disableCalls != 1 || tc.poll.Snapshot().Success.Text() != "系统代理已关闭" {
		t.Fatalf("calls=%d/%d view=%+v", enableCalls, disableCalls, tc.poll.Snapshot())
	}
}

func TestDisableProxyDoesNotWaitForKernelOperation(t *testing.T) {
	proxy := &fakeProxy{enabled: true}
	tc := newTestController(t, readyKernel(), proxy, &fakeAutoStart{})
	if _, ok := tc.poll.TryBeginOperation(domain.OpReloading); !ok {
		t.Fatal("未能占用内核槽")
	}
	tc.c.DisableProxy()
	waitUntil(t, "独立关闭代理", func() bool {
		return tc.poll.Snapshot().Success.Code() == notice.ProxyDisabled
	})
	if enabled, _, disableCalls, _, _ := tc.proxy.state(); enabled || disableCalls != 1 {
		t.Fatalf("enabled=%v disableCalls=%d", enabled, disableCalls)
	}
}

func TestSlowReloadDoesNotBlockProxyDisableOrExit(t *testing.T) {
	proxy := &fakeProxy{enabled: true}
	kernel := readyKernel()
	kernel.reloadStarted = make(chan struct{})
	kernel.releaseReload = make(chan struct{})
	kernel.reloadFnDone = make(chan struct{})
	tc := newTestController(t, kernel, proxy, &fakeAutoStart{})
	tc.c.Reload()
	select {
	case <-kernel.reloadStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("重载未开始")
	}
	if op := tc.poll.Snapshot().Operation; op != domain.OpReloading {
		t.Fatalf("重载进行态=%s", op)
	}

	tc.c.DisableProxy()
	waitUntil(t, "重载阻塞时关闭代理", func() bool {
		return tc.poll.Snapshot().Success.Code() == notice.ProxyDisabled
	})
	enabled, _, disableCalls, _, _ := proxy.state()
	if enabled || disableCalls != 1 {
		t.Fatalf("enabled=%v disableCalls=%d", enabled, disableCalls)
	}

	tc.c.Shutdown()
	if op := tc.poll.Snapshot().Operation; op != domain.OpExiting {
		t.Fatalf("退出态=%s", op)
	}
	close(kernel.releaseReload)
	select {
	case <-kernel.reloadFnDone:
	case <-time.After(2 * time.Second):
		t.Fatal("迟到重载未结束")
	}
	// 等迟到 goroutine 有机会运行完结果处理，再检查旧代次未发布成功。
	time.Sleep(10 * time.Millisecond)
	v := tc.poll.Snapshot()
	if v.Success.Code() != notice.ProxyDisabled || v.Operation != domain.OpExiting ||
		len(v.Issues) != 0 || len(v.Risks) > 0 {
		t.Fatalf("迟到重载覆盖退出状态: %+v", v)
	}
}

func TestSlowKernelWaitDoesNotBlockProxyDisableOrExit(t *testing.T) {
	proxy := &fakeProxy{enabled: true}
	kernel := &fakeKernel{startReady: false, readyAfterViews: 100000}
	tc := newTestController(t, kernel, proxy, &fakeAutoStart{})
	tc.c.InitialState()
	waitUntil(t, "启动等待进行态", func() bool {
		return tc.poll.Snapshot().Operation == domain.OpStartingKernel
	})

	tc.c.DisableProxy()
	waitUntil(t, "启动等待时关闭代理", func() bool {
		return tc.poll.Snapshot().Success.Code() == notice.ProxyDisabled
	})
	enabled, _, disableCalls, _, _ := proxy.state()
	if enabled || disableCalls != 1 {
		t.Fatalf("enabled=%v disableCalls=%d", enabled, disableCalls)
	}

	tc.c.Shutdown()
	select {
	case <-tc.poll.Done():
	default:
		t.Fatal("退出未使启动等待结束")
	}
	v := tc.poll.Snapshot()
	if v.Operation != domain.OpExiting || v.Success.Code() != notice.ProxyDisabled || len(v.Issues) != 0 {
		t.Fatalf("退出后状态=%+v", v)
	}
	if _, enableCalls, _, _, _ := proxy.state(); enableCalls != 0 {
		t.Fatalf("启动未完成不应开启代理，enableCalls=%d", enableCalls)
	}
}

func TestToggleProxyStartsKernelWhenAbsent(t *testing.T) {
	kernel := &fakeKernel{startReady: true}
	tc := newTestController(t, kernel, &fakeProxy{}, &fakeAutoStart{})
	tc.c.ToggleProxy()
	waitUntil(t, "启动并开启成功", func() bool {
		return tc.poll.Snapshot().Success.Code() == notice.ProxyEnabled
	})
	started, _, _, _, _ := tc.k.flags()
	_, enableCalls, _, _, _ := tc.proxy.state()
	if !started || enableCalls != 1 || tc.poll.Snapshot().Operation != domain.OpIdle {
		t.Fatalf("started=%v enableCalls=%d view=%+v", started, enableCalls, tc.poll.Snapshot())
	}
}

func TestStartFailureDoesNotEnableProxy(t *testing.T) {
	kernel := &fakeKernel{startNotice: notice.New(notice.KernelStartFailed)}
	tc := newTestController(t, kernel, &fakeProxy{}, &fakeAutoStart{})
	tc.c.ToggleProxy()
	waitUntil(t, "启动明确失败", func() bool { return len(tc.poll.Snapshot().Issues) == 1 })
	v := tc.poll.Snapshot()
	if v.Issues[0].Key != state.IssueProxyEnable || v.Issues[0].Notice.Code() != notice.KernelStartFailed {
		t.Fatalf("issue=%+v", v.Issues)
	}
	_, enableCalls, _, _, _ := tc.proxy.state()
	if enableCalls != 0 || v.Operation != domain.OpIdle {
		t.Fatalf("enableCalls=%d view=%+v", enableCalls, v)
	}
}

func TestStartWaitsWithInjectedClockUntilUsable(t *testing.T) {
	kernel := &fakeKernel{readyAfterViews: 3}
	tc := newTestController(t, kernel, &fakeProxy{}, &fakeAutoStart{})
	tc.c.ToggleProxy()
	advanceUntil(t, tc, "多次探测后就绪", func(v state.ViewModel) bool {
		return v.Success.Code() == notice.ProxyEnabled
	})
	if kernel.observeCount() < 3 {
		t.Fatalf("不应提前宣告就绪: observes=%d", kernel.observeCount())
	}
	_, enableCalls, _, _, _ := tc.proxy.state()
	if enableCalls != 1 {
		t.Fatalf("enableCalls=%d", enableCalls)
	}
}

func TestStartTimeoutUsesInjectedClockAndDoesNotEnableProxy(t *testing.T) {
	kernel := &fakeKernel{readyAfterViews: 100000}
	tc := newTestController(t, kernel, &fakeProxy{}, &fakeAutoStart{})
	tc.c.ToggleProxy()
	advanceUntil(t, tc, "启动超时", func(v state.ViewModel) bool { return len(v.Issues) == 1 })
	v := tc.poll.Snapshot()
	if v.Issues[0].Notice.Code() != notice.KernelStartTimeout || kernel.observeCount() < 2 {
		t.Fatalf("issue=%+v observes=%d", v.Issues, kernel.observeCount())
	}
	if _, enableCalls, _, _, _ := tc.proxy.state(); enableCalls != 0 {
		t.Fatalf("enableCalls=%d", enableCalls)
	}
	if v.Operation != domain.OpIdle {
		t.Fatalf("超时后操作未结束: %s", v.Operation)
	}
}

func TestStartAuthFailureIsNotTreatedAsTimeout(t *testing.T) {
	kernel := &fakeKernel{}
	// Start 后立即鉴权失败：只观察一次就应明确失败，不进入超时循环。
	kernel.obs = domain.KernelObservation{}
	kernel.readyAfterViews = 0
	tc := newTestController(t, kernel, &fakeProxy{}, &fakeAutoStart{})
	// 通过自定义 Start 的初始形态覆盖为鉴权失败。
	tc.c.kernel = &authFailingKernel{fakeKernel: kernel}
	tc.c.ToggleProxy()
	waitUntil(t, "鉴权失败", func() bool { return len(tc.poll.Snapshot().Issues) == 1 })
	issue := tc.poll.Snapshot().Issues[0]
	if issue.Key != state.IssueProxyEnable || issue.Notice.Code() != notice.KernelNotReadyAuthFailed {
		t.Fatalf("issue=%+v", issue)
	}
	_, enableCalls, _, _, _ := tc.proxy.state()
	if enableCalls != 0 {
		t.Fatalf("enableCalls=%d", enableCalls)
	}
}

type authFailingKernel struct{ *fakeKernel }

func (a *authFailingKernel) Start() notice.Notice {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.started = true
	a.obs.Process = domain.ProcessObservation{State: domain.ProcessPresentManaged, PID: 4242}
	a.obs.API = domain.APIObservation{Health: domain.APIAuthFailed, Mode: notice.ModeUnknown, Problem: notice.New(notice.APIAuthFailed)}
	return notice.Notice{}
}

func TestSetModeRequiresWritableKernelAndKeepsAuthFailureDistinct(t *testing.T) {
	t.Run("absent", func(t *testing.T) {
		tc := newTestController(t, &fakeKernel{}, &fakeProxy{}, &fakeAutoStart{})
		tc.c.SetMode("global")
		waitUntil(t, "拒绝不可用内核", func() bool { return len(tc.poll.Snapshot().Issues) == 1 })
		v := tc.poll.Snapshot()
		if v.Issues[0].Key != state.IssueMode || v.Issues[0].Notice.Code() != notice.KernelNotRunning {
			t.Fatalf("issue=%+v", v.Issues)
		}
		_, _, _, lastMode, _ := tc.k.flags()
		if lastMode != "" {
			t.Fatalf("lastMode=%q", lastMode)
		}
	})
	t.Run("auth failed", func(t *testing.T) {
		kernel := &fakeKernel{obs: domain.KernelObservation{
			Process: domain.ProcessObservation{State: domain.ProcessPresentManaged},
			API:     domain.APIObservation{Health: domain.APIAuthFailed, Problem: notice.New(notice.APIAuthFailed)},
		}}
		tc := newTestController(t, kernel, &fakeProxy{}, &fakeAutoStart{})
		tc.c.SetMode("global")
		waitUntil(t, "鉴权失败问题", func() bool { return len(tc.poll.Snapshot().Issues) == 1 })
		v := tc.poll.Snapshot()
		if v.Issues[0].Notice.Code() != notice.APIAuthFailed || v.Operation != domain.OpIdle {
			t.Fatalf("401 不应退出或写入内核: %+v", v)
		}
		started, _, _, lastMode, _ := tc.k.flags()
		if started || lastMode != "" {
			t.Fatalf("started=%v lastMode=%q", started, lastMode)
		}
	})
}

func TestSetModeForwards(t *testing.T) {
	tc := newTestController(t, readyKernel(), &fakeProxy{}, &fakeAutoStart{})
	tc.c.SetMode("global")
	waitUntil(t, "模式切换成功", func() bool {
		return tc.poll.Snapshot().Success.Code() == notice.ModeChanged
	})
	_, _, _, lastMode, _ := tc.k.flags()
	v := tc.poll.Snapshot()
	if lastMode != "global" || v.Success.Text() != "模式已切换为 global" || v.Operation != domain.OpIdle {
		t.Fatalf("lastMode=%q view=%+v", lastMode, v)
	}
}

func TestToggleTUNForwardsAndReportsSuccess(t *testing.T) {
	tc := newTestController(t, readyKernel(), &fakeProxy{}, &fakeAutoStart{})
	tc.c.ToggleTUN()
	waitUntil(t, "TUN 开启成功", func() bool { return tc.poll.Snapshot().Success.Code() == notice.TunEnabled })
	_, _, _, _, lastTun := tc.k.flags()
	if !lastTun || tc.poll.Snapshot().Operation != domain.OpIdle {
		t.Fatalf("lastTun=%v view=%+v", lastTun, tc.poll.Snapshot())
	}
}

func TestReloadSuccessAndControlledFailures(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		tc := newTestController(t, readyKernel(), &fakeProxy{}, &fakeAutoStart{})
		tc.c.Reload()
		waitUntil(t, "重载成功", func() bool { return tc.poll.Snapshot().Success.Code() == notice.Reloaded })
		_, _, reloaded, _, _ := tc.k.flags()
		if !reloaded || tc.poll.Snapshot().Operation != domain.OpIdle {
			t.Fatalf("reloaded=%v view=%+v", reloaded, tc.poll.Snapshot())
		}
	})
	for _, tcCase := range []struct {
		name string
		in   notice.Code
		want notice.Code
	}{
		{"timeout unknown", notice.APITimeout, notice.ReloadResultUnknown},
		{"auth stays auth", notice.APIAuthFailed, notice.APIAuthFailed},
		{"server error", notice.APIServerError, notice.ReloadFailed},
	} {
		t.Run(tcCase.name, func(t *testing.T) {
			kernel := readyKernel()
			kernel.reloadNotice = notice.New(tcCase.in)
			tc := newTestController(t, kernel, &fakeProxy{}, &fakeAutoStart{})
			tc.c.Reload()
			waitUntil(t, "重载失败问题", func() bool { return len(tc.poll.Snapshot().Issues) == 1 })
			v := tc.poll.Snapshot()
			if v.Issues[0].Key != state.IssueReload || v.Issues[0].Notice.Code() != tcCase.want || v.Operation != domain.OpIdle {
				t.Fatalf("issue=%+v view=%+v", v.Issues, v)
			}
		})
	}
}

func TestReloadDoesNotReportSuccessWhenFreshObservationFails(t *testing.T) {
	kernel := readyKernel()
	tc := newTestController(t, kernel, &fakeProxy{}, &fakeAutoStart{})
	// 重载前观测必须可用，因此用一个在 Reload 后翻转状态的假内核。
	flipping := &reloadFlipsKernel{fakeKernel: kernel}
	tc.c.kernel = flipping
	tc.c.Reload()
	waitUntil(t, "重载后观测失败", func() bool { return len(tc.poll.Snapshot().Issues) == 1 })
	v := tc.poll.Snapshot()
	if v.Issues[0].Notice.Code() != notice.ReloadFailed || v.Success.Valid() {
		t.Fatalf("view=%+v", v)
	}
}

type reloadFlipsKernel struct{ *fakeKernel }

func (r *reloadFlipsKernel) Observe() domain.KernelObservation {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.reloaded {
		r.obs.API = domain.APIObservation{Health: domain.APIUnresponsive, Mode: notice.ModeRule, Problem: notice.New(notice.APITimeout)}
	}
	return r.obs
}

func TestConcurrentKernelOperationIsExcluded(t *testing.T) {
	kernel := readyKernel()
	kernel.reloadStarted = make(chan struct{})
	kernel.releaseReload = make(chan struct{})
	tc := newTestController(t, kernel, &fakeProxy{}, &fakeAutoStart{})
	tc.c.Reload()
	select {
	case <-kernel.reloadStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("重载未开始")
	}
	before := kernel.observeCount()
	tc.c.SetMode("global")
	waitUntil(t, "竞争操作完成 Observe 后被拒绝", func() bool {
		return kernel.observeCount() > before
	})
	_, _, _, lastMode, _ := kernel.flags()
	if lastMode != "" {
		t.Fatalf("排他槽被绕过，lastMode=%q", lastMode)
	}
	if op := tc.poll.Snapshot().Operation; op != domain.OpReloading {
		t.Fatalf("进行态=%s", op)
	}
	close(kernel.releaseReload)
	waitUntil(t, "原重载完成", func() bool { return tc.poll.Snapshot().Success.Code() == notice.Reloaded })
	if tc.poll.Snapshot().Operation != domain.OpIdle {
		t.Fatal("完成后未回到 Idle")
	}
}

func TestShutdownDisablesProxyBeforeStoppingKernel(t *testing.T) {
	var seq []string
	kernel := readyKernel()
	kernel.shutdownSeq = &seq
	proxy := &fakeProxy{enabled: true, shutdownSeq: &seq}
	tc := newTestController(t, kernel, proxy, &fakeAutoStart{})
	tc.c.Shutdown()
	if len(seq) != 2 || seq[0] != "proxy" || seq[1] != "kernel" {
		t.Fatalf("清理顺序 = %v", seq)
	}
	started, stopped, _, _, _ := kernel.flags()
	if started || !stopped {
		t.Fatalf("started=%v stopped=%v", started, stopped)
	}
	if v := tc.poll.Snapshot(); v.Operation != domain.OpExiting {
		t.Fatalf("退出态=%s", v.Operation)
	}
}

func TestToggleAutoStartSuccessAndFailure(t *testing.T) {
	t.Run("enable succeeds", func(t *testing.T) {
		auto := &fakeAutoStart{}
		tc := newTestController(t, &fakeKernel{}, &fakeProxy{}, auto)
		tc.c.ToggleAutoStart()
		waitUntil(t, "自启动开启成功", func() bool { return tc.poll.Snapshot().Success.Code() == notice.AutoStartEnabled })
		enabled, lastVal, calls := auto.state()
		if !enabled || !lastVal || calls != 1 {
			t.Fatalf("auto state enabled=%v last=%v calls=%d", enabled, lastVal, calls)
		}
	})
	t.Run("disable fails", func(t *testing.T) {
		auto := &fakeAutoStart{enabled: true, notice: notice.New(notice.AutoStartDisableFailed)}
		tc := newTestController(t, &fakeKernel{}, &fakeProxy{}, auto)
		tc.c.ToggleAutoStart()
		waitUntil(t, "自启动关闭失败", func() bool { return len(tc.poll.Snapshot().Issues) == 1 })
		v := tc.poll.Snapshot()
		if v.Issues[0].Key != state.IssueAutoStartDisable || v.Issues[0].Notice.Code() != notice.AutoStartDisableFailed {
			t.Fatalf("issue=%+v", v.Issues)
		}
		enabled, lastVal, calls := auto.state()
		if !enabled || lastVal || calls != 1 {
			t.Fatalf("auto state enabled=%v last=%v calls=%d", enabled, lastVal, calls)
		}
	})
}

func TestReportConfigFailureIsIndependentFromSuccess(t *testing.T) {
	tc := newTestController(t, readyKernel(), &fakeProxy{}, &fakeAutoStart{})
	tc.c.ReportConfigFailure(notice.New(notice.ConfigInvalidYAML))
	tc.c.ToggleAutoStart()
	waitUntil(t, "无关成功", func() bool { return tc.poll.Snapshot().Success.Code() == notice.AutoStartEnabled })
	v := tc.poll.Snapshot()
	if len(v.Issues) != 1 || v.Issues[0].Key != state.IssueConfig || v.Issues[0].Notice.Code() != notice.ConfigInvalidYAML {
		t.Fatalf("配置问题被成功覆盖: %+v", v.Issues)
	}
	if v.LastError.Code() != notice.ConfigInvalidYAML {
		t.Fatalf("lastError=%+v", v.LastError)
	}
}

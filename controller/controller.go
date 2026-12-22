// Package controller 承载业务动作：系统代理、代理模式、TUN、自启与退出清理。
//
// 菜单只转发动作；会等待网络或进程的操作在一次性后台任务中执行，业务状态由 state
// 的原子代次和排他槽保护。持有状态锁时绝不调用界面、HTTP 或进程 API。
package controller

import (
	"sync"
	"sync/atomic"
	"time"

	"mihomo-tray/clock"
	"mihomo-tray/diagnostic"
	"mihomo-tray/domain"
	"mihomo-tray/notice"
	"mihomo-tray/state"
)

const (
	kernelStartTimeout = 10 * time.Second
	kernelPollInterval = 300 * time.Millisecond
)

// Kernel 抽象 mihomo 内核及其两条独立观测轴。实现负责在系统边界完成受控映射。
type Kernel interface {
	Start() notice.Notice
	Stop() notice.Notice
	Observe() domain.KernelObservation
	SetMode(mode string) notice.Notice
	SetTUN(enable bool) notice.Notice
	Reload() notice.Notice
}

// SystemProxy 抽象 Windows 系统代理；错误必须在适配器边界归类。
type SystemProxy interface {
	Enabled() bool
	Enable(port int, bypass []string) notice.Notice
	Disable() notice.Notice
}

// AutoStart 抽象开机自启动。
type AutoStart interface {
	Enabled() bool
	Set(enabled bool, exePath string) notice.Notice
}

// Clipboard 抽象纯文本剪贴板写入；适配器只返回是否成功，不泄露原始系统错误。
type Clipboard interface {
	WriteText(text string) bool
}

// Options 是构造 Controller 所需的依赖。
type Options struct {
	Kernel       Kernel
	SystemProxy  SystemProxy
	AutoStart    AutoStart
	Clipboard    Clipboard
	Poll         *state.Poller
	Clock        clock.Clock
	Bypass       []string
	MixedPort    int
	ExePath      string
	TrayElevated bool
	AppVersion   string
	ConfigPath   string
	KernelPath   string
}

// Controller 串联内核、系统代理与状态。
type Controller struct {
	kernel       Kernel
	sysProxy     SystemProxy
	autoStart    AutoStart
	clipboard    Clipboard
	poll         *state.Poller
	clock        clock.Clock
	bypass       []string
	mixedPort    int
	exePath      string
	trayElevated bool
	appVersion   string
	configPath   string
	kernelPath   string

	// proxyMu 只串行化系统代理的读写，不覆盖内核启动/重载的等待。
	proxyMu sync.Mutex
	// copyMu 串行化剪贴板写入顺序；exitMu 让结果发布与退出入口线性化。
	copyMu  sync.Mutex
	exitMu  sync.Mutex
	exiting atomic.Bool
}

// New 创建 Controller，并让状态轮询使用本对象的探测逻辑。
func New(opts Options) *Controller {
	c := &Controller{
		kernel:       opts.Kernel,
		sysProxy:     opts.SystemProxy,
		autoStart:    opts.AutoStart,
		clipboard:    opts.Clipboard,
		poll:         opts.Poll,
		clock:        clock.Or(opts.Clock),
		bypass:       opts.Bypass,
		mixedPort:    opts.MixedPort,
		exePath:      opts.ExePath,
		trayElevated: opts.TrayElevated,
		appVersion:   opts.AppVersion,
		configPath:   opts.ConfigPath,
		kernelPath:   opts.KernelPath,
	}
	if c.poll == nil {
		c.poll = state.NewPoller(nil, nil)
	}
	c.poll.SetProbe(c.probe)
	return c
}

// Poll 返回状态存储。
func (c *Controller) Poll() *state.Poller { return c.poll }

// probe 同时观测系统代理、自启动、进程侧与 API 侧，不在状态锁内运行。
func (c *Controller) probe() domain.ProbeResult {
	return domain.ProbeResult{
		Kernel:       c.kernel.Observe(),
		SystemProxy:  c.sysProxy.Enabled(),
		AutoStart:    c.autoStart.Enabled(),
		TrayElevated: c.trayElevated,
	}
}

// InitialState 在 D 阶段启动时尽力拉起内核并刷新状态。
//
// E1 将移除启动自动拉核；这仍是 v1.x 兼容行为，但等待已移出菜单线程。
func (c *Controller) InitialState() {
	go c.initialEnsureKernel()
}

func (c *Controller) initialEnsureKernel() {
	if c.exiting.Load() {
		return
	}
	obs := c.kernel.Observe()
	if obs.Process.State != domain.ProcessAbsent {
		c.poll.Trigger()
		return
	}
	token, ok := c.poll.TryBeginOperation(domain.OpStartingKernel)
	if !ok {
		return
	}
	ready, failure := c.startAndWait(token)
	if !c.poll.IsCurrent(token) {
		return
	}
	c.poll.EndOperation(token)
	if !ready && failure.Valid() {
		c.poll.ReportError(state.IssueKernelStart, failure)
	}
	c.poll.Trigger()
}

// ToggleProxy 是非阻塞菜单入口；关闭代理不等待任何内核锁。
func (c *Controller) ToggleProxy() { go c.toggleProxy() }

func (c *Controller) toggleProxy() {
	if c.exiting.Load() {
		return
	}
	c.proxyMu.Lock()
	enabled := c.sysProxy.Enabled()
	if enabled {
		failure := c.sysProxy.Disable()
		c.proxyMu.Unlock()
		if failure.Valid() {
			c.poll.ReportError(state.IssueProxyDisable, notice.New(notice.ProxyDisableFailed))
		} else {
			c.poll.ReportSuccess(state.IssueProxyDisable, notice.New(notice.ProxyDisabled))
		}
		c.poll.Trigger()
		return
	}
	c.proxyMu.Unlock()
	c.enableProxy()
}

// DisableProxy 是独立低延迟入口，D5 风险处置与退出清理均不经过内核操作槽。
func (c *Controller) DisableProxy() { go c.disableProxy() }

func (c *Controller) disableProxy() {
	if c.exiting.Load() {
		return
	}
	c.proxyMu.Lock()
	failure := c.sysProxy.Disable()
	c.proxyMu.Unlock()
	if failure.Valid() {
		c.poll.ReportError(state.IssueProxyDisable, notice.New(notice.ProxyDisableFailed))
	} else {
		c.poll.ReportSuccess(state.IssueProxyDisable, notice.New(notice.ProxyDisabled))
	}
	c.poll.Trigger()
}

func (c *Controller) enableProxy() {
	if c.exiting.Load() {
		return
	}
	obs := c.kernel.Observe()
	if !kernelWritable(obs) {
		if obs.Process.State == domain.ProcessAbsent {
			token, ok := c.poll.TryBeginOperation(domain.OpStartingKernel)
			if !ok {
				return
			}
			go c.enableProxyAfterStart(token)
			return
		}
		c.poll.ReportError(state.IssueProxyEnable, requireWritable(obs))
		c.poll.Trigger()
		return
	}
	c.writeEnableProxy()
}

func (c *Controller) writeEnableProxy() {
	c.proxyMu.Lock()
	if c.exiting.Load() {
		c.proxyMu.Unlock()
		return
	}
	failure := c.sysProxy.Enable(c.mixedPort, c.bypass)
	c.proxyMu.Unlock()
	if failure.Valid() {
		c.poll.ReportError(state.IssueProxyEnable, notice.New(notice.ProxyEnableFailed))
	} else {
		c.poll.ReportSuccess(state.IssueProxyEnable, notice.WithPort(notice.ProxyEnabled, c.mixedPort))
	}
	c.poll.Trigger()
}

func (c *Controller) enableProxyAfterStart(token uint64) {
	ready, failure := c.startAndWait(token)
	if !c.poll.IsCurrent(token) {
		return
	}
	if !ready {
		c.poll.EndOperation(token)
		c.poll.ReportError(state.IssueProxyEnable, failure)
		c.poll.Trigger()
		return
	}

	c.proxyMu.Lock()
	if !c.poll.IsCurrent(token) || c.exiting.Load() {
		c.proxyMu.Unlock()
		return
	}
	failure = c.sysProxy.Enable(c.mixedPort, c.bypass)
	c.proxyMu.Unlock()

	if !c.poll.IsCurrent(token) {
		return
	}
	c.poll.EndOperation(token)
	if failure.Valid() {
		c.poll.ReportError(state.IssueProxyEnable, notice.New(notice.ProxyEnableFailed))
	} else {
		c.poll.ReportSuccess(state.IssueProxyEnable, notice.WithPort(notice.ProxyEnabled, c.mixedPort))
	}
	c.poll.Trigger()
}

// startAndWait 在单次用户启动操作内有界等待受管进程与 API 就绪。
//
// 返回 ready=false/failure 非零表示明确失败；代次失效时返回 ready=false/零 Notice，
// 调用方必须先检查 IsCurrent 才能发布反馈。
func (c *Controller) startAndWait(token uint64) (bool, notice.Notice) {
	if !c.poll.IsCurrent(token) {
		return false, notice.Notice{}
	}
	if failure := c.kernel.Start(); failure.Valid() {
		return false, failure
	}

	deadline := c.clock.Now().Add(kernelStartTimeout)
	for {
		if !c.poll.IsCurrent(token) {
			return false, notice.Notice{}
		}
		obs := c.kernel.Observe()
		if obs.API.Health == domain.APIUsable && obs.Process.State == domain.ProcessPresentManaged {
			return true, notice.Notice{}
		}
		if obs.API.Health == domain.APIAuthFailed {
			return false, notice.New(notice.KernelNotReadyAuthFailed)
		}
		if obs.Process.State == domain.ProcessPresentUnowned {
			return false, notice.New(notice.TargetMismatch)
		}
		remaining := deadline.Sub(c.clock.Now())
		if remaining <= 0 {
			return false, notice.New(notice.KernelStartTimeout)
		}
		wait := kernelPollInterval
		if remaining < wait {
			wait = remaining
		}
		select {
		case <-c.clock.After(wait):
		case <-c.poll.Done():
			return false, notice.Notice{}
		}
	}
}

// SetMode 是异步菜单入口；无响应/鉴权失败不伪装为本机未安装内核。
func (c *Controller) SetMode(mode string) { go c.setMode(mode) }

func (c *Controller) setMode(mode string) {
	if c.exiting.Load() {
		return
	}
	parsed := notice.ParseMode(mode)
	if parsed == notice.ModeUnknown {
		c.poll.ReportError(state.IssueMode, notice.New(notice.ModeChangeFailed))
		return
	}
	obs := c.kernel.Observe()
	if !kernelWritable(obs) {
		c.poll.ReportError(state.IssueMode, requireWritable(obs))
		c.poll.Trigger()
		return
	}
	token, ok := c.poll.TryBeginOperation(domain.OpChangingMode)
	if !ok {
		return
	}
	failure := c.kernel.SetMode(string(parsed))
	if !c.poll.IsCurrent(token) {
		return
	}
	c.poll.EndOperation(token)
	if failure.Valid() {
		c.poll.ReportError(state.IssueMode, notice.New(notice.ModeChangeFailed))
	} else {
		c.poll.ReportSuccess(state.IssueMode, notice.WithMode(notice.ModeChanged, parsed))
	}
	c.poll.Trigger()
}

// ToggleTUN 是异步菜单入口；D 阶段直接操作已有受管内核。
func (c *Controller) ToggleTUN() { go c.toggleTUN() }

func (c *Controller) toggleTUN() {
	if c.exiting.Load() {
		return
	}
	obs := c.kernel.Observe()
	if !kernelWritable(obs) {
		c.poll.ReportError(state.IssueTunEnable, requireWritable(obs))
		c.poll.Trigger()
		return
	}
	enable := !obs.API.Tun
	issueKey := state.IssueTunDisable
	if enable {
		issueKey = state.IssueTunEnable
	}
	token, ok := c.poll.TryBeginOperation(domain.OpChangingTun)
	if !ok {
		return
	}
	failure := c.kernel.SetTUN(enable)
	if !c.poll.IsCurrent(token) {
		return
	}
	c.poll.EndOperation(token)
	if failure.Valid() {
		code := notice.TunDisableFailed
		if enable {
			code = notice.TunEnableFailed
		}
		c.poll.ReportError(issueKey, notice.New(code))
	} else if enable {
		c.poll.ReportSuccess(issueKey, notice.New(notice.TunEnabled))
	} else {
		c.poll.ReportSuccess(issueKey, notice.New(notice.TunDisabled))
	}
	c.poll.Trigger()
}

// Reload 是异步菜单入口：先原子发布 Reloading，再由一次性后台任务执行 HTTP。
func (c *Controller) Reload() {
	if c.exiting.Load() {
		return
	}
	token, ok := c.poll.TryBeginOperation(domain.OpReloading)
	if !ok {
		return
	}
	go c.runReload(token)
}

func (c *Controller) runReload(token uint64) {
	if !c.poll.IsCurrent(token) {
		return
	}
	obs := c.kernel.Observe()
	if !c.poll.IsCurrent(token) {
		return
	}
	if !kernelWritable(obs) {
		if !c.poll.EndOperation(token) {
			return
		}
		c.poll.ReportError(state.IssueReload, requireWritable(obs))
		c.poll.Trigger()
		return
	}
	failure := c.kernel.Reload()
	if !c.poll.IsCurrent(token) {
		return
	}

	if failure.Valid() {
		mapped := notice.New(notice.ReloadFailed)
		switch failure.Code() {
		case notice.APITimeout:
			mapped = notice.New(notice.ReloadResultUnknown)
		case notice.APIAuthFailed:
			mapped = failure
		}
		if !c.poll.EndOperation(token) {
			return
		}
		c.poll.ReportError(state.IssueReload, mapped)
		c.poll.Trigger()
		return
	}

	// HTTP 2xx 只表示请求被接受；恢复可操作态和成功提示前必须由新观测确认健康。
	fresh := c.kernel.Observe()
	if !c.poll.IsCurrent(token) {
		return
	}
	if !c.poll.EndOperation(token) {
		return
	}
	if fresh.API.Health != domain.APIUsable || fresh.Process.State != domain.ProcessPresentManaged {
		mapped := notice.New(notice.ReloadFailed)
		if fresh.API.Problem.Valid() && fresh.API.Health == domain.APIAuthFailed {
			mapped = fresh.API.Problem
		}
		c.poll.ReportError(state.IssueReload, mapped)
	} else {
		c.poll.ReportSuccess(state.IssueReload, notice.New(notice.Reloaded))
	}
	c.poll.Trigger()
}

// RestartKernel 是 D5 的显式修复动作。只有用户点击或调用方显式触发才会执行，
// 不接入任何自动重启循环，也不接管外部或状态未知的内核。
//
// 先根据最近一次已确认的快照占用操作槽，保证慢观察期间界面立即进入启动/重启态；
// 后台仍需重新观察，不能用可能过时的快照去 Stop/Start 一个已变化或未知的进程。
func (c *Controller) RestartKernel() {
	if c.exiting.Load() {
		return
	}
	snap := c.poll.Snapshot()
	if snap.Operation != domain.OpIdle {
		// 重载、模式、TUN、启停等共享唯一内核操作槽；在途时忽略重复或冲突请求。
		return
	}
	obs := snap.Facts.Kernel
	if obs.Process.State != domain.ProcessAbsent &&
		(obs.Process.State != domain.ProcessPresentManaged || obs.API.Health == domain.APIAuthFailed) {
		c.poll.ReportError(state.IssueKernelRestart, requireWritable(obs))
		c.poll.Trigger()
		return
	}
	op := domain.OpRestartingKernel
	if obs.Process.State == domain.ProcessAbsent {
		// 内核不在时“重启”复用启动路径，不另造入口。
		op = domain.OpStartingKernel
	}
	token, ok := c.poll.TryBeginOperation(op)
	if !ok {
		return
	}
	go c.restartKernel(token)
}

func (c *Controller) restartKernel(token uint64) {
	if !c.poll.IsCurrent(token) {
		return
	}
	obs := c.kernel.Observe()
	if !c.poll.IsCurrent(token) {
		return
	}
	if obs.Process.State == domain.ProcessPresentUnowned ||
		obs.Process.State == domain.ProcessUnknown ||
		obs.Process.State == "" || obs.API.Health == domain.APIAuthFailed {
		if !c.poll.EndOperation(token) {
			return
		}
		c.poll.ReportError(state.IssueKernelRestart, requireWritable(obs))
		c.poll.Trigger()
		return
	}

	// 权威观察可能发现快照之后的进程变化，据实更新进行态后再操作。
	if obs.Process.State == domain.ProcessAbsent {
		if !c.poll.TransitionOperation(token, domain.OpStartingKernel) {
			return
		}
	} else if obs.Process.State == domain.ProcessPresentManaged {
		if !c.poll.TransitionOperation(token, domain.OpRestartingKernel) {
			return
		}
	}

	ready := false
	if obs.Process.State == domain.ProcessAbsent {
		ready, _ = c.startAndWait(token)
	} else {
		if stopFailure := c.kernel.Stop(); stopFailure.Valid() {
			ready = false
		} else if !c.poll.IsCurrent(token) {
			return
		} else {
			ready, _ = c.startAndWait(token)
		}
	}
	if !c.poll.IsCurrent(token) {
		return
	}
	if !c.poll.EndOperation(token) {
		return
	}
	if ready {
		c.poll.ReportSuccess(state.IssueKernelRestart, notice.New(notice.KernelRestarted))
	} else {
		c.poll.ReportError(state.IssueKernelRestart, notice.New(notice.KernelRestartFailed))
	}
	c.poll.Trigger()
}

// ToggleAutoStart 读写 HKCU Run，不占用内核操作槽。
func (c *Controller) ToggleAutoStart() { go c.toggleAutoStart() }

func (c *Controller) toggleAutoStart() {
	if c.exiting.Load() {
		return
	}
	enable := !c.autoStart.Enabled()
	failure := c.autoStart.Set(enable, c.exePath)
	if enable {
		if failure.Valid() {
			c.poll.ReportError(state.IssueAutoStartEnable, notice.New(notice.AutoStartEnableFailed))
		} else {
			c.poll.ReportSuccess(state.IssueAutoStartEnable, notice.New(notice.AutoStartEnabled))
		}
	} else {
		if failure.Valid() {
			c.poll.ReportError(state.IssueAutoStartDisable, notice.New(notice.AutoStartDisableFailed))
		} else {
			c.poll.ReportSuccess(state.IssueAutoStartDisable, notice.New(notice.AutoStartDisabled))
		}
	}
	c.poll.Trigger()
}

// ClearIssue 只移除指定 D1 条目，不触碰事实、风险或配置告警。
func (c *Controller) ClearIssue(key state.IssueKey) { c.poll.ClearIssue(key) }

// ReportConfigFailure 由宿主在配置边界映射后写入独立 config 键。
func (c *Controller) ReportConfigFailure(failure notice.Notice) {
	if failure.Valid() {
		c.poll.ReportError(state.IssueConfig, failure)
	}
}

// CopyDiagnostics 在后台把白名单诊断报告写入系统剪贴板，不占用内核操作槽。
func (c *Controller) CopyDiagnostics() { go c.copyDiagnostics() }

func (c *Controller) copyDiagnostics() {
	c.copyMu.Lock()
	defer c.copyMu.Unlock()
	if c.exiting.Load() {
		return
	}

	view := c.poll.Snapshot()
	report := diagnostic.NewReport(c.appVersion)
	report.ConfigPath = c.configPath
	report.KernelPath = c.kernelPath
	// D 阶段没有可靠的内核 PID/管理员观测来源，显式保持未知。
	report.KernelPID = 0
	report.KernelAdmin = domain.TriUnknown
	report.Mode = view.Facts.Mode
	report.SystemProxyOn = view.Facts.SystemProxy
	report.TunOn = view.Facts.TunOn
	report.AutoStartOn = view.Facts.AutoStart
	report.LastError = view.LastError
	for _, issue := range view.Issues {
		if issue.Key == state.IssueConfig {
			report.ConfigError = issue.Notice
			break
		}
	}

	wrote := c.clipboard != nil && c.clipboard.WriteText(diagnostic.Format(report))
	c.exitMu.Lock()
	defer c.exitMu.Unlock()
	if c.exiting.Load() {
		return
	}
	if wrote {
		c.poll.ReportSuccess(state.IssueDiagnostics, notice.New(notice.DiagnosticsCopied))
	} else {
		c.poll.ReportError(state.IssueDiagnostics, notice.New(notice.ClipboardUnavailable))
	}
}

// Shutdown 置 Exiting、使旧代次失效，再先关代理后停受管内核。
//
// D 阶段仍同步完成清理后由 main 请求 systray.Quit；失败保留与重试在 E4/T20 交付。
func (c *Controller) Shutdown() {
	c.exitMu.Lock()
	c.exiting.Store(true)
	c.poll.BeginExit()
	c.exitMu.Unlock()
	c.proxyMu.Lock()
	proxyFailure := c.sysProxy.Disable()
	c.proxyMu.Unlock()
	if proxyFailure.Valid() {
		c.poll.ReportError(state.IssueProxyDisable, notice.New(notice.ProxyDisableFailed))
	}
	if stopFailure := c.kernel.Stop(); stopFailure.Valid() {
		c.poll.ReportError(state.IssueKernelStop, notice.New(notice.KernelStopFailed))
	}
	c.poll.Stop()
}

func kernelWritable(obs domain.KernelObservation) bool {
	return obs.Process.State == domain.ProcessPresentManaged && obs.API.Health == domain.APIUsable
}

func requireWritable(obs domain.KernelObservation) notice.Notice {
	switch obs.Process.State {
	case domain.ProcessPresentUnowned:
		return notice.New(notice.TargetNotManaged)
	case domain.ProcessAbsent:
		return notice.New(notice.KernelNotRunning)
	case domain.ProcessUnknown:
		return notice.New(notice.KernelNotRunning)
	}
	switch obs.API.Health {
	case domain.APIAuthFailed:
		return notice.New(notice.APIAuthFailed)
	case domain.APIUnresponsive:
		if obs.API.Problem.Valid() {
			return obs.API.Problem
		}
		return notice.New(notice.APITimeout)
	}
	return notice.New(notice.KernelNotRunning)
}

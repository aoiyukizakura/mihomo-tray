// Package state 保存托盘的事实、操作、成功提示、常驻问题和派生告警。
//
// 所有状态修改都在短临界区内完成；处理器只接收不可变的值快照，绝不在持锁时调用。
package state

import (
	"sort"
	"sync"
	"time"

	"mihomo-tray/clock"
	"mihomo-tray/domain"
	"mihomo-tray/notice"
)

// MessageTTL 是成功提示的存活时间。
const MessageTTL = 8 * time.Second

// Probe 返回一次事实轮询的结果。它可能包含网络/系统调用，调用时不得持有存储锁。
type Probe func() domain.ProbeResult

// IssueKey 是 D1 常驻问题的稳定键空间。
type IssueKey string

const (
	IssueGeneral          IssueKey = "general"
	IssueConfig           IssueKey = "config"
	IssueProxyEnable      IssueKey = "proxy.enable"
	IssueProxyDisable     IssueKey = "proxy.disable"
	IssueMode             IssueKey = "mode"
	IssueTunEnable        IssueKey = "tun.enable"
	IssueTunDisable       IssueKey = "tun.disable"
	IssueReload           IssueKey = "reload"
	IssueKernelStart      IssueKey = "kernel.start"
	IssueKernelRestart    IssueKey = "kernel.restart"
	IssueKernelStop       IssueKey = "kernel.stop"
	IssueAutoStartEnable  IssueKey = "autostart.enable"
	IssueAutoStartDisable IssueKey = "autostart.disable"
	IssueDiagnostics      IssueKey = "diagnostics"
	IssueOpenConfig       IssueKey = "open-config"
)

// WarningCode 是 D5-2 从已加载配置派生的固定告警类型。
type WarningCode string

const (
	WarningControllerExposedNoSecret WarningCode = "controller_exposed_no_secret"
	WarningControllerExposed         WarningCode = "controller_exposed"
	WarningControllerUncertain       WarningCode = "controller_uncertain"
)

// ConfigWarning 只携带固定分类和级别，不携带原始配置值或 secret。
type ConfigWarning struct {
	Code     WarningCode
	Severity notice.Severity
}

// RiskCode 是 D5-1 由事实与操作态派生的风险分类。
type RiskCode string

const (
	RiskExitIncomplete          RiskCode = "exit_incomplete"
	RiskProxyExternalKernel     RiskCode = "proxy_external_kernel"
	RiskProxyAuthFailed         RiskCode = "proxy_auth_failed"
	RiskProxyKernelDown         RiskCode = "proxy_kernel_down"
	RiskProxyKernelUnresponsive RiskCode = "proxy_kernel_unresponsive"
	RiskProxyKernelUnknown      RiskCode = "proxy_kernel_unknown"
)

// Risk 是无清除入口、随事实恢复自动消失的告警。
type Risk struct {
	Code     RiskCode
	Severity notice.Severity
}

// Facts 是最近一次轮询确认或已由上轮保留的事实。TUN 未知时不当成关闭。
type Facts struct {
	SystemProxy  bool
	AutoStart    bool
	TrayElevated bool
	Kernel       domain.KernelObservation
	Mode         notice.Mode
	TunOn        bool
	TunKnown     bool
}

// Issue 是一条按稳定键保存的 D1 常驻问题。
type Issue struct {
	Key    IssueKey
	Notice notice.Notice
}

// ViewModel 是菜单、图标和诊断可以读取的不可变快照。
type ViewModel struct {
	Facts          Facts
	Operation      domain.OperationState
	Success        notice.Notice
	Issues         []Issue
	ConfigWarnings []ConfigWarning
	Risks          []Risk
	LastError      notice.Notice
}

// Handler 在状态更新后接收快照；由单一分发循环串行调用。
type Handler func(ViewModel)

// Poller 既承担周期事实探测，也持有全部派生/持久界面状态。
type Poller struct {
	mu      sync.Mutex
	probe   Probe
	handler Handler
	clock   clock.Clock

	facts          Facts
	operation      domain.OperationState
	operationToken uint64
	operationSeq   uint64
	issues         map[IssueKey]notice.Notice
	configWarnings []ConfigWarning
	lastError      notice.Notice
	success        notice.Notice
	successExpiry  time.Time
	successSeq     uint64

	stopped   bool
	done      chan struct{}
	wake      chan struct{}
	stopOnce  sync.Once
	startOnce sync.Once

	latestProbe uint64
	inflight    bool
	pending     bool
}

// NewPoller 创建存储与串行分发循环。调用方在程序退出时调用 Stop。
func NewPoller(probe Probe, handler Handler) *Poller {
	p := &Poller{
		probe:     probe,
		handler:   handler,
		clock:     clock.Real{},
		operation: domain.OpIdle,
		issues:    make(map[IssueKey]notice.Notice),
		done:      make(chan struct{}),
		wake:      make(chan struct{}, 1),
		facts: Facts{
			Kernel: domain.InitialKernelObservation(),
			Mode:   notice.ModeUnknown,
		},
	}
	go p.dispatch()
	return p
}

// SetClock 注入时钟；只应在开始探测前调用。
func (p *Poller) SetClock(c clock.Clock) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clock = clock.Or(c)
}

// SetProbe 替换探测函数。
func (p *Poller) SetProbe(probe Probe) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.probe = probe
}

// SetHandler 替换串行回调。
func (p *Poller) SetHandler(handler Handler) {
	p.mu.Lock()
	p.handler = handler
	p.signalLocked()
	p.mu.Unlock()
}

// Snapshot 返回当前不可变视图，并按注入时钟淘汰过期成功提示。
func (p *Poller) Snapshot() ViewModel {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.snapshotLocked()
}

func (p *Poller) snapshotLocked() ViewModel {
	p.expireSuccessLocked()

	view := ViewModel{
		Facts:          p.facts,
		Operation:      p.operation,
		Success:        p.success,
		ConfigWarnings: append([]ConfigWarning(nil), p.configWarnings...),
		Risks:          deriveRisks(p.facts, p.operation),
		LastError:      p.lastError,
	}
	if len(p.issues) > 0 {
		keys := make([]IssueKey, 0, len(p.issues))
		for key := range p.issues {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
		view.Issues = make([]Issue, 0, len(keys))
		for _, key := range keys {
			view.Issues = append(view.Issues, Issue{Key: key, Notice: p.issues[key]})
		}
	}
	return view
}

// ReportSuccess 写入一条固定成功提示，只清除同目标键已解决的持久问题。
func (p *Poller) ReportSuccess(key IssueKey, success notice.Notice) {
	if !success.Valid() || success.Severity() != notice.SeveritySuccess {
		return
	}
	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return
	}
	now := p.clock.Now()
	p.success = success
	p.successExpiry = now.Add(MessageTTL)
	p.successSeq++
	seq := p.successSeq
	timer := p.clock.After(MessageTTL)
	if key != "" {
		delete(p.issues, key)
	}
	p.signalLocked()
	p.mu.Unlock()
	go p.expireSuccessAfter(seq, timer)
}

// ReportError 写入或更新一个持久问题键，同时记录最近一次受控错误。
func (p *Poller) ReportError(key IssueKey, failure notice.Notice) {
	if !failure.Valid() || failure.Severity() == notice.SeveritySuccess {
		return
	}
	if key == "" {
		key = IssueGeneral
	}
	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return
	}
	p.issues[key] = failure
	p.lastError = failure
	p.signalLocked()
	p.mu.Unlock()
}

// ClearIssue 只移除用户点击清除的那一条，不影响风险、配置告警或其他键。
func (p *Poller) ClearIssue(key IssueKey) {
	p.mu.Lock()
	if !p.stopped {
		if _, ok := p.issues[key]; ok {
			delete(p.issues, key)
			p.signalLocked()
		}
	}
	p.mu.Unlock()
}

// SetConfigWarnings 仅在加载配置成功或失败后的重算点被调用，不参与周期轮询。
func (p *Poller) SetConfigWarnings(warnings []ConfigWarning) {
	p.mu.Lock()
	if !p.stopped {
		p.configWarnings = append([]ConfigWarning(nil), warnings...)
		p.signalLocked()
	}
	p.mu.Unlock()
}

// TryBeginOperation 原子地占用唯一内核操作槽并发布进行态。
func (p *Poller) TryBeginOperation(op domain.OperationState) (uint64, bool) {
	if !op.BlocksKernel() || op == domain.OpExiting || op == domain.OpExitIncomplete {
		return 0, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopped || p.operation != domain.OpIdle {
		return 0, false
	}
	p.operationSeq++
	p.operationToken = p.operationSeq
	p.operation = op
	p.signalLocked()
	return p.operationToken, true
}

// TransitionOperation 在同一代次内更新阶段；旧代次或已结束代次返回 false。
func (p *Poller) TransitionOperation(token uint64, op domain.OperationState) bool {
	if !op.Active() {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopped || token == 0 || token != p.operationToken {
		return false
	}
	p.operation = op
	p.signalLocked()
	return true
}

// BeginExit 无条件抢占进行态并使旧代次失效，关闭代理不需要等待内核槽。
func (p *Poller) BeginExit() uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopped {
		return 0
	}
	p.operationSeq++
	p.operationToken = p.operationSeq
	p.operation = domain.OpExiting
	p.signalLocked()
	return p.operationToken
}

// EndOperation 仅结束仍是当前的代次；成功退出后也会回到 Idle。
func (p *Poller) EndOperation(token uint64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopped || token == 0 || token != p.operationToken {
		return false
	}
	p.operation = domain.OpIdle
	p.operationToken = 0
	p.signalLocked()
	return true
}

// IsCurrent 报告操作代次是否仍是当前命令且未进入退出/停止。
func (p *Poller) IsCurrent(token uint64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.stopped && token != 0 && token == p.operationToken
}

// CurrentOperation 返回进行态及代次（测试和调度观察用）。
func (p *Poller) CurrentOperation() (domain.OperationState, uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.operation, p.operationToken
}

// Done 在存储停止后关闭，等待中的一次性操作应同时监听它以尽快退出。
func (p *Poller) Done() <-chan struct{} { return p.done }

// Trigger 请求一次异步刷新。请求在单次探测在途时合并；更新的代次会使旧结果失效。
func (p *Poller) Trigger() {
	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return
	}
	p.latestProbe++
	if p.inflight {
		p.pending = true
		p.mu.Unlock()
		return
	}
	p.inflight = true
	gen := p.latestProbe
	p.mu.Unlock()
	go p.runProbe(gen)
}

// Start 立即请求一次事实探测，并运行唯一的 5 秒周期循环。
func (p *Poller) Start(interval time.Duration) {
	p.startOnce.Do(func() {
		p.mu.Lock()
		if p.stopped {
			p.mu.Unlock()
			return
		}
		ticks, stop := p.clock.NewTicker(interval)
		p.mu.Unlock()
		p.Trigger()
		go func() {
			defer stop()
			for {
				select {
				case <-ticks:
					p.Trigger()
				case <-p.done:
					return
				}
			}
		}()
	})
}

// Stop 停止轮询与异步状态生效；可重复调用，不等待慢探测。
func (p *Poller) Stop() {
	p.stopOnce.Do(func() {
		p.mu.Lock()
		p.stopped = true
		close(p.done)
		p.mu.Unlock()
	})
}

func (p *Poller) runProbe(gen uint64) {
	p.mu.Lock()
	probe := p.probe
	p.mu.Unlock()

	var result domain.ProbeResult
	if probe != nil {
		result = probe()
	}

	p.mu.Lock()
	if p.stopped {
		p.inflight = false
		p.mu.Unlock()
		return
	}
	if gen == p.latestProbe {
		p.applyProbeLocked(result)
		p.signalLocked()
	}
	p.inflight = false
	var next uint64
	if p.pending {
		p.pending = false
		p.latestProbe++
		next = p.latestProbe
		p.inflight = true
	}
	p.mu.Unlock()
	if next != 0 {
		go p.runProbe(next)
	}
}

func (p *Poller) applyProbeLocked(result domain.ProbeResult) {
	p.facts.SystemProxy = result.SystemProxy
	p.facts.AutoStart = result.AutoStart
	p.facts.TrayElevated = result.TrayElevated
	p.facts.Kernel = result.Kernel

	api := result.Kernel.API
	switch {
	case api.Health == domain.APIUsable:
		p.facts.Mode = notice.ParseMode(string(api.Mode))
		p.facts.TunOn = api.Tun
		p.facts.TunKnown = true
	case result.Kernel.Process.State == domain.ProcessAbsent:
		p.facts.Mode = notice.ModeUnknown
		p.facts.TunOn = false
		p.facts.TunKnown = true
	}
}

func (p *Poller) expireSuccessLocked() {
	if !p.success.Valid() {
		return
	}
	if p.clock.Now().Before(p.successExpiry) {
		return
	}
	p.success = notice.Notice{}
	p.successExpiry = time.Time{}
	p.successSeq++
}

func (p *Poller) expireSuccessAfter(seq uint64, timer <-chan time.Time) {
	select {
	case <-timer:
		p.mu.Lock()
		if !p.stopped && seq == p.successSeq && p.success.Valid() && !p.clock.Now().Before(p.successExpiry) {
			p.success = notice.Notice{}
			p.successExpiry = time.Time{}
			p.successSeq++
			p.signalLocked()
		}
		p.mu.Unlock()
	case <-p.done:
	}
}

func (p *Poller) signalLocked() {
	if p.stopped {
		return
	}
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *Poller) dispatch() {
	for {
		select {
		case <-p.done:
			return
		case <-p.wake:
			p.mu.Lock()
			if p.stopped {
				p.mu.Unlock()
				return
			}
			handler := p.handler
			p.mu.Unlock()
			if handler != nil {
				handler(p.Snapshot())
			}
		}
	}
}

func deriveRisks(f Facts, op domain.OperationState) []Risk {
	risks := make([]Risk, 0, 2)
	if op == domain.OpExitIncomplete {
		risks = append(risks, Risk{Code: RiskExitIncomplete, Severity: notice.SeverityError})
	}
	if !f.SystemProxy {
		return risks
	}
	if op == domain.OpStartingKernel || op == domain.OpRestartingKernel ||
		op == domain.OpWaitingElevation || op == domain.OpHelperRunning ||
		op == domain.OpVerifyingKernel || op == domain.OpExiting {
		return risks
	}

	kernel := f.Kernel
	// 401/403 是已观测到的鉴权结果，优先于进程分类：即使进程恰好退出或属于
	// 外部实例，也不能把鉴权失败误写成“重启内核即可恢复”。
	if kernel.API.Health == domain.APIAuthFailed {
		risks = append(risks, Risk{Code: RiskProxyAuthFailed, Severity: notice.SeverityError})
		return risks
	}
	switch kernel.Process.State {
	case domain.ProcessPresentUnowned:
		risks = append(risks, Risk{Code: RiskProxyExternalKernel, Severity: notice.SeverityError})
		return risks
	case domain.ProcessAbsent:
		risks = append(risks, Risk{Code: RiskProxyKernelDown, Severity: notice.SeverityError})
		return risks
	}

	switch kernel.API.Health {
	case domain.APIUnresponsive:
		if kernel.Process.State == domain.ProcessPresentManaged {
			risks = append(risks, Risk{Code: RiskProxyKernelUnresponsive, Severity: notice.SeverityError})
		} else {
			risks = append(risks, Risk{Code: RiskProxyKernelUnknown, Severity: notice.SeverityError})
		}
	case domain.APIUnchecked:
		// 受管进程存在但 API 尚未有有效观测时也不能报健康；未知与
		// 受管两种已观测进程都保留保守风险，交给下一次真实快照解除。
		if kernel.Process.State == domain.ProcessPresentManaged || kernel.Process.State == domain.ProcessUnknown {
			risks = append(risks, Risk{Code: RiskProxyKernelUnknown, Severity: notice.SeverityError})
		}
	}
	return risks
}

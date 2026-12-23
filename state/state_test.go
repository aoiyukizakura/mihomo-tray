package state

import (
	"sync/atomic"
	"testing"
	"time"

	"mihomo-tray/clocktest"
	"mihomo-tray/domain"
	"mihomo-tray/notice"
)

func newTestPoller(t *testing.T, probe Probe) (*Poller, *clocktest.Fake) {
	t.Helper()
	fake := clocktest.New(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
	p := NewPoller(probe, nil)
	p.SetClock(fake)
	t.Cleanup(p.Stop)
	return p, fake
}

func waitFor(t *testing.T, what string, condition func() bool) {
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

func TestTriggerBroadcastsFactsWithoutHoldingLock(t *testing.T) {
	result := domain.ProbeResult{
		SystemProxy:  true,
		AutoStart:    true,
		TrayElevated: true,
		Kernel: domain.KernelObservation{
			Process: domain.ProcessObservation{State: domain.ProcessPresentManaged},
			API:     domain.APIObservation{Health: domain.APIUsable, Mode: notice.ModeGlobal, Tun: true},
		},
	}
	p, _ := newTestPoller(t, func() domain.ProbeResult { return result })
	got := make(chan ViewModel, 1)
	p.SetHandler(func(v ViewModel) {
		_ = p.Snapshot() // 回调持锁会在这里自锁，测试会超时。
		if !v.Facts.SystemProxy {
			return
		}
		select {
		case got <- v:
		default:
		}
	})
	p.Trigger()

	select {
	case v := <-got:
		if !v.Facts.SystemProxy || !v.Facts.AutoStart || !v.Facts.TrayElevated {
			t.Fatalf("facts = %+v", v.Facts)
		}
		if v.Facts.Mode != notice.ModeGlobal || !v.Facts.TunOn || !v.Facts.TunKnown {
			t.Fatalf("内核事实 = %+v", v.Facts)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("未收到轮询回调")
	}
}

func TestStaleInflightProbeNeverOverwritesNewerObservation(t *testing.T) {
	started := make(chan int, 2)
	releaseOld := make(chan struct{})
	var seq atomic.Int32
	p, _ := newTestPoller(t, func() domain.ProbeResult {
		n := int(seq.Add(1))
		started <- n
		if n == 1 {
			<-releaseOld
			return domain.ProbeResult{
				SystemProxy: true,
				Kernel: domain.KernelObservation{
					Process: domain.ProcessObservation{State: domain.ProcessPresentUnowned},
					API:     domain.APIObservation{Health: domain.APIUnresponsive},
				},
			}
		}
		return domain.ProbeResult{
			SystemProxy: true,
			Kernel: domain.KernelObservation{
				Process: domain.ProcessObservation{State: domain.ProcessPresentManaged},
				API:     domain.APIObservation{Health: domain.APIUsable, Mode: notice.ModeDirect, Tun: false},
			},
		}
	})
	p.Trigger()
	if got := <-started; got != 1 {
		t.Fatalf("first probe id = %d", got)
	}
	p.Trigger() // 在途时只能合并，不能让第二次探测并行或使第一次结果生效。
	select {
	case got := <-started:
		t.Fatalf("probe %d started while old probe was still in flight", got)
	default:
	}
	close(releaseOld)
	if got := <-started; got != 2 {
		t.Fatalf("second probe id = %d", got)
	}
	waitFor(t, "较新的探测结果生效", func() bool {
		v := p.Snapshot()
		return v.Facts.Kernel.Process.State == domain.ProcessPresentManaged && v.Facts.Mode == notice.ModeDirect
	})
	v := p.Snapshot()
	if v.Facts.Kernel.API.Health != domain.APIUsable || len(v.Risks) != 0 {
		t.Fatalf("stale observation leaked: %+v", v)
	}
}

func TestStaleHealthyProbeCannotClearNewerRisk(t *testing.T) {
	started := make(chan int, 2)
	releaseOld := make(chan struct{})
	var seq atomic.Int32
	p, _ := newTestPoller(t, func() domain.ProbeResult {
		n := int(seq.Add(1))
		started <- n
		if n == 1 {
			<-releaseOld
			return domain.ProbeResult{
				SystemProxy: true,
				Kernel: domain.KernelObservation{
					Process: domain.ProcessObservation{State: domain.ProcessPresentManaged},
					API:     domain.APIObservation{Health: domain.APIUsable, Mode: notice.ModeRule},
				},
			}
		}
		return domain.ProbeResult{
			SystemProxy: true,
			Kernel: domain.KernelObservation{
				Process: domain.ProcessObservation{State: domain.ProcessAbsent},
				API:     domain.APIObservation{Health: domain.APIUnchecked, Mode: notice.ModeUnknown},
			},
		}
	})
	p.Trigger()
	if got := <-started; got != 1 {
		t.Fatalf("first probe id = %d", got)
	}
	p.Trigger() // 在途期间的新请求让旧健康结果失效。
	close(releaseOld)
	if got := <-started; got != 2 {
		t.Fatalf("second probe id = %d", got)
	}
	waitFor(t, "较新的风险快照生效", func() bool {
		v := p.Snapshot()
		return v.Facts.Kernel.Process.State == domain.ProcessAbsent &&
			len(v.Risks) == 1 && v.Risks[0].Code == RiskProxyKernelDown
	})
	if v := p.Snapshot(); v.Facts.Kernel.API.Health == domain.APIUsable {
		t.Fatalf("旧健康结果覆盖了新风险: %+v", v)
	}
}

func TestPeriodicPollingStaysOneProbePerTickWithRiskDisplayed(t *testing.T) {
	var probes atomic.Int32
	p, fake := newTestPoller(t, func() domain.ProbeResult {
		probes.Add(1)
		return domain.ProbeResult{
			SystemProxy: true,
			Kernel: domain.KernelObservation{
				Process: domain.ProcessObservation{State: domain.ProcessAbsent},
				API:     domain.APIObservation{Health: domain.APIUnchecked},
			},
		}
	})
	p.Start(5 * time.Second)
	waitFor(t, "启动立即探测一次并派生风险", func() bool {
		v := p.Snapshot()
		return probes.Load() == 1 && len(v.Risks) == 1 && v.Risks[0].Code == RiskProxyKernelDown
	})
	for i := int32(2); i <= 4; i++ {
		fake.Advance(5 * time.Second)
		waitFor(t, "每个周期仅新增一次探测", func() bool { return probes.Load() == i })
		time.Sleep(5 * time.Millisecond)
		if got := probes.Load(); got != i {
			t.Fatalf("周期 %d 探测次数 = %d，期望 %d", i, got, i)
		}
		if v := p.Snapshot(); len(v.Risks) != 1 {
			t.Fatalf("周期 %d 风险丢失: %+v", i, v.Risks)
		}
	}
}

func TestSuccessExpiresWithFakeClockAndDoesNotOverwriteIssues(t *testing.T) {
	p, fake := newTestPoller(t, nil)
	p.ReportError(IssueReload, notice.New(notice.ReloadFailed))
	p.ReportError(IssueMode, notice.New(notice.ModeChangeFailed))
	p.ReportSuccess(IssueReload, notice.New(notice.Reloaded))

	v := p.Snapshot()
	if v.Success.Code() != notice.Reloaded || !v.LastError.Valid() {
		t.Fatalf("成功与持久问题应并存: %+v", v)
	}
	if len(v.Issues) != 1 || v.Issues[0].Key != IssueMode {
		t.Fatalf("只应清除 reload 键: %+v", v.Issues)
	}
	if fake.Now().Before(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("时钟未注入")
	}
	fake.Advance(MessageTTL / 2)
	if !p.Snapshot().Success.Valid() {
		t.Fatal("成功提示提前过期")
	}
	fake.Advance(MessageTTL / 2)
	waitFor(t, "成功提示过期", func() bool { return !p.Snapshot().Success.Valid() })
	if len(p.Snapshot().Issues) != 1 {
		t.Fatal("过期不应清除持久问题")
	}
}

func TestUnrelatedSuccessAndConfigFailureDoNotEraseEachOther(t *testing.T) {
	p, _ := newTestPoller(t, nil)
	p.ReportError(IssueConfig, notice.New(notice.ConfigInvalidYAML))
	p.ReportSuccess(IssueProxyEnable, notice.WithPort(notice.ProxyEnabled, 7890))
	if v := p.Snapshot(); v.Success.Code() != notice.ProxyEnabled || len(v.Issues) != 1 || v.Issues[0].Key != IssueConfig {
		t.Fatalf("view = %+v", v)
	}
	p.ClearIssue(IssueConfig)
	if len(p.Snapshot().Issues) != 0 || len(p.Snapshot().ConfigWarnings) != 0 {
		t.Fatal("清理仅应作用于指定问题")
	}
}

func TestClearIssueDoesNotAffectDerivedRisk(t *testing.T) {
	result := domain.ProbeResult{
		SystemProxy: true,
		Kernel: domain.KernelObservation{
			Process: domain.ProcessObservation{State: domain.ProcessPresentManaged},
			API:     domain.APIObservation{Health: domain.APIUnresponsive, Problem: notice.New(notice.APITimeout)},
		},
	}
	p, _ := newTestPoller(t, func() domain.ProbeResult { return result })
	p.ReportError(IssueMode, notice.New(notice.ModeChangeFailed))
	p.ClearIssue(IssueMode)
	p.Trigger()
	waitFor(t, "派生风险", func() bool { return len(p.Snapshot().Risks) == 1 })
	if got := p.Snapshot().Risks[0].Code; got != RiskProxyKernelUnresponsive {
		t.Fatalf("risk = %q", got)
	}

	result.SystemProxy = false
	p.Trigger()
	waitFor(t, "风险随事实恢复", func() bool { return len(p.Snapshot().Risks) == 0 })
}

func TestProbeKeepsTunUnknownAndLastKnownValue(t *testing.T) {
	var result domain.ProbeResult
	p, _ := newTestPoller(t, func() domain.ProbeResult { return result })

	result.Kernel = domain.KernelObservation{
		Process: domain.ProcessObservation{State: domain.ProcessPresentManaged},
		API:     domain.APIObservation{Health: domain.APIUsable, Mode: notice.ModeRule, Tun: true},
	}
	p.Trigger()
	waitFor(t, "首次可用探测", func() bool { return p.Snapshot().Facts.TunKnown })

	result.Kernel.API = domain.APIObservation{Health: domain.APIUnresponsive, Problem: notice.New(notice.APITimeout)}
	p.Trigger()
	waitFor(t, "无响应探测", func() bool { return p.Snapshot().Facts.Kernel.API.Health == domain.APIUnresponsive })
	v := p.Snapshot()
	if !v.Facts.TunKnown || !v.Facts.TunOn || v.Facts.Mode != notice.ModeRule {
		t.Fatalf("无响应不得当作关闭: %+v", v.Facts)
	}

	result.Kernel = domain.KernelObservation{
		Process: domain.ProcessObservation{State: domain.ProcessAbsent},
		API:     domain.APIObservation{Health: domain.APIUnresponsive, Problem: notice.New(notice.KernelNotRunning)},
	}
	p.Trigger()
	waitFor(t, "进程消失", func() bool { return p.Snapshot().Facts.Kernel.Process.State == domain.ProcessAbsent })
	v = p.Snapshot()
	if !v.Facts.TunKnown || v.Facts.TunOn || v.Facts.Mode != notice.ModeUnknown {
		t.Fatalf("确认停运后应清零模式/TUN: %+v", v.Facts)
	}
}

func TestOperationSlotAndGeneration(t *testing.T) {
	p, _ := newTestPoller(t, nil)
	token, ok := p.TryBeginOperation(domain.OpReloading)
	if !ok || token == 0 || !p.IsCurrent(token) {
		t.Fatalf("token=%d ok=%v", token, ok)
	}
	if _, ok := p.TryBeginOperation(domain.OpChangingMode); ok {
		t.Fatal("第二个内核操作应被拒绝")
	}
	if !p.TransitionOperation(token, domain.OpVerifyingKernel) || p.Snapshot().Operation != domain.OpVerifyingKernel {
		t.Fatal("同代次阶段切换失败")
	}
	exitToken := p.BeginExit()
	if exitToken == token || p.IsCurrent(token) || p.Snapshot().Operation != domain.OpExiting {
		t.Fatal("退出应抢占并使旧代次失效")
	}
	if p.TransitionOperation(token, domain.OpReloading) || p.EndOperation(token) {
		t.Fatal("旧代次不得更新状态")
	}
	if !p.EndOperation(exitToken) || p.Snapshot().Operation != domain.OpIdle {
		t.Fatal("当前退出代次应可结束")
	}
}

func TestOperationTriggersDispatchButConfigWarningsSurviveProbe(t *testing.T) {
	p, _ := newTestPoller(t, nil)
	got := make(chan domain.OperationState, 4)
	p.SetHandler(func(v ViewModel) {
		select {
		case got <- v.Operation:
		default:
		}
	})
	token, ok := p.TryBeginOperation(domain.OpStartingKernel)
	if !ok {
		t.Fatal("未能占用操作槽")
	}
	select {
	case op := <-got:
		if op != domain.OpStartingKernel {
			t.Fatalf("op = %s", op)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("操作态未广播")
	}
	p.SetConfigWarnings([]ConfigWarning{{Code: WarningControllerExposedNoSecret, Severity: notice.SeverityWarning}})
	p.Trigger()
	waitFor(t, "配置告警不因轮询消失", func() bool {
		v := p.Snapshot()
		return v.Operation == domain.OpStartingKernel && len(v.ConfigWarnings) == 1
	})
	p.EndOperation(token)
	exitToken := p.BeginExit()
	if exitToken == 0 || !p.TransitionOperation(exitToken, domain.OpExitIncomplete) {
		t.Fatal("未能开始退出")
	}
	p.Trigger()
	waitFor(t, "退出未完成风险与配置告警共存", func() bool {
		v := p.Snapshot()
		return len(v.Risks) == 1 && v.ConfigWarnings[0].Code == WarningControllerExposedNoSecret
	})
}

func TestTryBeginRejectsNonBlockingStates(t *testing.T) {
	p, _ := newTestPoller(t, nil)
	for _, op := range []domain.OperationState{"", domain.OpIdle, domain.OpExiting, domain.OpExitIncomplete} {
		if _, ok := p.TryBeginOperation(op); ok {
			t.Fatalf("不应接受 %s", op)
		}
	}
}

func TestStopIsIdempotentAndSilencesWrites(t *testing.T) {
	p := NewPoller(nil, nil)
	p.Stop()
	p.Stop()
	p.ReportError(IssueMode, notice.New(notice.ModeChangeFailed))
	if p.Snapshot().LastError.Valid() {
		t.Fatal("停止后不应再写入")
	}
}

func TestDerivedRiskTable(t *testing.T) {
	base := Facts{SystemProxy: true}
	cases := []struct {
		name string
		f    Facts
		op   domain.OperationState
		want RiskCode
	}{
		{"external", Facts{SystemProxy: true, Kernel: domain.KernelObservation{Process: domain.ProcessObservation{State: domain.ProcessPresentUnowned}}}, domain.OpReloading, RiskProxyExternalKernel},
		{"down", Facts{SystemProxy: true, Kernel: domain.KernelObservation{Process: domain.ProcessObservation{State: domain.ProcessAbsent}}}, domain.OpReloading, RiskProxyKernelDown},
		{"auth", Facts{SystemProxy: true, Kernel: domain.KernelObservation{Process: domain.ProcessObservation{State: domain.ProcessPresentManaged}, API: domain.APIObservation{Health: domain.APIAuthFailed}}}, domain.OpReloading, RiskProxyAuthFailed},
		{"unresponsive", Facts{SystemProxy: true, Kernel: domain.KernelObservation{Process: domain.ProcessObservation{State: domain.ProcessPresentManaged}, API: domain.APIObservation{Health: domain.APIUnresponsive}}}, domain.OpReloading, RiskProxyKernelUnresponsive},
		{"unknown api", Facts{SystemProxy: true, Kernel: domain.KernelObservation{Process: domain.ProcessObservation{State: domain.ProcessUnknown}, API: domain.APIObservation{Health: domain.APIUnchecked}}}, domain.OpReloading, RiskProxyKernelUnknown},
		{"exit incomplete", Facts{SystemProxy: false}, domain.OpExitIncomplete, RiskExitIncomplete},
		{"managed usable", Facts{SystemProxy: true, Kernel: domain.KernelObservation{Process: domain.ProcessObservation{State: domain.ProcessPresentManaged}, API: domain.APIObservation{Health: domain.APIUsable}}}, domain.OpIdle, ""},
		{"proxy off", Facts{SystemProxy: false, Kernel: domain.KernelObservation{Process: domain.ProcessObservation{State: domain.ProcessAbsent}, API: domain.APIObservation{Health: domain.APIUnresponsive}}}, domain.OpIdle, ""},
		{"starting suppresses", Facts{SystemProxy: true, Kernel: domain.KernelObservation{Process: domain.ProcessObservation{State: domain.ProcessAbsent}, API: domain.APIObservation{Health: domain.APIUnchecked}}}, domain.OpStartingKernel, ""},
		{"restarting suppresses", Facts{SystemProxy: true, Kernel: domain.KernelObservation{Process: domain.ProcessObservation{State: domain.ProcessPresentManaged}, API: domain.APIObservation{Health: domain.APIUnresponsive}}}, domain.OpRestartingKernel, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := deriveRisks(tc.f, tc.op)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("risks = %+v, want none", got)
				}
				return
			}
			if len(got) != 1 || got[0].Code != tc.want {
				t.Fatalf("risks = %+v, want %s", got, tc.want)
			}
		})
	}
	if got := deriveRisks(base, domain.OpIdle); len(got) != 0 {
		t.Fatalf("未知但非 managed 不应误报: %+v", got)
	}
	if got := deriveRisks(Facts{SystemProxy: true}, domain.OpStartingKernel); len(got) != 0 {
		t.Fatalf("启动阶段应暂缓派生风险: %+v", got)
	}
}

func TestProcessAndAPIObservationsAreNotConflated(t *testing.T) {
	cases := []struct {
		name    string
		process domain.ProcessState
		health  domain.APIHealth
		want    RiskCode // 空表示不应派生代理风险
	}{
		{"managed+auth", domain.ProcessPresentManaged, domain.APIAuthFailed, RiskProxyAuthFailed},
		{"managed+unresponsive", domain.ProcessPresentManaged, domain.APIUnresponsive, RiskProxyKernelUnresponsive},
		{"managed+usable", domain.ProcessPresentManaged, domain.APIUsable, ""},
		{"managed+unchecked", domain.ProcessPresentManaged, domain.APIUnchecked, RiskProxyKernelUnknown},
		{"absent+auth", domain.ProcessAbsent, domain.APIAuthFailed, RiskProxyAuthFailed},
		{"absent+unresponsive", domain.ProcessAbsent, domain.APIUnresponsive, RiskProxyKernelDown},
		{"absent+usable", domain.ProcessAbsent, domain.APIUsable, RiskProxyKernelDown},
		{"unowned+auth", domain.ProcessPresentUnowned, domain.APIAuthFailed, RiskProxyAuthFailed},
		{"unowned+unresponsive", domain.ProcessPresentUnowned, domain.APIUnresponsive, RiskProxyExternalKernel},
		{"unknown+auth", domain.ProcessUnknown, domain.APIAuthFailed, RiskProxyAuthFailed},
		{"unknown+unresponsive", domain.ProcessUnknown, domain.APIUnresponsive, RiskProxyKernelUnknown},
		{"unknown+unchecked", domain.ProcessUnknown, domain.APIUnchecked, RiskProxyKernelUnknown},
		{"unknown+usable", domain.ProcessUnknown, domain.APIUsable, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			facts := Facts{
				SystemProxy: true,
				Kernel: domain.KernelObservation{
					Process: domain.ProcessObservation{State: tc.process},
					API:     domain.APIObservation{Health: tc.health},
				},
			}
			got := deriveRisks(facts, domain.OpIdle)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("risks = %+v, want none", got)
				}
				return
			}
			if len(got) != 1 || got[0].Code != tc.want {
				t.Fatalf("risks = %+v, want %s", got, tc.want)
			}
		})
	}
}

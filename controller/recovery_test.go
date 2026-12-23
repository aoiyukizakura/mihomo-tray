package controller

import (
	"sync"
	"testing"
	"time"

	"mihomo-tray/domain"
	"mihomo-tray/notice"
	"mihomo-tray/state"
)

func setKernelObservation(kernel *fakeKernel, obs domain.KernelObservation) {
	kernel.mu.Lock()
	kernel.obs = obs
	kernel.mu.Unlock()
}

func hasRisk(v state.ViewModel, code state.RiskCode) bool {
	for _, risk := range v.Risks {
		if risk.Code == code {
			return true
		}
	}
	return false
}

func findIssue(v state.ViewModel, key state.IssueKey) (notice.Notice, bool) {
	for _, issue := range v.Issues {
		if issue.Key == key {
			return issue.Notice, true
		}
	}
	return notice.Notice{}, false
}

func TestRestartKernelPublishesStartingBeforeSlowObservation(t *testing.T) {
	kernel := &fakeKernel{startReady: true}
	tc := newTestController(t, kernel, &fakeProxy{enabled: true}, &fakeAutoStart{})
	tc.poll.Trigger()
	waitUntil(t, "先确认代理开启且内核未运行", func() bool {
		v := tc.poll.Snapshot()
		return v.Facts.SystemProxy && v.Facts.Kernel.Process.State == domain.ProcessAbsent &&
			hasRisk(v, state.RiskProxyKernelDown)
	})

	entered := make(chan struct{})
	releaseObserve := make(chan struct{})
	var once sync.Once
	kernel.mu.Lock()
	kernel.beforeObserve = func() {
		once.Do(func() {
			close(entered)
			<-releaseObserve
		})
	}
	kernel.mu.Unlock()

	tc.c.RestartKernel()
	if op := tc.poll.Snapshot().Operation; op != domain.OpStartingKernel {
		t.Fatalf("重启缺席内核应立即显示启动中，got %s", op)
	}
	tc.c.RestartKernel()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("后台权威观察未开始")
	}
	if v := tc.poll.Snapshot(); v.Operation != domain.OpStartingKernel || len(v.Risks) != 0 {
		t.Fatalf("启动中应只显示进行态、不把旧事实报成异常退出: %+v", v)
	}
	close(releaseObserve)
	waitUntil(t, "缺席内核启动成功", func() bool {
		v := tc.poll.Snapshot()
		return v.Operation == domain.OpIdle && v.Success.Code() == notice.KernelRestarted
	})
	waitUntil(t, "成功后的新快照确认健康并消除风险", func() bool {
		v := tc.poll.Snapshot()
		return v.Facts.Kernel.Process.State == domain.ProcessPresentManaged &&
			v.Facts.Kernel.API.Health == domain.APIUsable && !hasRisk(v, state.RiskProxyKernelDown)
	})
	starts, stops, _ := kernel.callCounts()
	if starts != 1 || stops != 0 {
		t.Fatalf("启动调用=%d 停止调用=%d，期望 1/0", starts, stops)
	}
}

func TestRestartKernelFailureKeepsD5RiskAndD1IssueTogether(t *testing.T) {
	cases := []struct {
		name       string
		kernel     *fakeKernel
		wantRisk   state.RiskCode
		wantStarts int
		wantStops  int
	}{
		{
			name:       "absent kernel start fails",
			kernel:     &fakeKernel{startNotice: notice.New(notice.KernelStartFailed)},
			wantRisk:   state.RiskProxyKernelDown,
			wantStarts: 1,
		},
		{
			name: "managed unresponsive kernel stop fails",
			kernel: &fakeKernel{
				obs: domain.KernelObservation{
					Process: domain.ProcessObservation{State: domain.ProcessPresentManaged, PID: 4242},
					API:     domain.APIObservation{Health: domain.APIUnresponsive, Mode: notice.ModeUnknown, Problem: notice.New(notice.APITimeout)},
				},
				stopNotice: notice.New(notice.KernelStopFailed),
			},
			wantRisk:  state.RiskProxyKernelUnresponsive,
			wantStops: 1,
		},
	}
	for _, tcCase := range cases {
		t.Run(tcCase.name, func(t *testing.T) {
			tc := newTestController(t, tcCase.kernel, &fakeProxy{enabled: true}, &fakeAutoStart{})
			tc.poll.Trigger()
			waitUntil(t, "先确认断网风险", func() bool {
				v := tc.poll.Snapshot()
				return v.Operation == domain.OpIdle && hasRisk(v, tcCase.wantRisk)
			})

			tc.c.RestartKernel()
			waitUntil(t, "重启失败问题出现", func() bool {
				v := tc.poll.Snapshot()
				_, ok := findIssue(v, state.IssueKernelRestart)
				return ok && v.Operation == domain.OpIdle
			})
			v := tc.poll.Snapshot()
			issue, ok := findIssue(v, state.IssueKernelRestart)
			if !ok || issue.Code() != notice.KernelRestartFailed {
				t.Fatalf("重启失败 D1 = %+v", issue)
			}
			if !hasRisk(v, tcCase.wantRisk) {
				t.Fatalf("重启失败且风险未解除时必须同屏保留 D5: %+v", v)
			}

			tc.poll.ReportSuccess(state.IssueMode, notice.New(notice.ModeChanged))
			v = tc.poll.Snapshot()
			if !hasRisk(v, tcCase.wantRisk) {
				t.Fatalf("无关成功消息不得清除 D5 或风险事实: %+v", v)
			}
			tc.poll.ClearIssue(state.IssueKernelRestart)
			v = tc.poll.Snapshot()
			if _, ok := findIssue(v, state.IssueKernelRestart); ok || !hasRisk(v, tcCase.wantRisk) {
				t.Fatalf("清除 D1 只移除问题槽，不得改变风险: %+v", v)
			}

			starts, stops, _ := tcCase.kernel.callCounts()
			if starts != tcCase.wantStarts || stops != tcCase.wantStops {
				t.Fatalf("调用次数 starts=%d stops=%d，期望 %d/%d", starts, stops, tcCase.wantStarts, tcCase.wantStops)
			}
		})
	}
}

func TestRestartKernelRefusesForeignOrUncertainKernelWithoutProcessAction(t *testing.T) {
	cases := []struct {
		name     string
		obs      domain.KernelObservation
		wantCode notice.Code
	}{
		{
			name: "external unowned",
			obs: domain.KernelObservation{
				Process: domain.ProcessObservation{State: domain.ProcessPresentUnowned},
				API:     domain.UncheckedAPI(),
			},
			wantCode: notice.TargetNotManaged,
		},
		{
			name: "managed but auth failed",
			obs: domain.KernelObservation{
				Process: domain.ProcessObservation{State: domain.ProcessPresentManaged},
				API:     domain.APIObservation{Health: domain.APIAuthFailed, Problem: notice.New(notice.APIAuthFailed)},
			},
			wantCode: notice.APIAuthFailed,
		},
		{
			name: "process unknown",
			obs: domain.KernelObservation{
				Process: domain.ProcessObservation{State: domain.ProcessUnknown},
				API:     domain.UncheckedAPI(),
			},
			wantCode: notice.KernelNotRunning,
		},
	}
	for _, tcCase := range cases {
		t.Run(tcCase.name, func(t *testing.T) {
			tc := newTestController(t, &fakeKernel{obs: tcCase.obs}, &fakeProxy{enabled: true}, &fakeAutoStart{})
			tc.poll.Trigger()
			waitUntil(t, "先确认不可接管的内核事实", func() bool {
				return tc.poll.Snapshot().Facts.Kernel.Process.State == tcCase.obs.Process.State &&
					tc.poll.Snapshot().Facts.Kernel.API.Health == tcCase.obs.API.Health
			})
			tc.c.RestartKernel()
			waitUntil(t, "拒绝时给出受控问题", func() bool {
				_, ok := findIssue(tc.poll.Snapshot(), state.IssueKernelRestart)
				return ok
			})
			issue, _ := findIssue(tc.poll.Snapshot(), state.IssueKernelRestart)
			if issue.Code() != tcCase.wantCode {
				t.Fatalf("notice = %s, want %s", issue.Code(), tcCase.wantCode)
			}
			if op := tc.poll.Snapshot().Operation; op != domain.OpIdle {
				t.Fatalf("拒绝路径不得占用操作槽: %s", op)
			}
			starts, stops, _ := tc.k.callCounts()
			if starts != 0 || stops != 0 {
				t.Fatalf("拒绝路径仍操作了进程: starts=%d stops=%d", starts, stops)
			}
		})
	}
}

func TestRestartKernelReobservesBeforeStoppingAProcessThatBecameUnowned(t *testing.T) {
	kernel := &fakeKernel{}
	tc := newTestController(t, kernel, &fakeProxy{enabled: true}, &fakeAutoStart{})
	tc.poll.Trigger()
	waitUntil(t, "先确认内核缺席", func() bool {
		return tc.poll.Snapshot().Facts.Kernel.Process.State == domain.ProcessAbsent
	})

	// 已确认快照是 Absent；快照之后外部实例出现。后台 Observe 不得依据旧快照继续 Start/Stop。
	setKernelObservation(kernel, domain.KernelObservation{
		Process: domain.ProcessObservation{State: domain.ProcessPresentUnowned},
		API: domain.APIObservation{
			Health:  domain.APIUnresponsive,
			Problem: notice.New(notice.APITimeout),
		},
	})
	tc.c.RestartKernel()
	if op := tc.poll.Snapshot().Operation; op != domain.OpStartingKernel {
		t.Fatalf("按已确认快照应先发布启动中，got %s", op)
	}
	waitUntil(t, "权威观察后拒绝启动", func() bool {
		v := tc.poll.Snapshot()
		_, ok := findIssue(v, state.IssueKernelRestart)
		return ok && v.Operation == domain.OpIdle
	})
	issue, _ := findIssue(tc.poll.Snapshot(), state.IssueKernelRestart)
	if issue.Code() != notice.TargetNotManaged {
		t.Fatalf("竞态拒绝 notice = %s", issue.Code())
	}
	starts, stops, _ := kernel.callCounts()
	if starts != 0 || stops != 0 {
		t.Fatalf("快照后变成外部进程仍被操作: starts=%d stops=%d", starts, stops)
	}
}

func TestReloadingRejectsDuplicatesAndConflictsBeforeCompletion(t *testing.T) {
	kernel := readyKernel()
	kernel.reloadStarted = make(chan struct{})
	kernel.releaseReload = make(chan struct{})
	observeEntered := make(chan struct{})
	releaseObserve := make(chan struct{})
	var once sync.Once
	kernel.mu.Lock()
	kernel.beforeObserve = func() {
		once.Do(func() {
			close(observeEntered)
			<-releaseObserve
		})
	}
	kernel.mu.Unlock()
	tc := newTestController(t, kernel, &fakeProxy{}, &fakeAutoStart{})

	tc.c.Reload()
	if op := tc.poll.Snapshot().Operation; op != domain.OpReloading {
		t.Fatalf("Reload 应立即发布重载中，got %s", op)
	}
	select {
	case <-observeEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("重载未开始观察")
	}
	tc.c.Reload()
	tc.c.Reload()
	starts, stops, reloads := kernel.callCounts()
	if starts != 0 || stops != 0 || reloads != 0 {
		t.Fatalf("慢观察期间不得执行重复/冲突调用: starts=%d stops=%d reloads=%d", starts, stops, reloads)
	}

	close(releaseObserve)
	select {
	case <-kernel.reloadStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("观察结束后未进入慢 HTTP 重载")
	}
	before := kernel.observeCount()
	tc.c.SetMode("global")
	tc.c.ToggleTUN()
	tc.c.RestartKernel()
	waitUntil(t, "冲突请求完成观察后被操作槽拒绝", func() bool {
		return kernel.observeCount() >= before+2
	})
	_, _, reloaded, lastMode, lastTun := kernel.flags()
	starts, stops, reloads = kernel.callCounts()
	if reloaded != true || reloads != 1 || starts != 0 || stops != 0 || lastMode != "" || lastTun {
		t.Fatalf("重载在途时冲突动作生效: reloaded=%v reloads=%d starts=%d stops=%d lastMode=%q lastTun=%v",
			reloaded, reloads, starts, stops, lastMode, lastTun)
	}
	if op := tc.poll.Snapshot().Operation; op != domain.OpReloading {
		t.Fatalf("冲突请求改变了进行态: %s", op)
	}

	close(kernel.releaseReload)
	waitUntil(t, "原重载完成后恢复空闲", func() bool {
		v := tc.poll.Snapshot()
		return v.Operation == domain.OpIdle && v.Success.Code() == notice.Reloaded
	})
	_, _, reloads = kernel.callCounts()
	if reloads != 1 {
		t.Fatalf("快速连点后只应发一次重载请求，got %d", reloads)
	}
}

func TestDisableProxyRiskDisappearsOnlyAfterConfirmedSnapshot(t *testing.T) {
	t.Run("success confirms proxy off", func(t *testing.T) {
		proxy := &fakeProxy{enabled: true}
		tc := newTestController(t, &fakeKernel{}, proxy, &fakeAutoStart{})
		tc.poll.Trigger()
		waitUntil(t, "先确认代理开且内核未运行", func() bool {
			return hasRisk(tc.poll.Snapshot(), state.RiskProxyKernelDown)
		})
		tc.c.DisableProxy()
		waitUntil(t, "关闭成功后风险随确认快照消失", func() bool {
			v := tc.poll.Snapshot()
			return v.Success.Code() == notice.ProxyDisabled && !v.Facts.SystemProxy &&
				!hasRisk(v, state.RiskProxyKernelDown)
		})
		if _, _, disableCalls, _, _ := proxy.state(); disableCalls != 1 {
			t.Fatalf("disableCalls = %d", disableCalls)
		}
	})
	t.Run("failure keeps risk and reports D1", func(t *testing.T) {
		proxy := &fakeProxy{enabled: true, disableNotice: notice.New(notice.ProxyDisableFailed)}
		tc := newTestController(t, &fakeKernel{}, proxy, &fakeAutoStart{})
		tc.poll.Trigger()
		waitUntil(t, "先确认断网风险", func() bool {
			return hasRisk(tc.poll.Snapshot(), state.RiskProxyKernelDown)
		})
		tc.c.DisableProxy()
		waitUntil(t, "关闭失败出现常驻问题", func() bool {
			_, ok := findIssue(tc.poll.Snapshot(), state.IssueProxyDisable)
			return ok
		})
		v := tc.poll.Snapshot()
		if !v.Facts.SystemProxy || !hasRisk(v, state.RiskProxyKernelDown) {
			t.Fatalf("关闭失败后风险必须保留: %+v", v)
		}
		issue, _ := findIssue(v, state.IssueProxyDisable)
		if issue.Code() != notice.ProxyDisableFailed {
			t.Fatalf("issue = %+v", issue)
		}
	})
}

func TestRestartKernelManagedUnresponsiveShowsRestartingThenRecovers(t *testing.T) {
	kernel := &fakeKernel{
		startReady: true,
		obs: domain.KernelObservation{
			Process: domain.ProcessObservation{State: domain.ProcessPresentManaged, PID: 4242},
			API:     domain.APIObservation{Health: domain.APIUnresponsive, Mode: notice.ModeRule, Problem: notice.New(notice.APITimeout)},
		},
	}
	tc := newTestController(t, kernel, &fakeProxy{enabled: true}, &fakeAutoStart{})
	tc.poll.Trigger()
	waitUntil(t, "先确认内核无响应", func() bool {
		return hasRisk(tc.poll.Snapshot(), state.RiskProxyKernelUnresponsive)
	})
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	kernel.mu.Lock()
	kernel.beforeObserve = func() {
		once.Do(func() {
			close(entered)
			<-release
		})
	}
	kernel.mu.Unlock()

	tc.c.RestartKernel()
	if op := tc.poll.Snapshot().Operation; op != domain.OpRestartingKernel {
		t.Fatalf("重启受管内核应立即显示重启中，got %s", op)
	}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("后台权威观察未开始")
	}
	if v := tc.poll.Snapshot(); v.Operation != domain.OpRestartingKernel || len(v.Risks) != 0 {
		t.Fatalf("重启中应只显示进行态、暂不把旧事实报成无响应: %+v", v)
	}
	close(release)
	waitUntil(t, "受管内核重启成功并恢复健康", func() bool {
		v := tc.poll.Snapshot()
		return v.Operation == domain.OpIdle && v.Success.Code() == notice.KernelRestarted &&
			v.Facts.Kernel.Process.State == domain.ProcessPresentManaged &&
			v.Facts.Kernel.API.Health == domain.APIUsable &&
			!hasRisk(v, state.RiskProxyKernelUnresponsive)
	})
	starts, stops, _ := kernel.callCounts()
	if starts != 1 || stops != 1 {
		t.Fatalf("starts=%d stops=%d，期望各 1 次", starts, stops)
	}
}

func TestLateReloadFailureAfterExitIsDropped(t *testing.T) {
	kernel := readyKernel()
	kernel.reloadStarted = make(chan struct{})
	kernel.releaseReload = make(chan struct{})
	kernel.reloadFnDone = make(chan struct{})
	kernel.reloadNotice = notice.New(notice.APIServerError)
	tc := newTestController(t, kernel, &fakeProxy{enabled: true}, &fakeAutoStart{})
	tc.poll.Trigger()
	waitUntil(t, "先确认健康快照", func() bool {
		return tc.poll.Snapshot().Facts.Kernel.API.Health == domain.APIUsable
	})
	tc.c.Reload()
	select {
	case <-kernel.reloadStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("重载未开始")
	}
	tc.c.Shutdown()
	if op := tc.poll.Snapshot().Operation; op != domain.OpExiting {
		t.Fatalf("退出态 = %s", op)
	}
	close(kernel.releaseReload)
	select {
	case <-kernel.reloadFnDone:
	case <-time.After(2 * time.Second):
		t.Fatal("迟到重载未结束")
	}
	time.Sleep(10 * time.Millisecond)
	v := tc.poll.Snapshot()
	if v.Operation != domain.OpExiting || len(v.Issues) != 0 || v.Success.Valid() {
		t.Fatalf("退出后迟到失败被发布: %+v", v)
	}
	starts, stops, reloads := kernel.callCounts()
	if starts != 0 || stops != 1 || reloads != 1 {
		t.Fatalf("starts=%d stops=%d reloads=%d", starts, stops, reloads)
	}
}

func TestReloadTimeoutUnknownTriggersFreshSnapshotAndNoRetry(t *testing.T) {
	kernel := readyKernel()
	kernel.reloadNotice = notice.New(notice.APITimeout)
	tc := newTestController(t, kernel, &fakeProxy{}, &fakeAutoStart{})
	tc.poll.Trigger()
	waitUntil(t, "先确认健康快照", func() bool {
		return tc.poll.Snapshot().Facts.Kernel.API.Health == domain.APIUsable
	})
	before := kernel.observeCount()
	tc.c.Reload()
	waitUntil(t, "超时给出结果未知的常驻问题", func() bool {
		v := tc.poll.Snapshot()
		_, ok := findIssue(v, state.IssueReload)
		return ok && v.Operation == domain.OpIdle
	})
	issue, _ := findIssue(tc.poll.Snapshot(), state.IssueReload)
	if issue.Code() != notice.ReloadResultUnknown {
		t.Fatalf("超时映射 = %s", issue.Code())
	}
	waitUntil(t, "失败后刷新快照", func() bool { return kernel.observeCount() > before })
	time.Sleep(30 * time.Millisecond)
	if _, _, reloads := kernel.callCounts(); reloads != 1 {
		t.Fatalf("超时后自动重试: reloads=%d", reloads)
	}
}

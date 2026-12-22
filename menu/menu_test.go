package menu

import (
	"strings"
	"sync"
	"testing"
	"time"

	"mihomo-tray/domain"
	"mihomo-tray/notice"
	"mihomo-tray/state"
)

func TestBuildTooltip(t *testing.T) {
	got := buildTooltip(state.ViewModel{Facts: state.Facts{
		Kernel:      domain.KernelObservation{API: domain.APIObservation{Health: domain.APIUsable}},
		Mode:        notice.ModeRule,
		SystemProxy: true,
		TunKnown:    true,
	}})
	for _, want := range []string{"运行中", "rule", "代理: 开", "TUN: 关"} {
		if !strings.Contains(got, want) {
			t.Errorf("tooltip %q 缺少 %q", got, want)
		}
	}
}

func TestBuildTooltipStopped(t *testing.T) {
	got := buildTooltip(state.ViewModel{Facts: state.Facts{
		Kernel: domain.KernelObservation{Process: domain.ProcessObservation{State: domain.ProcessAbsent}, API: domain.UncheckedAPI()},
		Mode:   notice.ModeUnknown,
	}})
	for _, want := range []string{"内核未运行 · 模式未知", "代理: 关", "TUN: 未知"} {
		if !strings.Contains(got, want) {
			t.Errorf("tooltip %q 缺少 %q", got, want)
		}
	}
}

func TestTooltipDoesNotRenderUnknownTunAsOff(t *testing.T) {
	got := buildTooltip(state.ViewModel{Facts: state.Facts{
		Kernel:   domain.KernelObservation{API: domain.APIObservation{Health: domain.APIUsable}},
		TunKnown: false,
		TunOn:    false,
	}})
	if !strings.Contains(got, "TUN: 未知") || strings.Contains(got, "TUN: 关") {
		t.Fatalf("未知 TUN 被误报为关闭: %q", got)
	}
}

func TestTooltipShowsOperationWithoutClaimingReadiness(t *testing.T) {
	got := buildTooltip(state.ViewModel{Operation: domain.OpWaitingElevation})
	if !strings.Contains(got, "等待管理员授权") {
		t.Fatalf("tooltip = %q", got)
	}
	if strings.Contains(got, "内核运行中") {
		t.Fatalf("未知 API 不得显示运行中: %q", got)
	}
}

func TestStatusLabelCoversF1States(t *testing.T) {
	healthy := domain.KernelObservation{
		Process: domain.ProcessObservation{State: domain.ProcessPresentManaged},
		API:     domain.APIObservation{Health: domain.APIUsable},
	}
	cases := []struct {
		name string
		view state.ViewModel
		want string
	}{
		{"initial unknown", state.ViewModel{}, "内核状态未知 · 模式未知"},
		{"not running", state.ViewModel{Facts: state.Facts{Kernel: domain.KernelObservation{
			Process: domain.ProcessObservation{State: domain.ProcessAbsent}, API: domain.UncheckedAPI(),
		}}}, "内核未运行 · 模式未知"},
		{"auth failure", state.ViewModel{Facts: state.Facts{Kernel: domain.KernelObservation{
			Process: healthy.Process, API: domain.APIObservation{Health: domain.APIAuthFailed},
		}}}, "内核 API 鉴权失败 · 模式未知"},
		{"healthy rule", state.ViewModel{Facts: state.Facts{Kernel: healthy, Mode: notice.ModeRule}}, "内核运行中 · rule"},
		{"healthy unknown mode", state.ViewModel{Facts: state.Facts{Kernel: healthy, Mode: notice.Mode("invalid")}}, "内核运行中 · unknown"},
		{"starting", state.ViewModel{Operation: domain.OpStartingKernel, Facts: state.Facts{Kernel: healthy, Mode: notice.ModeRule}}, "内核启动中 · 模式未知"},
		{"restarting", state.ViewModel{Operation: domain.OpRestartingKernel}, "内核重启中 · 模式未知"},
		{"reloading keeps facts", state.ViewModel{Operation: domain.OpReloading, Facts: state.Facts{Kernel: healthy, Mode: notice.ModeDirect}}, "内核运行中 · direct"},
		{"unowned", state.ViewModel{Facts: state.Facts{Kernel: domain.KernelObservation{
			Process: domain.ProcessObservation{State: domain.ProcessPresentUnowned}, API: domain.UncheckedAPI(),
		}}}, "检测到外部内核 · 模式未知"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := statusLabel(tc.view); got != tc.want {
				t.Fatalf("statusLabel = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRenderLinesPreservesAllCategoriesInPriorityOrder(t *testing.T) {
	got := renderLines(state.ViewModel{
		Operation: domain.OpReloading,
		Success:   notice.WithPort(notice.ProxyEnabled, 7890),
		Issues:    []state.Issue{{Key: state.IssueReload, Notice: notice.New(notice.ReloadFailed)}},
		Risks:     []state.Risk{{Code: state.RiskProxyKernelDown}},
		ConfigWarnings: []state.ConfigWarning{
			{Code: state.WarningControllerExposedNoSecret},
		},
	})
	wantKinds := []lineKind{lineRisk, lineConfigWarning, lineIssue, lineOperation, lineSuccess, lineStatus}
	if len(got) != len(wantKinds) {
		t.Fatalf("got %d lines: %+v", len(got), got)
	}
	for i, kind := range wantKinds {
		if got[i].kind != kind {
			t.Fatalf("line %d kind = %v, want %v; lines=%+v", i, got[i].kind, kind, got)
		}
	}
	joined := ""
	for _, line := range got {
		joined += line.text + "\n"
	}
	for _, want := range []string{"重载配置失败", "系统代理已开启（端口 7890）", "内核未运行", "未设置 secret", "正在重载配置", "内核状态未知 · 模式未知"} {
		if !strings.Contains(joined, want) {
			t.Errorf("lines %q 缺少 %q", joined, want)
		}
	}
}

func TestRenderLinesShowsIncompleteExitOnce(t *testing.T) {
	got := renderLines(state.ViewModel{
		Operation: domain.OpExitIncomplete,
		Risks:     []state.Risk{{Code: state.RiskExitIncomplete}},
	})
	count := 0
	for _, line := range got {
		count += strings.Count(line.text, "退出清理未完成")
	}
	if count != 1 {
		t.Fatalf("退出清理未完成应只显示一次: %+v", got)
	}
}

func TestRenderLinesKeepsAllIssuesInStableOrder(t *testing.T) {
	got := renderLines(state.ViewModel{
		Issues: []state.Issue{
			{Key: state.IssueMode, Notice: notice.New(notice.ModeChangeFailed)},
			{Key: state.IssueConfig, Notice: notice.New(notice.ConfigInvalidYAML)},
			{Key: state.IssueReload, Notice: notice.New(notice.ReloadFailed)},
		},
		Risks: []state.Risk{{Code: state.RiskProxyKernelUnknown}, {Code: state.RiskProxyKernelDown}},
	})
	var issueKeys []state.IssueKey
	var riskCodes []state.RiskCode
	for _, line := range got {
		switch line.kind {
		case lineIssue:
			issueKeys = append(issueKeys, line.issueKey)
			if !strings.Contains(line.text, "（点击清除）") {
				t.Errorf("issue %q 缺少点击清除说明", line.text)
			}
		case lineRisk:
			riskCodes = append(riskCodes, state.RiskCode(strings.TrimPrefix(line.id, "risk:")))
		}
	}
	wantIssues := []state.IssueKey{state.IssueConfig, state.IssueReload, state.IssueMode}
	if len(issueKeys) != len(wantIssues) {
		t.Fatalf("issue keys = %v", issueKeys)
	}
	for i := range wantIssues {
		if issueKeys[i] != wantIssues[i] {
			t.Fatalf("issue keys = %v, want %v", issueKeys, wantIssues)
		}
	}
	wantRisks := []state.RiskCode{state.RiskProxyKernelDown, state.RiskProxyKernelUnknown}
	if len(riskCodes) != len(wantRisks) || riskCodes[0] != wantRisks[0] || riskCodes[1] != wantRisks[1] {
		t.Fatalf("risk codes = %v, want %v", riskCodes, wantRisks)
	}
}

func healthyView() state.ViewModel {
	return state.ViewModel{Facts: state.Facts{
		Kernel: domain.KernelObservation{
			Process: domain.ProcessObservation{State: domain.ProcessPresentManaged},
			API:     domain.APIObservation{Health: domain.APIUsable},
		},
		Mode:     notice.ModeRule,
		TunKnown: true,
	}}
}

func actionsByID(s state.ViewModel) map[actionID]actionView {
	out := make(map[actionID]actionView)
	for _, view := range renderActions(s) {
		out[view.id] = view
	}
	return out
}

func TestRenderActionsHealthyAndTunUnknown(t *testing.T) {
	actions := actionsByID(healthyView())
	for _, id := range []actionID{actionProxy, actionRule, actionGlobal, actionDirect, actionTun, actionReload, actionAutoStart, actionDiagnostics, actionQuit} {
		if !actions[id].enabled {
			t.Errorf("健康空闲态动作 %s 不应禁用: %+v", id, actions[id])
		}
	}
	if !actions[actionRule].checked || actions[actionGlobal].checked || actions[actionDirect].checked {
		t.Errorf("模式勾选错误: %+v", actions)
	}
	if actions[actionTun].checked {
		t.Error("TunKnown=true 且 TunOn=false 时 TUN 不应勾选")
	}
	unknown := actionsByID(state.ViewModel{Facts: state.Facts{
		Kernel: healthyView().Facts.Kernel,
		Mode:   notice.ModeRule,
		TunOn:  true,
	}})
	if unknown[actionTun].checked {
		t.Error("TunKnown=false 时不得把 TUN 显示为勾选")
	}
}

func TestRenderActionsExplainsDisabledReasons(t *testing.T) {
	cases := []struct {
		name          string
		view          state.ViewModel
		reason        string
		enabledIDs    []actionID
		disabledIDs   []actionID
		checkedTUN    bool
		textPrefixFor actionID
	}{
		{
			name:        "reloading keeps local actions",
			view:        withOperation(healthyView(), domain.OpReloading),
			reason:      "重载进行中",
			enabledIDs:  []actionID{actionProxy, actionAutoStart, actionDiagnostics, actionQuit},
			disabledIDs: []actionID{actionRule, actionGlobal, actionDirect, actionTun, actionReload},
		},
		{
			name: "kernel absent",
			view: state.ViewModel{Facts: state.Facts{Kernel: domain.KernelObservation{
				Process: domain.ProcessObservation{State: domain.ProcessAbsent}, API: domain.UncheckedAPI(),
			}}},
			reason:      "内核未运行",
			enabledIDs:  []actionID{actionProxy, actionAutoStart, actionDiagnostics, actionQuit},
			disabledIDs: []actionID{actionRule, actionGlobal, actionDirect, actionTun, actionReload},
		},
		{
			name: "auth failure",
			view: state.ViewModel{Facts: state.Facts{Kernel: domain.KernelObservation{
				Process: domain.ProcessObservation{State: domain.ProcessPresentManaged},
				API:     domain.APIObservation{Health: domain.APIAuthFailed},
			}}},
			reason:      "API 鉴权失败",
			enabledIDs:  []actionID{actionProxy, actionAutoStart, actionDiagnostics, actionQuit},
			disabledIDs: []actionID{actionRule, actionGlobal, actionDirect, actionTun, actionReload},
		},
		{
			name: "external kernel",
			view: state.ViewModel{Facts: state.Facts{Kernel: domain.KernelObservation{
				Process: domain.ProcessObservation{State: domain.ProcessPresentUnowned}, API: domain.UncheckedAPI(),
			}}},
			reason:      "内核不受本应用管理",
			enabledIDs:  []actionID{actionProxy, actionAutoStart, actionDiagnostics, actionQuit},
			disabledIDs: []actionID{actionRule, actionGlobal, actionDirect, actionTun, actionReload},
		},
		{
			name:        "starting kernel",
			view:        withOperation(state.ViewModel{}, domain.OpStartingKernel),
			reason:      "正在启动内核",
			enabledIDs:  []actionID{actionProxy, actionAutoStart, actionDiagnostics, actionQuit},
			disabledIDs: []actionID{actionRule, actionGlobal, actionDirect, actionTun, actionReload},
		},
		{
			name:        "exiting",
			view:        withOperation(healthyView(), domain.OpExiting),
			reason:      "正在退出",
			disabledIDs: []actionID{actionProxy, actionRule, actionGlobal, actionDirect, actionTun, actionReload, actionAutoStart, actionDiagnostics, actionQuit},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actions := actionsByID(tc.view)
			for _, id := range tc.enabledIDs {
				if !actions[id].enabled {
					t.Errorf("%s 应可用: %+v", id, actions[id])
				}
			}
			for _, id := range tc.disabledIDs {
				action := actions[id]
				if action.enabled {
					t.Errorf("%s 应禁用: %+v", id, action)
				}
				if !strings.Contains(action.text, tc.reason) || !strings.Contains(action.tooltip, tc.reason) {
					t.Errorf("%s 文案与 tooltip 都应解释原因 %q: text=%q tooltip=%q", id, tc.reason, action.text, action.tooltip)
				}
			}
		})
	}
	reload := actionsByID(withOperation(healthyView(), domain.OpReloading))[actionReload]
	if reload.text != "重载配置（重载进行中）" {
		t.Fatalf("reload text = %q", reload.text)
	}
}

func withOperation(view state.ViewModel, op domain.OperationState) state.ViewModel {
	view.Operation = op
	return view
}

func TestVersionLabel(t *testing.T) {
	if got := versionLabel("v99.8.7"); got != "mihomo-tray v99.8.7" {
		t.Fatalf("versionLabel = %q", got)
	}
	if got := versionLabel("dev"); got != "mihomo-tray dev" {
		t.Fatalf("local versionLabel = %q", got)
	}
}

// fakeItem 记录薄适配器实际收到的调用，并提供可控点击通道。
type fakeItem struct {
	mu        sync.Mutex
	title     string
	tooltip   string
	checkable bool
	checked   bool
	enabled   bool
	shown     bool
	hideCalls int
	showCalls int
	titleHits int
	clicks    chan struct{}
}

func (f *fakeItem) SetTitle(title string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.title = title
	f.titleHits++
}
func (f *fakeItem) SetTooltip(tooltip string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tooltip = tooltip
}
func (f *fakeItem) Show() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.shown = true
	f.showCalls++
}
func (f *fakeItem) Hide() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.shown = false
	f.hideCalls++
}
func (f *fakeItem) Enable() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enabled = true
}
func (f *fakeItem) Disable() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enabled = false
}
func (f *fakeItem) Checked() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.checked
}
func (f *fakeItem) Check() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checked = true
}
func (f *fakeItem) Uncheck() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checked = false
}
func (f *fakeItem) Clicked() <-chan struct{} { return f.clicks }
func (f *fakeItem) Click()                   { f.clicks <- struct{}{} }

type fakeItemState struct {
	title     string
	tooltip   string
	checkable bool
	checked   bool
	enabled   bool
	shown     bool
	hideCalls int
	showCalls int
	titleHits int
}

func (f *fakeItem) snapshot() fakeItemState {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fakeItemState{
		title: f.title, tooltip: f.tooltip, checkable: f.checkable, checked: f.checked,
		enabled: f.enabled, shown: f.shown, hideCalls: f.hideCalls, showCalls: f.showCalls,
		titleHits: f.titleHits,
	}
}

type fakeBackend struct {
	mu         sync.Mutex
	items      []*fakeItem
	separators int
	tooltip    string
}

func (b *fakeBackend) AddItem(title, tooltip string, checkable, checked bool) menuItem {
	item := &fakeItem{title: title, tooltip: tooltip, checkable: checkable, checked: checked, enabled: true, shown: true, clicks: make(chan struct{}, 1)}
	b.mu.Lock()
	b.items = append(b.items, item)
	b.mu.Unlock()
	return item
}
func (b *fakeBackend) AddSeparator() {
	b.mu.Lock()
	b.separators++
	b.mu.Unlock()
}
func (b *fakeBackend) SetTooltip(text string) {
	b.mu.Lock()
	b.tooltip = text
	b.mu.Unlock()
}

func (b *fakeBackend) visibleTitles() []string {
	b.mu.Lock()
	items := append([]*fakeItem(nil), b.items...)
	b.mu.Unlock()
	var titles []string
	for _, item := range items {
		snapshot := item.snapshot()
		if snapshot.shown {
			titles = append(titles, snapshot.title)
		}
	}
	return titles
}

type actionEvent struct {
	name string
	mode string
	key  state.IssueKey
}

type fakeActions struct {
	events chan actionEvent
}

func newFakeActions() *fakeActions { return &fakeActions{events: make(chan actionEvent, 16)} }

func (a *fakeActions) ToggleProxy()        { a.events <- actionEvent{name: "proxy"} }
func (a *fakeActions) SetMode(mode string) { a.events <- actionEvent{name: "mode", mode: mode} }
func (a *fakeActions) ToggleTUN()          { a.events <- actionEvent{name: "tun"} }
func (a *fakeActions) Reload()             { a.events <- actionEvent{name: "reload"} }
func (a *fakeActions) RestartKernel()      { a.events <- actionEvent{name: "restart"} }
func (a *fakeActions) ToggleAutoStart()    { a.events <- actionEvent{name: "autostart"} }
func (a *fakeActions) CopyDiagnostics()    { a.events <- actionEvent{name: "copyDiagnostics"} }
func (a *fakeActions) ClearIssue(key state.IssueKey) {
	a.events <- actionEvent{name: "clear", key: key}
}
func (a *fakeActions) Quit() { a.events <- actionEvent{name: "quit"} }

func receiveAction(t *testing.T, actions *fakeActions) actionEvent {
	t.Helper()
	select {
	case event := <-actions.events:
		return event
	case <-time.After(time.Second):
		t.Fatal("等待菜单点击分发超时")
		return actionEvent{}
	}
}

func TestMenuApplyUsesStableOrderedRowsAndAvoidsFlicker(t *testing.T) {
	backend := &fakeBackend{}
	actions := newFakeActions()
	m := newWithBackend(actions, "test-version", backend)
	m.Build()
	if backend.separators != 3 {
		t.Fatalf("separators = %d, want 3", backend.separators)
	}

	view := healthyView()
	view.Operation = domain.OpReloading
	view.Success = notice.New(notice.DiagnosticsCopied)
	view.Issues = []state.Issue{{Key: state.IssueReload, Notice: notice.New(notice.ReloadFailed)}}
	view.Risks = []state.Risk{{Code: state.RiskProxyKernelDown}}
	view.ConfigWarnings = []state.ConfigWarning{{Code: state.WarningControllerExposedNoSecret}}
	m.Apply(view)

	titles := backend.visibleTitles()
	if len(titles) < 6 {
		t.Fatalf("visible titles = %v", titles)
	}
	if !strings.Contains(titles[0], "系统代理已开启，但内核未运行") ||
		!strings.Contains(titles[1], "未设置 secret") ||
		!strings.Contains(titles[2], "重载配置失败") ||
		titles[3] != "正在重载配置…" ||
		titles[4] != "✅ 已复制诊断信息" ||
		titles[5] != "内核运行中 · rule" {
		t.Fatalf("top-level lines out of order: %v", titles)
	}
	if len(titles) < 2 || titles[len(titles)-2] != "mihomo-tray test-version" || titles[len(titles)-1] != "退出" {
		t.Fatalf("版本应位于退出之前并保持底部: %v", titles)
	}
	if len(titles) < 3 || titles[len(titles)-3] != "复制诊断信息" {
		t.Fatalf("复制诊断信息应位于版本之前: %v", titles)
	}
	foundReload := false
	for _, title := range titles {
		if title == "重载配置（重载进行中）" {
			foundReload = true
		}
	}
	if !foundReload {
		t.Fatalf("缺少重载禁用原因: %v", titles)
	}

	item := m.lineSlots[riskLineID(state.RiskProxyKernelDown)].item.(*fakeItem)
	before := item.snapshot()
	m.Apply(view)
	after := item.snapshot()
	if before.titleHits != after.titleHits || before.showCalls != after.showCalls || before.hideCalls != after.hideCalls {
		t.Fatalf("相同快照重复刷新造成无效调用: before=%+v after=%+v", before, after)
	}
}

func TestMenuClearIssueClickOnlyTargetsClickedKey(t *testing.T) {
	backend := &fakeBackend{}
	actions := newFakeActions()
	m := newWithBackend(actions, "test-version", backend)
	m.Build()
	view := healthyView()
	view.Risks = []state.Risk{{Code: state.RiskProxyKernelDown}}
	view.ConfigWarnings = []state.ConfigWarning{{Code: state.WarningControllerExposedNoSecret}}
	view.Issues = []state.Issue{
		{Key: state.IssueReload, Notice: notice.New(notice.ReloadFailed)},
		{Key: state.IssueConfig, Notice: notice.New(notice.ConfigInvalidYAML)},
	}
	m.Apply(view)
	reload := m.issueSlots[state.IssueReload].item.(*fakeItem)
	config := m.issueSlots[state.IssueConfig].item.(*fakeItem)
	if !reload.snapshot().shown || !config.snapshot().shown {
		t.Fatal("两个不同目标问题都应可见")
	}
	reload.Click()
	event := receiveAction(t, actions)
	if event.name != "clear" || event.key != state.IssueReload {
		t.Fatalf("clear event = %+v", event)
	}

	// 模拟 controller 只清除该键后的下一帧：配置错误、风险与安全提示仍保留。
	view.Issues = view.Issues[1:]
	m.Apply(view)
	if reload.snapshot().shown {
		t.Fatal("已清除的 reload 槽应隐藏")
	}
	if !config.snapshot().shown {
		t.Fatal("无关 config 问题不应消失")
	}
	visible := strings.Join(backend.visibleTitles(), "\n")
	if !strings.Contains(visible, "内核未运行") || !strings.Contains(visible, "未设置 secret") || !strings.Contains(visible, notice.New(notice.ConfigInvalidYAML).Text()) {
		t.Fatalf("清除 D1 误伤其他类别: %s", visible)
	}
}

func TestMenuActionClicksDispatchOnce(t *testing.T) {
	backend := &fakeBackend{}
	actions := newFakeActions()
	m := newWithBackend(actions, "test-version", backend)
	m.Build()
	m.Apply(healthyView())

	steps := []struct {
		id   actionID
		want actionEvent
	}{
		{actionProxy, actionEvent{name: "proxy"}},
		{actionRule, actionEvent{name: "mode", mode: "rule"}},
		{actionGlobal, actionEvent{name: "mode", mode: "global"}},
		{actionDirect, actionEvent{name: "mode", mode: "direct"}},
		{actionTun, actionEvent{name: "tun"}},
		{actionReload, actionEvent{name: "reload"}},
		{actionAutoStart, actionEvent{name: "autostart"}},
		{actionDiagnostics, actionEvent{name: "copyDiagnostics"}},
		{actionQuit, actionEvent{name: "quit"}},
	}
	for _, step := range steps {
		m.actionSlots[step.id].item.(*fakeItem).Click()
		if got := receiveAction(t, actions); got != step.want {
			t.Fatalf("%s click = %+v, want %+v", step.id, got, step.want)
		}
	}
}

func TestRestartActionOnlyVisibleForRepairableStates(t *testing.T) {
	backend := &fakeBackend{}
	actions := newFakeActions()
	m := newWithBackend(actions, "test-version", backend)
	m.Build()
	restart := m.actionSlots[actionRestart].item.(*fakeItem)
	if initial := restart.snapshot(); initial.shown {
		t.Fatalf("初始未知状态不应显示重启内核: %+v", initial)
	}

	repair := func() state.ViewModel {
		view := healthyView()
		view.Facts.SystemProxy = true
		view.Facts.Kernel.API.Health = domain.APIUnresponsive
		return view
	}
	cases := []struct {
		name   string
		mutate func(*state.ViewModel)
		want   bool
	}{
		{"managed kernel unresponsive with proxy on", func(*state.ViewModel) {}, true},
		{"absent kernel with proxy on", func(view *state.ViewModel) {
			view.Facts.Kernel.Process = domain.ProcessObservation{State: domain.ProcessAbsent}
			view.Facts.Kernel.API = domain.UncheckedAPI()
		}, true},
		{"healthy managed kernel", func(view *state.ViewModel) {
			view.Facts.Kernel.API.Health = domain.APIUsable
		}, false},
		{"unowned process", func(view *state.ViewModel) {
			view.Facts.Kernel.Process = domain.ProcessObservation{State: domain.ProcessPresentUnowned}
			view.Facts.Kernel.API = domain.UncheckedAPI()
		}, false},
		{"unknown process", func(view *state.ViewModel) {
			view.Facts.Kernel.Process = domain.ProcessObservation{}
			view.Facts.Kernel.API = domain.UncheckedAPI()
		}, false},
		{"api auth failed", func(view *state.ViewModel) {
			view.Facts.Kernel.API.Health = domain.APIAuthFailed
		}, false},
		{"system proxy off", func(view *state.ViewModel) {
			view.Facts.SystemProxy = false
		}, false},
		{"restart already in progress", func(view *state.ViewModel) {
			view.Operation = domain.OpRestartingKernel
		}, false},
		{"reload in progress", func(view *state.ViewModel) {
			view.Operation = domain.OpReloading
		}, false},
		{"exiting", func(view *state.ViewModel) {
			view.Operation = domain.OpExiting
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			view := repair()
			tc.mutate(&view)
			m.Apply(view)
			got := restart.snapshot()
			if got.shown != tc.want {
				t.Fatalf("restart shown = %v, want %v; state=%+v", got.shown, tc.want, got)
			}
			if tc.want && !got.enabled {
				t.Fatalf("可用的重启内核却处于禁用态: %+v", got)
			}
			if tc.want && got.title != "重启内核" {
				t.Fatalf("restart title = %q", got.title)
			}
		})
	}
}

func TestRestartActionHidesAgainAndDispatchesOneClick(t *testing.T) {
	backend := &fakeBackend{}
	actions := newFakeActions()
	m := newWithBackend(actions, "test-version", backend)
	m.Build()
	restart := m.actionSlots[actionRestart].item.(*fakeItem)

	repair := healthyView()
	repair.Facts.SystemProxy = true
	repair.Facts.Kernel.API.Health = domain.APIUnresponsive
	m.Apply(repair)
	if got := restart.snapshot(); !got.shown || !got.enabled {
		t.Fatalf("修复路径应可用: %+v", got)
	}

	m.Apply(healthyView())
	if got := restart.snapshot(); got.shown {
		t.Fatalf("恢复健康或代理关闭后重启入口应再次隐藏: %+v", got)
	}

	m.Apply(repair)
	restart.Click()
	event := receiveAction(t, actions)
	if event.name != "restart" {
		t.Fatalf("restart click = %+v", event)
	}
	select {
	case extra := <-actions.events:
		t.Fatalf("单次点击不应重复派发: %+v", extra)
	default:
	}
}

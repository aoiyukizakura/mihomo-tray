// Package menu 构建并刷新托盘菜单。
//
// 它只依赖 state/notice/domain 的数据语言与一层薄菜单后端：所有业务动作都通过 Actions 接口交给 controller。
package menu

import (
	"mihomo-tray/domain"
	"mihomo-tray/state"
)

// Actions 是菜单需要的业务动作。
type Actions interface {
	ToggleProxy()
	SetMode(mode string)
	ToggleTUN()
	Reload()
	RestartKernel()
	ToggleAutoStart()
	CopyDiagnostics()
	ClearIssue(key state.IssueKey)
	Quit()
}

// Menu 保存固定槽位，便于每次状态更新时原地刷新而不重排 Windows 原生菜单。
type Menu struct {
	actions Actions
	version string
	backend menuBackend

	lineSlots   map[string]*menuSlot
	actionSlots map[actionID]*menuSlot
	issueSlots  map[state.IssueKey]*menuSlot
	versionSlot *menuSlot
}

// menuSlot 记录我们上次向菜单后端写入的呈现状态，避免重复 Hide/Enable 造成闪烁。
type menuSlot struct {
	id      string
	item    menuItem
	title   string
	tooltip string
	shown   bool
	enabled bool
}

func (s *menuSlot) setTitle(title string) {
	if s.title == title {
		return
	}
	s.item.SetTitle(title)
	s.title = title
}

func (s *menuSlot) setTooltip(tooltip string) {
	if s.tooltip == tooltip {
		return
	}
	s.item.SetTooltip(tooltip)
	s.tooltip = tooltip
}

func (s *menuSlot) setShown(shown bool) {
	if s.shown == shown {
		return
	}
	if shown {
		s.item.Show()
	} else {
		s.item.Hide()
	}
	s.shown = shown
}

func (s *menuSlot) setEnabled(enabled bool) {
	if s.enabled == enabled {
		return
	}
	if enabled {
		s.item.Enable()
	} else {
		s.item.Disable()
	}
	s.enabled = enabled
}

func (s *menuSlot) setChecked(checked bool) {
	if s.item.Checked() == checked {
		return
	}
	if checked {
		s.item.Check()
	} else {
		s.item.Uncheck()
	}
}

// New 创建菜单并绑定回调。菜单项此时尚未加入（需在 onReady 中调用 Build）。
func New(actions Actions, version string) *Menu {
	return newWithBackend(actions, version, systrayBackend{})
}

func newWithBackend(actions Actions, version string, backend menuBackend) *Menu {
	return &Menu{
		actions:     actions,
		version:     version,
		backend:     backend,
		lineSlots:   make(map[string]*menuSlot),
		actionSlots: make(map[actionID]*menuSlot),
		issueSlots:  make(map[state.IssueKey]*menuSlot),
	}
}

// Build 创建并加入所有菜单项，只能在 onReady 内调用。
func (m *Menu) Build() {
	// 固定槽位先建后藏；Windows 原生菜单按创建顺序显示，后续 Show 不会打乱层级。
	for _, code := range riskOrder {
		m.addLineSlot(riskLineID(code))
	}
	for _, code := range warningOrder {
		m.addLineSlot(warningLineID(code))
	}
	for _, key := range issueOrder {
		slot := m.addLineSlot(issueLineID(key))
		m.issueSlots[key] = slot
	}
	m.addLineSlot("operation")
	m.addLineSlot("success")
	m.addLineSlot("status")

	m.backend.AddSeparator()

	initial := make(map[actionID]actionView)
	for _, action := range renderActions(state.ViewModel{}) {
		initial[action.id] = action
	}
	for _, id := range []actionID{actionProxy, actionRule, actionGlobal, actionDirect, actionTun, actionReload, actionRestart, actionAutoStart, actionDiagnostics} {
		view := initial[id]
		item := m.backend.AddItem(view.text, view.tooltip, view.checkable, view.checked)
		shown := id != actionRestart
		if !shown {
			item.Hide()
		}
		m.actionSlots[id] = &menuSlot{
			id:      string(id),
			item:    item,
			title:   view.text,
			tooltip: view.tooltip,
			shown:   shown,
			enabled: true,
		}
		if id == actionProxy || id == actionDirect {
			m.backend.AddSeparator()
		}
	}

	versionItem := m.backend.AddItem(versionLabel(m.version), "mihomo-tray 版本", false, false)
	versionItem.Disable()
	m.versionSlot = &menuSlot{
		id:      "version",
		item:    versionItem,
		title:   versionLabel(m.version),
		tooltip: "mihomo-tray 版本",
		shown:   true,
		enabled: false,
	}

	quitView := initial[actionQuit]
	quitItem := m.backend.AddItem(quitView.text, quitView.tooltip, quitView.checkable, quitView.checked)
	m.actionSlots[actionQuit] = &menuSlot{
		id:      string(actionQuit),
		item:    quitItem,
		title:   quitView.text,
		tooltip: quitView.tooltip,
		shown:   true,
		enabled: true,
	}

	go m.handleClicks()
	for key, slot := range m.issueSlots {
		go m.handleIssueClicks(key, slot.item)
	}
}

func (m *Menu) addLineSlot(id string) *menuSlot {
	item := m.backend.AddItem("", "", false, false)
	item.Hide()
	slot := &menuSlot{id: id, item: item, shown: false, enabled: true}
	m.lineSlots[id] = slot
	return slot
}

// Apply 根据不可变视图原地刷新固定槽位，不重建菜单，也不覆盖其他类别的信息。
func (m *Menu) Apply(s state.ViewModel) {
	desired := make(map[string]renderedLine)
	for _, line := range renderLines(s) {
		desired[line.id] = line
	}
	for id, slot := range m.lineSlots {
		line, ok := desired[id]
		if !ok {
			slot.setShown(false)
			continue
		}
		slot.setTitle(line.text)
		slot.setTooltip(line.tooltip)
		slot.setEnabled(true)
		slot.setShown(true)
	}

	for _, view := range renderActions(s) {
		slot := m.actionSlots[view.id]
		if slot == nil {
			continue
		}
		slot.setTitle(view.text)
		slot.setTooltip(view.tooltip)
		slot.setEnabled(view.enabled)
		if view.id == actionRestart {
			slot.setShown(view.enabled)
		}
		if view.checkable {
			slot.setChecked(view.checked)
		}
	}

	m.backend.SetTooltip(buildTooltip(s))
}

// handleClicks 把动作点击分发给 Actions；退出后该循环结束。
func (m *Menu) handleClicks() {
	for {
		select {
		case <-m.actionSlots[actionProxy].item.Clicked():
			m.actions.ToggleProxy()
		case <-m.actionSlots[actionRule].item.Clicked():
			m.actions.SetMode("rule")
		case <-m.actionSlots[actionGlobal].item.Clicked():
			m.actions.SetMode("global")
		case <-m.actionSlots[actionDirect].item.Clicked():
			m.actions.SetMode("direct")
		case <-m.actionSlots[actionTun].item.Clicked():
			m.actions.ToggleTUN()
		case <-m.actionSlots[actionReload].item.Clicked():
			m.actions.Reload()
		case <-m.actionSlots[actionRestart].item.Clicked():
			m.actions.RestartKernel()
		case <-m.actionSlots[actionAutoStart].item.Clicked():
			m.actions.ToggleAutoStart()
		case <-m.actionSlots[actionDiagnostics].item.Clicked():
			m.actions.CopyDiagnostics()
		case <-m.actionSlots[actionQuit].item.Clicked():
			m.actions.Quit()
			return
		}
	}
}

// handleIssueClicks 仅清除被点击的那一个固定键；清 D1 不触碰 D5 风险或配置安全提示。
func (m *Menu) handleIssueClicks(key state.IssueKey, item menuItem) {
	for range item.Clicked() {
		m.actions.ClearIssue(key)
	}
}

// buildTooltip 生成托盘图标的悬停提示；单项 tooltip 在 Windows 上不会显示，因此原因必须进标题。
func buildTooltip(s state.ViewModel) string {
	proxy := "关"
	if s.Facts.SystemProxy {
		proxy = "开"
	}
	tun := "未知"
	if s.Facts.TunKnown {
		tun = "关"
		if s.Facts.TunOn {
			tun = "开"
		}
	}
	status := statusLabel(s)
	if label := operationLabel(s.Operation); label != "" {
		return "mihomo: " + status + " · 代理: " + proxy + " · TUN: " + tun + " · " + label
	}
	return "mihomo: " + status + " · 代理: " + proxy + " · TUN: " + tun
}

func operationLabel(op domain.OperationState) string {
	switch op {
	case domain.OpStartingKernel:
		return "正在启动内核…"
	case domain.OpRestartingKernel:
		return "正在重启内核…"
	case domain.OpReloading:
		return "正在重载配置…"
	case domain.OpStoppingKernel:
		return "正在停止内核…"
	case domain.OpChangingMode:
		return "正在切换模式…"
	case domain.OpChangingTun:
		return "正在切换 TUN…"
	case domain.OpWaitingElevation:
		return "等待管理员授权…"
	case domain.OpHelperRunning:
		return "正在提权…"
	case domain.OpVerifyingKernel:
		return "正在确认内核…"
	case domain.OpExiting:
		return "正在退出…"
	case domain.OpExitIncomplete:
		return "退出清理未完成"
	default:
		return ""
	}
}

func riskLabel(code state.RiskCode) string {
	switch code {
	case state.RiskExitIncomplete:
		return "退出清理未完成"
	case state.RiskProxyExternalKernel:
		return "检测到未受管的外部 mihomo；请关闭系统代理，需要内核时先手动处理外部内核"
	case state.RiskProxyAuthFailed:
		return "系统代理已开启，但 API 鉴权失败；请核对 secret、控制器地址或访问权限"
	case state.RiskProxyKernelDown:
		return "系统代理已开启，但内核未运行；请关闭系统代理或重启内核"
	case state.RiskProxyKernelUnresponsive:
		return "系统代理已开启，但内核无响应；请关闭系统代理或重启内核"
	case state.RiskProxyKernelUnknown:
		return "无法确认内核是否运行或 API 是否可用；请先关闭系统代理"
	default:
		return "检测到未识别的断网风险"
	}
}

func warningLabel(code state.WarningCode) string {
	switch code {
	case state.WarningControllerExposedNoSecret:
		return "控制 API 可能对外暴露且未设置 secret；请仅监听本机或配置 secret 与防火墙"
	case state.WarningControllerExposed:
		return "控制 API 可能对外暴露；已设置 secret，但 HTTP 明文传输仍需核对监听地址与防火墙"
	case state.WarningControllerUncertain:
		return "无法确认控制 API 是否仅监听本机；请核对控制器地址，不会把凭据发往远端"
	default:
		return "检测到未识别的配置安全提示"
	}
}

func versionLabel(version string) string {
	return "mihomo-tray " + version
}

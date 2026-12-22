// Package menu 构建并刷新托盘菜单。
//
// 它只依赖 state 与 systray：所有业务动作都通过 Actions 接口交给 controller。
package menu

import (
	"fmt"
	"strings"

	"github.com/getlantern/systray"

	"mihomo-tray/domain"
	"mihomo-tray/notice"
	"mihomo-tray/state"
)

// Actions 是菜单需要的业务动作。
type Actions interface {
	ToggleProxy()
	SetMode(mode string)
	ToggleTUN()
	Reload()
	ToggleAutoStart()
	Quit()
}

// Menu 保存菜单项，便于每次状态更新时刷新。
type Menu struct {
	actions Actions
	version string

	mniProxy     *systray.MenuItem
	mniRule      *systray.MenuItem
	mniGlobal    *systray.MenuItem
	mniDirect    *systray.MenuItem
	mniTun       *systray.MenuItem
	mniReload    *systray.MenuItem
	mniAutoStart *systray.MenuItem
	mniMessage   *systray.MenuItem
	mniQuit      *systray.MenuItem
	mniVersion   *systray.MenuItem
}

// New 创建菜单并绑定回调。菜单项此时尚未加入（需在 onReady 中调用 Build）。
func New(actions Actions, version string) *Menu {
	return &Menu{actions: actions, version: version}
}

// Build 创建并加入所有菜单项，只能在 onReady 内调用。
func (m *Menu) Build() {
	m.mniProxy = systray.AddMenuItem("系统代理", "开启/关闭系统代理")
	systray.AddSeparator()

	m.mniRule = systray.AddMenuItemCheckbox("规则模式", "按规则分流", true)
	m.mniGlobal = systray.AddMenuItemCheckbox("全局模式", "全部走代理", false)
	m.mniDirect = systray.AddMenuItemCheckbox("直连模式", "全部直连", false)
	systray.AddSeparator()

	m.mniTun = systray.AddMenuItemCheckbox("TUN 模式", "开启/关闭虚拟网卡", false)
	m.mniReload = systray.AddMenuItem("重载配置", "让 mihomo 重新加载配置文件")
	m.mniAutoStart = systray.AddMenuItemCheckbox("开机自启动", "登录 Windows 时自动运行", false)
	m.mniMessage = systray.AddMenuItem("", "")
	m.mniMessage.Hide()
	m.mniQuit = systray.AddMenuItem("退出", "关闭系统代理并退出")
	m.mniVersion = systray.AddMenuItem(versionLabel(m.version), "mihomo-tray 版本")
	m.mniVersion.Disable()

	go m.handleClicks()
}

// Apply 根据不可变视图刷新菜单。
func (m *Menu) Apply(s state.ViewModel) {
	applyCheck(m.mniProxy, s.Facts.SystemProxy)

	applyCheck(m.mniRule, s.Facts.Mode == notice.ModeRule)
	applyCheck(m.mniGlobal, s.Facts.Mode == notice.ModeGlobal)
	applyCheck(m.mniDirect, s.Facts.Mode == notice.ModeDirect)

	applyCheck(m.mniTun, s.Facts.TunKnown && s.Facts.TunOn)
	applyCheck(m.mniAutoStart, s.Facts.AutoStart)

	exiting := s.Operation == domain.OpExiting || s.Operation == domain.OpExitIncomplete
	if exiting {
		m.mniProxy.Disable()
		m.mniAutoStart.Disable()
		m.mniQuit.Disable()
	} else {
		m.mniProxy.Enable()
		m.mniAutoStart.Enable()
		m.mniQuit.Enable()
	}

	writable := s.Facts.Kernel.Process.State == domain.ProcessPresentManaged &&
		s.Facts.Kernel.API.Health == domain.APIUsable && !s.Operation.BlocksKernel() && !exiting
	if writable {
		m.mniRule.Enable()
		m.mniGlobal.Enable()
		m.mniDirect.Enable()
		m.mniTun.Enable()
		m.mniReload.Enable()
	} else {
		m.mniRule.Disable()
		m.mniGlobal.Disable()
		m.mniDirect.Disable()
		m.mniTun.Disable()
		m.mniReload.Disable()
	}

	if title := messageTitle(s); title != "" {
		m.mniMessage.SetTitle(title)
		m.mniMessage.Show()
	} else {
		m.mniMessage.Hide()
	}

	systray.SetTooltip(buildTooltip(s))
}

// handleClicks 把菜单点击分发到 Actions。
func (m *Menu) handleClicks() {
	for {
		select {
		case <-m.mniProxy.ClickedCh:
			m.actions.ToggleProxy()
		case <-m.mniRule.ClickedCh:
			m.actions.SetMode("rule")
		case <-m.mniGlobal.ClickedCh:
			m.actions.SetMode("global")
		case <-m.mniDirect.ClickedCh:
			m.actions.SetMode("direct")
		case <-m.mniTun.ClickedCh:
			m.actions.ToggleTUN()
		case <-m.mniReload.ClickedCh:
			m.actions.Reload()
		case <-m.mniAutoStart.ClickedCh:
			m.actions.ToggleAutoStart()
		case <-m.mniQuit.ClickedCh:
			m.actions.Quit()
			return
		}
	}
}

// buildTooltip 生成鼠标悬停提示。
func buildTooltip(s state.ViewModel) string {
	kernel := "未运行"
	if s.Facts.Kernel.API.Health == domain.APIUsable {
		kernel = "运行中"
	}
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
	mode := string(s.Facts.Mode)
	if mode == "" {
		mode = string(notice.ModeUnknown)
	}
	if s.Operation.Active() {
		return fmt.Sprintf("mihomo: %s · 模式: %s · 代理: %s · TUN: %s · %s", kernel, mode, proxy, tun, operationLabel(s.Operation))
	}
	return fmt.Sprintf("mihomo: %s · 模式: %s · 代理: %s · TUN: %s", kernel, mode, proxy, tun)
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

// messageTitle 将进行态、成功提示、持久问题、风险与配置告警合并显示，任何一类都不覆盖另一类。
func messageTitle(s state.ViewModel) string {
	parts := make([]string, 0, 2+len(s.Issues)+len(s.Risks)+len(s.ConfigWarnings))
	if label := operationLabel(s.Operation); label != "" {
		if s.Operation != domain.OpExitIncomplete || !containsRisk(s.Risks, state.RiskExitIncomplete) {
			parts = append(parts, label)
		}
	}
	if s.Success.Valid() {
		parts = append(parts, "✅ "+s.Success.Text())
	}
	if len(s.Issues) > 0 {
		parts = append(parts, "❌ "+issueTitle(s.Issues[0].Notice))
		if len(s.Issues) > 1 {
			parts = append(parts, fmt.Sprintf("另有 %d 个问题，请查看诊断", len(s.Issues)-1))
		}
	}
	for _, risk := range s.Risks {
		parts = append(parts, "⚠️ "+riskLabel(risk.Code))
	}
	for _, warning := range s.ConfigWarnings {
		parts = append(parts, "⚠️ "+warningLabel(warning.Code))
	}
	return strings.Join(parts, "  |  ")
}

func containsRisk(risks []state.Risk, code state.RiskCode) bool {
	for _, risk := range risks {
		if risk.Code == code {
			return true
		}
	}
	return false
}

func issueTitle(n notice.Notice) string {
	return n.Text()
}

func riskLabel(code state.RiskCode) string {
	switch code {
	case state.RiskExitIncomplete:
		return "退出清理未完成"
	case state.RiskProxyExternalKernel:
		return "检测到非本应用管理的 mihomo；请手动关闭系统代理"
	case state.RiskProxyAuthFailed:
		return "控制 API 鉴权失败；系统代理仍指向 mihomo"
	case state.RiskProxyKernelDown:
		return "系统代理已开但 mihomo 未运行；请关闭系统代理"
	case state.RiskProxyKernelUnresponsive:
		return "mihomo 无响应，系统代理仍指向它"
	case state.RiskProxyKernelUnknown:
		return "无法确认 mihomo 状态，系统代理仍指向它"
	default:
		return string(code)
	}
}

func warningLabel(code state.WarningCode) string {
	switch code {
	case state.WarningControllerExposedNoSecret:
		return "控制 API 可能暴露且未设置 secret"
	case state.WarningControllerExposed:
		return "控制 API 可能监听外部地址，请确认 secret 与防火墙"
	case state.WarningControllerUncertain:
		return "无法确认控制 API 是否仅监听本机"
	default:
		return string(code)
	}
}

func versionLabel(version string) string {
	return "mihomo-tray " + version
}

// applyCheck 只在状态变化时调用 Check/Uncheck，避免无意义的重绘。
func applyCheck(item *systray.MenuItem, checked bool) {
	if item.Checked() == checked {
		return
	}
	if checked {
		item.Check()
	} else {
		item.Uncheck()
	}
}

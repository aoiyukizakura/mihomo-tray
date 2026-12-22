// Package menu 构建并刷新托盘菜单。
//
// 它只依赖 state 与 systray：所有业务动作都通过 Actions 接口交给 controller。
package menu

import (
	"fmt"

	"github.com/getlantern/systray"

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

// Apply 根据状态快照刷新菜单。
func (m *Menu) Apply(s state.AppState) {
	applyCheck(m.mniProxy, s.SystemProxy)

	applyCheck(m.mniRule, s.MihomoMode == "rule")
	applyCheck(m.mniGlobal, s.MihomoMode == "global")
	applyCheck(m.mniDirect, s.MihomoMode == "direct")

	applyCheck(m.mniTun, s.TunMode)
	applyCheck(m.mniAutoStart, s.AutoStart)

	if s.MihomoRunning {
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

	if s.Message != "" {
		if s.MessageIsError {
			m.mniMessage.SetTitle("❌ " + s.Message)
		} else {
			m.mniMessage.SetTitle("✅ " + s.Message)
		}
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
func buildTooltip(s state.AppState) string {
	kernel := "未运行"
	if s.MihomoRunning {
		kernel = "运行中"
	}
	proxy := "关"
	if s.SystemProxy {
		proxy = "开"
	}
	tun := "关"
	if s.TunMode {
		tun = "开"
	}
	return fmt.Sprintf("mihomo: %s · 模式: %s · 代理: %s · TUN: %s", kernel, s.MihomoMode, proxy, tun)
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

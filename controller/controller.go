// Package controller 承载所有业务动作：系统代理、代理模式、TUN、自启、退出清理。
//
// 它不依赖 systray，菜单层与 main 通过接口注入具体实现，便于测试。
package controller

import (
	"fmt"
	"time"

	"mihomo-tray/state"
)

// Kernel 抽象 mihomo 内核。
type Kernel interface {
	Start() error
	Stop() error
	Running() bool
	Snapshot() (alive bool, mode string, tun bool)
	SetMode(mode string) error
	SetTUN(enable bool) error
	Reload() error
}

// SystemProxy 抽象 Windows 系统代理。
type SystemProxy interface {
	Enabled() bool
	Enable(port int, bypass []string) error
	Disable() error
}

// AutoStart 抽象开机自启动。
type AutoStart interface {
	Enabled() bool
	Set(enabled bool, exePath string) error
}

// Notifier 用于向用户反馈瞬时消息。
type Notifier interface {
	Notify(msg string, isError bool)
}

// Options 是构造 Controller 所需的依赖。
type Options struct {
	Kernel      Kernel
	SystemProxy SystemProxy
	AutoStart   AutoStart
	Notifier    Notifier
	Poll        *state.Poller
	Bypass      []string
	MixedPort   int
	ExePath     string
}

// Controller 串联内核、系统代理与状态。
type Controller struct {
	kernel    Kernel
	sysProxy  SystemProxy
	autoStart AutoStart
	notifier  Notifier
	poll      *state.Poller
	bypass    []string
	mixedPort int
	exePath   string
}

// New 创建 Controller，并让状态轮询使用本对象的探测逻辑。
func New(opts Options) *Controller {
	c := &Controller{
		kernel:    opts.Kernel,
		sysProxy:  opts.SystemProxy,
		autoStart: opts.AutoStart,
		notifier:  opts.Notifier,
		poll:      opts.Poll,
		bypass:    opts.Bypass,
		mixedPort: opts.MixedPort,
		exePath:   opts.ExePath,
	}
	if c.poll == nil {
		c.poll = state.NewPoller(nil, nil)
	}
	c.poll.SetProbe(c.probe)
	c.poll.SetAutoStartReader(c.autoStart.Enabled)
	return c
}

// Poll 返回状态轮询器。
func (c *Controller) Poll() *state.Poller { return c.poll }

// probe 供状态轮询调用：探测内核、模式、系统代理与 TUN。
func (c *Controller) probe() (running bool, mode string, sysProxyOn bool, tun bool) {
	sysProxyOn = c.sysProxy.Enabled()
	alive, mode, tun := c.kernel.Snapshot()
	if !alive {
		return false, "unknown", sysProxyOn, false
	}
	return true, mode, sysProxyOn, tun
}

// InitialState 启动时调用：尽力启动内核，并同步一次状态。
func (c *Controller) InitialState() {
	_ = c.EnsureKernel()
	c.poll.Trigger()
}

// EnsureKernel 在内核未运行时拉起，并等待 API 可用。
//
// 只在内核运行且 API 存活时返回 nil；超时会返回错误，由调用方提示用户。
func (c *Controller) EnsureKernel() error {
	if c.kernel.Running() {
		return nil
	}
	if err := c.kernel.Start(); err != nil {
		return err
	}

	// 内核冷启动 + 加载大量规则可能需要几秒，最多等 10 秒。
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(300 * time.Millisecond)
		if alive, _, _ := c.kernel.Snapshot(); alive {
			return nil
		}
	}
	return fmt.Errorf("mihomo 启动超时，请检查配置文件或手动运行 mihomo 查看错误")
}

// ToggleProxy 开关系统代理。
//
// 开启前确认内核 API 可用，避免"代理指向不存在的端口"导致断网。
func (c *Controller) ToggleProxy() {
	if c.sysProxy.Enabled() {
		if err := c.sysProxy.Disable(); err != nil {
			c.ReportError(err)
			return
		}
		c.notifier.Notify("系统代理 已关闭", false)
		c.poll.Trigger()
		return
	}

	if alive, _, _ := c.kernel.Snapshot(); !alive {
		if err := c.EnsureKernel(); err != nil {
			c.ReportError(err)
			return
		}
	}

	if err := c.sysProxy.Enable(c.mixedPort, c.bypass); err != nil {
		c.ReportError(err)
		return
	}
	c.notifier.Notify(fmt.Sprintf("系统代理 已开启 (端口 %d)", c.mixedPort), false)
	c.poll.Trigger()
}

// SetMode 切换代理模式。
func (c *Controller) SetMode(mode string) {
	if err := c.requireKernel(); err != nil {
		c.ReportError(err)
		return
	}
	if err := c.kernel.SetMode(mode); err != nil {
		c.ReportError(err)
		return
	}
	c.notifier.Notify("模式已切换为 "+mode, false)
	c.poll.Trigger()
}

// ToggleTUN 开关 TUN。
func (c *Controller) ToggleTUN() {
	if err := c.requireKernel(); err != nil {
		c.ReportError(err)
		return
	}

	_, _, tun := c.kernel.Snapshot()
	next := !tun
	if err := c.kernel.SetTUN(next); err != nil {
		c.ReportError(err)
		return
	}
	if next {
		c.notifier.Notify("TUN 已开启", false)
	} else {
		c.notifier.Notify("TUN 已关闭", false)
	}
	c.poll.Trigger()
}

// Reload 触发内核重载配置。
func (c *Controller) Reload() {
	if err := c.requireKernel(); err != nil {
		c.ReportError(err)
		return
	}
	if err := c.kernel.Reload(); err != nil {
		c.ReportError(err)
		return
	}
	c.notifier.Notify("配置已重载", false)
	c.poll.Trigger()
}

// ToggleAutoStart 切换开机自启动。
func (c *Controller) ToggleAutoStart() {
	enable := !c.autoStart.Enabled()
	if err := c.autoStart.Set(enable, c.exePath); err != nil {
		c.ReportError(err)
		return
	}
	if enable {
		c.notifier.Notify("已开启开机自启动", false)
	} else {
		c.notifier.Notify("已关闭开机自启动", false)
	}
	c.poll.Trigger()
}

// Shutdown 退出清理：先关系统代理，再停内核。
//
// 顺序不能反：否则系统代理会指向一个已经消失的端口，用户会断网。
func (c *Controller) Shutdown() {
	c.poll.Stop()

	if err := c.sysProxy.Disable(); err != nil {
		c.ReportError(err)
	}
	if err := c.kernel.Stop(); err != nil {
		c.ReportError(err)
	}
}

// requireKernel 在操作内核前检查 API 是否可用。
func (c *Controller) requireKernel() error {
	if alive, _, _ := c.kernel.Snapshot(); !alive {
		return fmt.Errorf("mihomo 未响应，请先启动内核")
	}
	return nil
}

// ReportError 展示错误消息。
func (c *Controller) ReportError(err error) {
	c.ReportErrorMessage("操作失败: " + err.Error())
}

// ReportErrorMessage 展示一条错误文本。
func (c *Controller) ReportErrorMessage(msg string) {
	c.notifier.Notify(msg, true)
}

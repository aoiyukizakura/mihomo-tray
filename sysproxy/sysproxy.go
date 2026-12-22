// Package sysproxy 读写 Windows 系统代理（HKCU\Internet Settings）。
package sysproxy

import (
	"fmt"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

const internetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

const (
	internetOptionSettingsChanged = 39
	internetOptionRefresh         = 37
)

var (
	wininet                = syscall.NewLazyDLL("wininet.dll")
	procInternetSetOptionW = wininet.NewProc("InternetSetOptionW")
)

// Ops 把包级函数适配成 controller.SystemProxy 接口。
type Ops struct{}

func (Ops) Enabled() bool                          { return Enabled() }
func (Ops) Enable(port int, bypass []string) error { return Enable(port, bypass) }
func (Ops) Disable() error                         { return Disable() }

// notifyInternetChanged 通知 WinINET 设置已变化。
//
// 只改注册表不会让已运行的浏览器/客户端立即感知，必须再调用这两个选项。
func notifyInternetChanged() {
	_, _, _ = procInternetSetOptionW.Call(0, internetOptionSettingsChanged, 0, 0)
	_, _, _ = procInternetSetOptionW.Call(0, internetOptionRefresh, 0, 0)
}

// Enable 开启系统代理，指向 127.0.0.1:port。
//
// 已有的 ProxyOverride 会被保留；只有当前为空时才用 bypass 填充。
func Enable(port int, bypass []string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开 Internet Settings 注册表键失败: %w", err)
	}
	defer key.Close()

	if err := key.SetDWordValue("ProxyEnable", 1); err != nil {
		return fmt.Errorf("设置 ProxyEnable 失败: %w", err)
	}
	if err := key.SetStringValue("ProxyServer", fmt.Sprintf("127.0.0.1:%d", port)); err != nil {
		return fmt.Errorf("设置 ProxyServer 失败: %w", err)
	}

	if existing, _, err := key.GetStringValue("ProxyOverride"); err != nil || strings.TrimSpace(existing) == "" {
		if err := key.SetStringValue("ProxyOverride", BuildBypass(bypass)); err != nil {
			return fmt.Errorf("设置 ProxyOverride 失败: %w", err)
		}
	}

	notifyInternetChanged()
	return nil
}

// Disable 关闭系统代理。
func Disable() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开 Internet Settings 注册表键失败: %w", err)
	}
	defer key.Close()

	if err := key.SetDWordValue("ProxyEnable", 0); err != nil {
		return fmt.Errorf("设置 ProxyEnable 失败: %w", err)
	}

	notifyInternetChanged()
	return nil
}

// Enabled 返回系统代理是否开启。
func Enabled() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()

	value, _, err := key.GetIntegerValue("ProxyEnable")
	return err == nil && value == 1
}

// BuildBypass 把域名列表拼成 ProxyOverride 字符串，并追加 <local>。
//
// 不会修改入参切片。
func BuildBypass(extra []string) string {
	parts := make([]string, 0, len(extra)+1)
	for _, item := range extra {
		if item = strings.TrimSpace(item); item != "" {
			parts = append(parts, item)
		}
	}
	parts = append(parts, "<local>")
	return strings.Join(parts, ";")
}

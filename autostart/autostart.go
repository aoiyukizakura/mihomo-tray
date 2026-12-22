// Package autostart 通过 HKCU Run 键管理开机自启动。
package autostart

import (
	"fmt"

	"golang.org/x/sys/windows/registry"
)

const (
	runKey    = `Software\Microsoft\Windows\CurrentVersion\Run`
	valueName = "MihomoTray"
)

// Ops 把包级函数适配成 controller.AutoStart 接口。
type Ops struct{}

func (Ops) Enabled() bool                          { return Enabled() }
func (Ops) Set(enabled bool, exePath string) error { return Set(enabled, exePath) }

// Enabled 返回当前是否已注册开机自启动。
func Enabled() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()

	_, _, err = key.GetStringValue(valueName)
	return err == nil
}

// Set 注册或取消开机自启动。
func Set(enabled bool, exePath string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开 Run 注册表键失败: %w", err)
	}
	defer key.Close()

	if enabled {
		if err := key.SetStringValue(valueName, exePath); err != nil {
			return fmt.Errorf("设置开机自启动失败: %w", err)
		}
		return nil
	}

	if err := key.DeleteValue(valueName); err != nil && err != registry.ErrNotExist {
		return fmt.Errorf("取消开机自启动失败: %w", err)
	}
	return nil
}

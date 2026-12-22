# 004 · 分层边界

- 状态：已批准 · 优先级 P1 · 关联 A1 / A2

## 目标结构

`menu`（渲染）—`Actions` 接口→ `controller`（业务）—窄接口→ `mihomo` / `sysproxy` / `autostart` / `state`。

## 接口（权威定义）

```go
type Kernel interface {
	Running() bool
	Snapshot() (alive bool, mode string, tun bool)
	SetMode(mode string) error
	SetTUN(enable bool) error
	Reload() error
	Start() error
	Stop() error
}

type SystemProxy interface {
	Enabled() bool
	Enable(port int, bypass []string) error
	Disable() error
}

type AutoStart interface {
	Enabled() bool
	Set(enabled bool, exePath string) error
}

type Notifier interface {
	Notify(msg string, isErr bool)
	Trigger()
}
```

## 规则

1. `menu` 只 import `state`（数据结构）与 `systray`；不 import `mihomo` / `sysproxy` / `autostart`。
2. 所有菜单勾选状态**只**由 `Refresh(AppState)` 写入；点击处理器只调用 controller 命令。
3. 命令失败由 menu 调用 `ReportError(err)`；成功消息由 controller 负责（它知道端口、模式等细节）。
4. `state` 不 import `mihomo`；轮询通过 `Probe func() AppState` 注入。
5. controller 不 import `systray`：`Shutdown` 只做副作用，退出由 menu 调用 `systray.Quit()`。

## 验收标准

- [ ] `go list -deps ./menu` 输出中无 `mihomo-tray/mihomo`、`sysproxy`、`autostart`
- [ ] `menu/menu.go` ≤ 200 行且无注册表/HTTP/进程调用
- [ ] controller 全部方法在假实现下可测

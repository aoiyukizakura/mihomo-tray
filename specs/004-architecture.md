# 004 · 分层边界

- 状态：v1.x 已批准基线（历史）；P2 接口以 009/012 为准 · 原优先级 P1 · 关联 A1 / A2
- **P2 接口修订（权威变更为 009/012）**：下文接口是 v1.x 历史形状，不是 P2 必须保持的签名。P2 不再以 `Snapshot()(alive bool, mode, tun)` 同一布尔值等同于健康；控制器需接受受控 Notice 与观测/操作态、受管进程、助手/剪贴板/文件打开等可注入接缝。菜单只消费渲染视图和转发命令的原则保留；原“ReportError(err)”与“≤200 行”不构成阻止业务建模的硬要求，不能把系统调用藏进菜单辅助函数规避。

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

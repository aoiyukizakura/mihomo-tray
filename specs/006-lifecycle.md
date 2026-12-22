# 006 · 生命周期：单实例、提权、退出

- 状态：v1.x 已批准基线（历史）；P2 生命周期以 012/013 为准 · 原优先级 P0 · 关联 B4 / B5
- **P2 修订（优先）**：[012](012-e-unprivileged-kernel.md) E1 普通托盘以中完整性常驻、`Local\` 单实例、不再自举 runas、开机/启动托盘不再自动拉内核；E2/E3 普通内核由中权限托盘直接按需启停，仅 E4 TUN 管理员内核经 `ShellExecuteExW` 隐藏助手，参见 [013](013-e-tun-exit-open-config.md)。旧 `Global\`、首启整托盘提权、退出尝试提权停核或逃避清理失败的口径不得继续用于 E 系。退出先关代理再停受管内核的原则保留，但停止未确认/取消时保留托盘告警可重试；完整规则以 012/013 为准。

## 行为规格

### 1. 单实例

- 启动创建 `Global\mihomo-tray` 命名互斥量；已存在 → MessageBox 提示并退出。
- 互斥量因权限创建失败时不阻止启动（降级）。

### 2. 提权

- 用 `windows.GetCurrentProcessToken().IsElevated()` 判定。
- 未提权 → `ShellExecuteW("runas")` 重启本程序并退出。
- `ShellExecuteW` 返回值 ≤ 32（用户取消/失败）→ MessageBox 说明原因后退出，不再重复弹 UAC。

### 3. 启动内核

- `EnsureKernel()`：未运行则 `Start()`，随后最多等 10 s 让 `/configs` 可用；超时返回可读错误（提示检查 external-controller / secret）。

### 4. 退出

- 菜单只有一个「退出」：先关闭系统代理，再停止内核，避免用户退出后断网。
- 两条退出路径（菜单点击、`systray.Quit` 回调）用 `sync.Once` 合并，清理只执行一次。

### 5. manifest 决策

- 本期**不**嵌入 `.syso`：保持 `go build` 单命令可复现；运行时 runas 已覆盖提权需求。嵌入方案列入 008。

## v1.x 验收标准（历史；P2 以 012/013 为准）

- [ ] 二次启动只有一个托盘图标与一条提示
- [ ] 取消 UAC 后出现说明对话框（非静默消失）
- [ ] 停止内核退出后 `ProxyEnable=0`
- [ ] `EnsureKernel` 超时错误包含可操作提示

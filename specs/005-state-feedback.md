# 005 · 状态轮询与用户反馈

- 状态：已批准 · 优先级 P1 · 关联 B9 / B10 / B11

## 行为规格

### 1. Poller

- 单一 `Probe` + 单一 `Handler func(AppState)`，每 5 s 一次；去掉 `subs []chan`。
- `Trigger()` 立即异步刷新（用于操作后同步真实状态）。
- `Snapshot()` 返回最新状态并合并未过期的瞬时消息。
- 时间源可注入（`now func() time.Time`），便于测试 TTL。

### 2. 瞬时消息

- `Notify(msg, isErr)`：消息 TTL 8 s；`Snapshot` 到期后自动不再返回。
- 菜单新增隐藏项 `message`：有消息时 `Show()` 并显示 `✔ ` / `⚠ ` 前缀，无消息时 `Hide()`。
- 消息超过 48 个字符截断加 `…`，避免菜单过宽。

### 3. tooltip

- 每次 `Refresh` 重算：`Mihomo Tray · 代理:开/关 · <mode>`，长度 ≤ 64，替换启动时的一次性文案。

### 4. 启动时序

- 先用零值快照渲染菜单，再启动轮询与 `EnsureKernel`，避免首屏最长 8 s 空白。

## 验收标准

- [ ] 假时钟下单测消息值 / 过期 / 错误标记
- [ ] 轮询用假 Probe 时 Handler 被调用且收到合并后的消息
- [ ] 菜单在 `MihomoRunning=false` 时禁用系统代理、模式、TUN

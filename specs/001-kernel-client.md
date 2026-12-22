# 001 · 内核客户端与进程控制

- 状态：v1.x 已批准基线（历史）；P2 修订见 009/012/013 · 原优先级 P0 · 关联 B1 / B7 / B8
- **基线说明（P2 回填）**：以下为 v1.x 已实现行为的口径，不再是 P2 的完整安全或错误处理规范。原文“401/403 当不可用”“返回含响应体的中文错误”“按名称结束所有 mihomo.exe”只能作为旧版本事实；P2 由 [009](009-foundation-state-errors.md)（分类观测/受控错误）、[012](012-e-unprivileged-kernel.md)（受管中权限启停/助手）、[013](013-e-tun-exit-open-config.md)（令牌/TUN/退出）取代。尤其：401/403 不能报为内核退出；响应体不得进入界面/持久问题/诊断；不得继续批量终止同名进程。

## 背景

`mihomo/api.go` 每次轮询发 3 个请求（`/version`、`/configs`×2），且不发鉴权头；进程检测依赖 `tasklist` 子进程与本地化文本匹配。配置带 `secret` 的用户 100% 无法使用。

## 行为规格

### 1. 鉴权

- `config.secret` 非空时，**所有**请求带 `Authorization: Bearer <secret>`。
- 401/403 视为内核不可用（`alive=false`），错误信息需包含状态码，便于用户判断是 secret 问题。

### 2. 单次快照

- 新增 `Client.Snapshot() (alive bool, mode string, tun bool)`，只发一次 `GET /configs`。
- `mode` 为空时归一化为 `"unknown"`；响应体解析失败 → `alive=false`。
- `tun` 仅当 `tun.enable == true` 时为 true；`tun` 为 `null`/缺失/无 `enable` → false。

### 3. 写操作

- `SetMode` 仅接受 `rule|global|direct`，其他值本地报错，不发请求。
- `SetTUN(bool)`、`Reload()` 保留现有路径（`PATCH /configs`、`PUT /configs?force=true`）。
- `Reload()` 必须发送空 JSON 对象 `{}`：mihomo 的 `PUT /configs` 强制解析请求体，空 body 会返回 400 `Body invalid`。
- `Reload()` 使用独立的 30 秒超时：内核会同步重新解析并应用整份配置，实测已超过 2 秒；普通请求仍为 2 秒。
- 非 200/204 → 返回含状态码与响应体的中文错误。

### 4. 进程控制

- `IsRunning()` 用 `CreateToolhelp32Snapshot` 枚举，不启动子进程。
- `Stop()` 通过 `OpenProcess` + `TerminateProcess` 结束所有 `mihomo.exe`。
- `Start(configPath string)` 保持 PATH → 自身目录 → scoop shims 的查找顺序；`configPath` 非空时以 `-f <configPath>` 启动，保证内核与托盘读取同一份配置。

## 验收标准

- [ ] 带 secret 的假 API 能通过鉴权并返回正确快照（`mihomo/api_test.go`）
- [ ] `GetMode` + `HasTUN` 合并为一次 `Snapshot`，轮询期间 0 个 `/version` 请求
- [ ] `tun` 缺省 `enable` 时 `tun=false`
- [ ] 非 200 响应返回含状态码的错误
- [ ] `Reload()` 请求体为 `{}` 且 `Content-Type: application/json`（`mihomo/api_test.go`）
- [ ] 真实内核上重载返回 204 且不超时（手工）
- [ ] 代码中不再出现 `tasklist` / `taskkill`
- [ ] `go build` 通过，产物体积无显著增长

## 非目标

- 不支持 `external-controller-tls`（本地环回，不引入 TLS 依赖）。
- P2 仍不新增 TLS/运行时依赖；客户端额外拒绝非环回凭据外发、禁重定向、限制响应体，见 010 §6.3。

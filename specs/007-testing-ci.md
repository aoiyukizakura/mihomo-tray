# 007 · 测试与 CI

- 状态：已批准 · 优先级 P1

## 自动化

| 文件 | 覆盖 |
|---|---|
| `config/config_test.go` | 路径解析、端口回退、controller 归一化、secret、fake-ip 转换 |
| `mihomo/api_test.go` | 鉴权头、快照解析、tun 语义、写操作方法与错误 |
| `icons/icons_test.go` | ICO 头、3 个 entry、32bpp、offset 连续 |
| `state/state_test.go` | 快照合并、消息 TTL、Handler 回调 |
| `controller/controller_test.go` | 守卫、成功/失败路径、Shutdown 副作用 |
| `sysproxy/sysproxy_test.go` | `BuildBypass` 纯函数与入参不可变 |

约束：测试不得修改真实注册表 / 系统代理；只允许 `t.TempDir()` 与 `httptest`。

## CI

`windows-latest`：`gofmt -l .` 为空 → `go vet ./...` → `go test ./... -count=1` → release 构建。

## 手工回归（每次发版）

1. 取消 UAC / 非管理员账户
2. 带 secret 的配置能正常显示模式
3. 无 mihomo 时菜单置灰、开关不可点
4. 开/关系统代理后浏览器立即生效
5. TUN 开关后 `ping 1.1.1.1` 与浏览器均正常
6. 退出并停止内核后系统代理已关闭
7. 双开只保留一个实例
8. 开机自启注册/取消
9. 连续 5 min：CPU <0.1%、内存 <20 MB、无残留子进程
10. 「重载配置」返回成功（内核 v1.19.x 上必须发送 `{}` 请求体，否则 400 `Body invalid`）

## 预算

| 指标 | 目标 |
|---|---|
| 二进制 | ≤ 8 MB |
| 空闲内存 | < 20 MB |
| 空闲 CPU | < 0.1% |
| 轮询 | ≤ 1 HTTP / 5 s，0 子进程 |

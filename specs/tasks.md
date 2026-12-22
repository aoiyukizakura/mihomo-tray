# 任务板

> 规格见 `specs/`。状态：`[ ]` 待办，`[x]` 完成。每个任务完成后必须跑对应验收命令。

## P0

- [x] **T01 规格文件**（000–008）— 验收：文件齐全，索引与任务一致
- [x] **T02 内核客户端**（001）— 交付：`mihomo/api.go` 支持 secret、`Snapshot()`、TUN 语义
  验收：`go test ./mihomo/`
- [x] **T03 进程控制**（001.4）— 交付：`mihomo/process.go` 用 toolhelp 枚举与 `TerminateProcess`
  验收：`go build ./... && rg -n "tasklist|taskkill" .` 无结果
- [x] **T04 sysproxy / autostart**（002）— 交付：新包，写后 `InternetSetOptionW` 刷新
  验收：`go test ./sysproxy/`
- [x] **T05 配置**（003）— 交付：`ResolvePath`、`Load(path)`、端口回退、fake-ip 规范化
  验收：`go test ./config/`
- [x] **T06 state**（005）— 交付：单回调轮询 + 消息 TTL
  验收：`go test ./state/`
- [x] **T07 controller + menu**（004/005）— 交付：业务层接口注入，menu 只渲染
  验收：`go test ./controller/`；`go list -deps ./menu` 无业务包
- [x] **T08 main**（006）— 交付：单实例、`IsElevated`、UAC 失败提示、`--config`
  验收：`go build` + 手工清单 1/7
- [x] **T09 测试补齐**（007）— 交付：6 个测试文件
  验收：`go test ./... -count=1`
- [x] **T10 工程收口**（007）— 交付：CI、`go mod tidy`、README 同步
  验收：`gofmt -l .` 空、`go vet ./...` 空、构建 ≤ 8 MB

## P2（本期不做，见 008）

- [ ] 气泡通知、日志文件、左键交互、非提权运行、manifest 嵌入、版本号注入

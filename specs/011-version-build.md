# 011 · F2：版本号显示、确定性注入与构建门禁

- 状态：派生规格（需求已冻结，待实现）· 优先级 P1 · 可独立并行于 D/E
- 来源：[P2-REQ-1.0](../doc/feature-list.md) §3.3 F2、§4、§5、§6；冻结校验见 [009](009-foundation-state-errors.md)
- 适用基线：v1.x（`c2b994a`）目前没有版本变量、`--version`、Makefile 或 git tag；当前 CI 只跑 gofmt/vet/test 与普通 go build。以上均须实现，不将现状当成已经具备。

## 1. 范围与不变式

- 源码普通 `go run .` / 未注入 `go build` 可运行，显示 `dev`；正式构建必须从 git 元数据得到有效版本并注入，失败不静默回退 `dev`。
- Makefile 与 CI **同一生成实现**，不复制两份 shell 逻辑；不增加运行时依赖。`--version` 或菜单用同一个已注入 version 值。
- 不增加更新检查、构建 metadata REST 请求、遥测或发布回滚系统；F3 图标延后。

## 2. 源码与输出

在 `main` 包（或保持可验证符号路径的同一入口包）：

```go
const defaultVersion = "dev"
var version = defaultVersion // 构建脚本以 -ldflags -X 设置，-X 不能写 const
```

- 注入格式为 `-X main.version=<validated>`（若变量移到有导入路径的包，需实际用完整符号路径并用 sentinel 验证，不能假装 -X 生效）。
- 菜单底部显示 `mihomo-tray <version>`；注入样例只展示已通过白名单的版本或本地 `dev`。成功读取/复制诊断使用同一值。
- `--version`：在解析命令行早期、实例/UAC/托盘/配置读取等副作用之前处理，输出打印该 `version` 到标准输出并退出 0。Windows GUI 子系统未附加控制台时并非每个终端都显示 stdout，但通过管道捕获/重定向可读作为测试入口；若需要保证交互终端可见，作为单独命令行为实现验证，不静默变成启动托盘。`--version` 与助手内部命令、普通启动互斥，不被旧单实例/自动提权拦截。

## 3. 版本生成算法（统一实现）

生成器是确定性规则（Go 小程序/脚本均可，但必须共用一个入口，不依赖版本标签字符串拼命令）。输入：git 仓库工作树、可达版本标签、提交历史及 dirty 状态；输出：合法 ASCII 版本字符串及最终版本号/拒绝原因。

### 3.1 规范输出文法

定义只接受正式版本标签：恰好三段 `v<MAJOR>.<MINOR>.<PATCH>`，各段非空十进制数字、无字母前缀、无前后空白，数字长度上限（例如每段 ≤6 且整体长度 ≤80；防巨大输入）。只考虑匹配的语义版本标签，不把任意 tag、分支名或带引号/重定向的文本误当输入。

以 `git describe --tags --long --dirty --match 'v[0-9]*' --abbrev=12`（或等价读取并过滤）取得最近可达相符标签 `T`、距离 `N`、哈希 `H`；不直接用 `--always` 输出裸哈希冒充有效版本。对输出的 tag 部分**严格正则/解析验证**后生成：

| git 状态 | 输出（例） |
|---|---|
| 恰好位于合法标签 `v0.3.0` 且工作树干净 | `v0.3.0` |
| 距标签 4 个提交，干净 | `v0.3.0-4-g<至少7位、固定12位十六进制短哈希>`；不把 N=0 拼成 -0 额外信息 |
| 存在未提交改动 | 上述结果加 `-dirty`（如 `v0.3.0-4-gabcdef123456-dirty`）；仅测试/本地注入目标允许，正式发布拒绝 |
| 完整仓库没有可达的合法版本标签 | 先确认仓库有效且有 HEAD 提交；以规范化 `git rev-list --count HEAD` 与 `git rev-parse --short=12 HEAD` 生成 `v0.0.0-<提交总数>-g<哈希>`（dirty 时加 `-dirty`，同发布禁 dirty）。不是裸 `c2b994a`，不伪造成已有 tag。 |
| 空仓库/非 git/读取或关键命令失败/标签或哈希非法/格式超出上限 | 非零退出、固定可理解原因，不回退 `defaultVersion` |

- CI 普通检查在 PR 的 detached checkout、fork 上必须可运行：`actions/checkout@v4` 加 `fetch-depth: 0`（并获取 tags）取得完整历史与可达标签。**含 release 在内的所有正式注入构建遇到浅克隆（`git rev-parse --is-shallow-repository` 为 true）都失败并提示取完整历史**：浅克隆的 rev-list 总数和可达标签不可信，不生成 `v0.0.0-…`。普通本地 `go build` 不经注入仍可显示 `dev`；CI 不得以浅克隆结果退回默认值。
- 正式发布（release 目标）必须干净工作树：先以稳定方式判定 dirty（包含已跟踪修改、暂存变更及未被忽略的未跟踪源码；仅忽略构建输出/本构建生成的产物，不能漏掉会被编译进二进制的新源码）；`git status --porcelain` 与依赖它的状态判定需共同保证，不能只看 `git describe --dirty`。发布输出 `-dirty` 或未净状态即拒绝。构建后无写工作树操作（`-s -w` 不修改源码）。
- 正式构建不能用 `--always` 裸短哈希或默认 `dev`；普通本地 `go build`/`go run` 不经过脚本、仍允许 `defaultVersion`。

### 3.2 不被值注入

- 仅解析受信标签语义对象，不将任意 tag 原样放进 shell/PowerShell/Make 命令行。格式化后的最终版本再次按 ASCII 白名单整体验证（如 `^dev$`，或 `^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9]+-g[0-9a-f]{7,40})?(-dirty)?$`；正式目标进一步拒绝 `-dirty`），超长/异常字符立即拒绝并只报固定错误类别，不打印原标签文本。
- 生成器输出只交程序变量或环境/参数数组；Makefile 的 `-ldflags` 通过受控变量加引号/本地参数数组或安全 PowerShell 参数传递，不 `eval`、不 `Invoke-Expression`、`iex`、`source` 生成代码、不用 `go generate` 写入任意 Go 文件。`go build` 使用参数数组，`-X` 值只含已校验版本。
- 日志只打印校验后的最终版本值；不打印原始 `git describe` 未净化文本、环境转储、paths 除非固定必要上下文。

## 4. 构建入口与 CI

建议目标/命令语义（名称可调整但用途不可缺）：

| 入口 | 用途 | 行为 |
|---|---|---|
| `go run .` | 开发 | 菜单/`--version` 为 `dev` |
| `make build` 或等价注入构建 | 本地非发布构建 | 共享生成器；注入真实版本，允许标记 `-dirty`；用于验证非默认值 |
| `make release`（或 CI 发布构建调用同一 Go generator + build） | 正式产物 | 获取完整 git 历史、严格合法标签/无 tag 基础版本、工作树必须干净；拒绝 dirty、非 git、无提交、浅克隆、非法输出；构建后执行 `--version` 精确断言、记录 artifact size；构建日志打印版本 |
| `make test`/CI 普通 job | PR 开发门禁 | 不依赖恶意/外部标签；同时测试生成器单测与 sentinel；实际 CI build 调用共享生成逻辑，产物不是 dev |

- 当前仓库是 `.github/workflows/ci.yml` 的 windows-latest、setup-go 、gofmt/vet/test/build；implement 后必须加 checkout 全历史、运行创建临时 git 仓库的隔离测试、正式/测试注入、精确 `--version` 验证、体积预算检查。正式 release 的 tag 清理仍需应用白名单，外部标签即便非法让发布失败，日志不回显未校验原始值。
- 无需先存在真实发布 tag 才能实现此规格；验收在 `t.TempDir()`/专门临时 git 仓库中构造 fixture（commit/tag/dirty），不改用户仓库的 tag 或当前工作树。
- 体积门禁：正式构建产物按字节测，**≤ 8 MiB = 8,388,608 字节**（与旧文档“8 MB”口径统一）；CI 打印实际值/预算，超过即失败；基线当前构建仅参考 7,343,616 字节，不保证本轮新增后不变。不把未实测增量写成预算内。

## 5. 验收与测试矩阵

自动（生成器纯逻辑/fixture Git 仓库，可在 Windows runner 使用 git）：

- [x] 恰好合法 tag 干净→`vX.Y.Z`；tag 后多个提交→`vX.Y.Z-N-gH`；dirty 非发布→`-dirty`；正式发布 dirty→非零拒绝。
- [x] 完整无 tag 有提交→`v0.0.0-<count>-gH`；非 git/空仓库/生成命令失败→失败且不出现默认 `dev`；浅克隆发布/缺标签不得伪称完整或裸哈希。
- [x] 非法标签字符（引号、$()、反引号、分号、换行、超长、非正式版本）失败且不传给 shell/linker，日志无原值泄露。
- [x] sentinel 注入（如满足文法且区别于真实版本的 `v99.8.7`）完成一次真正 go build 后 `--version` 精确返回该 sentinel，证明 `-X main.version` 符号正确；默认未注入构建返回 `dev`；菜单与诊断版本来自同一变量。
- [x] Makefile/CI 使用同一 generator，CI 精确断言、记录日志与实际字节数并检查 ≤8,388,608；脚本失败退出码非零。

手工/集成：

- [x] 从普通无控制台双击与终端读出 `--version` 不弹 UAC、不产生托盘/内核/配置改动；Windows 交互终端 stdout 若不可见则给出受控捕获方式或单独 subcommand 实现在验收记录里说明，不声称已保证所有启动器可见。
  - 已通过 PowerShell 管道捕获 GUI 子系统产物：`(& .\mihomo-tray.exe --version | Out-String).Trim()`；`--version` 在实例/UAC/配置之前返回。未验证每个第三方启动器都能显示 stdout。
- [ ] 正式发布产物菜单底部 `mihomo-tray <实版本>`；注入失败人为构造时构建明确失败，无 `dev` 产物。

## 6. 实施记录（2026-12-22）

- `internal/versiongen` 是 Makefile 的 `tools/build` 与 CI 共用的唯一生成实现；`tools/versiongen` 仅作只读查看入口。构建参数直接传给 `go build`，不经过 shell 拼接；标签/哈希/最终版本逐层白名单校验，错误只返回固定类别。
- 自动化：`gofmt -l .` 无输出；`go vet ./...` 通过；`go test ./... -count=1` 通过。`internal/versiongen` fixture 覆盖精确/领先 tag、staged/untracked dirty、无 tag、无关 tag、非法/元字符 tag、空库/非库、浅克隆和 Git 关键命令失败；`tools/build` 对真实根模块完成未注入 `dev` 与 sentinel `v99.8.7` 构建，并精确比对 `--version` stdout。
- 本地实际注入：`go run ./tools/build -output mihomo-tray.exe` 得到并核验 `v0.0.0-6-g97e832d7b560-dirty`，PowerShell 捕获 stdout 完全相等；大小 7,346,176 字节，预算 8,388,608 字节。默认 `go run . --version` 精确输出 `dev`；脏树上 `go run ./tools/versiongen -release` 退出 1，未生成或打印发布版本。
- 干净树正式构建：提交 `e80647d` 上运行 `go run ./tools/build -release -output mihomo-tray.exe` 通过；注入并捕获得到 `v0.0.0-7-ge80647d546f6`，大小 7,346,176 字节。最终真实菜单视觉验收仍在阶段集成时记录。
- CI 已配置 `fetch-depth: 0` / `fetch-tags: true`，使用同一 `tools/build` 并打印预算/实际大小；尚未在远端 runner 执行。

# 010 · D 系（不含 D3）：常驻问题、诊断、健康告警与重载反馈

- 状态：派生规格（需求已冻结，待实现）· 优先级 P1 · 阶段：阶段 1
- 来源：[P2-REQ-1.0](../doc/feature-list.md) §3.1、§3.3 F1/F5、§5；冻结校验同 [009](009-foundation-state-errors.md)
- 关联：[009](009-foundation-state-errors.md)（消息目录、观测、操作态，本文不重新定义）；[011](011-version-build.md)（版本号来源）

## 1. 范围

交付 D1、D2、D5-1、D5-2、D6 和随行的 F1/F5；**本阶段不交付 D3「打开配置文件」**（移至 [013](013-e-tun-exit-open-config.md)）。此阶段仍为管理员常驻方案（见 §8 遗留风险），不提前改为按需提权。

**不引入**：网络/日志/遥测、对配置文件的新轮询、后台定时器、自动修改配置或自动重启。D6 只在用户触发后使用一次性后台执行和操作态；周期状态轮询仍只有既有 5 秒循环。

## 2. 菜单与信息架构

视觉示意（Windows 自动分配 Checkbox/菜单宽度；不固定像素）：

```text
[最高] ⚠ 退出未完成：内核仍在运行 / 重试退出         // 仅 E 系，D 阶段无
       ⚠ 系统代理已开启，但内核无响应 / 关闭系统代理  重启内核
       ⚠ API 正在向局域网开放且未配置 secret（或明文风险） // D5-2 提示，非可清除错误
[常驻] ⚠ 上次问题：…（点击清除；对应问题修复后消失）
       ⚠ 配置读取失败：…（独立常驻；可点击清除）
       ❌ 另一条未解决的操作问题（不同键并存）
[短时] ✓ 系统代理 已开启（端口 7890）                 // 8 秒，不覆盖常驻
[进行] 重载中… / 其他操作进行态；同一时刻不显示相互矛盾的状态摘要
[状态] 内核未运行 · 模式未知                           // F1，由事实/操作态渲染
────────────────────────────
☐ 系统代理
☐ 规则模式   ☐ 全局模式   ☐ 直连模式
☐ TUN 模式
重载配置
☐ 开机自启动
复制诊断信息
mihomo-tray <版本>                                    // F2，底部
退出
```

- 同一告警的多段文案放一个条目，或固定同组条目；不要把动作藏在不可点击的文本里。
- 文案前缀可用固定图标/文字表达严重级别，不能只靠颜色。匿名菜单项点击是否可用需用真实 systray 验证；若该项不可可靠接收点击，D1 可提供「清除上次问题」动作按钮，语义相同且不触碰 D5。

## 3. D1：常驻「上次问题」

### 3.1 状态与触发

| 事件 | 行为 |
|---|---|
| 操作失败（地图/代理/模式/重载/剪贴板等） | 用固定 `Notice` 写入对应目标键；常驻直到该目标成功修复、确认条件消失或用户主动清除该条 |
| 操作成功 | 仅清除同目标键中已由这次成功确认解决的持久问题；不影响配置问题、其他目标问题或系统派生的 D5 告警。写入/替换 8 秒成功提示 |
| 启动读取配置失败 | 以 `config` 键保存固定分类和可选数值行列；继续以默认配置运行的逻辑不变，但错误必须常驻 |
| 后续成功读取配置（如明确重新加载配置成功并与实现接线验证）或用户清除 | 仅此时移除 `config` 键。无关操作成功不能代替读取配置成功；D 阶段不新增定时重读文件 |
| 任意轮询、显式刷新、重建菜单、状态摘要变化 | 常驻集合不丢失、不闪烁；到期判断只作用于成功提示 |
| 点击清除某条 | 只移除这一条；若安全/断网风险条件仍成立，告警继续显示；下一次失败可重新出现 |

同一问题键再次失败时更新为最新受控消息；不累积无限重复条目。若两个同类问题被聚合为一项，文案必须准确且清除不得误删未解决问题。此阶段可用数量极少的固定问题键，但必须覆盖配置与每类用户动作。

### 3.2 呈现与交互

常驻问题位于 D5 风险与配置安全提示之下、状态/动作之上；完整文本允许在 tooltip 展开。与成功提示同区/相邻时两条都可读，成功出现不得隐去错误。若对超长文案截断，必须保留核心结论；不依赖截断可操作指引。

### 3.3 验收

- [x] 假时钟：操作失败后超过任意多个 5 秒周期仍在；期间成功提示 8 秒后消失但错误保持。
- [x] 不同目标失败并存；无关动作成功不清除它；修复成功仅清除对应问题；D5 告警不被 D1 清除。
- [x] 启动配置错误跨默认配置探测、轮询、其他成功操作保持；用户清除后消失；若实现提供成功重读，成功后可清除配置键。
- [x] 可点击清除与不能访问 systray 的纯模型单测分别验证，不把菜单 API 当纯函数。

### 3.4 实施记录（2026-12-22，T13）

- 状态归属不改：假时钟多轮刷新、不同键并存、无关成功/配置错误保留、修复仅清对应键、清除不影响派生风险以及配置错误跨探测的证据仍在 `C:\Users\samui\Claude-Code\mihomo-tray\state\state_test.go`（包括 `TestSuccessExpiresWithFakeClockAndDoesNotOverwriteIssues`、`TestUnrelatedSuccessAndConfigFailureDoNotEraseEachOther`、`TestClearIssueDoesNotAffectDerivedRisk`）。
- 呈现边界：`C:\Users\samui\Claude-Code\mihomo-tray\menu\presentation.go` 只从 `state.ViewModel` 的受控字段生成行与动作；固定优先级为风险→配置提示→D1→操作态→成功→事实状态，未知问题码不原样显示，重复码不累加。D1 每条显示受控文案并提示可点击清除，与操作态/成功摘要可同屏；退出未完成告警只出现一次。
- F1/F5：事实状态区分进行态、未运行、鉴权失败、无响应、外部内核、健康模式与未知；只有确无可用内核或退出/重载在途等真实阻塞才禁用动作，禁用原因写入标题与 tooltip（Windows 托盘单项 tooltip 未必显示，不能作为唯一原因载体）。重载中仍可关闭代理、管理自启动和退出；TUN 未知不伪装为关闭。
- 点击链路：`C:\Users\samui\Claude-Code\mihomo-tray\menu\menu.go` 经窄 `menuBackend` 适配 systray，问题和动作均为固定槽位，只做增量更新；`C:\Users\samui\Claude-Code\mihomo-tray\menu\menu_test.go` 的 fake backend 验证每个常驻问题点击只提交自己的 `ClearIssue(key)`，清除不触及配置提示/风险，八个动作分别转发；纯模型另测优先级、稳定顺序和禁用表。`main` 已将 `ClearIssue` 接到 controller。
- 自动验证：`go test ./menu -count=1`、`go test ./... -count=1`、`go vet ./...`、`go test -race ./... -count=1`、`git diff --check` 通过；`go list -deps ./menu` 内部依赖仅 notice/domain/clock/state/menu，未新增依赖、轮询或网络。注入构建（阶段完成前脏树）版本 `v0.0.0-9-g68ba0c4d1f49-dirty`，产物 7,514,112 字节，低于 8,388,608 字节预算，`--version` 精确匹配。
- 阶段集成进展（2026-12-23，T16）：真实 Windows 剪贴板与真实 mihomo 状态/恢复路径已由 §9.2 的隔离真机集成 harness 验证（D1 问题发布/清除、D5 风险派生与恢复都在真实观测上成立）；真实系统托盘的视觉与手工点击仍未执行（当前 CUA `systemInput=false`，Explorer 访问授权超时），因此 T13 继续保留未勾选，不把 fake backend 或 harness 对 controller 的调用表述为真实托盘点击烟测。

## 4. D2：「复制诊断信息」

### 4.1 数据与格式

从 009 §5 的 `DiagnosticReport` 生成纯文本，UTF-8 内存字符串 → UTF-16 → Windows 剪贴板 `CF_UNICODETEXT`，面板行统一 CRLF。固定中文标签可参考：

```text
Mihomo Tray 诊断信息
程序版本：dev（或注入版本）
配置文件：C:\...\config.yaml（或 未知）
内核路径：C:\...\mihomo.exe（或 未知）
内核 PID：无（或数字 / 未知）
内核管理员：是 / 否 / 未知
当前模式：rule / global / direct / unknown
系统代理：开 / 关
TUN：开 / 关
开机自启：开 / 关
上次问题：<固定目录文案；无则 无>
配置读取错误：<固定目录文案；无则 无>
```

D 阶段没有可靠内核管理员/PID观测来源时显式显示“未知/未知”，不得猜 `os.Geteuid()` 或把托盘权限当内核权限。E 系复用同一构造器，用 OS 查询填入实际值。诊断不包含配置文件正文、secret/SHA、API 响应体、环境变量、完整命令行/节点或日志。

### 4.2 写入与反馈

- `OpenClipboard` 失败或占用可做有限重试（次数/总时长有界，注入延迟以便测试），不得无限阻塞菜单；随后 `EmptyClipboard`、`SetClipboardData(CF_UNICODETEXT, 分配并移交的全局内存块)`，成功后由系统接管内存；失败释放未移交资源。
- 写入仅成功才返回成功。字体/重试次数可控，但成功/失败必须有结果；写入失败不保留半份敏感信息在界面或日志。
- 成功：8 秒提示「已复制诊断信息」。失败：固定常驻问题，可再次点击重试；不显示裸 Win32 错误。
- 不轮询剪贴板、不自动清空、不联网；用户自行理解报告可能含 Windows 用户名路径。

### 4.3 验收

- [x] 纯构造器表驱动：有/无配置错误、未知 PID/管理员、模式非法枚举；逐字段断言仅白名单；无空闲/错误字段泄露。
- [x] 对抗输入：坏 YAML 根值为随机 secret/片段、401/403/500 响应回显 secret、实际 secret 为空与单字符、含 userinfo/query 的控制器地址/错误链；菜单 D1 文本与 clipboard 载荷均不含秘密或原响应。
- [x] 假 Clipboard 的占用/重试后成功、常失败、内存移交边界单测；真实剪贴板粘贴可读且 CRLF 正确（手工；2026-12-23 真机集成已验证，见 §9.2）。

### 4.4 实施记录（2026-12-22，T14）

- 纯构造器：`C:\Users\samui\Claude-Code\mihomo-tray\diagnostic\format.go` 只接收 `DiagnosticReport`，按本节固定 12 行、CRLF 且无尾换行；`C:\Users\samui\Claude-Code\mihomo-tray\diagnostic\format_test.go` 表驱动覆盖有/无配置错误、未知 PID/管理员、非法模式、控制字符路径、版本注入和回归黄金输出。`C:\Users\samui\Claude-Code\mihomo-tray\diagnostic\report.go` 的 `LocalPath` 拒绝控制字符，`C:\Users\samui\Claude-Code\mihomo-tray\mihomo\process.go` 的 `FindExecutable` 只读解析已存在的绝对路径。
- 剪贴板边界：`C:\Users\samui\Claude-Code\mihomo-tray\clipboard\clipboard_windows.go` 使用 `OpenClipboard`（最多 5 次、每次间隔 40ms）、`EmptyClipboard`、`GlobalAlloc` + UTF-16 终止 NUL、`SetClipboardData(CF_UNICODETEXT)`；仅在系统接管后不移交释放，失败释放未移交内存。`C:\Users\samui\Claude-Code\mihomo-tray\clipboard\clipboard_test.go` 用 fake API 验证编码、有界重试、失败路径与所有权边界；未调用真实剪贴板做单测，避免污染用户粘贴板。
- 反馈与并发：`C:\Users\samui\Claude-Code\mihomo-tray\controller\controller.go` 的后台复制串行化写入，成功发布 8 秒「已复制诊断信息」，失败发布常驻可重试的固定问题「无法写入系统剪贴板；请稍后重试」；退出完成后迟到结果不发布。`C:\Users\samui\Claude-Code\mihomo-tray\controller\diagnostics_test.go` 用假时钟、可控假 Clipboard 和阻塞写入验证成功/过期、失败/重试、8 个并发调用串行、写入中退出不迟到、快照变化不影响已构造报告。`C:\Users\samui\Claude-Code\mihomo-tray\menu\presentation.go` 在版本项前提供「复制诊断信息」，退出时禁用；`C:\Users\samui\Claude-Code\mihomo-tray\menu\menu_test.go` 验证固定槽位、启用/禁用条件和点击转发。
- 对抗证据：`C:\Users\samui\Claude-Code\mihomo-tray\controller\diagnostics_adversarial_test.go` 用真实 `config.Load` 喂坏 YAML 根值/内联 secret、用 httptest 回显 Authorization 的 401/403/500、配置中 secret 为空和单字符、带 userinfo/query 的控制器地址，断言 D1 受控文本和最终剪贴板载荷均不含原始秘密或响应；`C:\Users\samui\Claude-Code\mihomo-tray\menu\d1_adversarial_test.go` 直接从真实坏 YAML 的受控失败构造菜单行，断言行文本/tooltip 不含原始值。
- 自动验证：`gofmt -l .` 无输出、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1`、`git diff --check` 均通过。`go list -deps ./menu` 仍仅依赖内部 notice/domain/clock/state/menu，`clipboard`/`diagnostic` 无内部业务依赖，未新增模块依赖、轮询或网络。注入构建（阶段完成前脏树）版本 `v0.0.0-10-g6bb7df4652d4-dirty`，产物 7,537,152 字节，低于 8,388,608 字节预算，`--version` 精确匹配。
- 阶段集成验证（2026-12-23，T16）：§9.2 的隔离真机集成 harness 已通过真实 Windows 跨进程剪贴板成功/占用失败/释放后重试、报告 12 行 CRLF 与 secret 缺失断言；`T14` 的剪贴板验收由真实结果覆盖。真实托盘菜单点击仍未执行，菜单固定槽位/点击转发仍只由 fake backend 测试覆盖；该共享的真实托盘点击烟测由 T13 的待办跟踪，不将 controller 层真机调用表述为系统托盘点击。

## 5. D5-1：断网风险告警与修复

### 5.1 派生表

风险条件是“最近有效快照确认系统代理开 && 内核侧不是健康的 Usable”。用显式操作态处理过渡，不把探测慢当故障。

| 系统代理 | 进程观测 / API | 操作态 | 告警/动作 |
|---|---|---|---|
| 开 | Absent / Absent 或 Unchecked | Idle | 顶部常驻「系统代理已开启，但内核未运行」；动作固定为「关闭系统代理」/「重启内核」（无进程时该动作实际执行启动，不另造不同入口） |
| 开 | Managed 中权限 / Unresponsive | Idle | 「系统代理已开启，但内核无响应」；关闭系统代理 / 重启内核 |
| 开 | Unknown 进程 / Unresponsive 或 Unchecked | Idle | 「无法确认内核是否运行/API 不可用」，风险保持；不自动杀/重启 |
| 开 | 任意已观测进程 / AuthFailed | Idle | 顶部鉴权风险「系统代理已开启，但 API 鉴权失败；请核对 secret、控制器地址或访问权限」，动作优先关闭系统代理/复制诊断，不显示“重启内核”修复；不把鉴权失败写成内核退出 |
| 开 | Unowned | Idle | 不认领、不自动管控；风险如实提示外部内核未受管，动作关闭代理；需要内核时提示先手动处理外部内核 |
| 开 | Managed / Usable | Idle | 无 D5 告警 |
| 关 | 任意 | Idle | 无断网风险告警 |
| 任意 | 待确认/可观测未就绪 | 启动中/重启中（由用户显式触发） | 显示“启动中/重启中”，暂不发“异常退出”结论；等待有界，不以旧 5 秒快照立刻判定失败 |
| 任意 | 任意 | Reloading | 只表示重载进行态；不被误当成内核死亡/自动重启；事实不被清除 |

默认值/探测未完成阶段不能把“未知”伪装成“代理开且内核死”。超时后依赖最后真实观测显示风险与固定原因；只有新的有效同步确认代理关闭或健康可用（进程存在且 API Usable）风险才自动消失。D/K 阶段仍由托盘管理员直接拥有现有启停路径，但告警规则不得因此弱化。

### 5.2 动作

- 「关闭系统代理」：独立低延迟命令，仅写 HKCU 并刷新 WinINet；不依赖内核、不经过内核操作锁、不提权。先执行再获取新快照确认；写入失败则风险告警仍显示并可另出对应 D1 错误。成功后新事实确认关闭使风险区自动消失并给短成功提示。
- 「重启内核」：走当前 009 要求的显式操作态与有界等待；D 阶段复用现有内核启动路径，E 阶段接 012/013 按需路径。用户主动触发，不自动重启循环。重启失败产生常驻 D1；风险条件未解除则 D5 仍保留。
- **同屏**：重载中途发生风险/重载失败等场景，D1 错误在独立槽，D5 继续由真实条件派生；禁止一个 `Notify` 覆盖另一个。

### 5.3 验收

- [x] 决策表覆盖 §5.1 各组合，包含进程存在但 401/403/超时/拒绝连接、进程未知、代理关、启动中/重启中、恢复自动消失。
- [x] 并发发送过时代码/旧快照不消除新风险；显式关闭代理一次成功后风险随确认快照消失；失败保留。
- [x] 重启动作失败时 D5 与 D1 同屏；D1 清除或成功消息不改变风险事实。
- [x] 恢复条件仅由新快照确认，非乐观勾选；探测次数不因新增告警而增加（每周期仍一次状态快照逻辑）。

### 5.4 实施记录（2026-12-23，T15）

- 派生规则：`C:\Users\samui\Claude-Code\mihomo-tray\state\state.go` 的 `deriveRisks` 只从最近事实与操作态派生，不落库、不可清除；`C:\Users\samui\Claude-Code\mihomo-tray\menu\menu.go` 的 `riskLabel` 为固定受控文案，鉴权失败优先于进程分类且不提供「重启内核」，外部内核只提示关闭代理并先手动处理外部实例。
- 决策表证据：`C:\Users\samui\Claude-Code\mihomo-tray\state\state_test.go` 的 `TestDerivedRiskTable` 覆盖外部内核、内核未运行、鉴权失败、受管无响应、进程未知、退出未完成、受管健康、代理关、启动中/重启中暂缓；`TestProcessAndAPIObservationsAreNotConflated` 覆盖受管/缺席/外部/未知进程与鉴权失败/无响应/未检查/可用的组合。HTTP 层由 `C:\Users\samui\Claude-Code\mihomo-tray\mihomo\api_test.go` 的 `TestSnapshotClassifiesWithoutRawBody`（401/403→`APIAuthFailed`）、`TestSnapshotTimeoutIsControlled`（超时）、`TestConnectionRefusedIsUnresponsiveNotAbsent`（拒绝连接）映射为受控健康分类，再由状态层派生风险；`C:\Users\samui\Claude-Code\mihomo-tray\menu\menu_test.go` 的 `TestRestartActionOnlyVisibleForRepairableStates` 验证鉴权失败、外部、未知、健康、重载中与退出态都不显示重启。
- 过时快照与恢复：`C:\Users\samui\Claude-Code\mihomo-tray\state\state_test.go` 的 `TestStaleInflightProbeNeverOverwritesNewerObservation` 与 `TestStaleHealthyProbeCannotClearNewerRisk` 验证旧健康结果不能覆盖新风险；`TestPeriodicPollingStaysOneProbePerTickWithRiskDisplayed` 用假时钟验证风险显示时每个 5 秒周期仍只新增一次探测。`C:\Users\samui\Claude-Code\mihomo-tray\controller\recovery_test.go` 的 `TestDisableProxyRiskDisappearsOnlyAfterConfirmedSnapshot` 验证关闭成功并由新快照确认后风险消失、关闭失败时 D5 与 D1 并存；`TestRestartKernelManagedUnresponsiveShowsRestartingThenRecovers` 验证受管无响应时先显示重启中、暂不报旧结论，成功后由新快照恢复；`TestRestartKernelPublishesStartingBeforeSlowObservation`、`TestRestartKernelFailureKeepsD5RiskAndD1IssueTogether` 与 `C:\Users\samui\Claude-Code\mihomo-tray\state\state_test.go` 的 `TestClearIssueDoesNotAffectDerivedRisk` 验证失败同屏与清除/成功不改变风险事实。
- 自动验证：`gofmt -l .` 无输出、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1`、`git diff --check` 通过。未新增轮询、网络或自动改写配置；`go list -deps ./menu` 仍只含 notice/domain/clock/state/menu。

## 6. D5-2：可操作的错误与监听风险

### 6.1 鉴权指引

401/403 映射定稿：「API 鉴权失败，请核对配置中的 secret、external-controller 或访问权限。」不加原始 `401 Unauthorized: ...` 响应正文，不承诺 secret 必然错误，不自动清空 token、修改配置或弹重启。

### 6.2 配置保留双值

`config.Load` 为只读解析保留**原始 `external-controller`（仅供宿主解析/告警，不直接渲染）**及实际访问地址；未配置时使用默认环回地址，不与显式 `0.0.0.0` 混淆。无 secret 事实只作为 `hasSecret bool`。`normalizeController` 持续为客户端提供安全环回地址，不把内核实际监听改成环回；注意 mihomo 的实际绑定语义若有差异需在真实内核验证，告警宁可覆盖明确通配写法，不虚构实时监听探测。

建议分类函数输入为原始配置字符串 `external-controller`、secret 是否非空：

| 原始写法（允许空白、引导协议前缀等现有容错） | 环回客户端地址 | 暴露判定 | 提示级别 |
|---|---|---|---|
| 未配置/空 | 默认 `127.0.0.1:9090` | 非对外 | 无 |
| `127.0.0.1:p`、`localhost:p`、`[::1]:p` | 归一化安全可连接地址；`[::1]`需正确保留 IPv6 括号 | 非通配 | 无 |
| `0.0.0.0:p`、`:p`、空 host 绑定、`::`、`[::]` | 客户端用环回对应端口 | 对外/通配 | secret 空：高风险“API 对局域网开放且无 secret”；非空：明文 HTTP/对外暴露风险 |
| 明确非环回的局域网/其他 IP（如 `192.168.1.2:p`） | 不把 Bearer 发给远端，见 §6.3 | 对外 | 与上同分级；提示核对外部暴露 |
| 格式无法可靠分类 | 不得误发 secret | 未知→保守提示核对控制器地址/由用户确认 | 不渲染原值，不自动改配置 |

406 类边界如无 scheme 的主机名、IPv6 写法、`0` 端口、非法端口分别做合法验证用例，规格实现前与 mihomo 实际格式对齐；不得让删除冒号/大小写变体绕过通配分类。仅提示、不在运行中阻断普通操作。

### 6.3 本地 HTTP 客户端安全

保留本地 HTTP 不引入 TLS 依赖。环回之外的控制器地址不得发送 Bearer；客户端固定仅用环回访问（拒绝重定向、限制响应体读取上限，当前只需小 JSON；错误只映射状态码）。配置外部地址而本地控制面走默认端口可能不可用，应给受控提示，不连接远程控制器；不把远端 URL/密码回显。此加固与诊断白名单共享，避免 2.x 客户端通过配置把凭据外泄露。

### 6.4 验收

- [x] 表驱动：`0.0.0.0:9090`、`:9090`、`::`、`[::]`、空/未配置、环回、局域网 IP 分别有预期原始值、规范化地址和告警级别；有/无 secret 两级文案分明。
- [x] 非法原始值/模式不被原样显示；诊断与 D1 不泄露配置哈希/原始 YAML。
- [x] 仅加载配置变更新提示；测试确认不打开文件监听、不新增周期读文件。

### 6.5 实施记录（2026-12-23，T15）

- 双值与分类：`C:\Users\samui\Claude-Code\mihomo-tray\config\config.go` 保留只读 `rawController` 与 `hasSecret`，客户端地址始终由 `loopback.Normalize` 生成安全环回目标；`C:\Users\samui\Claude-Code\mihomo-tray\internal\loopback\loopback.go` 分类并拒绝把凭据发往远端，`C:\Users\samui\Claude-Code\mihomo-tray\mihomo\api.go` 只连接环回地址、拒绝重定向并限制响应体。
- 表驱动：`C:\Users\samui\Claude-Code\mihomo-tray\internal\loopback\loopback_test.go` 的 `TestNormalizeAndExposureTable` 覆盖空/空白、`127.0.0.1`、`localhost`、`[::1]`、`0.0.0.0:9099`、`:9100`、`::`、`[::]`、局域网 IP、主机名不确定、零/超范围/非数字端口、其他 scheme、userinfo、路径与畸形括号；`TestIsLoopbackHost` 覆盖环回判定。`C:\Users\samui\Claude-Code\mihomo-tray\config\config_test.go` 的 `TestLoadKeepsRawControllerOnlyForExposureClassification` 补充 `[::1]:9197`、`[::]:9198/9199`，验证有/无 secret 的告警码与级别、规范化地址以及原始主机/秘密哨兵不出现在告警中；`TestDefaultConfigHasNoExposureWarning` 验证默认与 nil 配置无告警。`C:\Users\samui\Claude-Code\mihomo-tray\menu\menu.go` 的 `warningLabel` 只渲染固定枚举。
- 不泄露：`C:\Users\samui\Claude-Code\mihomo-tray\controller\diagnostics_adversarial_test.go` 的 `TestDiagnosticPayloadExcludesAdversarialConfigAndHTTPInputs` 与 `C:\Users\samui\Claude-Code\mihomo-tray\menu\d1_adversarial_test.go` 的 `TestD1AdversarialConfigFailureNeverRendersRawInput` 验证坏 YAML、401/403/500 回显、空/单字符 secret、带 userinfo/query 的地址均不进入 D1 或诊断；`C:\Users\samui\Claude-Code\mihomo-tray\mihomo\api_test.go` 的 `TestSnapshotRejectsInvalidOversizeAndRedirect` 与 `TestEveryAPIMutationRejectsRedirect` 验证重定向/超限/非法响应只映射固定错误。
- 仅加载更新：`config.Load` 在非测试代码中只有 `C:\Users\samui\Claude-Code\mihomo-tray\main.go:78` 一处调用，`poll.SetConfigWarnings` 只在启动时调用一次（`main.go:83`）；`go.mod`/`go.sum` 无 fsnotify 等文件监听依赖，代码中没有新增配置定时器；`C:\Users\samui\Claude-Code\mihomo-tray\state\state_test.go` 的 `TestOperationTriggersDispatchButConfigWarningsSurviveProbe` 验证告警跨探测保留，只有显式 `SetConfigWarnings` 才改变。
- 自动验证：`gofmt -l .` 无输出、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1`、`git diff --check` 通过；未新增模块依赖。

## 7. D6：重载进行中反馈与非阻塞

### 7.1 交互顺序

1. 用户点「重载配置」。主事件循环只转发并立刻返回，不等待 HTTP。
2. 控制器原子检查：若已有内核变更/重载在途，忽略重复触发。D 阶段内核未运行时保持既有前置守卫并给出固定提示；E 阶段按 012/013 接入按需内核路径。有效请求先发布 `Reloading`，再在一次性后台任务发 `PUT /configs?force=true`，体 `{}`，保留 30 秒超时（可注入测试时间）。
3. `Reloading` 时菜单显示「重载中…」并禁用重载及同一内核的冲突动作（模式、TUN、重启/启停内核等）；**系统代理开关、复制诊断与退出仍可点击**。E 阶段关闭代理不受内核锁影响，退出可以取消/打断展示等待，真实 HTTP 是否停止属传输层尽力而为。
4. 成功：清除 `Reloading`，触发新快照，给 8 秒短成功提示，恢复正常可执行态；仅当新快照确认健康。失败（明确非成功响应）或超时（`ReloadResultUnknown`）：退出进行态，刷新快照，给对应 D1 常驻问题；不自动重发、不假定配置已经回滚。
5. 退出开始/代次失效后返回的结果：不得清除新操作的状态、弹成功提示、重新启用已退出界面或续做任何动作。

### 7.2 验收

- [x] 延迟可控的假 HTTP/假内核：重载大延迟时点击转发不阻塞；1 秒内可见 Reloading，快速连点只发 1 次请求；冲突动作不生效。
- [x] 重载中关闭代理可完成并确认；退出可开始且退出后迟到成功/失败被丢弃，不触发恢复操作或旧菜单更新。
- [x] 成功恢复短提示、非成功响应固定常驻错误、超时 `ReloadResultUnknown` 且刷新快照；三类均不自动重试。
- [x] 竞争检测下 handler 不持锁调用、无死锁/数据竞争。

### 7.3 实施记录（2026-12-23，T15）

- 非阻塞顺序：`C:\Users\samui\Claude-Code\mihomo-tray\controller\controller.go` 的 `Reload` 先在调用线程原子占用 `OpReloading`（`TryBeginOperation` 同步发布），随后才启动一次性 `runReload` 后台任务；后台依次做权威观察、`PUT /configs?force=true`（30 秒超时）与结果映射。`Shutdown` 置退出态并使旧代次失效，`ReportSuccess`/`ReportError` 对已停止状态不再写入。
- 进行态与互斥：`C:\Users\samui\Claude-Code\mihomo-tray\controller\recovery_test.go` 的 `TestReloadingRejectsDuplicatesAndConflictsBeforeCompletion` 验证慢观察/慢 HTTP 期间快速连点只发一次重载、模式/TUN/重启等冲突请求被拒且操作态保持 `OpReloading`；`C:\Users\samui\Claude-Code\mihomo-tray\state\state_test.go` 的 `TestOperationSlotAndGeneration` 验证旧代次无法结束新代次。`C:\Users\samui\Claude-Code\mihomo-tray\controller\recovery_test.go` 的 `TestSlowReloadDoesNotBlockProxyDisableOrExit` 验证重载在途时关闭代理仍完成并给成功提示、退出可进入 `OpExiting`，以及退出后迟到成功不发布。
- 结果分支：`C:\Users\samui\Claude-Code\mihomo-tray\controller\controller_test.go` 的 `TestReloadSuccessAndControlledFailures` 验证成功给 8 秒 `Reloaded`、超时映射 `ReloadResultUnknown`、鉴权失败保留 `APIAuthFailed`、服务端错误映射 `ReloadFailed` 且都常驻 `reload` 键；`TestReloadDoesNotReportSuccessWhenFreshObservationFails` 验证 HTTP 2xx 但新观测不健康时不报成功；`C:\Users\samui\Claude-Code\mihomo-tray\controller\recovery_test.go` 的 `TestReloadTimeoutUnknownTriggersFreshSnapshotAndNoRetry` 验证超时后触发新快照且只调用一次重载；`TestLateReloadFailureAfterExitIsDropped` 验证退出后迟到失败不写 D1/成功、操作态保持退出。以上均不自动重试。
- 自动验证：`gofmt -l .` 无输出、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1`、`git diff --check` 通过；handler 在状态锁外调用由 `C:\Users\samui\Claude-Code\mihomo-tray\state\state_test.go` 的 `TestTriggerBroadcastsFactsWithoutHoldingLock` 与竞态运行覆盖。
- 阶段集成验证（2026-12-23，T16）：§9.2 的隔离真机集成 harness 已用真实 mihomo 验证 401、断连/超时/进程不存在与恢复、1200ms 慢重载（controller 调用 0ms 返回、操作态先发布、快照读取 0µs、成功后固定文案）及 300ms 客户端超时→`reload_result_unknown` 且不显示成功；`T15` 的 D5/D6 验收由真实结果覆盖。真实系统托盘视觉点击仍未执行；慢重载期间代理关闭/退出仅由自动化竞态用例覆盖。

## 8. F1/F5 随行与阶段 1 过渡

- **F1**：菜单文字直接呈现状态，至少能区分内核未运行、启动中/重启中、鉴权失败、健康时的模式（如“内核运行中 · rule”）；TUN/代理关键状态仍可通过静态菜单/tooltip 理解。告警优先级高于摘要。
- **F5**：统一文案并给不可用原因：重载中可解释“重载进行中”；管理员模式打开配置的禁用文字按 013 实现（D 阶段右项尚未交付）。D/E 过渡时不得把“内核未运行”永久置灰；E3 接入后由点击驱动按需启动。仅在在途互斥、无权限或外部内核未受管等真实阻塞下禁用并解释，已观测的断网风险用 D5 动作而非只置灰。
- **已接受风险**：阶段 1 仍管理员托盘；本地 YAML 原始错误不得直接渲染成 D1。这是一个收紧行为，需与旧的含响应体错误测试同步重写，不退回到任意 error。
- **交付不包含**：F2 的具体版本注入（见 011，可并行）、F3 图标重做、气泡通知、本地日志。

## 9. 手工回归与完成定义

自动化可按 §3–§7 验收项拆到 012/013 的测试接缝；真实 Windows 必测：

- [x] 真实剪贴板成功粘贴、被占用失败提示及再次复制重试；敏感样例值不出现在任何界面/报告字段。（2026-12-23 真机集成，见 §9.2）
- [x] 实际内核 401/403 文案准确；拒绝连接、超时、进程不存在与恢复场景告警正确且周期探测不增加。（实际 mihomo 错误 secret 命中 401；403 由真实环回 HTTP 服务覆盖；周期探测不增加由自动化用例覆盖；见 §9.2）
- [x] 实际内核重载慢请求时菜单可响应，完成后显示正确结果；超时显示不确定而非成功。（慢重载期间 Snapshot 0µs 且操作态先发布；真实托盘视觉点击未执行，见 §9.2）
- [x] 完整 `gofmt`/`vet`/`go test ./... -count=1`（带竞态覆盖）通过；实测并记录二进制大小，目标见 011 的体积门禁；无新增依赖。

### 9.1 自动化验收记录（2026-12-23，T16）

- 自动门禁：`gofmt -l .` 无输出；`go vet ./...` 通过；`go test ./... -count=1` 与 `go test -race ./... -count=1` 全绿（含本轮 T15 新增用例）；`git diff --check` 通过。
- 依赖：`git diff --stat -- go.mod go.sum` 为空，direct require 仍只有 `github.com/getlantern/systray v1.2.2`、`golang.org/x/sys v0.51.0`、`gopkg.in/yaml.v3 v3.0.1`；未新增模块。
- 注入构建与体积：在提交 `af9d189` 的脏工作树上运行 `go run ./tools/build -output mihomo-tray-t16.exe` 通过，版本 `v0.0.0-12-gaf9d18985674-dirty`，`--version` stdout 精确匹配，产物 7,550,976 字节 ≤ 8,388,608 字节预算。（临时产物已删除，不纳入提交。）
- 真机手工项在本次自动门禁后继续推进：用户先前选择「只继续到自动门禁为止」，随后在任务树中要求继续；§9.2 记录后续真机集成验证。此前运行的托盘/内核已退出，验证在隔离临时配置与随机环回端口上进行，不修改用户系统代理/自启动，不使用测试替身冒充真实 Windows/真实 mihomo 结果。

### 9.2 真机集成验证记录（2026-12-23，T16）

- 环境与隔离：先前运行的托盘/内核已退出；本会话 shell 为普通（Medium）权限。使用真实 Windows 剪贴板 API、`C:\Users\samui\scoop\shims\mihomo.exe`（1.19.35）与隔离临时配置、随机环回端口；系统代理/自启动输入由进程内固定适配器提供，未改写用户系统代理或自启动设置。真实剪贴板在运行前后经 .NET 全格式备份/恢复；临时配置使用 sentinel secret 且未落盘到用户配置。
- 真实剪贴板：跨进程写入并读回 `T16 第一行 — ẞ` / `第二行 😀`，UTF-8 Base64 完全一致（CRLF、CJK、emoji 保留）；`CopyDiagnostics` 写出真实 12 行 CRLF 报告，含真实内核 mode，报告与 `fmt.Sprintf("%+v", view)` 均不含 secret sentinel。用独立进程持有 `GetDesktopWindow()` 的 `OpenClipboard` 占用：产品 `clipboard.WriteText` 5 次有界重试失败（182ms）并发布 `ClipboardUnavailable` 固定文案，旧剪贴板报告未被改写；释放后再次复制清除同一 Issue 并写出新报告。该测试辅助器最初用 `OpenClipboard(0)` 未形成占用，改为桌面窗口句柄后复现真实占用；这是测试辅助器问题，不是产品缺陷。
- 真实内核状态：真实 mihomo + 模拟 proxy-on 基线为 `process=present_managed`、`API=usable`、无风险；杀真实内核后为 `process=absent`、`API=unresponsive/api_unreachable`，固定文案「无法连接内核 API，请检查内核是否正在运行。」与风险 `proxy_kernel_down`；重启同一真实内核后 API 恢复 `usable`、风险清零。真实内核错 secret 返回 401，映射 `auth_failed`、风险 `proxy_auth_failed` 且不提供重启；真实 mihomo 此场景不产生 403，403 由真实环回 HTTP 服务返回并验证 `Snapshot=auth_failed` / `Reload=api_auth_failed`。无监听端口拒绝连接 0ms 得 `api_unreachable`；接受连接但不响应的真实 TCP socket 在 2000ms 后得 `api_timeout` 与固定超时文案。
- 真实慢重载与超时：在真实 mihomo 前用本地反向代理将 `PUT /configs` 延迟 1200ms；`Reload()` 调用 0ms 返回且同步发布 `reloading`，重复点击被拒，期间 `Snapshot` 最大 0µs、操作态保持 `reloading`，完成后成功文案「配置已重载」且 PUT 最终计数 1。客户端 `ReloadTimeout=300ms`、网关延迟 900ms 时得 `reload_result_unknown` 与「重载结果未知：请求超时，内核可能已应用配置，请检查当前状态。」，无成功文案、操作态回 `idle`、PUT 计数 1，之后真实快照为 `usable`；不自动重试。周期探测不增加由 `TestPeriodicPollingStaysOneProbePerTickWithRiskDisplayed` 覆盖。
- 未执行/未覆盖：**真实系统托盘视觉呈现与手工点击未执行**——当前 CUA `systemInput=false` 且请求 Explorer 访问授权超时；真实提权托盘主程序与真实全路径未启动。D2 的剪贴板与 D5/D6 的状态/重载数据路径由真机 harness 覆盖；菜单固定槽位/点击转发仍由 fake backend 与模型测试覆盖。慢重载期间关闭代理/退出仅由自动化竞态用例覆盖。以上限制不表述为已通过真实托盘烟测。
- 真机 harness 完整 PASS 记录（运行命令：`powershell.exe -NoProfile -STA -ExecutionPolicy Bypass -File .\.t16-manual\run-with-clipboard.ps1`，退出码 0；临时目录随后清理）：

```text
PASS: real mihomo started from C:\Users\samui\scoop\shims\mihomo.exe with isolated config and loopback API 127.0.0.1:7930
PASS: real Windows clipboard cross-process round trip preserved CRLF, CJK and emoji
PASS: CopyDiagnostics wrote real 12-line CRLF report with real kernel mode; secret sentinel absent from report and view
PASS: busy real clipboard rejected the write with controlled ClipboardUnavailable in 182ms (5-attempt bound); prior clipboard preserved
PASS: after clipboard release, retry cleared IssueDiagnostics and wrote a fresh valid report again
PASS: real kernel + proxy-on baseline: process=present_managed API=usable risks=[]
PASS: after killing real kernel: process=absent API=unresponsive/api_unreachable notice="无法连接内核 API，请检查内核是否正在运行。" risk=[proxy_kernel_down]
PASS: after restarting the same real kernel: API=usable process=present_managed risks cleared to []
PASS: real kernel 401 with wrong secret: API=auth_failed notice="API 鉴权失败，请核对配置中的 secret、external-controller 或访问权限。" risk=[proxy_auth_failed] (no restart)
PASS: real HTTP 403 over loopback: Snapshot=API auth_failed, Reload=api_auth_failed; copy="API 鉴权失败，请核对配置中的 secret、external-controller 或访问权限。"
PASS: connection refused on 127.0.0.1:7949: API=unresponsive/api_unreachable in 0ms notice="无法连接内核 API，请检查内核是否正在运行。"
PASS: unresponsive socket 127.0.0.1:7951: API=unresponsive/api_timeout after 2000ms (bounded ~2s) notice="API 请求超时，内核可能未响应。"
PASS: real kernel behind 1200ms PUT delay: Reload returned in 0ms, state=reloading; duplicate click ignored; Snapshot max=0us; after reload success="配置已重载", PUT count=1
PASS: reload timeout path (300ms client bound, 900ms gateway delay): IssueReload=reload_result_unknown notice="重载结果未知：请求超时，内核可能已应用配置，请检查当前状态。"; success not shown; operation=idle; subsequent real snapshot=usable
RESULT: ALL T16 REAL INTEGRATION CHECKS PASSED
```

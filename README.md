# Mihomo Tray

一个使用 Go 编写的 Windows 系统托盘工具，用于管理本地 [mihomo](https://github.com/MetaCubeX/mihomo) (Clash Meta) 代理内核及其系统级网络设置。

目标是**轻量与便捷**：只做日常最常用的几个动作，右键即可完成，无需打开管理面板。

## 功能

- **系统代理开关** — 一键开关 Windows 系统代理，指向配置中的端口；写入注册表后主动通知 WinINET，浏览器立即生效
- **代理模式切换** — Rule / Global / Direct 三选一
- **TUN 模式开关** — 系统级接管，覆盖不走系统代理的应用
- **自动拉起内核** — 启动时在内核未运行时后台启动 `mihomo.exe`
- **状态轮询** — 每 5 秒同步一次内核、模式、代理、TUN 状态
- **操作反馈** — 成功/失败消息直接显示在菜单顶部，8 秒后自动消失
- **开机自启动** — 写入 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
- **配置热重载** — 让内核重新读取 `config.yaml`
- **安全退出** — 先关系统代理，再停内核，避免退出后断网
- **单实例** — 重复启动直接退出，不会出现多个图标

## 菜单

```
系统代理                  ← 勾选表示已开启
──────────────
规则模式 / 全局模式 / 直连模式   ← 内核未运行时置灰
──────────────
TUN 模式
重载配置
开机自启动
✅ 操作结果消息（出现时才显示）
退出
mihomo-tray <版本号>
```

## 图标颜色

| 颜色 | 状态 |
|------|------|
| 灰色 | 系统代理关闭，或内核未运行 |
| 绿色 | 系统代理开启且内核正常 |
| 蓝色 | TUN 模式已激活 |

## 环境要求

- Windows 10/11 (amd64)
- Go 1.21+（仅构建需要）
- [mihomo](https://github.com/MetaCubeX/mihomo) 已安装并可在命令行运行

## 快速开始

### 1. 安装 mihomo

确保 `mihomo.exe` 在 PATH 中，推荐 Scoop：

```bash
scoop install mihomo
```

查找顺序：PATH → 程序所在目录 → `~/scoop/shims/mihomo.exe`。

### 2. 配置文件

默认读取 `%USERPROFILE%\.config\mihomo\config.yaml`，可用 `--config` 或环境变量 `MIHOMO_CONFIG` 指定：

```bash
mihomo-tray.exe --config "D:\clash\config.yaml"
```

只读取以下字段，其余字段由内核自己使用：

| 字段 | 说明 | 默认值 |
|------|------|--------|
| `mixed-port` | 系统代理指向的端口（没有时回退 `port`） | `7890` |
| `external-controller` | REST API 地址，`:9090`、`0.0.0.0:9090` 均可 | `127.0.0.1:9090` |
| `secret` | API 密钥，有则自动带上 `Authorization: Bearer` | 空 |
| `dns.fake-ip-filter` | 自动加入系统代理例外（`+.a.com` → `*.a.com`） | 空 |

> 配置读取失败时程序仍会启动：使用默认端口，并在菜单里显示错误原因。

### 3. 构建

```bash
go run .                    # 本地调试，版本为 dev
go run . --version          # 打印当前版本
make build                  # 注入 Git 版本，允许带 -dirty
make release                # 正式构建：要求完整历史和干净工作树
```

`make build` / `make release` 与 CI 都调用 `tools/build`：版本由 `tools/versiongen` 的同一实现从 Git 标签与提交历史生成，注入后用生成的程序 `--version` 精确核验，并检查产物不超过 8 MiB（8,388,608 字节）。没有正式版本标签时使用 `v0.0.0-<提交总数>-g<12位哈希>`；浅克隆、空仓库和非法标签不会回退为 `dev`。

没有 `make` 时可直接运行 `go run ./tools/build -output mihomo-tray.exe`，正式构建加 `-release`。只查看待注入版本可运行 `go run ./tools/versiongen`。

### 4. 启动

双击 `mihomo-tray.exe`，UAC 弹窗选择「是」。

程序需要管理员权限来修改系统代理与注册开机自启动；如果取消提权，会弹出一个说明框后退出。

## 项目结构

```
main.go            入口：提权、单实例、装配依赖、托盘生命周期
config/            读取 config.yaml（端口 / API 地址 / secret / 例外域名）
mihomo/            内核进程管理 + REST API 客户端
sysproxy/          Windows 系统代理读写（注册表 + WinINET 刷新）
autostart/         开机自启动（HKCU Run）
controller/        业务动作：代理、模式、TUN、重载、自启、退出清理
state/             5 秒轮询、状态快照、瞬时消息（8 秒 TTL）
menu/              托盘菜单构建与刷新（只依赖 state 与 systray）
icons/             运行时生成三色 ICO 图标
specs/             设计规格与任务拆分
```

依赖方向是单向的：`menu → state`，`controller → state`，`main` 负责把具体实现注入进去；`menu` 不直接碰注册表、HTTP 或进程。

## 测试与 CI

```bash
gofmt -l .        # 应无输出
go vet ./...
go test ./...
```

单测覆盖解析规则、API 请求（含鉴权头）、系统代理例外拼接、状态轮询与消息过期、控制器动作顺序（退出时先关代理再停内核）、菜单文案。CI 在 `windows-latest` 上跑 gofmt / vet / test，以及带版本与体积门禁的 `-release` 构建，并上传构建产物到 Actions Artifacts。

构建通过后自动发布 GitHub Release：

- 推送 `vX.Y.Z` 版本 tag（例如 `git tag v0.1.0 && git push origin v0.1.0`）：测试和构建成功后，自动创建同名 tag 的 **Pre-release**，附 `mihomo-tray.exe` 与 `SHA256SUMS.txt`。
- 在 Actions 页面手动运行 `CI` 工作流：从所选分支构建并创建 **Pre-release**，使用 `build-<版本>-run<运行号>` 标签；在已有版本 tag 上手动运行则使用该 tag。
- 自动发布一律先标记为 Pre-release，不直接设为 Latest；确认产物后再在 GitHub Release 页面手动提升为正式版。普通 `main` 推送和 PR 只运行测试与构建，不创建 Release。

## 设计取舍

- **不做**：订阅管理、流量统计、自动更新、多语言、托盘左键菜单、日志文件。功能越多越容易出错，这些交给 mihomo 面板或其它工具。
- **不嵌入 UAC manifest**：改为运行时检测并 `ShellExecute("runas")` 提权，取消提权时能给出明确提示；`manifest/` 仅作可选参考。
- **不常驻日志**：错误通过菜单消息呈现，调试用非 `windowsgui` 构建看控制台。

## 已知限制

- 仅支持 Windows（依赖 Win32 注册表、WinINET、进程快照与 systray）
- 所有注册表操作仅作用于当前用户（`HKCU`）
- 轮询间隔与 API 超时固定（5s / 2s）
- 与内核通信走 `127.0.0.1` HTTP
- 无代码签名，SmartScreen 可能提示

## License

MIT

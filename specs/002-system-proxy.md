# 002 · 系统代理

- 状态：v1.x 已批准基线（历史）；P2 接缝见 009/010/013 · 原优先级 P0 · 关联 B2 / B3 / B6
- **P2 接缝**：HKCU 写后 WinINET 刷新仍有效；D5/E 后“内核未运行”不再永久禁用全部路径（可见的开启系统代理先按需启中权限内核，见 009/010/012）；关闭系统代理始终是可独立完成的低延迟修复动作，不得等待内核锁或 UAC（013）。

## 行为规格

### 1. 开启

- 写 `HKCU\...\Internet Settings`：`ProxyEnable=1`，`ProxyServer=127.0.0.1:<mixed-port>`。
- `ProxyOverride` 仅在不存在或为空时写入（保留用户自定义），内容 = fake-ip-filter 转换结果 + `<local>`。
- 写完必须调用 `InternetSetOptionW`：`INTERNET_OPTION_SETTINGS_CHANGED(39)` 与 `INTERNET_OPTION_REFRESH(37)`，使已运行进程立即感知。

### 2. 关闭

- `ProxyEnable=0`，随后同样通知 WinINET。

### 3. 守卫

- 内核未运行（进程不存在）时，controller 拒绝开启系统代理，返回"无法开启系统代理：Mihomo 未运行"。
- 菜单项在内核未运行时置灰（由 005 的 `Refresh` 保证）。

### 4. Bypass 构建

- `BuildBypass(extra)`：过滤空串 → 追加 `<local>` → `;` 连接；不修改入参切片。
- `+.example.com` → `*.example.com`；`geosite:` / `rule-set:` 等含 `:` 的条目跳过。

## 验收标准

- [ ] `BuildBypass([]string{"*.a.com"})` == `"*.a.com;<local>"`，且入参未被修改
- [ ] 业务代码中所有 `ProxyEnable` 写入后都走同一通知函数
- [ ] 内核未运行时 `ToggleProxy` 返回错误且不写注册表
- [ ] 手工：开关后 1 秒内 Chrome 代理状态跟随变化，无需重启浏览器

## 测试约束

- 单测**不得**调用真实 `Enable/Disable`（会改用户系统），只测纯函数与守卫逻辑。

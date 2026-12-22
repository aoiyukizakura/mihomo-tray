# 003 · 配置加载

- 状态：v1.x 已批准基线（历史）；P2 接缝见 009/010/012/013 · 原优先级 P1 · 关联 B6
- **P2 接缝**：`Config.ControllerAddr` 继续供客户端使用规范化环回地址；[010](010-d-diagnostics-recovery.md) D5-2 要求额外只读保留**原始 `external-controller`**与安全 secret 存在标记，不能把原始值写回客户端或直接渲染。加载失败可继续默认配置；错误文本必须归一为固定受控目录，不把原始解析文本/回显密钥展示或复制。E 系的相对/环境变量路径在提权前固定，不使用另一账户的默认配置（012/013）。

## 行为规格

### 1. 路径解析

优先级：`--config` 参数 > 环境变量 `MIHOMO_CONFIG` > `%USERPROFILE%\.config\mihomo\config.yaml`。

### 2. Load 语义

`Load(path) (*Config, error)`：失败时返回 `Default()` 的非零配置 + 错误（调用方展示，程序继续以默认端口运行）。

### 3. 字段

| 字段 | 规则 |
|---|---|
| `mixed-port` | int/int64/float64/数字字符串；缺失时回退 `port`；仍缺失用 7890 |
| `external-controller` | 支持 `host:port`、`:port`、`0.0.0.0:port`；host 为空/通配时归一化为 `127.0.0.1`；端口非法用 9090 |
| `secret` | 顶层字符串，原样保存 |
| `dns.fake-ip-filter` | 列表 → 规范化 bypass 域名；跳过空串与 geo 类条目 |

## 验收标准

- [ ] 表驱动覆盖：缺失文件、坏 YAML、字符串端口、浮点端口、`port` 回退、`:9090`、`0.0.0.0:9090`、secret、fake-ip 转换
- [ ] `Config.ControllerAddr` 始终形如 `127.0.0.1:<port>`，不出现空 host
- [ ] 默认值：`MixedPort=7890`、`ControllerAddr=127.0.0.1:9090`

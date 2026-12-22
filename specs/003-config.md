# 003 · 配置加载

- 状态：已批准 · 优先级 P1 · 关联 B6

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

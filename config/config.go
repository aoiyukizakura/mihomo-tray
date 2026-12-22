package config

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// DefaultMixedPort 是 mihomo 混合端口的默认值。
	DefaultMixedPort = 7890
	// DefaultControllerPort 是 external-controller 的默认端口。
	DefaultControllerPort = 9090
	// DefaultControllerHost 是本机 API 的固定访问地址。
	DefaultControllerHost = "127.0.0.1"
	// EnvConfigPath 可用环境变量覆盖配置文件路径。
	EnvConfigPath = "MIHOMO_CONFIG"
)

// Config 是托盘程序需要的全部配置。
type Config struct {
	Path           string   // 实际读取的配置文件路径
	MixedPort      int      // 系统代理指向的端口
	ControllerAddr string   // 归一化后的 API 地址，形如 127.0.0.1:9090
	Secret         string   // external-controller 的 secret
	FakeIPFilter   []string // 规范化后的 bypass 域名
}

// Default 返回一份可直接使用的默认配置。
func Default() *Config {
	return &Config{
		MixedPort:      DefaultMixedPort,
		ControllerAddr: net.JoinHostPort(DefaultControllerHost, strconv.Itoa(DefaultControllerPort)),
	}
}

// DefaultPath 返回 mihomo 的默认配置文件路径。
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("无法获取用户目录: %w", err)
	}
	return filepath.Join(home, ".config", "mihomo", "config.yaml"), nil
}

// ResolvePath 按 --config > MIHOMO_CONFIG > 默认路径的顺序解析配置文件路径。
func ResolvePath(explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if env := os.Getenv(EnvConfigPath); env != "" {
		return env, nil
	}
	return DefaultPath()
}

// Load 读取并解析配置文件。
//
// 失败时返回默认配置与错误：托盘程序应当继续以默认端口运行，并把错误展示给用户。
func Load(path string) (*Config, error) {
	cfg := Default()
	cfg.Path = path

	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("无法读取配置文件 (%s): %w", path, err)
	}

	var raw map[string]interface{}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return cfg, fmt.Errorf("配置文件解析失败: %w", err)
	}

	if port, ok := intValue(raw["mixed-port"]); ok {
		cfg.MixedPort = port
	} else if port, ok := intValue(raw["port"]); ok {
		// 只配置了 HTTP 端口时，系统代理同样可以指向它。
		cfg.MixedPort = port
	}

	if addr, ok := raw["external-controller"].(string); ok && strings.TrimSpace(addr) != "" {
		cfg.ControllerAddr = normalizeController(addr)
	}

	if secret, ok := raw["secret"].(string); ok {
		cfg.Secret = secret
	}

	cfg.FakeIPFilter = parseFakeIPFilter(raw)
	return cfg, nil
}

// intValue 把 YAML 里可能出现的数字/数字字符串转成正整数。
func intValue(v interface{}) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, n > 0
	case int64:
		return int(n), n > 0
	case float64:
		return int(n), n > 0
	case string:
		if p, err := strconv.Atoi(strings.TrimSpace(n)); err == nil && p > 0 {
			return p, true
		}
	}
	return 0, false
}

// normalizeController 把 external-controller 归一化成 127.0.0.1:<port>。
//
// 支持 "host:port"、":port"、"0.0.0.0:port" 三种写法；host 为空或通配时统一
// 使用环回地址（API 只在本机使用）。
func normalizeController(addr string) string {
	addr = strings.TrimSpace(addr)
	addr = strings.TrimPrefix(addr, "http://")
	addr = strings.TrimPrefix(addr, "https://")

	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		// 可能只写了端口，或者只写了主机。
		if p, convErr := strconv.Atoi(addr); convErr == nil && p > 0 {
			host, portStr = "", addr
		} else {
			host, portStr = addr, ""
		}
	}

	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		port = DefaultControllerPort
	}
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = DefaultControllerHost
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

// parseFakeIPFilter 读取 dns.fake-ip-filter 并转换成 Windows 代理例外。
func parseFakeIPFilter(raw map[string]interface{}) []string {
	dns, ok := raw["dns"].(map[string]interface{})
	if !ok {
		return nil
	}
	list, ok := dns["fake-ip-filter"].([]interface{})
	if !ok {
		return nil
	}

	out := make([]string, 0, len(list))
	for _, entry := range list {
		s, ok := entry.(string)
		if !ok {
			continue
		}
		if domain := NormalizeBypassDomain(s); domain != "" {
			out = append(out, domain)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// NormalizeBypassDomain 把 mihomo 的域名规则转换成 Windows ProxyOverride 可用的形式。
//
//   - "+.example.com" -> "*.example.com"（mihomo 的通配前缀 + Windows 的通配）
//   - "geosite:cn" / "rule-set:xxx" 这类非域名条目返回空串（无法映射）
func NormalizeBypassDomain(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.Contains(s, ":") {
		return ""
	}
	s = strings.TrimPrefix(s, "+")
	if strings.HasPrefix(s, ".") {
		s = "*" + s
	}
	return s
}

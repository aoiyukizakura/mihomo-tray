package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写入临时配置失败: %v", err)
	}
	return path
}

func TestLoadParsesCommonFields(t *testing.T) {
	path := writeTempConfig(t, `
mixed-port: 7891
external-controller: 0.0.0.0:9091
secret: "s3cret"
dns:
  fake-ip-filter:
    - +.example.com
    - geosite:cn
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() 返回错误: %v", err)
	}
	if cfg.Path != path {
		t.Errorf("Path = %q, 期望 %q", cfg.Path, path)
	}
	if cfg.MixedPort != 7891 {
		t.Errorf("MixedPort = %d, 期望 7891", cfg.MixedPort)
	}
	if cfg.ControllerAddr != "127.0.0.1:9091" {
		t.Errorf("ControllerAddr = %q, 期望 127.0.0.1:9091", cfg.ControllerAddr)
	}
	if cfg.Secret != "s3cret" {
		t.Errorf("Secret = %q", cfg.Secret)
	}
	if len(cfg.FakeIPFilter) != 1 || cfg.FakeIPFilter[0] != "*.example.com" {
		t.Errorf("FakeIPFilter = %v, 期望 [*.example.com]", cfg.FakeIPFilter)
	}
}

func TestLoadFallsBackToDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err == nil {
		t.Fatal("配置文件不存在时期望返回错误")
	}
	if cfg.MixedPort != DefaultMixedPort {
		t.Errorf("MixedPort = %d, 期望 %d", cfg.MixedPort, DefaultMixedPort)
	}
	if cfg.ControllerAddr != "127.0.0.1:9090" {
		t.Errorf("ControllerAddr = %q", cfg.ControllerAddr)
	}
	if cfg.Path == "" {
		t.Error("Path 不应为空")
	}
}

func TestLoadHTTPPortFallback(t *testing.T) {
	cfg, err := Load(writeTempConfig(t, "port: 7892\n"))
	if err != nil {
		t.Fatalf("Load() 返回错误: %v", err)
	}
	if cfg.MixedPort != 7892 {
		t.Errorf("MixedPort = %d, 期望 7892", cfg.MixedPort)
	}
}

func TestNormalizeController(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1:9090":        "127.0.0.1:9090",
		":9095":                 "127.0.0.1:9095",
		"0.0.0.0:9091":          "127.0.0.1:9091",
		"http://127.0.0.1:9096": "127.0.0.1:9096",
		"9097":                  "127.0.0.1:9097",
	}
	for in, want := range cases {
		if got := normalizeController(in); got != want {
			t.Errorf("normalizeController(%q) = %q, 期望 %q", in, got, want)
		}
	}
}

func TestNormalizeBypassDomain(t *testing.T) {
	cases := map[string]string{
		"+.example.com": "*.example.com",
		".example.com":  "*.example.com",
		"example.com":   "example.com",
		"geosite:cn":    "",
		"rule-set:foo":  "",
		"":              "",
	}
	for in, want := range cases {
		if got := NormalizeBypassDomain(in); got != want {
			t.Errorf("NormalizeBypassDomain(%q) = %q, 期望 %q", in, got, want)
		}
	}
}

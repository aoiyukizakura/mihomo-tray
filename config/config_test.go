package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomo-tray/notice"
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
	cfg, failure := Load(path)
	if failure.Valid() {
		t.Fatalf("Load() 返回错误: %+v", failure)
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
	cfg, failure := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if failure.Code() != notice.ConfigMissing {
		t.Fatalf("failure = %+v", failure)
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
	cfg, failure := Load(writeTempConfig(t, "port: 7892\n"))
	if failure.Valid() {
		t.Fatalf("Load() 返回错误: %+v", failure)
	}
	if cfg.MixedPort != 7892 {
		t.Errorf("MixedPort = %d, 期望 7892", cfg.MixedPort)
	}
}

func TestLoadClassifiesYAMLErrorWithoutRawSecret(t *testing.T) {
	cfg, failure := Load(writeTempConfig(t, "secret: TOP-SECRET\nmixed-port: [\n"))
	if failure.Code() != notice.ConfigInvalidYAML || !strings.Contains(failure.Text(), "第") {
		t.Fatalf("failure = %+v text=%q", failure, failure.Text())
	}
	if strings.Contains(failure.Text(), "SECRET") {
		t.Fatalf("配置正文进入 Notice: %q", failure.Text())
	}
	if cfg.MixedPort != DefaultMixedPort {
		t.Fatalf("失败回退端口 = %d", cfg.MixedPort)
	}
}

func TestLoadUnreadable(t *testing.T) {
	// 目录不能作为普通文件读取；错误被归为不可读而非不存在。
	cfg, failure := Load(t.TempDir())
	if failure.Code() != notice.ConfigUnreadable {
		t.Fatalf("failure = %+v", failure)
	}
	if cfg.MixedPort != DefaultMixedPort || cfg.ControllerAddr != "127.0.0.1:9090" {
		t.Fatalf("默认回退 = %+v", cfg)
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

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomo-tray/notice"
	"mihomo-tray/state"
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

func TestLoadKeepsRawControllerOnlyForExposureClassification(t *testing.T) {
	cases := []struct {
		name       string
		controller string
		secret     string
		wantAddr   string
		wantClass  Exposure
		wantCode   state.WarningCode
		wantLevel  notice.Severity
	}{
		{"omitted", "", "", "127.0.0.1:9090", ExposureLoopback, "", ""},
		{"loopback", "127.0.0.1:9191", "SECRET-SENTINEL", "127.0.0.1:9191", ExposureLoopback, "", ""},
		{"loopback no secret", "localhost:9192", "", "127.0.0.1:9192", ExposureLoopback, "", ""},
		{"ipv6 loopback", "[::1]:9197", "", "[::1]:9197", ExposureLoopback, "", ""},
		{"ipv6 wildcard no secret", "[::]:9198", "", "127.0.0.1:9198", ExposureWildcard, state.WarningControllerExposedNoSecret, notice.SeverityError},
		{"ipv6 wildcard secret", "[::]:9199", "SECRET-SENTINEL", "127.0.0.1:9199", ExposureWildcard, state.WarningControllerExposed, notice.SeverityWarning},
		{"wildcard no secret", "0.0.0.0:9193", "", "127.0.0.1:9193", ExposureWildcard, state.WarningControllerExposedNoSecret, notice.SeverityError},
		{"remote no secret", "192.168.50.20:9194", "", "127.0.0.1:9194", ExposureRemote, state.WarningControllerExposedNoSecret, notice.SeverityError},
		{"wildcard secret", "0.0.0.0:9195", "SECRET-SENTINEL", "127.0.0.1:9195", ExposureWildcard, state.WarningControllerExposed, notice.SeverityWarning},
		{"remote secret", "192.168.50.20:9196", "SECRET-SENTINEL", "127.0.0.1:9196", ExposureRemote, state.WarningControllerExposed, notice.SeverityWarning},
		{"uncertain with secret", "RAW-HOST-SENTINEL:invalid", "SECRET-SENTINEL", "127.0.0.1:9090", ExposureUncertain, state.WarningControllerUncertain, notice.SeverityWarning},
		{"uncertain without secret", "user:pass@RAW-HOST-SENTINEL", "", "127.0.0.1:9090", ExposureUncertain, state.WarningControllerUncertain, notice.SeverityWarning},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			content := "mixed-port: 7890\n"
			if tc.controller != "" {
				content += "external-controller: \"" + tc.controller + "\"\n"
			}
			if tc.secret != "" {
				content += "secret: \"" + tc.secret + "\"\n"
			}
			cfg, failure := Load(writeTempConfig(t, content))
			if failure.Valid() {
				t.Fatalf("Load() 返回错误: %+v", failure)
			}
			if cfg.ControllerAddr != tc.wantAddr || cfg.ControllerExposure() != tc.wantClass {
				t.Fatalf("addr/exposure = (%q, %q), want (%q, %q)", cfg.ControllerAddr, cfg.ControllerExposure(), tc.wantAddr, tc.wantClass)
			}
			warnings := cfg.ControllerWarnings()
			if tc.wantCode == "" {
				if len(warnings) != 0 {
					t.Fatalf("warnings = %+v, want none", warnings)
				}
				return
			}
			if len(warnings) != 1 || warnings[0].Code != tc.wantCode || warnings[0].Severity != tc.wantLevel {
				t.Fatalf("warnings = %+v, want code=%q severity=%v", warnings, tc.wantCode, tc.wantLevel)
			}
			serialized := fmt.Sprintf("%+v", warnings)
			for _, forbidden := range []string{"RAW-HOST-SENTINEL", "SECRET-SENTINEL", "user:pass"} {
				if strings.Contains(serialized, forbidden) {
					t.Fatalf("原始值泄漏到告警: %q", serialized)
				}
			}
		})
	}
}

func TestDefaultConfigHasNoExposureWarning(t *testing.T) {
	cfg := Default()
	if cfg.ControllerExposure() != ExposureLoopback || len(cfg.ControllerWarnings()) != 0 {
		t.Fatalf("默认配置不应对外提示: exposure=%q warnings=%+v", cfg.ControllerExposure(), cfg.ControllerWarnings())
	}
	var nilConfig *Config
	if nilConfig.ControllerExposure() != ExposureLoopback || nilConfig.ControllerWarnings() != nil {
		t.Fatal("nil 配置应保守保持本机默认且无告警")
	}
}

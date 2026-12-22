package diagnostic

import (
	"runtime"
	"strings"
	"testing"

	"mihomo-tray/domain"
	"mihomo-tray/notice"
)

func TestFormatAllWhitelistedFieldsWithCRLF(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows 绝对路径示例只在 Windows 上断言")
	}
	report := NewReport("v1.2.3-test+abc")
	report.ConfigPath = `C:\Users\example\config.yaml\..\config.yaml`
	report.KernelPath = `C:\Apps\mihomo.exe`
	report.KernelPID = 4242
	report.KernelAdmin = domain.TriYes
	report.Mode = notice.ModeDirect
	report.SystemProxyOn = true
	report.TunOn = false
	report.AutoStartOn = true
	report.LastError = notice.New(notice.KernelStartTimeout)
	report.ConfigError = notice.New(notice.ConfigMissing)

	wantLines := []string{
		"Mihomo Tray 诊断信息",
		"程序版本：v1.2.3-test+abc",
		`配置文件：C:\Users\example\config.yaml`,
		`内核路径：C:\Apps\mihomo.exe`,
		"内核 PID：4242",
		"内核管理员：是",
		"当前模式：direct",
		"系统代理：开",
		"TUN：关",
		"开机自启：开",
		"上次问题：" + report.LastError.Text(),
		"配置读取错误：" + report.ConfigError.Text(),
	}
	want := strings.Join(wantLines, "\r\n")
	if got := Format(report); got != want {
		t.Fatalf("Format =\n%q\n期望\n%q", got, want)
	}
	lines := strings.Split(Format(report), "\r\n")
	if len(lines) != 12 {
		t.Fatalf("行数 = %d，期望 12", len(lines))
	}
	for i, line := range lines {
		if line == "" || strings.ContainsAny(line, "\r\n") {
			t.Fatalf("第 %d 行不是单行非空文本: %q", i+1, line)
		}
	}
}

func TestFormatUnknownDefaults(t *testing.T) {
	wantLines := []string{
		"Mihomo Tray 诊断信息",
		"程序版本：dev",
		"配置文件：未知",
		"内核路径：未知",
		"内核 PID：未知",
		"内核管理员：未知",
		"当前模式：unknown",
		"系统代理：关",
		"TUN：关",
		"开机自启：关",
		"上次问题：无",
		"配置读取错误：无",
	}
	if got, want := Format(NewReport("")), strings.Join(wantLines, "\r\n"); got != want {
		t.Fatalf("未知值格式 =\n%q\n期望\n%q", got, want)
	}
}

func TestFormatTriStateAndModeTables(t *testing.T) {
	adminCases := []struct {
		name string
		in   domain.TriState
		want string
	}{
		{"yes", domain.TriYes, "是"},
		{"no", domain.TriNo, "否"},
		{"unknown", domain.TriUnknown, "未知"},
		{"other", domain.TriState("yes\r\nsecret"), "未知"},
	}
	for _, tt := range adminCases {
		t.Run("admin/"+tt.name, func(t *testing.T) {
			if got := diagnosticAdmin(tt.in); got != tt.want {
				t.Fatalf("diagnosticAdmin(%q) = %q，期望 %q", tt.in, got, tt.want)
			}
		})
	}

	modeCases := []struct {
		name string
		in   notice.Mode
		want string
	}{
		{"rule", notice.ModeRule, "rule"},
		{"global", notice.ModeGlobal, "global"},
		{"direct", notice.ModeDirect, "direct"},
		{"unknown", notice.ModeUnknown, "unknown"},
		{"empty", "", "unknown"},
		{"injected", notice.Mode("direct\r\nsecret=foo"), "unknown"},
	}
	for _, tt := range modeCases {
		t.Run("mode/"+tt.name, func(t *testing.T) {
			if got := diagnosticMode(tt.in); got != tt.want {
				t.Fatalf("diagnosticMode(%q) = %q，期望 %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestFormatVersionAndPathAreRevalidated(t *testing.T) {
	versionCases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", "dev"},
		{"semver", "v0.1.0-rc1+build_7", "v0.1.0-rc1+build_7"},
		{"newline", "v1\r\nsecret=hunter2", "未知"},
		{"space", "v1 secret", "未知"},
		{"unicode", "版本1", "未知"},
		{"too_long", strings.Repeat("a", 129), "未知"},
	}
	for _, tt := range versionCases {
		t.Run("version/"+tt.name, func(t *testing.T) {
			if got := diagnosticVersion(tt.in); got != tt.want {
				t.Fatalf("diagnosticVersion(%q) = %q，期望 %q", tt.in, got, tt.want)
			}
		})
	}

	pathCases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", "未知"},
		{"relative", `relative\config.yaml`, "未知"},
		{"percent", `%USERPROFILE%\config.yaml`, "未知"},
		{"line_break", "C:\\Users\\example\\config.yaml\r\nsecret", "未知"},
		{"nul", "C:\\Users\\example\\config.yaml\x00secret", "未知"},
		{"delete", "C:\\Users\\example\\config.yaml\x7fsecret", "未知"},
	}
	for _, tt := range pathCases {
		t.Run("path/"+tt.name, func(t *testing.T) {
			if got := diagnosticPath(tt.in); got != tt.want {
				t.Fatalf("diagnosticPath(%q) = %q，期望 %q", tt.in, got, tt.want)
			}
		})
	}
	if runtime.GOOS == "windows" {
		if got, want := diagnosticPath(`C:\Users\example\config.yaml`), `C:\Users\example\config.yaml`; got != want {
			t.Fatalf("合法绝对路径 = %q，期望 %q", got, want)
		}
	}
}

func TestFormatDoesNotLeakAdversarialFieldValues(t *testing.T) {
	report := NewReport("v1\r\nsecret=TOPSECRET")
	report.ConfigPath = "relative/TOPSECRET\r\n"
	report.KernelPath = "C:\\secret\x00TOPSECRET"
	report.Mode = notice.Mode("rule\r\nsecret=TOPSECRET")
	report.KernelAdmin = domain.TriState("yes\nTOPSECRET")
	got := Format(report)
	if strings.Contains(got, "TOPSECRET") || strings.Contains(got, "secret=") {
		t.Fatalf("非法字段值进入诊断文本: %q", got)
	}
	if strings.Count(got, "\r\n") != 11 || strings.ContainsAny(strings.ReplaceAll(got, "\r\n", ""), "\r\n") {
		t.Fatalf("诊断文本换行不符合固定 12 行 CRLF 结构: %q", got)
	}
}

func TestFormatLastErrorAndConfigErrorIndependent(t *testing.T) {
	for _, tc := range []struct {
		name         string
		last, config notice.Notice
		wantLast     string
		wantConfig   string
	}{
		{"both", notice.New(notice.KernelStartTimeout), notice.New(notice.ConfigMissing), notice.New(notice.KernelStartTimeout).Text(), notice.New(notice.ConfigMissing).Text()},
		{"last_only", notice.New(notice.KernelStartTimeout), notice.Notice{}, notice.New(notice.KernelStartTimeout).Text(), "无"},
		{"config_only", notice.Notice{}, notice.New(notice.ConfigMissing), "无", notice.New(notice.ConfigMissing).Text()},
		{"neither", notice.Notice{}, notice.Notice{}, "无", "无"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := NewReport("dev")
			r.LastError = tc.last
			r.ConfigError = tc.config
			lines := strings.Split(Format(r), "\r\n")
			if got := strings.TrimPrefix(lines[10], "上次问题："); got != tc.wantLast {
				t.Fatalf("上次问题 = %q，期望 %q", got, tc.wantLast)
			}
			if got := strings.TrimPrefix(lines[11], "配置读取错误："); got != tc.wantConfig {
				t.Fatalf("配置读取错误 = %q，期望 %q", got, tc.wantConfig)
			}
		})
	}
}

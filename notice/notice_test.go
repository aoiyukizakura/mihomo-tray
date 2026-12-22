package notice

import (
	"strings"
	"testing"
)

func TestCatalogIsCompleteAndSelfDescribing(t *testing.T) {
	codes := AllCodes()
	if len(codes) != 47 {
		t.Fatalf("catalog has %d entries, want all 47 codes", len(codes))
	}
	seen := make(map[Code]bool, len(codes))
	warnings := map[Code]bool{
		ReloadResultUnknown: true, OpenConfigUnsupported: true,
		ElevationCancelled: true, ElevationUnavailable: true,
	}
	successes := map[Code]bool{
		ProxyEnabled: true, ProxyDisabled: true, ModeChanged: true, TunEnabled: true, TunDisabled: true,
		Reloaded: true, AutoStartEnabled: true, AutoStartDisabled: true, DiagnosticsCopied: true, KernelRestarted: true,
	}
	for _, code := range codes {
		if seen[code] {
			t.Errorf("duplicate code %q", code)
		}
		seen[code] = true
		n := New(code)
		if !n.Valid() || n.Code() != code {
			t.Errorf("code %q does not round-trip: %+v", code, n)
		}
		text := n.Text()
		if strings.TrimSpace(text) == "" {
			t.Errorf("code %q has no text", code)
		}
		wantSeverity := SeverityError
		if successes[code] {
			wantSeverity = SeveritySuccess
		} else if warnings[code] {
			wantSeverity = SeverityWarning
		}
		if n.Severity() != wantSeverity {
			t.Errorf("code %q severity = %q, want %q", code, n.Severity(), wantSeverity)
		}
	}
}

func TestUnknownCodeAndParametersCannotInjectText(t *testing.T) {
	raw := "<script>secret-token</script>"
	n := New(Code(raw))
	if n.Code() != InternalFailure || strings.Contains(n.Text(), raw) {
		t.Fatalf("unknown code leaked: %+v / %q", n, n.Text())
	}
	n = WithPort(ProxyEnabled, 70000)
	if got := n.Text(); got != "系统代理已开启" {
		t.Fatalf("out-of-range port entered text: %q", got)
	}
	n = WithPort(ProxyEnabled, 7890)
	if got := n.Text(); got != "系统代理已开启（端口 7890）" {
		t.Fatalf("valid port missing: %q", got)
	}
	n = WithStatus(APIServerError, 503)
	if got := n.Text(); got != "内核 API 返回服务器错误（状态码 503），请稍后重试。" {
		t.Fatalf("valid status missing: %q", got)
	}
	n = WithStatus(APIUnexpectedStatus, 42)
	if got := n.Text(); strings.Contains(got, "42") {
		t.Fatalf("invalid status entered text: %q", got)
	}
	n = WithPosition(ConfigInvalidYAML, 12, 3)
	if got := n.Text(); !strings.Contains(got, "第 12 行，第 3 列") {
		t.Fatalf("valid position missing: %q", got)
	}
	n = WithPosition(ConfigInvalidYAML, -1, 9)
	if got := n.Text(); strings.Contains(got, "-1") || strings.Contains(got, "9") {
		t.Fatalf("invalid position entered text: %q", got)
	}
	n = WithMode(ModeChanged, Mode(raw))
	if n.Mode() != ModeUnknown || strings.Contains(n.Text(), raw) {
		t.Fatalf("unknown mode leaked: %+v / %q", n, n.Text())
	}
	n = WithMode(ModeChanged, ModeGlobal)
	if n.Mode() != ModeGlobal || !strings.Contains(n.Text(), "global") {
		t.Fatalf("known mode missing: %+v / %q", n, n.Text())
	}
	if WithMode(ProxyEnabled, ModeGlobal).Mode() != ModeUnknown {
		t.Fatal("mode parameter must only apply to ModeChanged")
	}
	empty := Notice{}
	if empty.Valid() || empty.Text() != "" || empty.Severity() != "" || empty.Mode() != ModeUnknown {
		t.Fatalf("zero Notice is not empty: %+v", empty)
	}
	if New("").Valid() {
		t.Fatal("New(\"\") should be empty")
	}
}

func TestParseModeTrimsButRejectsUnknown(t *testing.T) {
	cases := map[string]Mode{" rule ": ModeRule, "GLOBAL": ModeUnknown, "direct": ModeDirect, "": ModeUnknown}
	for in, want := range cases {
		if got := ParseMode(in); got != want {
			t.Errorf("ParseMode(%q) = %q, want %q", in, got, want)
		}
	}
}

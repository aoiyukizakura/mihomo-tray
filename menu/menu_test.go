package menu

import (
	"strings"
	"testing"

	"mihomo-tray/state"
)

func TestBuildTooltip(t *testing.T) {
	got := buildTooltip(state.AppState{
		MihomoRunning: true,
		MihomoMode:    "rule",
		SystemProxy:   true,
		TunMode:       false,
	})
	for _, want := range []string{"运行中", "rule", "代理: 开", "TUN: 关"} {
		if !strings.Contains(got, want) {
			t.Errorf("tooltip %q 缺少 %q", got, want)
		}
	}
}

func TestBuildTooltipStopped(t *testing.T) {
	got := buildTooltip(state.AppState{})
	for _, want := range []string{"未运行", "代理: 关", "TUN: 关"} {
		if !strings.Contains(got, want) {
			t.Errorf("tooltip %q 缺少 %q", got, want)
		}
	}
}

func TestVersionLabel(t *testing.T) {
	if got := versionLabel("v99.8.7"); got != "mihomo-tray v99.8.7" {
		t.Fatalf("versionLabel = %q", got)
	}
	if got := versionLabel("dev"); got != "mihomo-tray dev" {
		t.Fatalf("local versionLabel = %q", got)
	}
}

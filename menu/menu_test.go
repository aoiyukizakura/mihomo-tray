package menu

import (
	"strings"
	"testing"

	"mihomo-tray/domain"
	"mihomo-tray/notice"
	"mihomo-tray/state"
)

func TestBuildTooltip(t *testing.T) {
	got := buildTooltip(state.ViewModel{Facts: state.Facts{
		Kernel:      domain.KernelObservation{API: domain.APIObservation{Health: domain.APIUsable}},
		Mode:        notice.ModeRule,
		SystemProxy: true,
		TunKnown:    true,
	}})
	for _, want := range []string{"运行中", "rule", "代理: 开", "TUN: 关"} {
		if !strings.Contains(got, want) {
			t.Errorf("tooltip %q 缺少 %q", got, want)
		}
	}
}

func TestBuildTooltipStopped(t *testing.T) {
	got := buildTooltip(state.ViewModel{})
	for _, want := range []string{"未运行", "代理: 关", "TUN: 未知"} {
		if !strings.Contains(got, want) {
			t.Errorf("tooltip %q 缺少 %q", got, want)
		}
	}
}

func TestTooltipDoesNotRenderUnknownTunAsOff(t *testing.T) {
	got := buildTooltip(state.ViewModel{Facts: state.Facts{
		Kernel:   domain.KernelObservation{API: domain.APIObservation{Health: domain.APIUsable}},
		TunKnown: false,
		TunOn:    false,
	}})
	if !strings.Contains(got, "TUN: 未知") || strings.Contains(got, "TUN: 关") {
		t.Fatalf("未知 TUN 被误报为关闭: %q", got)
	}
}

func TestTooltipShowsOperationWithoutClaimingReadiness(t *testing.T) {
	got := buildTooltip(state.ViewModel{Operation: domain.OpWaitingElevation})
	if !strings.Contains(got, "等待管理员授权") {
		t.Fatalf("tooltip = %q", got)
	}
	if strings.Contains(got, "运行中") {
		t.Fatalf("未知 API 不得显示运行中: %q", got)
	}
}

func TestMessageTitleKeepsSuccessIssueRiskAndWarning(t *testing.T) {
	got := messageTitle(state.ViewModel{
		Operation: domain.OpReloading,
		Success:   notice.WithPort(notice.ProxyEnabled, 7890),
		Issues:    []state.Issue{{Key: state.IssueReload, Notice: notice.New(notice.ReloadFailed)}},
		Risks:     []state.Risk{{Code: state.RiskProxyKernelDown}},
		ConfigWarnings: []state.ConfigWarning{
			{Code: state.WarningControllerExposedNoSecret},
		},
	})
	for _, want := range []string{"正在重载配置", "系统代理已开启（端口 7890）", "重载配置失败", "mihomo 未运行", "未设置 secret"} {
		if !strings.Contains(got, want) {
			t.Errorf("title %q 缺少 %q", got, want)
		}
	}
}

func TestMessageTitleShowsIncompleteExitOnce(t *testing.T) {
	got := messageTitle(state.ViewModel{
		Operation: domain.OpExitIncomplete,
		Risks:     []state.Risk{{Code: state.RiskExitIncomplete}},
	})
	if strings.Count(got, "退出清理未完成") != 1 {
		t.Fatalf("title = %q，退出清理未完成应只显示一次", got)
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

package menu

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomo-tray/config"
	"mihomo-tray/state"
)

func TestD1AdversarialConfigFailureNeverRendersRawInput(t *testing.T) {
	const rawSecret = "MENU-D1-TOP-SECRET-4e19"
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(rawSecret+": ["), 0o600); err != nil {
		t.Fatal(err)
	}
	_, failure := config.Load(path)
	if !failure.Valid() {
		t.Fatal("恶意 YAML 应产生配置失败")
	}
	view := state.ViewModel{
		LastError: failure,
		Issues:    []state.Issue{{Key: state.IssueConfig, Notice: failure}},
	}
	lines := renderLines(view)
	foundConfig := false
	for _, line := range lines {
		for _, text := range []string{line.text, line.tooltip} {
			if strings.Contains(text, rawSecret) {
				t.Fatalf("D1 菜单泄露了原始 YAML: %q", text)
			}
		}
		if line.kind == lineIssue && line.issueKey == state.IssueConfig {
			foundConfig = true
			if !strings.Contains(line.text, failure.Text()) {
				t.Fatalf("D1 配置行缺少受控错误: %q", line.text)
			}
		}
	}
	if !foundConfig {
		t.Fatalf("缺少独立配置错误行: %+v", lines)
	}
}

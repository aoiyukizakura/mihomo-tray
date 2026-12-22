package diagnostic

import (
	"path/filepath"
	"runtime"
	"testing"

	"mihomo-tray/domain"
	"mihomo-tray/notice"
)

func TestNewReportUsesOnlyNeutralDefaults(t *testing.T) {
	r := NewReport("")
	if r.AppVersion != "dev" || r.KernelAdmin != domain.TriUnknown {
		t.Fatalf("defaults = %+v", r)
	}
	if r.Mode != "" || r.LastError.Valid() || r.ConfigError.Valid() {
		t.Fatalf("unknown diagnostics must stay empty: %+v", r)
	}
	if NewReport("v1.2.3").AppVersion != "v1.2.3" {
		t.Fatal("explicit app version was lost")
	}
}

func TestLocalPathRequiresAbsoluteAndDoesNotExpandEnvironment(t *testing.T) {
	if got := LocalPath(""); got != "" {
		t.Fatalf("empty path = %q", got)
	}
	if got := LocalPath("relative/config.yaml"); got != "" {
		t.Fatalf("relative path accepted: %q", got)
	}
	if runtime.GOOS == "windows" {
		abs := `C:\Users\example\config.yaml`
		if got := LocalPath(abs + `\..\config.yaml`); got != abs {
			t.Fatalf("clean abs = %q", got)
		}
		if got := LocalPath(`%USERPROFILE%\config.yaml`); got != "" {
			t.Fatalf("environment path was accepted: %q", got)
		}
	} else {
		abs := "/home/example/config.yaml"
		if got := LocalPath(filepath.Join(abs, "..", "config.yaml")); got != abs {
			t.Fatalf("clean abs = %q", got)
		}
		if got := LocalPath("${HOME}/config.yaml"); got != "" {
			t.Fatalf("environment path was accepted: %q", got)
		}
	}
}

func TestReportCanCarryOnlyControlledNotices(t *testing.T) {
	r := NewReport("dev")
	r.LastError = notice.New(notice.KernelStartTimeout)
	r.ConfigError = notice.WithPosition(notice.ConfigInvalidYAML, 4, 2)
	if !r.LastError.Valid() || !r.ConfigError.Valid() {
		t.Fatal("valid notices missing")
	}
	if r.KernelPID != 0 || r.Mode != "" {
		t.Fatalf("zero values unexpectedly filled: %+v", r)
	}
}

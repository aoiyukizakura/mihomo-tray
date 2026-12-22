package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomo-tray/internal/versiongen"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("repository root %s: %v", root, err)
	}
	return root
}

func TestInjectedSentinelAndDefaultVersion(t *testing.T) {
	root := repoRoot(t)
	for _, tc := range []struct {
		name    string
		version string
	}{
		{"injected-sentinel", "v99.8.7"},
		{"default-dev", "dev"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "mihomo-tray.exe")
			if err := goBuild(root, tc.version, output, io.Discard); err != nil {
				t.Fatalf("go build with %q: %v", tc.version, err)
			}
			got, err := builtVersion(output)
			if err != nil {
				t.Fatal(err)
			}
			if want := tc.version + "\n"; got != want {
				t.Fatalf("--version stdout = %q, want exact %q", got, want)
			}
			size, err := artifactSize(output)
			if err != nil || !withinBudget(size) {
				t.Fatalf("artifact size %d, budget %d, err %v", size, maxArtifactBytes, err)
			}
		})
	}
}

func TestRunInjectsGeneratedVersionAndVerifiesArtifact(t *testing.T) {
	root := repoRoot(t)
	want, err := versiongen.Resolve(root, false)
	if err != nil {
		t.Fatalf("resolve repository version: %v", err)
	}
	output := filepath.Join(t.TempDir(), "mihomo-tray.exe")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-output", output}, root, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit=%d\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "version: "+want+"\n") {
		t.Fatalf("build log does not name generated version %q:\n%s", want, stdout.String())
	}
	if !strings.Contains(stdout.String(), "budget=8388608 bytes") {
		t.Fatalf("build log lacks byte budget:\n%s", stdout.String())
	}
	got, err := builtVersion(output)
	if err != nil || got != want+"\n" {
		t.Fatalf("artifact --version = %q, %v; want %q", got, err, want)
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatalf("artifact was not retained: %v", err)
	}
}

func TestRunRejectsNonRepositoryWithoutFallback(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "mihomo-tray.exe")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-release", "-output", output}, dir, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("run succeeded in non-repository")
	}
	if stdout.Len() != 0 {
		t.Fatalf("failed run printed a version:\n%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "not a git work tree") {
		t.Fatalf("missing fixed reason:\n%s", stderr.String())
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("failed run produced an artifact: %v", err)
	}
}

func TestArtifactBudgetBoundary(t *testing.T) {
	if !withinBudget(8388608) {
		t.Fatal("exactly 8 MiB must be accepted")
	}
	if withinBudget(8388609) {
		t.Fatal("one byte over 8 MiB must be rejected")
	}
	if withinBudget(-1) {
		t.Fatal("negative size must be rejected")
	}
}

func TestResolveOutputPathAlwaysAbsolute(t *testing.T) {
	got, err := resolveOutputPath(".", "mihomo-tray.exe")
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(got) {
		t.Fatalf("probe path %q is relative", got)
	}
	if filepath.Base(got) != "mihomo-tray.exe" {
		t.Fatalf("probe path %q lost output name", got)
	}
}

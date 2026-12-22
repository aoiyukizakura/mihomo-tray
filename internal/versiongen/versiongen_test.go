package versiongen

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runFixtureGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimRight(string(out), "\r\n")
}

func newFixtureRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runFixtureGit(t, dir, "init", "-q", "-b", "main")
	runFixtureGit(t, dir, "config", "user.name", "Version Fixture")
	runFixtureGit(t, dir, "config", "user.email", "fixture@example.invalid")
	runFixtureGit(t, dir, "config", "commit.gpgsign", "false")
	runFixtureGit(t, dir, "config", "tag.gpgsign", "false")
	runFixtureGit(t, dir, "config", "core.autocrlf", "false")
	commitFile(t, dir, "README.md", "fixture\n", "initial")
	return dir
}

func commitFile(t *testing.T, dir, name, content, message string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	runFixtureGit(t, dir, "add", "--", name)
	runFixtureGit(t, dir, "commit", "-q", "-m", message)
}

func headShort(t *testing.T, dir string) string {
	t.Helper()
	hash := runFixtureGit(t, dir, "rev-parse", "HEAD")
	if len(hash) < 12 {
		t.Fatalf("short HEAD %q", hash)
	}
	return hash[:12]
}

func TestTagExactlyAndAfterCommits(t *testing.T) {
	dir := newFixtureRepo(t)
	runFixtureGit(t, dir, "tag", "-a", "v1.2.3", "-m", "release")
	for _, release := range []bool{false, true} {
		got, err := Resolve(dir, release)
		if err != nil || got != "v1.2.3" {
			t.Fatalf("at tag release=%v: got %q, %v", release, got, err)
		}
	}

	commitFile(t, dir, "next.txt", "next\n", "next")
	want := "v1.2.3-1-g" + headShort(t, dir)
	for _, release := range []bool{false, true} {
		got, err := Resolve(dir, release)
		if err != nil || got != want {
			t.Fatalf("after tag release=%v: got %q, want %q, err %v", release, got, want, err)
		}
	}
}

func TestDirtyTrackedAndUntracked(t *testing.T) {
	for _, tc := range []struct {
		name  string
		dirty func(t *testing.T, dir string)
	}{
		{"tracked", func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("changed\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{"untracked", func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "new.go"), []byte("package fixture\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := newFixtureRepo(t)
			runFixtureGit(t, dir, "tag", "v0.9.0")
			tc.dirty(t, dir)
			want := "v0.9.0-dirty"
			got, err := Resolve(dir, false)
			if err != nil || got != want {
				t.Fatalf("local: got %q, %v; want %q", got, err, want)
			}
			if got, err := Resolve(dir, true); !errors.Is(err, ErrDirtyRelease) || got != "" {
				t.Fatalf("release: got %q, %v; want ErrDirtyRelease", got, err)
			}
		})
	}
}

func TestNoTagUsesCommitCountAndHash(t *testing.T) {
	dir := newFixtureRepo(t)
	commitFile(t, dir, "second.txt", "second\n", "second")
	want := "v0.0.0-2-g" + headShort(t, dir)
	for _, release := range []bool{false, true} {
		got, err := Resolve(dir, release)
		if err != nil || got != want {
			t.Fatalf("release=%v: got %q, want %q, err %v", release, got, want, err)
		}
	}
}

func TestUnrelatedTagsAreIgnored(t *testing.T) {
	dir := newFixtureRepo(t)
	runFixtureGit(t, dir, "tag", "release-candidate")
	runFixtureGit(t, dir, "tag", "vnot-a-version")
	got, err := Resolve(dir, true)
	want := "v0.0.0-1-g" + headShort(t, dir)
	if err != nil || got != want {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

func TestInvalidReachableTagFails(t *testing.T) {
	for _, tc := range []struct {
		name string
		tag  string
	}{
		{"two-part", "v1.2"},
		{"four-part", "v1.2.3.4"},
		{"oversized-segment", "v1234567.2.3"},
		{"shell-metacharacters", "v1.2.3;$(touch${IFS}PWNED)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := newFixtureRepo(t)
			runFixtureGit(t, dir, "tag", tc.tag)
			got, err := Resolve(dir, false)
			if !errors.Is(err, ErrInvalidTag) || got != "" {
				t.Fatalf("got %q, %v; want ErrInvalidTag", got, err)
			}
			if strings.Contains(err.Error(), tc.tag) {
				t.Fatalf("error leaks raw tag: %v", err)
			}
			if _, statErr := os.Stat(filepath.Join(dir, "PWNED")); !os.IsNotExist(statErr) {
				t.Fatalf("tag text was executed or created a file")
			}
		})
	}
}

func TestTagWhitelist(t *testing.T) {
	valid := []string{"v0.0.0", "v1.2.3", "v999999.999999.999999"}
	invalid := []string{
		"", "dev", "1.2.3", "V1.2.3", "v1.2", "v1.2.3.4", "v1.2.3-rc1",
		"v01x.2.3", "v1234567.1.1", "v1.2.3 ", " v1.2.3", "v1.2.3\n",
		`v1.2.3"`, `v1.2.3$(id)`, "v1.2.3`id`", "v1.2.3;id", "v１.2.3",
		"v1.2.3/" + strings.Repeat("9", 80),
	}
	for _, tag := range valid {
		if !ValidTag(tag) {
			t.Errorf("ValidTag(%q) = false", tag)
		}
	}
	for _, tag := range invalid {
		if ValidTag(tag) {
			t.Errorf("ValidTag(%q) = true", tag)
		}
	}
}

func TestValidateGeneratedVersion(t *testing.T) {
	valid := []string{"v99.8.7", "v0.0.0-12-gabcdef123456", "v1.2.3-4-gabcdef123456-dirty"}
	for _, version := range valid {
		if err := Validate(version, false); err != nil {
			t.Errorf("Validate(%q, local) = %v", version, err)
		}
	}
	for _, version := range []string{
		"dev", "v1.2", "v1.2.3-4-gABCDEF123456", "v1.2.3-4-gabc",
		"v1.2.3;id", "v1.2.3\n", "v1.2.3-dirty\n",
		"v9999999.1.1", "v1.2.3-" + strings.Repeat("9", 80),
	} {
		if err := Validate(version, false); err == nil {
			t.Errorf("Validate(%q, local) = nil", version)
		}
	}
	if err := Validate("v1.2.3-4-gabcdef123456-dirty", true); !errors.Is(err, ErrInvalidVersion) {
		t.Fatalf("dirty release validation: %v", err)
	}
	if err := Validate("v1.2.3", true); err != nil {
		t.Fatalf("clean release validation: %v", err)
	}
}

func TestNonRepositoryAndEmptyRepository(t *testing.T) {
	if got, err := Resolve(t.TempDir(), false); !errors.Is(err, ErrNotRepository) || got != "" {
		t.Fatalf("non-repository: got %q, %v", got, err)
	}

	dir := t.TempDir()
	runFixtureGit(t, dir, "init", "-q", "-b", "main")
	if got, err := Resolve(dir, false); !errors.Is(err, ErrEmptyRepository) || got != "" {
		t.Fatalf("empty repository: got %q, %v", got, err)
	}
}

func TestShallowRepositoryFailsForInjectedBuilds(t *testing.T) {
	source := newFixtureRepo(t)
	runFixtureGit(t, source, "tag", "v5.0.0")
	clone := filepath.Join(t.TempDir(), "clone")
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(source)}
	cmd := exec.Command("git", "clone", "--quiet", "--depth", "1", "--no-tags", u.String(), clone)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("shallow clone fixture: %v\n%s", err, out)
	}
	if shallow := runFixtureGit(t, clone, "rev-parse", "--is-shallow-repository"); shallow != "true" {
		t.Fatalf("fixture is not shallow: %q", shallow)
	}
	for _, release := range []bool{false, true} {
		got, err := Resolve(clone, release)
		if !errors.Is(err, ErrShallowRepository) || got != "" {
			t.Fatalf("release=%v: got %q, %v; want ErrShallowRepository", release, got, err)
		}
	}
}

func TestCommandFailureDoesNotBecomeDev(t *testing.T) {
	failing := func(string, ...string) (string, error) { return "", ErrGitCommand }
	got, err := resolve(t.TempDir(), false, failing)
	if !errors.Is(err, ErrNotRepository) || got != "" {
		t.Fatalf("initial command failure: got %q, %v", got, err)
	}

	commits := 0
	responses := map[string]string{
		"rev-parse --is-inside-work-tree":                "true",
		"rev-parse --is-shallow-repository":              "false",
		"rev-parse --verify HEAD^{commit}":               strings.Repeat("a", 40),
		"status --porcelain=v1 --untracked-files=normal": "",
		"tag --list --merged HEAD v[0-9]*":               "",
		"rev-list --count HEAD":                          "1",
	}
	serve := func(_ string, args ...string) (string, error) {
		key := strings.Join(args, " ")
		commits++
		if key == "rev-list --count HEAD" || key == "describe --tags --abbrev=0 --match v[0-9]*" {
			return "", ErrGitCommand
		}
		if value, ok := responses[key]; ok {
			return value, nil
		}
		return "", fmt.Errorf("unexpected fixture command %q", key)
	}
	got, err = resolve(t.TempDir(), false, serve)
	if !errors.Is(err, ErrGitCommand) || got != "" {
		t.Fatalf("critical command failure: got %q, %v; calls=%d", got, err, commits)
	}
}

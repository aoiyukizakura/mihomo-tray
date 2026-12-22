// Package versiongen derives a displayable version from Git metadata.
//
// It never returns the unvalidated output of a Git command. Errors describe
// fixed categories and do not include tag names or raw command output.
package versiongen

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// MaxLength is the maximum accepted version string length.
const MaxLength = 80

var (
	ErrNotRepository     = errors.New("version generation: not a git work tree")
	ErrEmptyRepository   = errors.New("version generation: repository has no commits")
	ErrShallowRepository = errors.New("version generation: shallow repository; fetch full history and tags")
	ErrGitCommand        = errors.New("version generation: git metadata is unavailable")
	ErrInvalidTag        = errors.New("version generation: reachable version tag is invalid")
	ErrInvalidVersion    = errors.New("version generation: generated version is invalid")
	ErrDirtyRelease      = errors.New("version generation: release requires a clean work tree")
)

var (
	semanticTagPattern = regexp.MustCompile(`^v[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)
	versionPattern     = regexp.MustCompile(`^v[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}(-[0-9]{1,6}-g[0-9a-f]{12})?(-dirty)?$`)
	countPattern       = regexp.MustCompile(`^[0-9]{1,6}$`)
	fullHashPattern    = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
)

type gitFunc func(dir string, args ...string) (string, error)

// Resolve derives a version from the repository at dir. A release never
// accepts a dirty work tree. Injected builds never accept a shallow clone.
func Resolve(dir string, release bool) (string, error) {
	return resolve(dir, release, runGit)
}

func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		return "", ErrGitCommand
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

func resolve(dir string, release bool, git gitFunc) (string, error) {
	if dir == "" {
		dir = "."
	}

	inside, err := git(dir, "rev-parse", "--is-inside-work-tree")
	if err != nil || inside != "true" {
		return "", ErrNotRepository
	}

	shallow, err := git(dir, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return "", ErrGitCommand
	}
	switch shallow {
	case "true":
		return "", ErrShallowRepository
	case "false":
	default:
		return "", ErrGitCommand
	}

	head, err := git(dir, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", ErrEmptyRepository
	}
	if !fullHashPattern.MatchString(head) {
		return "", ErrGitCommand
	}

	status, err := git(dir, "status", "--porcelain=v1", "--untracked-files=normal")
	if err != nil {
		return "", ErrGitCommand
	}
	dirty := status != ""
	if release && dirty {
		return "", ErrDirtyRelease
	}

	short := head[:12]
	var base string

	tag, err := git(dir, "describe", "--tags", "--abbrev=0", "--match", "v[0-9]*")
	if err != nil {
		// Only a real, complete repository with no reachable matching tag uses
		// the synthetic v0.0.0 base. Any other Git failure remains an error.
		reachable, listErr := git(dir, "tag", "--list", "--merged", "HEAD", "v[0-9]*")
		if listErr != nil {
			return "", ErrGitCommand
		}
		if reachable != "" {
			return "", ErrGitCommand
		}
		count, err := git(dir, "rev-list", "--count", "HEAD")
		if err != nil || !countPattern.MatchString(count) {
			return "", ErrGitCommand
		}
		base = fmt.Sprintf("v0.0.0-%s-g%s", count, short)
	} else {
		if !semanticTagPattern.MatchString(tag) {
			return "", ErrInvalidTag
		}
		count, err := git(dir, "rev-list", "--count", tag+"..HEAD")
		if err != nil || !countPattern.MatchString(count) {
			return "", ErrGitCommand
		}
		if count == "0" {
			base = tag
		} else {
			base = fmt.Sprintf("%s-%s-g%s", tag, count, short)
		}
	}

	result := base
	if dirty {
		result += "-dirty"
	}
	if err := Validate(result, release); err != nil {
		return "", err
	}
	return result, nil
}

// Validate checks the final ASCII form. Release builds reject dirty versions.
func Validate(version string, release bool) error {
	if len(version) > MaxLength || !versionPattern.MatchString(version) {
		return ErrInvalidVersion
	}
	if release && strings.HasSuffix(version, "-dirty") {
		return ErrInvalidVersion
	}
	return nil
}

// ValidTag reports whether tag is a strict vMAJOR.MINOR.PATCH version tag.
func ValidTag(tag string) bool {
	return semanticTagPattern.MatchString(tag)
}

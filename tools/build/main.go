// Command build is the single injected-build entry point used by the Makefile
// and CI. It derives the version, invokes the Go toolchain without a shell,
// then verifies the produced executable's --version output and size.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"mihomo-tray/internal/versiongen"
)

const maxArtifactBytes int64 = 8 * 1024 * 1024

var (
	errVersionMismatch = errors.New("built executable returned an unexpected version")
	errVersionCheck    = errors.New("built executable --version check failed")
)

func main() {
	os.Exit(run(os.Args[1:], ".", os.Stdout, os.Stderr))
}

func run(args []string, cwd string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(stderr)
	release := fs.Bool("release", false, "require a clean work tree and reject dirty versions")
	output := fs.String("output", "mihomo-tray.exe", "path of the executable to build")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "build: unexpected arguments")
		return 2
	}

	version, err := versiongen.Resolve(cwd, *release)
	if err != nil {
		fmt.Fprintf(stderr, "build: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "version: %s\n", version)

	outputPath, err := resolveOutputPath(cwd, *output)
	if err != nil {
		fmt.Fprintln(stderr, "build: output path is invalid")
		return 1
	}
	if err := goBuild(cwd, version, outputPath, stderr); err != nil {
		fmt.Fprintln(stderr, "build: go build failed")
		return 1
	}

	size, err := artifactSize(outputPath)
	if err != nil {
		fmt.Fprintln(stderr, "build: built executable is missing or unreadable")
		return 1
	}
	fmt.Fprintf(stdout, "artifact: %s size=%d bytes budget=%d bytes\n", filepath.Base(outputPath), size, maxArtifactBytes)

	got, err := builtVersion(outputPath)
	if err != nil {
		fmt.Fprintf(stderr, "build: built executable --version check failed: %v\n", err)
		return 1
	}
	if got != version+"\n" {
		fmt.Fprintln(stderr, errVersionMismatch.Error())
		return 1
	}
	if !withinBudget(size) {
		fmt.Fprintf(stderr, "build: artifact exceeds the %d-byte budget\n", maxArtifactBytes)
		return 1
	}

	fmt.Fprintf(stdout, "build: verified version %s\n", version)
	return 0
}

func resolveOutputPath(cwd, output string) (string, error) {
	if !filepath.IsAbs(output) {
		output = filepath.Join(cwd, output)
	}
	// The post-build probe needs an absolute path: Go refuses to execute a
	// bare relative program name under its ErrDot protection.
	return filepath.Abs(output)
}

func ldflagsFor(version string) string {
	return "-H windowsgui -s -w -X main.version=" + version
}

func goBuild(cwd, version, output string, stderr io.Writer) error {
	cmd := exec.Command("go", "build", "-ldflags", ldflagsFor(version), "-o", output, ".")
	cmd.Dir = cwd
	cmd.Stdout = stderr
	cmd.Stderr = stderr
	return cmd.Run()
}

func artifactSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, errors.New("artifact is not a regular file")
	}
	return info.Size(), nil
}

func withinBudget(size int64) bool {
	return size >= 0 && size <= maxArtifactBytes
}

func builtVersion(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%w: %v", errVersionCheck, err)
	}
	if ctx.Err() != nil {
		return "", errVersionCheck
	}
	return out.String(), nil
}

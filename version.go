package main

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// version is set at build time via -ldflags.
var version = "dev"

// computeVersion uses svu to calculate the next semantic version.
// It first checks for svu on PATH, then falls back to "go tool svu".
func computeVersion(bumpType string) (string, error) {
	logInfo("Computing next version (bump: %s)...", bumpType)

	// Try to get current version first
	current, err := runSVU("current")
	if err != nil {
		current = "v0.0.0"
	}
	logInfo("Current version: %s", current)

	// Compute next version
	next, err := runSVU(bumpType)
	if err != nil {
		return "", fmt.Errorf("computing next version: %w", err)
	}

	// Ensure v prefix
	if !strings.HasPrefix(next, "v") {
		next = "v" + next
	}

	logSuccess("Next version: %s", next)
	return next, nil
}

// getCurrentVersion returns the current version via svu, or "v0.0.0" on failure.
func getCurrentVersion() string {
	v, err := runSVU("current")
	if err != nil {
		return "v0.0.0"
	}
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	return v
}

// runSVU executes svu with the given subcommand. It tries the system-wide svu
// binary first, then falls back to "go tool svu".
func runSVU(subcmd string) (string, error) {
	// Attempt 1: svu on PATH
	if svuPath, err := exec.LookPath("svu"); err == nil {
		out, err := execCmd(svuPath, subcmd)
		if err == nil {
			return out, nil
		}
	}

	// Attempt 2: go tool svu
	goPath, err := exec.LookPath("go")
	if err == nil {
		out, err := execCmd(goPath, "tool", "svu", subcmd)
		if err == nil {
			return out, nil
		}
	}

	return "", errors.New(
		"svu not found. Install it globally:\n" +
			"  go install github.com/caarlos0/svu/v2@latest\n" +
			"or add it as a tool dependency in your go.mod:\n" +
			"  go get -tool github.com/caarlos0/svu/v2/cmd/svu@latest",
	)
}

// execCmd runs a command and returns its trimmed stdout.
func execCmd(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, stderr.String())
	}
	return strings.TrimSpace(stdout.String()), nil
}

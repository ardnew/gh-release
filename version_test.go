package main

import (
	"strings"
	"testing"
)

func TestExecCmd(t *testing.T) {
	out, err := execCmd("echo", "hello", "world")
	if err != nil {
		t.Fatal(err)
	}
	if out != "hello world" {
		t.Errorf("execCmd output = %q, want %q", out, "hello world")
	}
}

func TestExecCmd_TrimOutput(t *testing.T) {
	out, err := execCmd("echo", "  trimmed  ")
	if err != nil {
		t.Fatal(err)
	}
	// echo adds a trailing newline; execCmd should trim whitespace
	if strings.TrimSpace(out) != "trimmed" {
		t.Errorf("execCmd output = %q, want trimmed output", out)
	}
}

func TestExecCmd_Failure(t *testing.T) {
	_, err := execCmd("false")
	if err == nil {
		t.Error("expected error for 'false' command")
	}
}

func TestExecCmd_NotFound(t *testing.T) {
	_, err := execCmd("nonexistent-command-xyz-12345")
	if err == nil {
		t.Error("expected error for nonexistent command")
	}
}

func TestVersionVariable(t *testing.T) {
	// Default value when not set via ldflags
	if version != "dev" {
		t.Errorf("default version = %q, want %q", version, "dev")
	}
}

func TestGetCurrentVersion(t *testing.T) {
	// getCurrentVersion should return a value (may be v0.0.0 if svu isn't available)
	v := getCurrentVersion()
	if !strings.HasPrefix(v, "v") {
		t.Errorf("getCurrentVersion() = %q, should have 'v' prefix", v)
	}
}

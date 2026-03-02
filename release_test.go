package main

import (
	"os"
	"testing"
)

func TestResolveToken_GITHUB_TOKEN(t *testing.T) {
	// Save and restore
	origGH := os.Getenv("GITHUB_TOKEN")
	origGHT := os.Getenv("GH_TOKEN")
	defer func() {
		restoreEnv("GITHUB_TOKEN", origGH)
		restoreEnv("GH_TOKEN", origGHT)
	}()

	os.Setenv("GITHUB_TOKEN", "ghp_test123")
	os.Unsetenv("GH_TOKEN")

	token, err := resolveToken()
	if err != nil {
		t.Fatal(err)
	}
	if token != "ghp_test123" {
		t.Errorf("token = %q, want %q", token, "ghp_test123")
	}
}

func TestResolveToken_GH_TOKEN(t *testing.T) {
	origGH := os.Getenv("GITHUB_TOKEN")
	origGHT := os.Getenv("GH_TOKEN")
	defer func() {
		restoreEnv("GITHUB_TOKEN", origGH)
		restoreEnv("GH_TOKEN", origGHT)
	}()

	os.Unsetenv("GITHUB_TOKEN")
	os.Setenv("GH_TOKEN", "gho_fallback456")

	token, err := resolveToken()
	if err != nil {
		t.Fatal(err)
	}
	if token != "gho_fallback456" {
		t.Errorf("token = %q, want %q", token, "gho_fallback456")
	}
}

func TestResolveToken_Priority(t *testing.T) {
	origGH := os.Getenv("GITHUB_TOKEN")
	origGHT := os.Getenv("GH_TOKEN")
	defer func() {
		restoreEnv("GITHUB_TOKEN", origGH)
		restoreEnv("GH_TOKEN", origGHT)
	}()

	os.Setenv("GITHUB_TOKEN", "primary")
	os.Setenv("GH_TOKEN", "secondary")

	token, err := resolveToken()
	if err != nil {
		t.Fatal(err)
	}
	if token != "primary" {
		t.Errorf("token = %q, want %q (GITHUB_TOKEN should take priority)", token, "primary")
	}
}

func TestResolveToken_NotSet(t *testing.T) {
	origGH := os.Getenv("GITHUB_TOKEN")
	origGHT := os.Getenv("GH_TOKEN")
	defer func() {
		restoreEnv("GITHUB_TOKEN", origGH)
		restoreEnv("GH_TOKEN", origGHT)
	}()

	os.Unsetenv("GITHUB_TOKEN")
	os.Unsetenv("GH_TOKEN")

	_, err := resolveToken()
	if err == nil {
		t.Error("expected error when no token is set")
	}
}

func restoreEnv(key, val string) {
	if val != "" {
		os.Setenv(key, val)
	} else {
		os.Unsetenv(key)
	}
}

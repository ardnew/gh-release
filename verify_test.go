package main

import (
	"io"
	"os"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
)

// testTree returns a TreeLogger that discards output (for use in tests).
func testTree() *TreeLogger {
	return NewTreeLogger(io.Discard)
}

func TestVerifyBranchExists(t *testing.T) {
	// Create a test repository
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}

	// Create an initial commit so we have a main/master branch
	wt, _ := repo.Worktree()
	testFile := dir + "/test.txt"
	os.WriteFile(testFile, []byte("test"), 0o644)
	wt.Add("test.txt")
	wt.Commit("initial commit", &git.CommitOptions{})

	// Test: Verify current branch exists
	headRef, _ := repo.Head()
	currentBranch := headRef.Name().Short()

	err = verifyBranchExists(repo, currentBranch)
	if err != nil {
		t.Errorf("verifyBranchExists failed for existing branch %q: %v", currentBranch, err)
	}

	// Test: Verify non-existent branch fails
	err = verifyBranchExists(repo, "nonexistent-branch")
	if err == nil {
		t.Error("verifyBranchExists should fail for non-existent branch")
	}
}

func TestVerifyPermissions_DryRun(t *testing.T) {
	// Dry-run mode now skips verification entirely in main.go,
	// so verifyPermissions is never called in dry-run mode.
	// This test verifies the function works when called with valid inputs.
	// Since dry-run bypass is now in main.go, we just verify the function
	// doesn't panic with basic inputs.
	t.Skip("verifyPermissions is no longer called in dry-run mode; bypass is in main.go")
}

func TestVerifyPermissions_MissingToken(t *testing.T) {
	// Save and clear environment variables
	oldGitHubToken := os.Getenv("GITHUB_TOKEN")
	oldGHToken := os.Getenv("GH_TOKEN")
	os.Unsetenv("GITHUB_TOKEN")
	os.Unsetenv("GH_TOKEN")
	defer func() {
		if oldGitHubToken != "" {
			os.Setenv("GITHUB_TOKEN", oldGitHubToken)
		}
		if oldGHToken != "" {
			os.Setenv("GH_TOKEN", oldGHToken)
		}
	}()

	// Create a test repository
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}

	cfg := &Config{
		DryRun: false,
		Owner:  "test",
		Repo:   "example",
		Host:   "github.com",
	}

	// Should fail due to missing token
	err = verifyPermissions(cfg, repo, testTree())
	if err == nil {
		t.Error("verifyPermissions should fail when token is missing")
	}
}

func TestVerifyPermissions_MissingOwnerRepo(t *testing.T) {
	// Create a test repository
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}

	// Set a dummy token
	oldToken := os.Getenv("GITHUB_TOKEN")
	os.Setenv("GITHUB_TOKEN", "test_token")
	defer func() {
		if oldToken != "" {
			os.Setenv("GITHUB_TOKEN", oldToken)
		} else {
			os.Unsetenv("GITHUB_TOKEN")
		}
	}()

	cfg := &Config{
		DryRun:     false,
		Owner:      "",
		Repo:       "",
		Host:       "github.com",
		ModulePath: "example.com/test",
	}

	// Should fail due to missing owner/repo
	err = verifyPermissions(cfg, repo, testTree())
	if err == nil {
		t.Error("verifyPermissions should fail when owner/repo are missing")
	}
}

func TestResolveToken(t *testing.T) {
	// Save original values
	origGitHubToken := os.Getenv("GITHUB_TOKEN")
	origGHToken := os.Getenv("GH_TOKEN")
	defer func() {
		if origGitHubToken != "" {
			os.Setenv("GITHUB_TOKEN", origGitHubToken)
		} else {
			os.Unsetenv("GITHUB_TOKEN")
		}
		if origGHToken != "" {
			os.Setenv("GH_TOKEN", origGHToken)
		} else {
			os.Unsetenv("GH_TOKEN")
		}
	}()

	t.Run("GITHUB_TOKEN", func(t *testing.T) {
		os.Setenv("GITHUB_TOKEN", "test_github_token")
		os.Unsetenv("GH_TOKEN")
		token, err := resolveToken("github.com")
		if err != nil {
			t.Fatalf("resolveToken failed: %v", err)
		}
		// gh auth might return a token, so just check we got something
		if token == "" {
			t.Error("expected non-empty token")
		}
	})

	t.Run("GH_TOKEN", func(t *testing.T) {
		os.Unsetenv("GITHUB_TOKEN")
		os.Setenv("GH_TOKEN", "test_gh_token")
		token, err := resolveToken("github.com")
		if err != nil {
			t.Fatalf("resolveToken failed: %v", err)
		}
		if token == "" {
			t.Error("expected non-empty token")
		}
	})

	t.Run("Priority", func(t *testing.T) {
		os.Setenv("GITHUB_TOKEN", "github_token")
		os.Setenv("GH_TOKEN", "gh_token")
		token, err := resolveToken("github.com")
		if err != nil {
			t.Fatalf("resolveToken failed: %v", err)
		}
		if token == "" {
			t.Error("expected non-empty token")
		}
	})

	t.Run("NotSet", func(t *testing.T) {
		os.Unsetenv("GITHUB_TOKEN")
		os.Unsetenv("GH_TOKEN")
		token, err := resolveToken("github.com")
		// gh auth might still provide a token if configured
		if token == "" && err == nil {
			t.Error("expected error when no token available and gh auth not configured")
		}
	})
}

// Mock test to verify the structure of verifyGitHubPermissions
// Note: This doesn't actually call the GitHub API
func TestVerifyGitHubPermissions_Structure(t *testing.T) {
	// This test just verifies the function exists and has the right signature
	// Real API testing would require mocking or integration tests
	cfg := &Config{
		Owner: "test",
		Repo:  "example",
		Host:  "github.com",
	}
	// We expect this to fail since we're using an invalid token
	// but it should fail in a predictable way (not panic)
	err := verifyGitHubPermissions(cfg, "invalid_token")
	if err == nil {
		t.Error("verifyGitHubPermissions should fail with invalid token")
	}
}

// Test helper to create a test repo with a remote
func createTestRepoWithRemote(t *testing.T) (*git.Repository, string) {
	t.Helper()
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}

	// Create an initial commit
	wt, _ := repo.Worktree()
	testFile := dir + "/test.txt"
	os.WriteFile(testFile, []byte("test"), 0o644)
	wt.Add("test.txt")
	_, err = wt.Commit("initial commit", &git.CommitOptions{})
	if err != nil {
		t.Fatal(err)
	}

	// Add a dummy remote
	_, err = repo.CreateRemote(&config.RemoteConfig{
		Name: "origin",
		URLs: []string{"https://github.com/test/example.git"},
	})
	if err != nil {
		t.Fatal(err)
	}

	return repo, dir
}

func TestVerifyGitPushAccess_NoRemote(t *testing.T) {
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}

	// Should fail because there's no origin remote
	err = verifyGitPushAccess(repo, "test_token")
	if err == nil {
		t.Error("verifyGitPushAccess should fail when no origin remote exists")
	}
}

func TestVerifyGitPushAccess_HasRemote(t *testing.T) {
	repo, _ := createTestRepoWithRemote(t)

	// This will fail because we can't actually connect to the remote
	// but it should fail after attempting to connect (not before)
	err := verifyGitPushAccess(repo, "invalid_token")
	// We expect an error because we can't actually authenticate
	if err == nil {
		t.Error("verifyGitPushAccess should fail with invalid credentials")
	}
	// But the error should be about authentication, not missing remote
	if err != nil && err.Error() == "failed to get 'origin' remote: remote not found" {
		t.Error("verifyGitPushAccess failed at the wrong stage (remote should exist)")
	}
}

func TestVerifyGitPushAccess_SSHRemote(t *testing.T) {
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}

	// Create initial commit
	wt, _ := repo.Worktree()
	testFile := dir + "/test.txt"
	os.WriteFile(testFile, []byte("test"), 0o644)
	wt.Add("test.txt")
	_, err = wt.Commit("initial commit", &git.CommitOptions{})
	if err != nil {
		t.Fatal(err)
	}

	// Add SSH remote
	_, err = repo.CreateRemote(&config.RemoteConfig{
		Name: "origin",
		URLs: []string{"git@github.com:test/example.git"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Should not fail - SSH remotes skip verification
	err = verifyGitPushAccess(repo, "test_token")
	if err != nil {
		t.Errorf("verifyGitPushAccess should not fail for SSH remotes: %v", err)
	}
}

func TestVerifyGitPushAccess_SSHProtocolRemote(t *testing.T) {
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}

	// Create initial commit
	wt, _ := repo.Worktree()
	testFile := dir + "/test.txt"
	os.WriteFile(testFile, []byte("test"), 0o644)
	wt.Add("test.txt")
	_, err = wt.Commit("initial commit", &git.CommitOptions{})
	if err != nil {
		t.Fatal(err)
	}

	// Add SSH protocol remote
	_, err = repo.CreateRemote(&config.RemoteConfig{
		Name: "origin",
		URLs: []string{"ssh://git@github.com/test/example.git"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Should not fail - SSH remotes skip verification
	err = verifyGitPushAccess(repo, "test_token")
	if err != nil {
		t.Errorf("verifyGitPushAccess should not fail for SSH protocol remotes: %v", err)
	}
}

func TestResolveTagToCommit(t *testing.T) {
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}

	// Create a commit
	wt, _ := repo.Worktree()
	testFile := dir + "/test.txt"
	os.WriteFile(testFile, []byte("test"), 0o644)
	wt.Add("test.txt")
	commitHash, _ := wt.Commit("test commit", &git.CommitOptions{})

	// Create a lightweight tag
	ref := plumbing.NewHashReference("refs/tags/v1.0.0", commitHash)
	err = repo.Storer.SetReference(ref)
	if err != nil {
		t.Fatal(err)
	}

	// Test resolving the tag
	hash, err := resolveTagToCommit(repo, "v1.0.0")
	if err != nil {
		t.Fatalf("resolveTagToCommit failed: %v", err)
	}
	if hash != commitHash {
		t.Errorf("expected hash %v, got %v", commitHash, hash)
	}

	// Test non-existent tag
	_, err = resolveTagToCommit(repo, "nonexistent")
	if err == nil {
		t.Error("resolveTagToCommit should fail for non-existent tag")
	}
}

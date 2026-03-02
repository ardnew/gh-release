package main

import (
	"context"
	"fmt"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/google/go-github/v68/github"
	"golang.org/x/oauth2"
)

// verifyPermissions checks that all required permissions and authentication
// are in place before attempting any build, commit, tag, or release operations.
// This ensures we fail fast if there are permission issues.
func verifyPermissions(cfg *Config, repo *git.Repository) error {
	logInfo("Verifying permissions and authentication...")

	// Skip GitHub verification in dry-run mode (changes preview)
	if cfg.DryRun {
		logSuccess("Skipping permission checks (dry-run mode)")
		return nil
	}

	// 1. Verify GitHub token exists
	token, err := resolveToken()
	if err != nil {
		return fmt.Errorf("GitHub authentication failed: %w", err)
	}

	// 2. Verify GitHub owner/repo are set
	if cfg.Owner == "" || cfg.Repo == "" {
		return fmt.Errorf("cannot determine GitHub owner/repo from module path %q (expected github.com/<owner>/<repo>)", cfg.ModulePath)
	}

	// 3. Verify GitHub API access and repository permissions
	if err := verifyGitHubPermissions(cfg, token); err != nil {
		return fmt.Errorf("GitHub API verification failed: %w", err)
	}

	// 4. Verify git remote access (push permissions)
	if err := verifyGitPushAccess(repo, token); err != nil {
		return fmt.Errorf("git remote access verification failed: %w", err)
	}

	logSuccess("All permissions verified successfully")
	return nil
}

// verifyGitHubPermissions checks that the token has the required GitHub API permissions.
func verifyGitHubPermissions(cfg *Config, token string) error {
	ctx := context.Background()
	ts := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
	tc := oauth2.NewClient(ctx, ts)
	client := github.NewClient(tc)

	// Check 1: Verify we can access the repository
	logInfo("Checking GitHub repository access...")
	repo, resp, err := client.Repositories.Get(ctx, cfg.Owner, cfg.Repo)
	if err != nil {
		if resp != nil && resp.StatusCode == 404 {
			return fmt.Errorf("repository %s/%s not found or token lacks access", cfg.Owner, cfg.Repo)
		}
		return fmt.Errorf("failed to access repository: %w", err)
	}
	logSuccess("Repository access: OK (%s)", repo.GetFullName())

	// Check 2: Verify repository permissions - need push access
	perms := repo.GetPermissions()
	if !perms["push"] && !perms["admin"] {
		return fmt.Errorf("token lacks push permission for %s/%s (required for creating releases)", cfg.Owner, cfg.Repo)
	}
	logSuccess("Repository permissions: OK (push: %v, admin: %v)", perms["push"], perms["admin"])

	// Check 3: Verify we can list releases (tests contents:write scope)
	logInfo("Checking GitHub API release permissions...")
	_, resp, err = client.Repositories.ListReleases(ctx, cfg.Owner, cfg.Repo, &github.ListOptions{PerPage: 1})
	if err != nil {
		if resp != nil && (resp.StatusCode == 403 || resp.StatusCode == 401) {
			return fmt.Errorf("token lacks permission to access releases (needs 'repo' or 'contents:write' scope)")
		}
		return fmt.Errorf("failed to check release permissions: %w", err)
	}
	logSuccess("Release API permissions: OK")

	// Check 4: Check OAuth scopes if available
	if resp != nil && resp.Header != nil {
		scopes := resp.Header.Get("X-OAuth-Scopes")
		if scopes != "" {
			logInfo("OAuth scopes: %s", scopes)
		}
	}

	return nil
}

// verifyGitPushAccess verifies that we can authenticate and access the git remote.
func verifyGitPushAccess(repo *git.Repository, token string) error {
	logInfo("Checking git remote access...")

	// Get the remote
	remote, err := repo.Remote("origin")
	if err != nil {
		return fmt.Errorf("failed to get 'origin' remote: %w", err)
	}

	remoteConfig := remote.Config()
	if len(remoteConfig.URLs) == 0 {
		return fmt.Errorf("origin remote has no URLs configured")
	}

	logInfo("Remote URL: %s", remoteConfig.URLs[0])

	// Create auth
	auth := &http.BasicAuth{
		Username: "x-access-token",
		Password: token,
	}

	// List remote references to verify we can authenticate
	// This is a lightweight operation that tests authentication without making changes
	refs, err := remote.List(&git.ListOptions{
		Auth: auth,
	})
	if err != nil {
		if err == transport.ErrAuthenticationRequired {
			return fmt.Errorf("authentication failed: token may be invalid or expired")
		}
		if err == transport.ErrAuthorizationFailed {
			return fmt.Errorf("authorization failed: token may lack push access to the repository")
		}
		return fmt.Errorf("failed to access remote: %w", err)
	}

	// Verify we can see references (indicates successful authentication)
	if len(refs) == 0 {
		logWarn("No references found on remote (empty repository?)")
	} else {
		logSuccess("Git remote access: OK (%d refs found)", len(refs))
	}

	// Check if the remote is configured for fetch/push
	if len(remoteConfig.Fetch) == 0 {
		logWarn("Remote 'origin' has no fetch refspecs configured")
	}

	return nil
}

// verifyBranchExists checks if the specified branch exists locally.
func verifyBranchExists(repo *git.Repository, branch string) error {
	// Check local branch
	branchRefName := plumbing.NewBranchReferenceName(branch)
	_, err := repo.Reference(branchRefName, true)
	if err != nil {
		return fmt.Errorf("branch %q not found locally: %w", branch, err)
	}

	return nil
}

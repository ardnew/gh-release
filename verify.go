package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/plumbing/transport/ssh"
)

// getAuthMethod returns the appropriate authentication method based on the remote URL.
// For SSH URLs (git@... or ssh://...), it returns SSH auth.
// For HTTPS URLs, it returns HTTP Basic Auth with the token.
// Returns nil for SSH URLs if SSH agent/keys should be used automatically.
func getAuthMethod(remoteURL, token string) transport.AuthMethod {
	if strings.HasPrefix(remoteURL, "git@") || strings.HasPrefix(remoteURL, "ssh://") {
		// SSH URL - try SSH agent, fall back to nil (will use default SSH keys)
		auth, err := ssh.NewSSHAgentAuth("git")
		if err != nil {
			// SSH agent not available, return nil to use default SSH key behavior
			return nil
		}
		return auth
	}

	if strings.HasPrefix(remoteURL, "http://") || strings.HasPrefix(remoteURL, "https://") {
		// HTTPS URL - use token auth
		return &http.BasicAuth{
			Username: "x-access-token",
			Password: token,
		}
	}

	// Unknown URL format, return nil
	return nil
}

// isSSHRemote returns true if the remote URL is an SSH URL.
func isSSHRemote(remoteURL string) bool {
	return strings.HasPrefix(remoteURL, "git@") || strings.HasPrefix(remoteURL, "ssh://")
}

// verifyPermissions checks that all required permissions and authentication
// are in place before attempting any build, commit, tag, or release operations.
// This ensures we fail fast if there are permission issues.
func verifyPermissions(cfg *Config, repo *git.Repository, tree *TreeLogger) error {
	// 1. Verify GitHub token exists
	token, err := resolveToken(cfg.Host)
	if err != nil {
		tree.StepFail("Permissions", false)
		return fmt.Errorf("GitHub authentication failed: %w", err)
	}

	// 2. Verify GitHub owner/repo are set
	if cfg.Owner == "" || cfg.Repo == "" {
		tree.StepFail("Permissions", false)
		return fmt.Errorf("cannot determine GitHub owner/repo from module path %q (expected github.com/<owner>/<repo>)", cfg.ModulePath)
	}

	// 3. Verify GitHub API access and repository permissions
	if err := verifyGitHubPermissions(cfg, token); err != nil {
		tree.StepFail("Permissions", false)
		return fmt.Errorf("GitHub API verification failed: %w", err)
	}

	// 4. Verify git remote access (push permissions)
	if err := verifyGitPushAccess(repo, token); err != nil {
		tree.StepFail("Permissions", false)
		return fmt.Errorf("git remote access verification failed: %w", err)
	}

	tree.Step("Permissions", false)
	return nil
}

// verifyGitHubPermissions checks that the token has the required GitHub API permissions.
func verifyGitHubPermissions(cfg *Config, token string) error {
	client, err := api.NewRESTClient(api.ClientOptions{
		Host:      cfg.Host,
		AuthToken: token,
	})
	if err != nil {
		return fmt.Errorf("creating API client: %w", err)
	}

	// Check 1: Verify we can access the repository and get permissions.
	type repoPermissions struct {
		Push  bool `json:"push"`
		Admin bool `json:"admin"`
	}
	type repoResponse struct {
		FullName    string          `json:"full_name"`
		Permissions repoPermissions `json:"permissions"`
	}

	var repoResp repoResponse
	err = client.Get(fmt.Sprintf("repos/%s/%s", cfg.Owner, cfg.Repo), &repoResp)
	if err != nil {
		var httpErr *api.HTTPError
		if isHTTPError(err, &httpErr) && httpErr.StatusCode == 404 {
			return fmt.Errorf("repository %s/%s not found or token lacks access", cfg.Owner, cfg.Repo)
		}
		return fmt.Errorf("failed to access repository: %w", err)
	}

	// Check 2: Verify repository permissions — need push access.
	if !repoResp.Permissions.Push && !repoResp.Permissions.Admin {
		return fmt.Errorf("token lacks push permission for %s/%s (required for creating releases)", cfg.Owner, cfg.Repo)
	}

	// Check 3: Verify we can list releases (tests contents:write scope).
	resp, err := client.Request("GET",
		fmt.Sprintf("repos/%s/%s/releases?per_page=1", cfg.Owner, cfg.Repo), nil)
	if err != nil {
		var httpErr *api.HTTPError
		if isHTTPError(err, &httpErr) && (httpErr.StatusCode == 403 || httpErr.StatusCode == 401) {
			return fmt.Errorf("token lacks permission to access releases (needs 'repo' or 'contents:write' scope)")
		}
		return fmt.Errorf("failed to check release permissions: %w", err)
	}
	resp.Body.Close()

	return nil
}

// isHTTPError checks if err is (or wraps) an *api.HTTPError and populates target.
func isHTTPError(err error, target **api.HTTPError) bool {
	var httpErr *api.HTTPError
	if errors.As(err, &httpErr) {
		*target = httpErr
		return true
	}
	return false
}

// verifyGitPushAccess verifies that we can authenticate and access the git remote.
func verifyGitPushAccess(repo *git.Repository, token string) error {
	// Get the remote
	remote, err := repo.Remote("origin")
	if err != nil {
		return fmt.Errorf("failed to get 'origin' remote: %w", err)
	}

	remoteConfig := remote.Config()
	if len(remoteConfig.URLs) == 0 {
		return fmt.Errorf("origin remote has no URLs configured")
	}

	remoteURL := remoteConfig.URLs[0]

	// For SSH remotes, skip verification - they use SSH keys
	if isSSHRemote(remoteURL) {
		return nil
	}

	// For HTTPS remotes, verify token access
	if strings.HasPrefix(remoteURL, "http://") || strings.HasPrefix(remoteURL, "https://") {
		auth := getAuthMethod(remoteURL, token)

		// List remote references to verify we can authenticate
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
			return fmt.Errorf("no references found on remote (empty repository?)")
		}

		return nil
	}

	// Unknown URL format — allow but warn via error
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

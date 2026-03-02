package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/cli/go-gh/v2/pkg/auth"
)

// resolveToken returns the GitHub API token for the given host using gh's auth
// library. auth.TokenForHost already checks GH_TOKEN → GITHUB_TOKEN → config
// file → gh auth token --secure-storage, so no manual env var fallbacks are
// needed.
func resolveToken(host string) (string, error) {
	token, _ := auth.TokenForHost(host)
	if token != "" {
		return token, nil
	}

	return "", fmt.Errorf(
		"GitHub token not found for host %s. Please authenticate using one of:\n"+
			"  1. gh auth login (recommended)\n"+
			"  2. Set GH_TOKEN environment variable\n"+
			"  3. Set GITHUB_TOKEN environment variable\n"+
			"Create a token at https://%s/settings/tokens", host, host)
}

// createGitHubRelease creates a GitHub release and uploads all archive assets.
func createGitHubRelease(cfg *Config, ver, releaseNotes string, archives []string, tree *TreeLogger) error {
	if cfg.Owner == "" || cfg.Repo == "" {
		return fmt.Errorf("cannot determine GitHub owner/repo from module path %q (expected github.com/<owner>/<repo>)", cfg.ModulePath)
	}

	token, err := resolveToken(cfg.Host)
	if err != nil {
		return err
	}

	// Create REST client for release creation.
	restClient, err := api.NewRESTClient(api.ClientOptions{
		Host:      cfg.Host,
		AuthToken: token,
	})
	if err != nil {
		return fmt.Errorf("creating API client: %w", err)
	}

	isPrerelease := strings.Contains(ver, "-")

	type createReleaseRequest struct {
		TagName    string `json:"tag_name"`
		Name       string `json:"name"`
		Body       string `json:"body"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}

	type createReleaseResponse struct {
		ID        int    `json:"id"`
		HTMLURL   string `json:"html_url"`
		UploadURL string `json:"upload_url"`
	}

	reqBody, err := jsonMarshal(createReleaseRequest{
		TagName:    ver,
		Name:       ver,
		Body:       releaseNotes,
		Draft:      false,
		Prerelease: isPrerelease,
	})
	if err != nil {
		return fmt.Errorf("marshaling release request: %w", err)
	}

	var release createReleaseResponse
	err = restClient.Post(
		fmt.Sprintf("repos/%s/%s/releases", cfg.Owner, cfg.Repo),
		reqBody,
		&release,
	)
	if err != nil {
		tree.StepFail("Created", false)
		return fmt.Errorf("creating release: %w", err)
	}
	tree.Step("Created", false)

	// Use raw HTTP client for asset uploads (need custom Content-Type).
	httpClient, err := api.NewHTTPClient(api.ClientOptions{
		Host:      cfg.Host,
		AuthToken: token,
	})
	if err != nil {
		return fmt.Errorf("creating upload client: %w", err)
	}

	// The upload_url is a URI template like:
	//   https://uploads.github.com/repos/owner/repo/releases/123/assets{?name,label}
	// Strip the template suffix and use query params directly.
	uploadBase := strings.SplitN(release.UploadURL, "{", 2)[0]

	for _, archivePath := range archives {
		name := filepath.Base(archivePath)

		f, err := os.Open(archivePath)
		if err != nil {
			return fmt.Errorf("opening %s: %w", name, err)
		}

		fi, err := f.Stat()
		if err != nil {
			f.Close()
			return fmt.Errorf("stat %s: %w", name, err)
		}

		var mediaType string
		switch {
		case strings.HasSuffix(name, ".tar.gz"):
			mediaType = "application/gzip"
		case strings.HasSuffix(name, ".zip"):
			mediaType = "application/zip"
		default:
			mediaType = "application/octet-stream"
		}

		uploadURL := uploadBase + "?name=" + name
		req, err := newHTTPRequest("POST", uploadURL, f)
		if err != nil {
			f.Close()
			return fmt.Errorf("creating upload request for %s: %w", name, err)
		}
		req.ContentLength = fi.Size()
		req.Header.Set("Content-Type", mediaType)

		resp, err := httpClient.Do(req)
		f.Close()
		if err != nil {
			tree.StepFail(name, false)
			return fmt.Errorf("uploading %s: %w", name, err)
		}
		resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			tree.StepFail(name, false)
			return fmt.Errorf("uploading %s: HTTP %d", name, resp.StatusCode)
		}
		tree.Step(name, false)
	}

	releaseURL := fmt.Sprintf("https://%s/%s/%s/releases/tag/%s", cfg.Host, cfg.Owner, cfg.Repo, ver)
	tree.StepText(releaseURL, true)

	return nil
}

// jsonMarshal marshals v to JSON and returns a bytes.Reader suitable for use
// as an io.Reader body argument.
func jsonMarshal(v any) (io.Reader, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}

// newHTTPRequest creates a new http.Request. This is a thin wrapper to keep
// the net/http import in a single file.
func newHTTPRequest(method, url string, body io.Reader) (*http.Request, error) {
	return http.NewRequest(method, url, body)
}

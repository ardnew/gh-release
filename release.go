package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/go-github/v68/github"
	"golang.org/x/oauth2"
)

// resolveToken returns the GitHub API token from the environment.
// It checks GITHUB_TOKEN first, then GH_TOKEN.
func resolveToken() (string, error) {
	if t := os.Getenv("GITHUB_TOKEN"); t != "" {
		return t, nil
	}
	if t := os.Getenv("GH_TOKEN"); t != "" {
		return t, nil
	}
	return "", fmt.Errorf(
		"GitHub token not found. Set GITHUB_TOKEN or GH_TOKEN environment variable.\n" +
			"Create one at https://github.com/settings/tokens")
}

// createGitHubRelease creates a GitHub release and uploads all archive assets.
func createGitHubRelease(cfg *Config, ver, releaseNotes string, archives []string) error {
	logInfo("Creating GitHub release %s...", ver)

	if cfg.Owner == "" || cfg.Repo == "" {
		return fmt.Errorf("cannot determine GitHub owner/repo from module path %q (expected github.com/<owner>/<repo>)", cfg.ModulePath)
	}

	token, err := resolveToken()
	if err != nil {
		return err
	}

	ctx := context.Background()
	ts := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
	tc := oauth2.NewClient(ctx, ts)
	client := github.NewClient(tc)

	isPrerelease := strings.Contains(ver, "-")

	release, _, err := client.Repositories.CreateRelease(ctx, cfg.Owner, cfg.Repo,
		&github.RepositoryRelease{
			TagName:    github.Ptr(ver),
			Name:       github.Ptr(ver),
			Body:       github.Ptr(releaseNotes),
			Draft:      github.Ptr(false),
			Prerelease: github.Ptr(isPrerelease),
		},
	)
	if err != nil {
		return fmt.Errorf("creating release: %w", err)
	}

	logInfo("Uploading %d distribution packages...", len(archives))

	for _, archivePath := range archives {
		name := filepath.Base(archivePath)
		logInfo("Uploading %s...", name)

		f, err := os.Open(archivePath)
		if err != nil {
			return fmt.Errorf("opening %s: %w", name, err)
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

		_, _, err = client.Repositories.UploadReleaseAsset(
			ctx, cfg.Owner, cfg.Repo, release.GetID(),
			&github.UploadOptions{
				Name:      name,
				MediaType: mediaType,
			},
			f,
		)
		f.Close()
		if err != nil {
			return fmt.Errorf("uploading %s: %w", name, err)
		}
		logSuccess("Uploaded %s", name)
	}

	releaseURL := release.GetHTMLURL()
	logSuccess("GitHub release created: %s", ver)
	logInfo("View release at: %s", releaseURL)

	return nil
}

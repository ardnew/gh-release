// gh-release automates semantic-versioned releases for Go projects.
//
// It computes the next version (via svu), generates changelog entries from git
// commits, cross-compiles for multiple platforms, creates distribution archives,
// and publishes a GitHub release — all from a single command.
//
// Install as a go tool in any Go project:
//
//	go get -tool github.com/ardnew/gh-release@latest
//
// Then invoke with:
//
//	go tool gh-release [flags] [major|minor|patch|prerelease|version <version-number>|changes]
package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/go-git/go-git/v5"
)

func main() {
	cfg := parseFlags()

	// Resolve working directory to absolute path
	absDir, err := filepath.Abs(cfg.Dir)
	if err != nil {
		die("Resolving directory: %v", err)
	}
	cfg.Dir = absDir

	// Parse go.mod for project metadata
	if err := parseGoMod(cfg); err != nil {
		die("Reading project metadata: %v", err)
	}

	// Resolve extra files to include in archives
	if err := resolveExtraFiles(cfg); err != nil {
		die("Resolving extra files: %v", err)
	}

	// Open git repository
	repo, err := openRepo(cfg.Dir)
	if err != nil {
		die("Opening repository: %v", err)
	}

	// Verify permissions and authentication before doing any work
	// This checks GitHub API access, git remote access, and required permissions
	// Skipped in dry-run mode since no modifications will be made
	if err := verifyPermissions(cfg, repo); err != nil {
		die("Permission verification failed: %v", err)
	}

	// Dry-run mode: preview changelog and exit
	if cfg.DryRun {
		previewChanges(cfg, repo)
		return
	}

	fmt.Println()
	logInfo("=== %s Release ===", cfg.ProjectName)
	fmt.Println()

	// 1. Check workspace is clean
	if err := checkWorkspace(repo); err != nil {
		die("%v", err)
	}

	// 2. Compute next version via svu (or use explicit version)
	var nextVersion string
	if cfg.ExplicitVersion != "" {
		nextVersion = cfg.ExplicitVersion
		logInfo("Using explicit version: %s", nextVersion)
	} else {
		var err error
		nextVersion, err = computeVersion(cfg.BumpType)
		if err != nil {
			die("%v", err)
		}
	}

	// 3. Verify tag doesn't exist
	if err := checkTagExists(repo, nextVersion); err != nil {
		die("%v", err)
	}

	// 4. Interactive confirmation
	if !cfg.SkipConfirm {
		fmt.Println()
		logWarn("Ready to release %s", nextVersion)
		fmt.Print("Continue? (y/N): ")
		reader := bufio.NewReader(os.Stdin)
		answer, _ := reader.ReadString('\n')
		answer = strings.TrimSpace(answer)
		if !strings.EqualFold(answer, "y") {
			logInfo("Release cancelled")
			return
		}
		fmt.Println()
	}

	// 5. Get commits since last release
	prevVersion, err := getPreviousVersion(repo)
	if err != nil {
		logWarn("Could not determine previous version: %v", err)
	}
	commits, err := getCommitsSince(repo, prevVersion)
	if err != nil {
		die("Getting commits: %v", err)
	}

	// 6. Update CHANGELOG.md
	changelogPath := filepath.Join(cfg.Dir, "CHANGELOG.md")
	if err := updateChangelogFile(changelogPath, nextVersion, commits); err != nil {
		die("Updating changelog: %v", err)
	}

	// 7. Run tests (unless skipped)
	if !cfg.SkipTests {
		logInfo("Running tests...")
		testCmd := exec.Command("go", "test", "./...")
		testCmd.Dir = cfg.Dir
		testCmd.Stdout = os.Stdout
		testCmd.Stderr = os.Stderr
		if err := testCmd.Run(); err != nil {
			die("Tests failed: %v", err)
		}
		logSuccess("Tests passed")
	}

	// 8. Build distributions
	archives, err := buildDistributions(cfg, nextVersion)
	if err != nil {
		die("Building distributions: %v", err)
	}

	// 9. Resolve branch
	branch := cfg.Branch
	if branch == "" {
		branch, err = getCurrentBranch(repo)
		if err != nil {
			die("Determining branch: %v", err)
		}
	}

	// 10. Commit CHANGELOG and tag
	if err := commitAndTag(repo, nextVersion, branch); err != nil {
		die("Committing and tagging: %v", err)
	}

	// 11. Create GitHub release
	releaseNotes, err := extractReleaseNotes(changelogPath, nextVersion)
	if err != nil {
		logWarn("Could not extract release notes: %v", err)
		releaseNotes = "Release " + nextVersion
	}
	if err := createGitHubRelease(cfg, nextVersion, releaseNotes, archives); err != nil {
		die("Creating GitHub release: %v", err)
	}

	// 12. Clean up dist directory
	logInfo("Cleaning up...")
	os.RemoveAll(cfg.DistDir)

	fmt.Println()
	logSuccess("=== Release %s completed successfully! ===", nextVersion)
	fmt.Println()
}

// previewChanges shows what the changelog would look like without releasing.
func previewChanges(cfg *Config, repo *git.Repository) {
	// Compute what the version would be (silently)
	nextVersion, err := runSVU(cfg.BumpType)
	if err != nil {
		nextVersion = "vX.Y.Z"
		logWarn("svu not available, using placeholder version")
	}
	if !strings.HasPrefix(nextVersion, "v") {
		nextVersion = "v" + nextVersion
	}

	prevVersion, _ := getPreviousVersion(repo)
	commits, err := getCommitsSince(repo, prevVersion)
	if err != nil {
		die("Getting commits: %v", err)
	}

	showChangelogPreview(nextVersion, commits)
}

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

	// Resolve GitHub owner/repo from git remotes (primary) or go.mod (fallback)
	resolveGitHubRepo(cfg)

	// Resolve extra files to include in archives
	if err := resolveExtraFiles(cfg); err != nil {
		die("Resolving extra files: %v", err)
	}

	// Open git repository
	repo, err := openRepo(cfg.Dir)
	if err != nil {
		die("Opening repository: %v", err)
	}

	// Dry-run mode: preview changelog and exit
	if cfg.DryRun {
		previewChanges(cfg, repo)
		return
	}

	// --- Compute version early (before verification) ---
	var nextVersion string
	if cfg.ExplicitVersion != "" {
		nextVersion = cfg.ExplicitVersion
	} else {
		var err error
		nextVersion, err = computeVersion(cfg.BumpType)
		if err != nil {
			die("%v", err)
		}
	}

	// --- Confirmation prompt (before tree output) ---
	if !cfg.SkipConfirm {
		fmt.Fprintf(os.Stderr, "\n  Release %s?\n\n", nextVersion)
		fmt.Fprint(os.Stderr, "  Continue? (y/N): ")
		reader := bufio.NewReader(os.Stdin)
		answer, _ := reader.ReadString('\n')
		answer = strings.TrimSpace(answer)
		if !strings.EqualFold(answer, "y") {
			fmt.Fprintln(os.Stderr, "  Cancelled.")
			return
		}
		fmt.Fprintln(os.Stderr)
	}

	// --- Tree output begins ---
	tree := NewTreeLogger(os.Stderr)
	tree.Root(nextVersion)

	// Section 1: Preflight
	tree.BeginSection("Preflight", false)
	if err := verifyPermissions(cfg, repo, tree); err != nil {
		die("Permission verification failed: %v", err)
	}
	if err := checkWorkspace(repo, tree); err != nil {
		die("%v", err)
	}
	if err := checkTagExists(repo, nextVersion, tree); err != nil {
		die("%v", err)
	}
	tree.EndSection()

	// Section 2: Changelog
	tree.BeginSection("Changelog", false)
	prevVersion, err := getPreviousVersion(repo)
	if err != nil {
		tree.StepWarn(fmt.Sprintf("Previous version: %v", err), false)
	}
	commits, err := getCommitsSince(repo, prevVersion)
	if err != nil {
		die("Getting commits: %v", err)
	}
	changelogPath := filepath.Join(cfg.Dir, "CHANGELOG.md")
	if err := updateChangelogFile(changelogPath, nextVersion, commits, tree); err != nil {
		die("Updating changelog: %v", err)
	}
	tree.EndSection()

	// Section 3: Tests
	if !cfg.SkipTests {
		tree.BeginSection("Tests", false)
		testCmd := exec.Command("go", "test", "./...")
		testCmd.Dir = cfg.Dir
		testOutput, testErr := testCmd.CombinedOutput()
		if testErr != nil {
			tree.StepFail("Failed", true)
			die("Tests failed: %v\n%s", testErr, string(testOutput))
		}
		tree.Step("Passed", true)
		tree.EndSection()
	}

	// Section 4: Build
	tree.BeginSection("Build", false)
	archives, err := buildDistributions(cfg, nextVersion, tree)
	if err != nil {
		die("Building distributions: %v", err)
	}
	tree.EndSection()

	// Section 5: Publish
	tree.BeginSection("Publish", false)
	branch := cfg.Branch
	if branch == "" {
		branch, err = getCurrentBranch(repo)
		if err != nil {
			die("Determining branch: %v", err)
		}
	}
	if err := commitAndTag(cfg, repo, nextVersion, branch, tree); err != nil {
		die("Committing and tagging: %v", err)
	}
	tree.EndSection()

	// Section 6: Release
	releaseNotes, err := extractReleaseNotes(changelogPath, nextVersion)
	if err != nil {
		releaseNotes = "Release " + nextVersion
	}
	tree.BeginSection("Release", true)
	if err := createGitHubRelease(cfg, nextVersion, releaseNotes, archives, tree); err != nil {
		die("Creating GitHub release: %v", err)
	}
	tree.EndSection()

	// Clean up dist directory (silent)
	os.RemoveAll(cfg.DistDir)
}

// previewChanges shows what the changelog would look like without releasing.
func previewChanges(cfg *Config, repo *git.Repository) {
	// Compute what the version would be (silently)
	nextVersion, err := runSVU(cfg.BumpType)
	if err != nil {
		nextVersion = "vX.Y.Z"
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

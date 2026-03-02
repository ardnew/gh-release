package main

import (
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/cli/go-gh/v2/pkg/auth"
	"github.com/cli/go-gh/v2/pkg/repository"
	"golang.org/x/mod/modfile"
)

// Platform represents a GOOS/GOARCH build target.
type Platform struct {
	OS   string
	Arch string
}

func (p Platform) String() string { return p.OS + "/" + p.Arch }

// Config holds all configuration for a release run.
type Config struct {
	// Project metadata (auto-detected from go.mod or overridden)
	ProjectName string
	ModulePath  string
	Owner       string // GitHub owner (e.g. "ardnew")
	Repo        string // GitHub repo  (e.g. "lsi")
	Host        string // GitHub host  (e.g. "github.com")

	// Git
	Branch string // branch to push (default: current branch)

	// Build
	Platforms []Platform
	LDFlags   string // additional ldflags for go build
	Strip     bool   // strip debug symbols from binaries (-s -w)
	DistDir   string

	// Release
	BumpType        string // major | minor | patch | prerelease
	ExplicitVersion string // explicit version number (when using "version" command)
	DryRun          bool   // "changes" mode — preview changelog only
	SkipConfirm     bool
	SkipTests       bool

	// Extra files to include in archives
	ExtraFiles      []string // explicitly requested via -include
	NoDefaultExtras bool     // skip auto-detecting README/LICENSE/CHANGELOG
	ResolvedExtras  []string // final list after detection + merge

	// Working directory (the project being released)
	Dir string
}

// DefaultPlatforms mirrors the 9 targets from the original release.sh.
var DefaultPlatforms = []Platform{
	{"linux", "amd64"},
	{"linux", "arm64"},
	{"linux", "386"},
	{"darwin", "amd64"},
	{"darwin", "arm64"},
	{"windows", "amd64"},
	{"windows", "386"},
	{"freebsd", "amd64"},
	{"openbsd", "amd64"},
}

// stringSliceFlag implements flag.Value for repeatable -include flags.
type stringSliceFlag []string

func (s *stringSliceFlag) String() string { return strings.Join(*s, ", ") }
func (s *stringSliceFlag) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// parseFlags parses CLI flags and positional arguments into a Config.
func parseFlags() *Config {
	cfg := &Config{
		Platforms: DefaultPlatforms,
		DistDir:   ".dist",
		BumpType:  "minor",
		Strip:     true, // Strip debug symbols by default
		Dir:       ".",
	}

	var includes stringSliceFlag
	var platformStr string
	var showVersion bool
	var noStrip bool

	flag.StringVar(&cfg.ProjectName, "project", "", "project name (default: auto-detect from go.mod)")
	flag.StringVar(&cfg.Branch, "branch", "", "branch to push (default: current branch)")
	flag.StringVar(&platformStr, "platforms", "", "comma-separated GOOS/GOARCH list (default: all 9 standard targets)")
	flag.Var(&includes, "include", "extra file or glob to include in archives (repeatable)")
	flag.BoolVar(&cfg.NoDefaultExtras, "no-extras", false, "skip auto-detecting README/LICENSE/CHANGELOG")
	flag.StringVar(&cfg.LDFlags, "ldflags", "", "additional ldflags for go build")
	flag.BoolVar(&noStrip, "no-strip", false, "disable stripping debug symbols (keep -s -w out of ldflags)")
	flag.BoolVar(&cfg.SkipConfirm, "skip-confirm", false, "skip interactive confirmation prompt")
	flag.BoolVar(&cfg.SkipTests, "skip-tests", false, "skip running go test ./...")
	flag.StringVar(&cfg.DistDir, "dist", ".dist", "output directory for distribution archives")
	flag.StringVar(&cfg.Dir, "dir", ".", "project directory (default: current directory)")
	flag.BoolVar(&showVersion, "version", false, "print gh-release version and exit")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: gh-release [flags] [major|minor|patch|prerelease|version <version-number>|changes]\n\n")
		fmt.Fprintf(os.Stderr, "Automates semantic-versioned releases for Go projects.\n\n")
		fmt.Fprintf(os.Stderr, "Positional argument:\n")
		fmt.Fprintf(os.Stderr, "  major|minor|patch|prerelease   Version bump type (default: minor)\n")
		fmt.Fprintf(os.Stderr, "  version <version-number>       Use explicit version number (e.g., version 1.2.3)\n")
		fmt.Fprintf(os.Stderr, "  changes                        Dry-run: preview changelog without releasing\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	if showVersion {
		fmt.Println("gh-release " + version)
		os.Exit(0)
	}

	cfg.ExtraFiles = []string(includes)

	// Handle -no-strip flag
	if noStrip {
		cfg.Strip = false
	}

	// Parse positional argument (bump type)
	if flag.NArg() > 0 {
		arg := flag.Arg(0)
		if arg == "changes" {
			cfg.DryRun = true
			// Allow optional bump type after "changes"
			if flag.NArg() > 1 {
				cfg.BumpType = flag.Arg(1)
			}
		} else if arg == "version" {
			// "version" requires a version number as the next argument
			if flag.NArg() < 2 {
				die("'version' command requires a version number argument (e.g., 'version 1.2.3')")
			}
			cfg.ExplicitVersion = flag.Arg(1)
			// Validate version format (basic check for non-empty)
			if cfg.ExplicitVersion == "" {
				die("Version number cannot be empty")
			}
			// Ensure version starts with 'v' prefix
			if !strings.HasPrefix(cfg.ExplicitVersion, "v") {
				cfg.ExplicitVersion = "v" + cfg.ExplicitVersion
			}
		} else {
			cfg.BumpType = arg
		}
	}

	// Validate bump type (only if not using explicit version)
	if cfg.ExplicitVersion == "" {
		switch cfg.BumpType {
		case "major", "minor", "patch", "prerelease":
			// ok
		default:
			die("Invalid bump type: %s. Must be one of: major, minor, patch, prerelease", cfg.BumpType)
		}
	}

	// Parse -platforms override
	if platformStr != "" {
		cfg.Platforms = parsePlatforms(platformStr)
	}

	return cfg
}

// parsePlatforms parses a comma-separated "GOOS/GOARCH,..." string.
func parsePlatforms(s string) []Platform {
	var platforms []Platform
	for _, entry := range strings.Split(s, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.SplitN(entry, "/", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			die("Invalid platform: %q (expected GOOS/GOARCH)", entry)
		}
		platforms = append(platforms, Platform{OS: parts[0], Arch: parts[1]})
	}
	if len(platforms) == 0 {
		die("No valid platforms specified")
	}
	return platforms
}

// parseGoMod reads go.mod in dir and populates cfg with module metadata.
func parseGoMod(cfg *Config) error {
	data, err := os.ReadFile(filepath.Join(cfg.Dir, "go.mod"))
	if err != nil {
		return fmt.Errorf("reading go.mod: %w", err)
	}

	mf, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		return fmt.Errorf("parsing go.mod: %w", err)
	}

	cfg.ModulePath = mf.Module.Mod.Path

	// Derive project name from module path if not overridden
	if cfg.ProjectName == "" {
		cfg.ProjectName = path.Base(cfg.ModulePath)
	}

	// Derive GitHub owner/repo from module path
	parts := strings.Split(cfg.ModulePath, "/")
	if len(parts) >= 3 && parts[0] == "github.com" {
		cfg.Host = parts[0]
		cfg.Owner = parts[1]
		cfg.Repo = parts[2]
	}

	return nil
}

// resolveGitHubRepo attempts to determine the GitHub host, owner, and repo
// using repository.Current() (which reads git remotes and GH_REPO env var)
// as the primary source. If that fails or doesn't match a GitHub host, it
// falls back to the values already parsed from go.mod.
func resolveGitHubRepo(cfg *Config) {
	repo, err := repository.Current()
	if err == nil {
		host := repo.Host
		owner := repo.Owner
		name := repo.Name
		if host != "" && owner != "" && name != "" {
			cfg.Host = host
			cfg.Owner = owner
			cfg.Repo = name
			return
		}
	}

	// Fallback: keep go.mod-derived values (if any).
	// Ensure Host has a default if it was set from go.mod.
	if cfg.Host == "" && cfg.Owner != "" {
		cfg.Host, _ = auth.DefaultHost()
	}
}

// detectExtraFiles finds common documentation files in dir.
func detectExtraFiles(dir string) []string {
	patterns := []string{
		"README*", "readme*", "Readme*",
		"LICENSE*", "license*", "License*", "LICENCE*", "licence*",
		"CHANGELOG*", "changelog*", "Changelog*",
		"CHANGES*", "changes*",
		"COPYING*", "copying*",
		"NOTICE*", "notice*",
	}
	seen := make(map[string]bool)
	var files []string
	for _, pat := range patterns {
		matches, _ := filepath.Glob(filepath.Join(dir, pat))
		for _, m := range matches {
			// Only include regular files
			info, err := os.Stat(m)
			if err != nil || info.IsDir() {
				continue
			}
			base := filepath.Base(m)
			if !seen[base] {
				seen[base] = true
				files = append(files, m)
			}
		}
	}
	return files
}

// resolveExtraFiles merges auto-detected and user-specified extra files.
// It validates that all resolved files exist and deduplicates by basename.
func resolveExtraFiles(cfg *Config) error {
	seen := make(map[string]bool)
	var resolved []string

	addFile := func(p string) error {
		abs, err := filepath.Abs(p)
		if err != nil {
			return fmt.Errorf("resolving path %q: %w", p, err)
		}
		info, err := os.Stat(abs)
		if err != nil {
			return fmt.Errorf("file not found: %s", p)
		}
		if info.IsDir() {
			return fmt.Errorf("cannot include directory: %s", p)
		}
		base := filepath.Base(abs)
		if !seen[base] {
			seen[base] = true
			resolved = append(resolved, abs)
		}
		return nil
	}

	// Auto-detected files first (unless disabled)
	if !cfg.NoDefaultExtras {
		for _, f := range detectExtraFiles(cfg.Dir) {
			if err := addFile(f); err != nil {
				// Silently skip auto-detected files that can't be resolved
				_ = err
			}
		}
	}

	// User-specified extras (with glob expansion)
	for _, pattern := range cfg.ExtraFiles {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return fmt.Errorf("invalid glob pattern %q: %w", pattern, err)
		}
		if len(matches) == 0 {
			// Treat as literal path
			if err := addFile(pattern); err != nil {
				return err
			}
		} else {
			for _, m := range matches {
				if err := addFile(m); err != nil {
					return err
				}
			}
		}
	}

	cfg.ResolvedExtras = resolved
	return nil
}

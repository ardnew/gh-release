# gh-release

Automated semantic-versioned releases for Go projects.

`gh-release` handles the entire release lifecycle — version bumping, changelog
generation, multi-platform binary compilation, git tagging, and GitHub release
creation — in a single command.

## Installation

### As a `go tool` (recommended)

Add `gh-release` to any Go module as a [tool dependency](https://go.dev/doc/modules/managing-dependencies#tools) (Go 1.24+):

```sh
go get -tool github.com/ardnew/gh-release@latest
```

This adds a `tool` directive to your `go.mod`. Then invoke with:

```sh
go tool gh-release [flags] [bump]
```

### Standalone install

```sh
go install github.com/ardnew/gh-release@latest
```

Then invoke directly:

```sh
gh-release [flags] [bump]
```

## Prerequisites

- **Go 1.24+**
- **svu** — [semantic version utility](https://github.com/caarlos0/svu) for computing the next version.
  Install globally (`go install github.com/caarlos0/svu/v2@latest`) or add as a
  tool dependency alongside `gh-release`:
  ```sh
  go get -tool github.com/caarlos0/svu/v2/cmd/svu@latest
  ```
- **GitHub authentication** — `gh-release` uses the
  [go-gh](https://github.com/cli/go-gh) auth chain. Any of the following will
  work (checked in order):
  1. `GH_TOKEN` environment variable
  2. `GITHUB_TOKEN` environment variable
  3. `gh auth login` session (config file / secure storage)

> **Note:** `gh-release` uses [go-git](https://github.com/go-git/go-git) and
> GitHub's [go-gh](https://github.com/cli/go-gh) library directly — the `git`
> and `gh` CLI tools are **not** required.

## Quick Start

```sh
# From your project directory:
go tool gh-release minor        # bump minor version and release
go tool gh-release patch        # bump patch version and release
go tool gh-release major        # bump major version and release
go tool gh-release              # defaults to minor
```

## Usage

```
Usage: gh-release [flags] [major|minor|patch|prerelease|version <version-number>|changes]

Positional argument:
  major|minor|patch|prerelease   Version bump type (default: minor)
  version <version-number>       Use explicit version number (e.g., version 1.2.3)
  changes                        Dry-run: preview changelog without releasing

Flags:
  -branch string
        branch to push (default: current branch)
  -dir string
        project directory (default: current directory)
  -dist string
        output directory for distribution archives (default ".dist")
  -include value
        extra file or glob to include in archives (repeatable)
  -ldflags string
        additional ldflags for go build
  -no-extras
        skip auto-detecting README/LICENSE/CHANGELOG
  -no-strip
        disable stripping debug symbols (keep -s -w out of ldflags)
  -platforms string
        comma-separated GOOS/GOARCH list (default: all 9 standard targets)
  -project string
        project name (default: auto-detect from go.mod)
  -skip-confirm
        skip interactive confirmation prompt
  -skip-tests
        skip running go test ./...
  -version
        print gh-release version and exit
```

## Examples

### Preview changelog without releasing

```sh
go tool gh-release changes
go tool gh-release changes patch   # preview with a specific bump type
```

### Release with default settings

```sh
go tool gh-release minor
```

This will:
1. Compute the next minor version via `svu`
2. Prompt for confirmation
3. **Preflight** — verify GitHub permissions, clean workspace, and unique tag
4. Generate a CHANGELOG.md entry from commits since the last tag
5. Run `go test ./...`
6. Cross-compile for 9 platforms (Linux, macOS, Windows, FreeBSD, OpenBSD)
7. Create `.tar.gz` / `.zip` archives with the binary + documentation files
8. Commit CHANGELOG.md, create an annotated git tag, and push
9. Create a GitHub release with all archives attached

Progress is displayed as a structured tree:

```
v0.2.0
├─ Preflight
│  ├─ Permissions ✓
│  ├─ Workspace ✓
│  └─ Tag unique ✓
├─ Changelog
│  └─ Updated ✓
├─ Tests
│  └─ Passed ✓
├─ Build
│  ├─ linux/amd64 ✓
│  │  └─ gh-release-v0.2.0-linux-amd64.tar.gz ✓
│  └─ darwin/arm64 ✓
│     └─ gh-release-v0.2.0-darwin-arm64.tar.gz ✓
├─ Publish
│  ├─ Commit abc1234 ✓
│  ├─ Tag v0.2.0 ✓
│  ├─ Push main ✓
│  └─ Push v0.2.0 ✓
└─ Release
   ├─ Created ✓
   ├─ gh-release-v0.2.0-linux-amd64.tar.gz ✓
   ├─ gh-release-v0.2.0-darwin-arm64.tar.gz ✓
   └─ https://github.com/ardnew/gh-release/releases/tag/v0.2.0
```

### Include extra files in release archives

By default, `gh-release` auto-detects and includes `README*`, `LICENSE*`, and
`CHANGELOG*` files. You can add more:

```sh
go tool gh-release -include docs/INSTALL.md -include config.example.yaml minor
```

Or disable auto-detection entirely and specify files manually:

```sh
go tool gh-release -no-extras -include LICENSE -include README.md patch
```

### Build for specific platforms only

```sh
go tool gh-release -platforms "linux/amd64,darwin/arm64" minor
```

### Inject custom ldflags

```sh
go tool gh-release -ldflags "-X main.commit=$(git rev-parse HEAD)" patch
```

### Non-interactive (CI/CD)

```sh
go tool gh-release -skip-confirm -skip-tests minor
```

### Release a project in another directory

```sh
go tool gh-release -dir /path/to/project patch
```

## Default Platforms

| OS      | Architectures     |
|---------|-------------------|
| Linux   | amd64, arm64, 386 |
| macOS   | amd64, arm64      |
| Windows | amd64, 386        |
| FreeBSD | amd64             |
| OpenBSD | amd64             |

## How It Works

`gh-release` reads your `go.mod` to auto-detect:
- **Project name** — last element of the module path
- **GitHub owner/repo** — first tries git remote detection via
  [go-gh](https://github.com/cli/go-gh) (reads `origin` remote and `GH_REPO`
  env var), then falls back to parsing `github.com/<owner>/<repo>` from the
  module path

The version is computed by `svu` based on git tags and the requested bump type.

Archives are named `<project>-<version>-<os>-<arch>.tar.gz` (or `.zip` for
Windows) and contain the compiled binary alongside any detected or explicitly
included documentation files.

### Release Pipeline

```mermaid
flowchart TD
    Start([go tool gh-release]) --> Mode{changes?}

    Mode -->|Yes| Preview[Preview Changelog]
    Preview --> Done([Exit])

    Mode -->|No| Version[Compute Next Version<br/>via svu]
    Version --> Confirm{User Confirms?}
    Confirm -->|No| Cancel([Cancelled])

    Confirm -->|Yes| Preflight[Preflight Checks]
    Preflight --> Perms{Permissions OK?}
    Perms -->|No| Err1([Error])
    Perms -->|Yes| Clean{Workspace Clean?}
    Clean -->|No| Err2([Error])
    Clean -->|Yes| TagCheck{Tag Unique?}
    TagCheck -->|No| Err3([Error])

    TagCheck -->|Yes| Changelog[Update CHANGELOG.md]
    Changelog --> Tests{Tests Pass?}
    Tests -->|No| Err4([Error])
    Tests -->|Yes| Build[Build & Archive<br/>All Platforms]

    Build --> Push[Commit + Tag + Push]
    Push --> Release[Create GitHub Release<br/>Upload Archives]
    Release --> Success([Done!])
```

### Build & Archive

```mermaid
flowchart LR
    Platforms[For Each<br/>Platform] --> Compile[go build<br/>GOOS/GOARCH]
    Compile --> Bundle[Bundle Binary +<br/>README, LICENSE, …]
    Bundle --> Archive{Windows?}
    Archive -->|Yes| Zip[.zip]
    Archive -->|No| Tar[.tar.gz]
```

### Auto-Detection

```mermaid
flowchart LR
    GoMod[go.mod] --> Name[Project Name]
    Remote[git remote / GH_REPO] --> Owner1[GitHub Owner/Repo]
    GoMod --> Owner2[GitHub Owner/Repo<br/>fallback]
    Dir[Project Dir] --> Extras[README*, LICENSE*,<br/>CHANGELOG*]
    SVU[svu] --> Ver[Next Version]
```

## Authentication

`gh-release` uses GitHub's [go-gh](https://github.com/cli/go-gh) library to
resolve authentication. Credentials are checked in the following order:

1. **`GH_TOKEN`** environment variable
2. **`GITHUB_TOKEN`** environment variable
3. **`gh` CLI config** — if you've run `gh auth login`, the stored token is
   used automatically (including secure storage / keyring)

The simplest setup for CI is an environment variable:

```sh
export GH_TOKEN=ghp_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
```

For local development, `gh auth login` is recommended — no environment
variables needed.

The token needs `repo` scope (classic PAT) or `contents:write` permission
(fine-grained PAT) for creating releases, pushing tags, and uploading assets.

`gh-release` uses the token for both pushing git tags (via HTTPS) and creating
GitHub releases via the API.

### SSH remotes

If your `origin` remote uses an SSH URL (`git@github.com:...`), git push
operations authenticate via your SSH agent or default keys (`~/.ssh/id_rsa`,
etc.) — the token is only used for the GitHub API.

A **GitHub token is still required** even with SSH remotes, because the release
API (creating releases, uploading assets, verifying permissions) always uses
token auth.

If you use an SSH agent, ensure `SSH_AUTH_SOCK` is set in your environment.
Without it, `gh-release` falls back to default SSH key files, which may not
work in CI or containers where keys aren't pre-installed.

```sh
# Typical CI setup with SSH remote:
export GH_TOKEN=ghp_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
eval "$(ssh-agent -s)"
ssh-add ~/.ssh/my_deploy_key
go tool gh-release minor
```

## Credits

This tool and documentation was created entirely by Claude Opus 4.6 based on a GNU Makefile I've been reusing for years.

## License

See [LICENSE](LICENSE) for details.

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
- **`GITHUB_TOKEN`** (or `GH_TOKEN`) environment variable with `repo` scope for
  creating releases and pushing tags.

> **Note:** `gh-release` uses [go-git](https://github.com/go-git/go-git) and the
> [GitHub API client](https://github.com/google/go-github) directly — the `git`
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
Usage: gh-release [flags] [major|minor|patch|prerelease|changes]

Positional argument:
  major|minor|patch|prerelease   Version bump type (default: minor)
  changes                        Dry-run: preview changelog without releasing

Flags:
  -branch string
        branch to push (default: current branch)
  -dir string
        project directory (default: current directory)
  -dist string
        output directory for distribution archives (default "dist")
  -include value
        extra file or glob to include in archives (repeatable)
  -ldflags string
        additional ldflags for go build
  -no-extras
        skip auto-detecting README/LICENSE/CHANGELOG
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
1. Verify the workspace is clean (no uncommitted/untracked files)
2. Compute the next minor version via `svu`
3. Prompt for confirmation
4. Generate a CHANGELOG.md entry from commits since the last tag
5. Run `go test ./...`
6. Cross-compile for 9 platforms (Linux, macOS, Windows, FreeBSD, OpenBSD)
7. Create `.tar.gz` / `.zip` archives with the binary + documentation files
8. Commit CHANGELOG.md, create an annotated git tag, and push
9. Create a GitHub release with all archives attached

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
- **GitHub owner/repo** — from `github.com/<owner>/<repo>` in the module path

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

    Mode -->|No| Clean{Workspace Clean?}
    Clean -->|No| Err1([Error])
    Clean -->|Yes| Version[Compute Next Version<br/>via svu]

    Version --> TagCheck{Tag Unique?}
    TagCheck -->|No| Err2([Error])
    TagCheck -->|Yes| Confirm{User Confirms?}
    Confirm -->|No| Cancel([Cancelled])

    Confirm -->|Yes| Changelog[Update CHANGELOG.md]
    Changelog --> Tests{Tests Pass?}
    Tests -->|No| Err3([Error])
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
    GoMod --> Owner[GitHub Owner/Repo]
    Dir[Project Dir] --> Extras[README*, LICENSE*,<br/>CHANGELOG*]
    SVU[svu] --> Ver[Next Version]
```

## Authentication

Set one of these environment variables with a
[personal access token](https://github.com/settings/tokens) that has `repo` scope:

```sh
export GITHUB_TOKEN=ghp_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
# or
export GH_TOKEN=ghp_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
```

`gh-release` uses the token for both pushing git tags (via HTTPS) and creating
GitHub releases via the API.

## Credits

This tool and documentation was created entirely by Claude Opus 4.6 based on a GNU Makefile I've been reusing for years.

## License

See [LICENSE](LICENSE) for details.

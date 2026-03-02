package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFormatChangelog_WithCommits(t *testing.T) {
	commits := []CommitInfo{
		{ShortHash: "abc1234", Subject: "Add feature X", BodyLines: []string{"detail 1", "detail 2"}},
		{ShortHash: "def5678", Subject: "Fix bug Y"},
	}

	result := formatChangelog("v1.2.0", commits)

	today := time.Now().Format("2006-01-02")
	if !strings.Contains(result, "## [v1.2.0] - "+today) {
		t.Error("missing version header with today's date")
	}
	if !strings.Contains(result, "### (abc1234) Add feature X") {
		t.Error("missing first commit header")
	}
	if !strings.Contains(result, "- detail 1") {
		t.Error("missing body line 1")
	}
	if !strings.Contains(result, "- detail 2") {
		t.Error("missing body line 2")
	}
	if !strings.Contains(result, "### (def5678) Fix bug Y") {
		t.Error("missing second commit header")
	}
	// Second commit has no body lines, so subject is used as bullet
	if !strings.Contains(result, "- Fix bug Y") {
		t.Error("expected subject as bullet for commit without body")
	}
}

func TestFormatChangelog_NoCommits(t *testing.T) {
	result := formatChangelog("v0.1.0", nil)

	if !strings.Contains(result, "### Initial release") {
		t.Error("expected initial release header")
	}
	if !strings.Contains(result, "- Initial release") {
		t.Error("expected initial release bullet")
	}
}

func TestUpdateChangelogFile_Creates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "CHANGELOG.md")

	commits := []CommitInfo{
		{ShortHash: "aaa1111", Subject: "First commit"},
	}

	if err := updateChangelogFile(path, "v0.1.0", commits); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)

	if !strings.Contains(content, "# Changelog") {
		t.Error("missing changelog header")
	}
	if !strings.Contains(content, "## [v0.1.0]") {
		t.Error("missing version entry")
	}
}

func TestUpdateChangelogFile_Inserts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "CHANGELOG.md")

	// Create initial changelog with v0.1.0
	initial := changelogHeader + "## [v0.1.0] - 2025-01-01\n\n- Initial release\n"
	os.WriteFile(path, []byte(initial), 0o644)

	commits := []CommitInfo{
		{ShortHash: "bbb2222", Subject: "Second release feature"},
	}

	if err := updateChangelogFile(path, "v0.2.0", commits); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(path)
	content := string(data)

	// v0.2.0 should appear before v0.1.0
	idx02 := strings.Index(content, "## [v0.2.0]")
	idx01 := strings.Index(content, "## [v0.1.0]")
	if idx02 < 0 || idx01 < 0 {
		t.Fatal("missing version entries in changelog")
	}
	if idx02 > idx01 {
		t.Error("v0.2.0 should appear before v0.1.0")
	}
}

func TestExtractReleaseNotes_Found(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "CHANGELOG.md")

	content := `# Changelog

## [v0.2.0] - 2025-06-01

### (abc1234) New feature

- feature detail

## [v0.1.0] - 2025-01-01

### Initial release

- Initial release
`
	os.WriteFile(path, []byte(content), 0o644)

	notes, err := extractReleaseNotes(path, "v0.2.0")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(notes, "New feature") {
		t.Errorf("release notes should contain 'New feature': %q", notes)
	}
	if strings.Contains(notes, "v0.1.0") {
		t.Error("release notes should not contain previous version")
	}
}

func TestExtractReleaseNotes_NotFound(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "CHANGELOG.md")
	os.WriteFile(path, []byte("# Changelog\n"), 0o644)

	notes, err := extractReleaseNotes(path, "v9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	if notes != "Release v9.9.9" {
		t.Errorf("expected fallback notes, got %q", notes)
	}
}

func TestExtractReleaseNotes_MissingFile(t *testing.T) {
	notes, err := extractReleaseNotes("/nonexistent/CHANGELOG.md", "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if notes != "Release v1.0.0" {
		t.Errorf("expected fallback notes for missing file, got %q", notes)
	}
}

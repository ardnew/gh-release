package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatChangelog_WithCommits(t *testing.T) {
	commits := []CommitInfo{
		{ShortHash: "abc1234", Subject: "Add feature X", BodyLines: []string{"detail 1", "detail 2"}},
		{ShortHash: "def5678", Subject: "Fix bug Y"},
	}

	result := formatChangelog("v1.2.0", commits)

	if !strings.Contains(result, "## [v1.2.0]") {
		t.Error("missing version header")
	}
	if strings.Contains(result, "## [v1.2.0] -") {
		t.Error("version header should not contain datestamp")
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
	// Second commit has no body lines — no bullet should be emitted
	if strings.Count(result, "Fix bug Y") != 1 {
		t.Error("subject without body should appear only once (in the header)")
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

	if err := updateChangelogFile(path, "v0.1.0", commits, testTree()); err != nil {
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
	initial := changelogHeader + "## [v0.1.0]\n\n- Initial release\n"
	os.WriteFile(path, []byte(initial), 0o644)

	commits := []CommitInfo{
		{ShortHash: "bbb2222", Subject: "Second release feature"},
	}

	if err := updateChangelogFile(path, "v0.2.0", commits, testTree()); err != nil {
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

## [v0.2.0]

### (abc1234) New feature

- feature detail

## [v0.1.0]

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

func TestUpdateChangelogFile_MergesIntoExisting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "CHANGELOG.md")

	// First release with one commit.
	commits1 := []CommitInfo{
		{ShortHash: "aaa1111", Subject: "First commit"},
	}
	if err := updateChangelogFile(path, "v0.1.0", commits1, testTree()); err != nil {
		t.Fatal(err)
	}

	// Second call with the same version but a new commit.
	commits2 := []CommitInfo{
		{ShortHash: "aaa1111", Subject: "First commit"},  // duplicate
		{ShortHash: "bbb2222", Subject: "Second commit"}, // new
	}
	if err := updateChangelogFile(path, "v0.1.0", commits2, testTree()); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(path)
	content := string(data)

	// Should have exactly one version header.
	count := strings.Count(content, "## [v0.1.0]")
	if count != 1 {
		t.Errorf("expected 1 version header, got %d\n%s", count, content)
	}

	// Both commits should be present.
	if !strings.Contains(content, "### (aaa1111)") {
		t.Error("missing first commit entry")
	}
	if !strings.Contains(content, "### (bbb2222)") {
		t.Error("missing second commit entry (merge failed)")
	}

	// Duplicate should not appear twice.
	if strings.Count(content, "### (aaa1111)") != 1 {
		t.Error("first commit entry should appear exactly once")
	}
}

func TestUpdateChangelogFile_MergeNoNewCommits(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "CHANGELOG.md")

	commits := []CommitInfo{
		{ShortHash: "ccc3333", Subject: "Only commit"},
	}
	if err := updateChangelogFile(path, "v1.0.0", commits, testTree()); err != nil {
		t.Fatal(err)
	}

	original, _ := os.ReadFile(path)

	// Call again with the same commits — file should be unchanged.
	if err := updateChangelogFile(path, "v1.0.0", commits, testTree()); err != nil {
		t.Fatal(err)
	}

	after, _ := os.ReadFile(path)
	if string(original) != string(after) {
		t.Error("file should not change when no new commits are added")
	}
}

func TestFormatChangelog_NoDatestamp(t *testing.T) {
	result := formatChangelog("v2.0.0", nil)
	if strings.Contains(result, " - ") {
		t.Errorf("version header should not contain datestamp: %q", result)
	}
}

func TestUpdateChangelogFile_BlankLineSeparators(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "CHANGELOG.md")

	// First release — creates the file from scratch.
	commits1 := []CommitInfo{
		{ShortHash: "aaa1111", Subject: "Initial feature"},
	}
	if err := updateChangelogFile(path, "v0.1.0", commits1, testTree()); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(path)
	content := string(data)

	// Preamble must be separated from the version header by a blank line.
	if strings.Contains(content, "versioning).\n## [") ||
		strings.Contains(content, "versioning).## [") {
		t.Errorf("missing blank line between preamble and first version:\n%s", content)
	}

	// Second release — inserts before the existing version.
	commits2 := []CommitInfo{
		{ShortHash: "bbb2222", Subject: "New feature"},
	}
	if err := updateChangelogFile(path, "v0.2.0", commits2, testTree()); err != nil {
		t.Fatal(err)
	}

	data, _ = os.ReadFile(path)
	content = string(data)

	// Preamble must still be separated by a blank line.
	if strings.Contains(content, "versioning).\n## [") ||
		strings.Contains(content, "versioning).## [") {
		t.Errorf("missing blank line between preamble and version after insert:\n%s", content)
	}

	// Each version section must be separated by a blank line.
	if strings.Contains(content, "\n## [v0.2.0]\n## [") ||
		strings.Contains(content, "\n## [v0.1.0]\n## [") {
		t.Errorf("missing blank line between version sections:\n%s", content)
	}

	// Version ordering: v0.2.0 before v0.1.0.
	idx02 := strings.Index(content, "## [v0.2.0]")
	idx01 := strings.Index(content, "## [v0.1.0]")
	if idx02 < 0 || idx01 < 0 || idx02 > idx01 {
		t.Errorf("v0.2.0 should appear before v0.1.0:\n%s", content)
	}

	// File must end with exactly one newline.
	if !strings.HasSuffix(content, "\n") || strings.HasSuffix(content, "\n\n") {
		t.Errorf("file should end with exactly one newline, got trailing: %q",
			content[len(content)-5:])
	}
}

package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// changelogHeader is prepended when creating a new CHANGELOG.md.
const changelogHeader = `# Changelog

All notable changes to this project will be documented in this file.

This project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

`

// formatChangelog formats commits into a changelog section for the given version.
func formatChangelog(version string, commits []CommitInfo) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("## [%s] - %s\n\n", version, time.Now().Format("2006-01-02")))

	if len(commits) == 0 {
		sb.WriteString("### Initial release\n\n- Initial release\n\n")
		return sb.String()
	}

	for _, c := range commits {
		sb.WriteString(fmt.Sprintf("### (%s) %s\n\n", c.ShortHash, c.Subject))

		if len(c.BodyLines) > 0 {
			for _, line := range c.BodyLines {
				sb.WriteString(fmt.Sprintf("- %s\n", line))
			}
		} else {
			sb.WriteString(fmt.Sprintf("- %s\n", c.Subject))
		}
		sb.WriteString("\n")
	}

	return sb.String()
}

// updateChangelogFile writes the new version's changelog section into
// CHANGELOG.md, inserting it before any existing version entries.
func updateChangelogFile(filePath, version string, commits []CommitInfo) error {
	logInfo("Updating CHANGELOG.md...")

	// Read or create CHANGELOG.md
	var content string
	data, err := os.ReadFile(filePath)
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("reading %s: %w", filePath, err)
		}
		logInfo("Creating CHANGELOG.md...")
		content = changelogHeader
	} else {
		content = string(data)
	}

	newEntry := formatChangelog(version, commits)

	// Find insertion point: before the first existing "## [" line
	lines := strings.Split(content, "\n")
	insertIdx := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "## [") {
			insertIdx = i
			break
		}
	}

	var result string
	if insertIdx >= 0 {
		// Insert new entry before existing versions
		header := strings.Join(lines[:insertIdx], "\n")
		rest := strings.Join(lines[insertIdx:], "\n")
		result = header + newEntry + rest
	} else {
		// No existing versions — append after header
		result = content + newEntry
	}

	if err := os.WriteFile(filePath, []byte(result), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", filePath, err)
	}

	logSuccess("CHANGELOG.md updated")
	return nil
}

// showChangelogPreview prints the changelog that would be generated, without
// writing to disk (dry-run mode).
func showChangelogPreview(version string, commits []CommitInfo) {
	fmt.Println()
	logInfo("=== CHANGELOG.md Preview ===")
	fmt.Println()
	logInfo("This would be inserted into CHANGELOG.md:")
	fmt.Println()
	fmt.Print(formatChangelog(version, commits))
}

// extractReleaseNotes reads the changelog section for a specific version from
// CHANGELOG.md, for use as GitHub release notes.
func extractReleaseNotes(filePath, version string) (string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "Release " + version, nil //nolint:nilerr // fallback is fine
	}

	content := string(data)
	lines := strings.Split(content, "\n")

	// Find the section for this version
	startMarker := fmt.Sprintf("## [%s]", version)
	startIdx := -1
	endIdx := len(lines)

	for i, line := range lines {
		if strings.HasPrefix(line, startMarker) {
			startIdx = i + 1 // skip the header line itself
			continue
		}
		if startIdx >= 0 && strings.HasPrefix(line, "## [") {
			endIdx = i
			break
		}
	}

	if startIdx < 0 {
		return "Release " + version, nil
	}

	section := strings.TrimSpace(strings.Join(lines[startIdx:endIdx], "\n"))
	if section == "" {
		return "Release " + version, nil
	}

	return section, nil
}

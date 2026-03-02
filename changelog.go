package main

import (
	"fmt"
	"os"
	"strings"
)

// changelogHeader is prepended when creating a new CHANGELOG.md.
const changelogHeader = `# Changelog

All notable changes to this project will be documented in this file.

This project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

`

// formatChangelog formats commits into a changelog section for the given version.
// formatCommitEntries formats commit entries as changelog bullet sections
// (without the version header line).
func formatCommitEntries(commits []CommitInfo) string {
	var sb strings.Builder

	if len(commits) == 0 {
		sb.WriteString("### Initial release\n\n- Initial release\n\n")
		return sb.String()
	}

	for _, c := range commits {
		sb.WriteString(fmt.Sprintf("### (%s) %s\n", c.ShortHash, c.Subject))

		if len(c.BodyLines) > 0 {
			sb.WriteString("\n")
			for _, line := range c.BodyLines {
				sb.WriteString(fmt.Sprintf("- %s\n", line))
			}
		}
		sb.WriteString("\n")
	}

	return sb.String()
}

// formatChangelog formats a full changelog section (header + entries) for a
// new version.
func formatChangelog(version string, commits []CommitInfo) string {
	return fmt.Sprintf("## [%s]\n\n", version) + formatCommitEntries(commits)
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

	lines := strings.Split(content, "\n")
	versionMarker := fmt.Sprintf("## [%s]", version)

	// Check if this version already has a section.
	existingStart := -1
	existingEnd := -1
	for i, line := range lines {
		if strings.HasPrefix(line, versionMarker) {
			existingStart = i
			continue
		}
		if existingStart >= 0 && strings.HasPrefix(line, "## [") {
			existingEnd = i
			break
		}
	}

	var result string
	if existingStart >= 0 {
		// Merge new commits into the existing version section.
		if existingEnd < 0 {
			existingEnd = len(lines)
		}

		// Collect hashes already present so we don't duplicate entries.
		existingHashes := make(map[string]bool)
		for _, line := range lines[existingStart:existingEnd] {
			if strings.HasPrefix(line, "### (") {
				if end := strings.Index(line[5:], ")"); end >= 0 {
					existingHashes[line[5:5+end]] = true
				}
			}
		}

		// Build new entries for commits not yet present.
		var newCommits []CommitInfo
		for _, c := range commits {
			if !existingHashes[c.ShortHash] {
				newCommits = append(newCommits, c)
			}
		}

		if len(newCommits) == 0 {
			logSuccess("CHANGELOG.md already up-to-date for %s", version)
			return nil
		}

		// Insert new commit entries right after the version header line.
		newEntries := formatCommitEntries(newCommits)
		before := strings.Join(lines[:existingStart+1], "\n")
		rest := strings.Join(lines[existingStart+1:], "\n")

		// Ensure a blank line between header and new entries.
		if !strings.HasSuffix(before, "\n") {
			before += "\n"
		}
		result = before + "\n" + newEntries + rest
	} else {
		// No existing section for this version — insert a new one.
		newEntry := formatChangelog(version, commits)

		insertIdx := -1
		for i, line := range lines {
			if strings.HasPrefix(line, "## [") {
				insertIdx = i
				break
			}
		}

		if insertIdx >= 0 {
			header := strings.Join(lines[:insertIdx], "\n")
			rest := strings.Join(lines[insertIdx:], "\n")
			result = header + newEntry + rest
		} else {
			result = content + newEntry
		}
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

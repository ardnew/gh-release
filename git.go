package main

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/storer"
)

// CommitInfo holds parsed information about a single commit.
type CommitInfo struct {
	ShortHash string
	Subject   string   // first line of commit message
	BodyLines []string // remaining non-empty lines
}

// openRepo opens the git repository at (or above) dir.
func openRepo(dir string) (*git.Repository, error) {
	repo, err := git.PlainOpenWithOptions(dir, &git.PlainOpenOptions{
		DetectDotGit: true,
	})
	if err != nil {
		return nil, fmt.Errorf("opening git repository: %w", err)
	}
	return repo, nil
}

// checkWorkspace verifies no uncommitted or untracked changes exist.
func checkWorkspace(repo *git.Repository, tree *TreeLogger) error {
	wt, err := repo.Worktree()
	if err != nil {
		tree.StepFail("Workspace", false)
		return fmt.Errorf("getting worktree: %w", err)
	}

	status, err := wt.Status()
	if err != nil {
		tree.StepFail("Workspace", false)
		return fmt.Errorf("getting worktree status: %w", err)
	}

	if !status.IsClean() {
		var uncommitted, untracked []string
		for filePath, fileStatus := range status {
			if fileStatus.Worktree == git.Untracked || fileStatus.Staging == git.Untracked {
				untracked = append(untracked, filePath)
			} else {
				uncommitted = append(uncommitted, filePath)
			}
		}
		if len(uncommitted) > 0 {
			tree.StepFail("Workspace", false)
			return fmt.Errorf("workspace has uncommitted changes:\n  %s\nCommit or stash them first",
				strings.Join(uncommitted, "\n  "))
		}
		if len(untracked) > 0 {
			tree.StepFail("Workspace", false)
			return fmt.Errorf("workspace has untracked files:\n  %s\nAdd or ignore them first",
				strings.Join(untracked, "\n  "))
		}
	}

	tree.Step("Workspace", false)
	return nil
}

// getPreviousVersion returns the most recent tag reachable from HEAD,
// equivalent to git describe --tags --abbrev=0.
func getPreviousVersion(repo *git.Repository) (string, error) {
	tagCommits := make(map[plumbing.Hash]string)
	tagIter, err := repo.Tags()
	if err != nil {
		return "", fmt.Errorf("listing tags: %w", err)
	}
	err = tagIter.ForEach(func(ref *plumbing.Reference) error {
		name := ref.Name().Short()
		hash := ref.Hash()
		tagObj, err := repo.TagObject(hash)
		if err == nil {
			commit, err := tagObj.Commit()
			if err == nil {
				hash = commit.Hash
			}
		}
		tagCommits[hash] = name
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("iterating tags: %w", err)
	}

	if len(tagCommits) == 0 {
		return "", nil
	}

	headRef, err := repo.Head()
	if err != nil {
		return "", fmt.Errorf("getting HEAD: %w", err)
	}

	logIter, err := repo.Log(&git.LogOptions{
		From:  headRef.Hash(),
		Order: git.LogOrderCommitterTime,
	})
	if err != nil {
		return "", fmt.Errorf("walking log: %w", err)
	}

	var prevTag string
	err = logIter.ForEach(func(c *object.Commit) error {
		if name, ok := tagCommits[c.Hash]; ok {
			prevTag = name
			return storer.ErrStop
		}
		return nil
	})
	if err != nil && !errors.Is(err, storer.ErrStop) {
		return "", fmt.Errorf("walking history: %w", err)
	}

	return prevTag, nil
}

// getCommitsSince returns all non-merge commits between prevVersion (exclusive)
// and HEAD (inclusive). If prevVersion is empty, all commits are returned.
func getCommitsSince(repo *git.Repository, prevVersion string) ([]CommitInfo, error) {
	headRef, err := repo.Head()
	if err != nil {
		return nil, fmt.Errorf("getting HEAD: %w", err)
	}

	var boundaryHash plumbing.Hash
	if prevVersion != "" {
		h, err := resolveTagToCommit(repo, prevVersion)
		if err != nil {
			return nil, fmt.Errorf("resolving %s: %w", prevVersion, err)
		}
		boundaryHash = h
	}

	logIter, err := repo.Log(&git.LogOptions{
		From:  headRef.Hash(),
		Order: git.LogOrderCommitterTime,
	})
	if err != nil {
		return nil, fmt.Errorf("iterating commits: %w", err)
	}

	var commits []CommitInfo
	err = logIter.ForEach(func(c *object.Commit) error {
		if prevVersion != "" && c.Hash == boundaryHash {
			return storer.ErrStop
		}
		if c.NumParents() > 1 {
			return nil
		}
		commits = append(commits, parseCommit(c))
		return nil
	})
	if err != nil && !errors.Is(err, storer.ErrStop) {
		return nil, fmt.Errorf("walking commits: %w", err)
	}

	return commits, nil
}

// parseCommit extracts CommitInfo from a go-git Commit object.
func parseCommit(c *object.Commit) CommitInfo {
	lines := strings.Split(strings.TrimSpace(c.Message), "\n")

	info := CommitInfo{
		ShortHash: c.Hash.String()[:7],
	}

	if len(lines) > 0 {
		info.Subject = strings.TrimSpace(lines[0])
	}

	if len(lines) > 1 {
		for _, line := range lines[1:] {
			trimmed := strings.TrimSpace(line)
			if trimmed != "" {
				trimmed = strings.TrimPrefix(trimmed, "- ")
				info.BodyLines = append(info.BodyLines, trimmed)
			}
		}
	}

	return info
}

// checkTagExists returns an error if tag version already exists.
func checkTagExists(repo *git.Repository, ver string, tree *TreeLogger) error {
	_, err := repo.Tag(ver)
	if err == nil {
		tree.StepFail("Tag unique", true)
		return fmt.Errorf("tag %s already exists", ver)
	}

	_, err = repo.Reference(plumbing.NewTagReferenceName(ver), true)
	if err == nil {
		tree.StepFail("Tag unique", true)
		return fmt.Errorf("tag %s already exists", ver)
	}

	tree.Step("Tag unique", true)
	return nil
}

// getCurrentBranch returns the name of the current branch.
func getCurrentBranch(repo *git.Repository) (string, error) {
	headRef, err := repo.Head()
	if err != nil {
		return "", fmt.Errorf("getting HEAD: %w", err)
	}
	if !headRef.Name().IsBranch() {
		return "", errors.New("HEAD is detached (not on a branch)")
	}
	return headRef.Name().Short(), nil
}

// commitAndTag stages CHANGELOG.md, creates a commit + annotated tag,
// and pushes both to origin.
func commitAndTag(cfg *Config, repo *git.Repository, ver, branch string, tree *TreeLogger) error {
	token, err := resolveToken(cfg.Host)
	if err != nil {
		return err
	}

	wt, err := repo.Worktree()
	if err != nil {
		return fmt.Errorf("getting worktree: %w", err)
	}

	if _, err := wt.Add("CHANGELOG.md"); err != nil {
		return fmt.Errorf("staging CHANGELOG.md: %w", err)
	}

	authorName, authorEmail := gitAuthor(repo)

	sig := &object.Signature{
		Name:  authorName,
		Email: authorEmail,
		When:  time.Now(),
	}

	commitHash, err := wt.Commit("Release "+ver, &git.CommitOptions{
		Author: sig,
	})
	if err != nil {
		tree.StepFail(fmt.Sprintf("Commit %s", commitHash.String()[:7]), false)
		return fmt.Errorf("creating commit: %w", err)
	}
	tree.Step(fmt.Sprintf("Commit %s", commitHash.String()[:7]), false)

	_, err = repo.CreateTag(ver, commitHash, &git.CreateTagOptions{
		Tagger:  sig,
		Message: "Release " + ver,
	})
	if err != nil {
		tree.StepFail(fmt.Sprintf("Tag %s", ver), false)
		return fmt.Errorf("creating tag: %w", err)
	}
	tree.Step(fmt.Sprintf("Tag %s", ver), false)

	// Get the remote URL to determine auth method
	remote, err := repo.Remote("origin")
	if err != nil {
		return fmt.Errorf("getting remote: %w", err)
	}

	remoteConfig := remote.Config()
	if len(remoteConfig.URLs) == 0 {
		return fmt.Errorf("origin remote has no URLs configured")
	}

	remoteURL := remoteConfig.URLs[0]
	auth := getAuthMethod(remoteURL, token)

	branchRef := plumbing.NewBranchReferenceName(branch)
	err = repo.Push(&git.PushOptions{
		RemoteName: "origin",
		RefSpecs: []config.RefSpec{
			config.RefSpec(branchRef + ":" + branchRef),
		},
		Auth: auth,
	})
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		tree.StepFail(fmt.Sprintf("Push %s", branch), false)
		return fmt.Errorf("pushing branch %s: %w", branch, err)
	}
	tree.Step(fmt.Sprintf("Push %s", branch), false)

	tagRef := plumbing.ReferenceName("refs/tags/" + ver)
	err = repo.Push(&git.PushOptions{
		RemoteName: "origin",
		RefSpecs: []config.RefSpec{
			config.RefSpec(tagRef + ":" + tagRef),
		},
		Auth: auth,
	})
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		tree.StepFail(fmt.Sprintf("Push %s", ver), true)
		return fmt.Errorf("pushing tag %s: %w", ver, err)
	}
	tree.Step(fmt.Sprintf("Push %s", ver), true)

	return nil
}

// gitAuthor reads user.name and user.email from the repo's git config,
// falling back to environment variables and sensible defaults.
func gitAuthor(repo *git.Repository) (name, email string) {
	name = "gh-release"
	email = "gh-release@noreply"

	cfg, err := repo.ConfigScoped(config.GlobalScope)
	if err == nil && cfg.User.Name != "" {
		name = cfg.User.Name
	}
	if err == nil && cfg.User.Email != "" {
		email = cfg.User.Email
	}

	if env := os.Getenv("GIT_AUTHOR_NAME"); env != "" {
		name = env
	}
	if env := os.Getenv("GIT_AUTHOR_EMAIL"); env != "" {
		email = env
	}

	return name, email
}

// resolveTagToCommit resolves a tag name to its target commit hash,
// handling both lightweight and annotated tags.
func resolveTagToCommit(repo *git.Repository, tagName string) (plumbing.Hash, error) {
	ref, err := repo.Tag(tagName)
	if err != nil {
		ref, err = repo.Reference(plumbing.NewTagReferenceName(tagName), true)
		if err != nil {
			return plumbing.ZeroHash, fmt.Errorf("tag %s not found: %w", tagName, err)
		}
	}

	hash := ref.Hash()

	tagObj, err := repo.TagObject(hash)
	if err == nil {
		commit, err := tagObj.Commit()
		if err == nil {
			return commit.Hash, nil
		}
	}

	return hash, nil
}

// allTags returns all tag names sorted by commit time (newest first).
func allTags(repo *git.Repository) ([]string, error) {
	type tagEntry struct {
		name string
		when time.Time
	}
	var tags []tagEntry

	iter, err := repo.Tags()
	if err != nil {
		return nil, err
	}
	err = iter.ForEach(func(ref *plumbing.Reference) error {
		name := ref.Name().Short()
		hash := ref.Hash()
		when := time.Time{}

		tagObj, err := repo.TagObject(hash)
		if err == nil {
			when = tagObj.Tagger.When
			commit, err := tagObj.Commit()
			if err == nil {
				when = commit.Committer.When
			}
		} else {
			commit, err := repo.CommitObject(hash)
			if err == nil {
				when = commit.Committer.When
			}
		}

		tags = append(tags, tagEntry{name: name, when: when})
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(tags, func(i, j int) bool {
		return tags[i].when.After(tags[j].when)
	})

	names := make([]string, len(tags))
	for i, t := range tags {
		names[i] = t.name
	}
	return names, nil
}

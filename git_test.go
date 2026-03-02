package main

import (
	"os"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// initTestRepo creates a temporary git repository with an initial commit.
func initTestRepo(t *testing.T) (*git.Repository, string) {
	t.Helper()
	dir := t.TempDir()

	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}

	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}

	// Create a file and commit
	os.WriteFile(dir+"/init.txt", []byte("init"), 0o644)
	wt.Add("init.txt")
	_, err = wt.Commit("Initial commit", &git.CommitOptions{
		Author: &object.Signature{
			Name:  "Test",
			Email: "test@test.com",
			When:  time.Now(),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	return repo, dir
}

func TestOpenRepo(t *testing.T) {
	_, dir := initTestRepo(t)

	repo, err := openRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if repo == nil {
		t.Error("expected non-nil repo")
	}
}

func TestOpenRepo_NotARepo(t *testing.T) {
	dir := t.TempDir()
	_, err := openRepo(dir)
	if err == nil {
		t.Error("expected error for non-repo directory")
	}
}

func TestCheckWorkspace_Clean(t *testing.T) {
	repo, _ := initTestRepo(t)

	if err := checkWorkspace(repo, testTree()); err != nil {
		t.Errorf("expected clean workspace, got: %v", err)
	}
}

func TestCheckWorkspace_Dirty(t *testing.T) {
	repo, dir := initTestRepo(t)

	// Modify tracked file
	os.WriteFile(dir+"/init.txt", []byte("modified"), 0o644)

	err := checkWorkspace(repo, testTree())
	if err == nil {
		t.Error("expected error for dirty workspace")
	}
}

func TestCheckWorkspace_UntrackedFiles(t *testing.T) {
	repo, dir := initTestRepo(t)

	// Create untracked file
	os.WriteFile(dir+"/untracked.txt", []byte("untracked"), 0o644)

	err := checkWorkspace(repo, testTree())
	if err == nil {
		t.Error("expected error for untracked files")
	}
}

func TestGetCurrentBranch(t *testing.T) {
	repo, _ := initTestRepo(t)

	branch, err := getCurrentBranch(repo)
	if err != nil {
		t.Fatal(err)
	}
	// Default branch for go-git PlainInit is "master"
	if branch != "master" {
		t.Errorf("branch = %q, want %q", branch, "master")
	}
}

func TestCheckTagExists_NotExists(t *testing.T) {
	repo, _ := initTestRepo(t)

	// Should succeed (no error) when tag doesn't exist
	if err := checkTagExists(repo, "v99.99.99", testTree()); err != nil {
		t.Errorf("expected no error for non-existent tag, got: %v", err)
	}
}

func TestCheckTagExists_Exists(t *testing.T) {
	repo, _ := initTestRepo(t)

	head, _ := repo.Head()
	_, err := repo.CreateTag("v1.0.0", head.Hash(), &git.CreateTagOptions{
		Tagger: &object.Signature{
			Name:  "Test",
			Email: "test@test.com",
			When:  time.Now(),
		},
		Message: "v1.0.0",
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := checkTagExists(repo, "v1.0.0", testTree()); err == nil {
		t.Error("expected error for existing tag")
	}
}

func TestGetPreviousVersion_NoTags(t *testing.T) {
	repo, _ := initTestRepo(t)

	ver, err := getPreviousVersion(repo)
	if err != nil {
		t.Fatal(err)
	}
	if ver != "" {
		t.Errorf("expected empty string for no tags, got %q", ver)
	}
}

func TestGetPreviousVersion_WithTag(t *testing.T) {
	repo, dir := initTestRepo(t)

	head, _ := repo.Head()
	_, err := repo.CreateTag("v0.1.0", head.Hash(), &git.CreateTagOptions{
		Tagger: &object.Signature{
			Name:  "Test",
			Email: "test@test.com",
			When:  time.Now(),
		},
		Message: "v0.1.0",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Add another commit after the tag
	wt, _ := repo.Worktree()
	os.WriteFile(dir+"/second.txt", []byte("second"), 0o644)
	wt.Add("second.txt")
	wt.Commit("Second commit", &git.CommitOptions{
		Author: &object.Signature{
			Name:  "Test",
			Email: "test@test.com",
			When:  time.Now(),
		},
	})

	ver, err := getPreviousVersion(repo)
	if err != nil {
		t.Fatal(err)
	}
	if ver != "v0.1.0" {
		t.Errorf("getPreviousVersion = %q, want %q", ver, "v0.1.0")
	}
}

func TestGetCommitsSince_All(t *testing.T) {
	repo, dir := initTestRepo(t)

	// Add more commits
	wt, _ := repo.Worktree()

	os.WriteFile(dir+"/a.txt", []byte("a"), 0o644)
	wt.Add("a.txt")
	wt.Commit("Commit A", &git.CommitOptions{
		Author: &object.Signature{Name: "Test", Email: "test@test.com", When: time.Now()},
	})

	os.WriteFile(dir+"/b.txt", []byte("b"), 0o644)
	wt.Add("b.txt")
	wt.Commit("Commit B", &git.CommitOptions{
		Author: &object.Signature{Name: "Test", Email: "test@test.com", When: time.Now()},
	})

	// No previous version → get all commits
	commits, err := getCommitsSince(repo, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) < 3 {
		t.Errorf("expected at least 3 commits, got %d", len(commits))
	}
}

func TestGetCommitsSince_AfterTag(t *testing.T) {
	repo, dir := initTestRepo(t)

	head, _ := repo.Head()
	_, err := repo.CreateTag("v0.1.0", head.Hash(), &git.CreateTagOptions{
		Tagger:  &object.Signature{Name: "Test", Email: "test@test.com", When: time.Now()},
		Message: "v0.1.0",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Add commits after tag
	wt, _ := repo.Worktree()
	os.WriteFile(dir+"/post-tag.txt", []byte("post"), 0o644)
	wt.Add("post-tag.txt")
	wt.Commit("Post-tag commit", &git.CommitOptions{
		Author: &object.Signature{Name: "Test", Email: "test@test.com", When: time.Now()},
	})

	commits, err := getCommitsSince(repo, "v0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 1 {
		t.Errorf("expected 1 commit after tag, got %d", len(commits))
	}
	if commits[0].Subject != "Post-tag commit" {
		t.Errorf("commit subject = %q, want %q", commits[0].Subject, "Post-tag commit")
	}
}

func TestParseCommit(t *testing.T) {
	tests := []struct {
		name     string
		message  string
		wantSubj string
		wantBody int
		wantHash int // length
	}{
		{
			name:     "subject only",
			message:  "Simple commit",
			wantSubj: "Simple commit",
			wantBody: 0,
		},
		{
			name:     "subject with body",
			message:  "Add feature\n\n- detail 1\n- detail 2\n",
			wantSubj: "Add feature",
			wantBody: 2,
		},
		{
			name:     "multiline body",
			message:  "Title\n\nFirst paragraph\n\nSecond paragraph",
			wantSubj: "Title",
			wantBody: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &object.Commit{
				Hash:    plumbing.NewHash("abcdef1234567890abcdef1234567890abcdef12"),
				Message: tt.message,
			}
			info := parseCommit(c)
			if info.Subject != tt.wantSubj {
				t.Errorf("Subject = %q, want %q", info.Subject, tt.wantSubj)
			}
			if len(info.BodyLines) != tt.wantBody {
				t.Errorf("len(BodyLines) = %d, want %d; body=%v", len(info.BodyLines), tt.wantBody, info.BodyLines)
			}
			if len(info.ShortHash) != 7 {
				t.Errorf("ShortHash length = %d, want 7", len(info.ShortHash))
			}
		})
	}
}

func TestGitAuthor_Defaults(t *testing.T) {
	repo, _ := initTestRepo(t)

	// Unset env vars for predictable behavior
	origName := os.Getenv("GIT_AUTHOR_NAME")
	origEmail := os.Getenv("GIT_AUTHOR_EMAIL")
	os.Unsetenv("GIT_AUTHOR_NAME")
	os.Unsetenv("GIT_AUTHOR_EMAIL")
	defer func() {
		if origName != "" {
			os.Setenv("GIT_AUTHOR_NAME", origName)
		}
		if origEmail != "" {
			os.Setenv("GIT_AUTHOR_EMAIL", origEmail)
		}
	}()

	name, email := gitAuthor(repo)
	// Should return defaults or git config values
	if name == "" {
		t.Error("expected non-empty author name")
	}
	if email == "" {
		t.Error("expected non-empty author email")
	}
}

func TestGitAuthor_EnvOverride(t *testing.T) {
	repo, _ := initTestRepo(t)

	origName := os.Getenv("GIT_AUTHOR_NAME")
	origEmail := os.Getenv("GIT_AUTHOR_EMAIL")
	defer func() {
		if origName != "" {
			os.Setenv("GIT_AUTHOR_NAME", origName)
		} else {
			os.Unsetenv("GIT_AUTHOR_NAME")
		}
		if origEmail != "" {
			os.Setenv("GIT_AUTHOR_EMAIL", origEmail)
		} else {
			os.Unsetenv("GIT_AUTHOR_EMAIL")
		}
	}()

	os.Setenv("GIT_AUTHOR_NAME", "Env Name")
	os.Setenv("GIT_AUTHOR_EMAIL", "env@test.com")

	name, email := gitAuthor(repo)
	if name != "Env Name" {
		t.Errorf("name = %q, want %q", name, "Env Name")
	}
	if email != "env@test.com" {
		t.Errorf("email = %q, want %q", email, "env@test.com")
	}
}

func TestAllTags(t *testing.T) {
	repo, dir := initTestRepo(t)

	wt, _ := repo.Worktree()

	// Create tagged commits at staggered times
	tags := []string{"v0.1.0", "v0.2.0", "v0.3.0"}
	for i, tag := range tags {
		fname := dir + "/" + tag + ".txt"
		os.WriteFile(fname, []byte(tag), 0o644)
		wt.Add(tag + ".txt")
		hash, err := wt.Commit("Release "+tag, &git.CommitOptions{
			Author: &object.Signature{
				Name:  "Test",
				Email: "test@test.com",
				When:  time.Now().Add(time.Duration(i) * time.Hour),
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = repo.CreateTag(tag, hash, &git.CreateTagOptions{
			Tagger: &object.Signature{
				Name:  "Test",
				Email: "test@test.com",
				When:  time.Now().Add(time.Duration(i) * time.Hour),
			},
			Message: tag,
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	result, err := allTags(repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 3 {
		t.Fatalf("expected 3 tags, got %d", len(result))
	}
	// Should be sorted newest first
	if result[0] != "v0.3.0" {
		t.Errorf("first tag = %q, want %q (newest first)", result[0], "v0.3.0")
	}
}

func TestResolveTagToCommit_Annotated(t *testing.T) {
	repo, _ := initTestRepo(t)

	head, _ := repo.Head()
	tagName := "v1.0.0"
	_, err := repo.CreateTag(tagName, head.Hash(), &git.CreateTagOptions{
		Tagger: &object.Signature{
			Name:  "Test",
			Email: "test@test.com",
			When:  time.Now(),
		},
		Message: tagName,
	})
	if err != nil {
		t.Fatal(err)
	}

	hash, err := resolveTagToCommit(repo, tagName)
	if err != nil {
		t.Fatal(err)
	}
	if hash != head.Hash() {
		t.Errorf("resolved hash = %s, want %s", hash, head.Hash())
	}
}

func TestResolveTagToCommit_Lightweight(t *testing.T) {
	repo, _ := initTestRepo(t)

	head, _ := repo.Head()
	tagName := "v0.0.1"
	// Create lightweight tag (no message/tagger)
	ref := plumbing.NewHashReference(plumbing.NewTagReferenceName(tagName), head.Hash())
	if err := repo.Storer.SetReference(ref); err != nil {
		t.Fatal(err)
	}

	hash, err := resolveTagToCommit(repo, tagName)
	if err != nil {
		t.Fatal(err)
	}
	if hash != head.Hash() {
		t.Errorf("resolved hash = %s, want %s", hash, head.Hash())
	}
}

func TestResolveTagToCommit_NotFound(t *testing.T) {
	repo, _ := initTestRepo(t)

	_, err := resolveTagToCommit(repo, "vNOPE")
	if err == nil {
		t.Error("expected error for non-existent tag")
	}
}

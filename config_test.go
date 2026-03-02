package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlatformString(t *testing.T) {
	tests := []struct {
		p    Platform
		want string
	}{
		{Platform{"linux", "amd64"}, "linux/amd64"},
		{Platform{"darwin", "arm64"}, "darwin/arm64"},
		{Platform{"windows", "386"}, "windows/386"},
	}
	for _, tt := range tests {
		if got := tt.p.String(); got != tt.want {
			t.Errorf("Platform.String() = %q, want %q", got, tt.want)
		}
	}
}

func TestParsePlatforms(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []Platform
	}{
		{
			name:  "single",
			input: "linux/amd64",
			want:  []Platform{{"linux", "amd64"}},
		},
		{
			name:  "multiple",
			input: "linux/amd64,darwin/arm64,windows/386",
			want:  []Platform{{"linux", "amd64"}, {"darwin", "arm64"}, {"windows", "386"}},
		},
		{
			name:  "with spaces",
			input: " linux/amd64 , darwin/arm64 ",
			want:  []Platform{{"linux", "amd64"}, {"darwin", "arm64"}},
		},
		{
			name:  "trailing comma",
			input: "linux/amd64,",
			want:  []Platform{{"linux", "amd64"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parsePlatforms(tt.input)
			if len(got) != len(tt.want) {
				t.Fatalf("parsePlatforms(%q) returned %d platforms, want %d", tt.input, len(got), len(tt.want))
			}
			for i, p := range got {
				if p != tt.want[i] {
					t.Errorf("parsePlatforms(%q)[%d] = %v, want %v", tt.input, i, p, tt.want[i])
				}
			}
		})
	}
}

func TestDefaultPlatformsCount(t *testing.T) {
	if len(DefaultPlatforms) != 9 {
		t.Errorf("DefaultPlatforms has %d entries, want 9", len(DefaultPlatforms))
	}
}

func TestParseGoMod(t *testing.T) {
	dir := t.TempDir()

	gomod := "module github.com/ardnew/lsi\n\ngo 1.24\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("auto-detect project name and owner/repo", func(t *testing.T) {
		cfg := &Config{Dir: dir}
		if err := parseGoMod(cfg); err != nil {
			t.Fatal(err)
		}
		if cfg.ModulePath != "github.com/ardnew/lsi" {
			t.Errorf("ModulePath = %q, want %q", cfg.ModulePath, "github.com/ardnew/lsi")
		}
		if cfg.ProjectName != "lsi" {
			t.Errorf("ProjectName = %q, want %q", cfg.ProjectName, "lsi")
		}
		if cfg.Owner != "ardnew" {
			t.Errorf("Owner = %q, want %q", cfg.Owner, "ardnew")
		}
		if cfg.Repo != "lsi" {
			t.Errorf("Repo = %q, want %q", cfg.Repo, "lsi")
		}
	})

	t.Run("project name override preserved", func(t *testing.T) {
		cfg := &Config{Dir: dir, ProjectName: "custom"}
		if err := parseGoMod(cfg); err != nil {
			t.Fatal(err)
		}
		if cfg.ProjectName != "custom" {
			t.Errorf("ProjectName = %q, want %q (override should be preserved)", cfg.ProjectName, "custom")
		}
	})

	t.Run("non-github module path", func(t *testing.T) {
		dir2 := t.TempDir()
		gomod2 := "module example.com/myproject\n\ngo 1.24\n"
		os.WriteFile(filepath.Join(dir2, "go.mod"), []byte(gomod2), 0o644)
		cfg := &Config{Dir: dir2}
		if err := parseGoMod(cfg); err != nil {
			t.Fatal(err)
		}
		if cfg.ProjectName != "myproject" {
			t.Errorf("ProjectName = %q, want %q", cfg.ProjectName, "myproject")
		}
		if cfg.Owner != "" {
			t.Errorf("Owner = %q, want empty for non-github module", cfg.Owner)
		}
	})

	t.Run("missing go.mod", func(t *testing.T) {
		cfg := &Config{Dir: t.TempDir()}
		if err := parseGoMod(cfg); err == nil {
			t.Error("expected error for missing go.mod")
		}
	})
}

func TestDetectExtraFiles(t *testing.T) {
	dir := t.TempDir()

	for _, name := range []string{"README.md", "LICENSE", "CHANGELOG.md", "main.go", "go.mod"} {
		os.WriteFile(filepath.Join(dir, name), []byte("test"), 0o644)
	}
	os.MkdirAll(filepath.Join(dir, "README_dir"), 0o755)

	files := detectExtraFiles(dir)

	found := make(map[string]bool)
	for _, f := range files {
		found[filepath.Base(f)] = true
	}

	if !found["README.md"] {
		t.Error("expected README.md to be detected")
	}
	if !found["LICENSE"] {
		t.Error("expected LICENSE to be detected")
	}
	if !found["CHANGELOG.md"] {
		t.Error("expected CHANGELOG.md to be detected")
	}
	if found["main.go"] {
		t.Error("main.go should not be detected as extra file")
	}
	if found["go.mod"] {
		t.Error("go.mod should not be detected as extra file")
	}
}

func TestDetectExtraFiles_Empty(t *testing.T) {
	dir := t.TempDir()
	files := detectExtraFiles(dir)
	if len(files) != 0 {
		t.Errorf("expected 0 files, got %d", len(files))
	}
}

func TestDetectExtraFiles_CaseVariants(t *testing.T) {
	dir := t.TempDir()

	for _, name := range []string{"readme.txt", "license.md", "NOTICE"} {
		os.WriteFile(filepath.Join(dir, name), []byte("test"), 0o644)
	}

	files := detectExtraFiles(dir)
	found := make(map[string]bool)
	for _, f := range files {
		found[filepath.Base(f)] = true
	}

	if !found["readme.txt"] {
		t.Error("expected readme.txt to be detected")
	}
	if !found["license.md"] {
		t.Error("expected license.md to be detected")
	}
	if !found["NOTICE"] {
		t.Error("expected NOTICE to be detected")
	}
}

func TestResolveExtraFiles(t *testing.T) {
	dir := t.TempDir()

	os.WriteFile(filepath.Join(dir, "README.md"), []byte("readme"), 0o644)
	os.WriteFile(filepath.Join(dir, "LICENSE"), []byte("license"), 0o644)
	os.WriteFile(filepath.Join(dir, "extra.txt"), []byte("extra"), 0o644)

	t.Run("auto-detect + manual includes", func(t *testing.T) {
		cfg := &Config{
			Dir:        dir,
			ExtraFiles: []string{filepath.Join(dir, "extra.txt")},
		}
		if err := resolveExtraFiles(cfg); err != nil {
			t.Fatal(err)
		}
		if len(cfg.ResolvedExtras) < 3 {
			t.Errorf("expected at least 3 resolved extras, got %d", len(cfg.ResolvedExtras))
		}
		count := 0
		for _, f := range cfg.ResolvedExtras {
			if filepath.Base(f) == "extra.txt" {
				count++
			}
		}
		if count != 1 {
			t.Errorf("extra.txt appears %d times, want 1", count)
		}
	})

	t.Run("no-extras disables auto-detection", func(t *testing.T) {
		cfg := &Config{
			Dir:             dir,
			NoDefaultExtras: true,
			ExtraFiles:      []string{filepath.Join(dir, "extra.txt")},
		}
		if err := resolveExtraFiles(cfg); err != nil {
			t.Fatal(err)
		}
		if len(cfg.ResolvedExtras) != 1 {
			t.Errorf("expected 1 resolved extra with no-extras, got %d", len(cfg.ResolvedExtras))
		}
	})

	t.Run("nonexistent file errors", func(t *testing.T) {
		cfg := &Config{
			Dir:             dir,
			NoDefaultExtras: true,
			ExtraFiles:      []string{filepath.Join(dir, "nonexistent.txt")},
		}
		if err := resolveExtraFiles(cfg); err == nil {
			t.Error("expected error for nonexistent file")
		}
	})

	t.Run("directory rejected", func(t *testing.T) {
		subdir := filepath.Join(dir, "subdir")
		os.MkdirAll(subdir, 0o755)
		cfg := &Config{
			Dir:             dir,
			NoDefaultExtras: true,
			ExtraFiles:      []string{subdir},
		}
		if err := resolveExtraFiles(cfg); err == nil {
			t.Error("expected error for directory include")
		}
	})
}

func TestStringSliceFlag(t *testing.T) {
	var f stringSliceFlag

	f.Set("a")
	f.Set("b")
	f.Set("c")

	if len(f) != 3 {
		t.Fatalf("expected 3 items, got %d", len(f))
	}
	if f[0] != "a" || f[1] != "b" || f[2] != "c" {
		t.Errorf("unexpected values: %v", f)
	}

	s := f.String()
	if s != "a, b, c" {
		t.Errorf("String() = %q, want %q", s, "a, b, c")
	}
}

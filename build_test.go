package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopyFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "original.txt")
	dst := filepath.Join(dir, "copy.txt")

	content := "hello world\nline two\n"
	os.WriteFile(src, []byte(content), 0o644)

	if err := copyFile(src, dst); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != content {
		t.Errorf("copied content = %q, want %q", string(got), content)
	}
}

func TestCopyFile_NonexistentSrc(t *testing.T) {
	dir := t.TempDir()
	err := copyFile(filepath.Join(dir, "nope.txt"), filepath.Join(dir, "out.txt"))
	if err == nil {
		t.Error("expected error for nonexistent source")
	}
}

func TestCopyExtraFiles(t *testing.T) {
	dir := t.TempDir()
	destDir := t.TempDir()

	files := []string{"README.md", "LICENSE"}
	var paths []string
	for _, name := range files {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte("content of "+name), 0o644)
		paths = append(paths, p)
	}

	if err := copyExtraFiles(destDir, paths); err != nil {
		t.Fatal(err)
	}

	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(destDir, name))
		if err != nil {
			t.Errorf("expected %s to exist in dest dir: %v", name, err)
			continue
		}
		if string(data) != "content of "+name {
			t.Errorf("%s content = %q, want %q", name, string(data), "content of "+name)
		}
	}
}

func TestCreateTarGz_Roundtrip(t *testing.T) {
	// Create source directory with files
	srcDir := t.TempDir()
	innerDir := filepath.Join(srcDir, "myproject-v1.0.0-linux-amd64")
	os.MkdirAll(innerDir, 0o755)

	fileContents := map[string]string{
		"mybinary":  "fake-binary-data",
		"README.md": "# My Project",
		"LICENSE":   "MIT License",
	}
	for name, content := range fileContents {
		os.WriteFile(filepath.Join(innerDir, name), []byte(content), 0o644)
	}

	// Create archive
	archivePath := filepath.Join(srcDir, "test.tar.gz")
	if err := createTarGz(archivePath, innerDir); err != nil {
		t.Fatal(err)
	}

	// Verify archive exists and is non-empty
	info, err := os.Stat(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Error("archive is empty")
	}

	// Extract and verify contents
	extractedFiles := extractTarGz(t, archivePath)

	for name, content := range fileContents {
		found := false
		for entryName, entryContent := range extractedFiles {
			if strings.HasSuffix(entryName, "/"+name) || entryName == name {
				found = true
				if entryContent != content {
					t.Errorf("file %s content = %q, want %q", name, entryContent, content)
				}
				break
			}
		}
		if !found {
			t.Errorf("file %s not found in archive; found: %v", name, keys(extractedFiles))
		}
	}
}

func TestCreateZip_Roundtrip(t *testing.T) {
	srcDir := t.TempDir()
	innerDir := filepath.Join(srcDir, "myproject-v1.0.0-windows-amd64")
	os.MkdirAll(innerDir, 0o755)

	fileContents := map[string]string{
		"mybinary.exe": "fake-exe-data",
		"README.md":    "# My Project",
		"LICENSE":      "MIT License",
	}
	for name, content := range fileContents {
		os.WriteFile(filepath.Join(innerDir, name), []byte(content), 0o644)
	}

	archivePath := filepath.Join(srcDir, "test.zip")
	if err := createZip(archivePath, innerDir); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Error("archive is empty")
	}

	// Extract and verify
	extractedFiles := extractZip(t, archivePath)

	for name, content := range fileContents {
		found := false
		for entryName, entryContent := range extractedFiles {
			if strings.HasSuffix(entryName, "/"+name) || entryName == name {
				found = true
				if entryContent != content {
					t.Errorf("file %s content = %q, want %q", name, entryContent, content)
				}
				break
			}
		}
		if !found {
			t.Errorf("file %s not found in archive; found: %v", name, keys(extractedFiles))
		}
	}
}

func TestCreateTarGz_EmptyDir(t *testing.T) {
	srcDir := t.TempDir()
	innerDir := filepath.Join(srcDir, "empty-dir")
	os.MkdirAll(innerDir, 0o755)

	archivePath := filepath.Join(srcDir, "empty.tar.gz")
	if err := createTarGz(archivePath, innerDir); err != nil {
		t.Fatal(err)
	}

	info, _ := os.Stat(archivePath)
	if info.Size() == 0 {
		t.Error("archive should not be zero-length even for empty dir")
	}
}

func TestCreateZip_EmptyDir(t *testing.T) {
	srcDir := t.TempDir()
	innerDir := filepath.Join(srcDir, "empty-dir")
	os.MkdirAll(innerDir, 0o755)

	archivePath := filepath.Join(srcDir, "empty.zip")
	if err := createZip(archivePath, innerDir); err != nil {
		t.Fatal(err)
	}

	info, _ := os.Stat(archivePath)
	if info.Size() == 0 {
		t.Error("archive should not be zero-length even for empty dir")
	}
}

// --- helpers ---

func extractTarGz(t *testing.T, path string) map[string]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	gr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer gr.Close()

	tr := tar.NewReader(gr)
	result := make(map[string]string)

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Typeflag == tar.TypeDir {
			continue
		}
		data, _ := io.ReadAll(tr)
		result[hdr.Name] = string(data)
	}
	return result
}

func extractZip(t *testing.T, path string) map[string]string {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	result := make(map[string]string)
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(rc)
		rc.Close()
		result[f.Name] = string(data)
	}
	return result
}

func keys(m map[string]string) []string {
	k := make([]string, 0, len(m))
	for key := range m {
		k = append(k, key)
	}
	return k
}

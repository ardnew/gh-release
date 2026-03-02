package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// buildBinary compiles the Go binary for the given platform.
// It returns the path to the built binary.
func buildBinary(cfg *Config, p Platform, version string) (string, error) {
	binaryName := cfg.ProjectName
	if p.OS == "windows" {
		binaryName += ".exe"
	}

	platformDir := filepath.Join(cfg.DistDir, fmt.Sprintf("%s-%s-%s-%s",
		cfg.ProjectName, version, p.OS, p.Arch))

	if err := os.MkdirAll(platformDir, 0o755); err != nil {
		return "", fmt.Errorf("creating platform dir: %w", err)
	}

	outputPath := filepath.Join(platformDir, binaryName)

	// Construct ldflags
	ldflags := fmt.Sprintf("-X main.version=%s", version)
	if cfg.Strip {
		ldflags = fmt.Sprintf("-s -w %s", ldflags)
	}
	if cfg.LDFlags != "" {
		ldflags += " " + cfg.LDFlags
	}

	cmd := exec.Command("go", "build",
		"-ldflags="+ldflags,
		"-o", outputPath,
		".",
	)
	cmd.Dir = cfg.Dir
	cmd.Env = append(os.Environ(),
		"GOOS="+p.OS,
		"GOARCH="+p.Arch,
		"CGO_ENABLED=0",
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("build failed for %s/%s: %w", p.OS, p.Arch, err)
	}

	return platformDir, nil
}

// copyExtraFiles copies resolved extra files into the platform directory.
func copyExtraFiles(platformDir string, extras []string) error {
	for _, src := range extras {
		dst := filepath.Join(platformDir, filepath.Base(src))
		if err := copyFile(src, dst); err != nil {
			return fmt.Errorf("copying %s: %w", filepath.Base(src), err)
		}
	}
	return nil
}

// copyFile copies a single file from src to dst.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

// createTarGz creates a .tar.gz archive of the given directory.
func createTarGz(archivePath, sourceDir string) error {
	f, err := os.Create(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gw := gzip.NewWriter(f)
	defer gw.Close()

	tw := tar.NewWriter(gw)
	defer tw.Close()

	baseDir := filepath.Base(sourceDir)

	return filepath.Walk(sourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Create tar header
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}

		// Use relative path with the base directory prefix
		relPath, err := filepath.Rel(filepath.Dir(sourceDir), path)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(relPath)

		if info.IsDir() {
			header.Name += "/"
		}

		// Preserve the base directory name
		if !strings.HasPrefix(header.Name, baseDir) {
			return nil
		}

		if err := tw.WriteHeader(header); err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()

		_, err = io.Copy(tw, file)
		return err
	})
}

// createZip creates a .zip archive of the given directory.
func createZip(archivePath, sourceDir string) error {
	f, err := os.Create(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	defer zw.Close()

	baseDir := filepath.Base(sourceDir)

	return filepath.Walk(sourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		relPath, err := filepath.Rel(filepath.Dir(sourceDir), path)
		if err != nil {
			return err
		}
		relPath = filepath.ToSlash(relPath)

		if !strings.HasPrefix(relPath, baseDir) {
			return nil
		}

		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = relPath
		header.Method = zip.Deflate

		w, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}

		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()

		_, err = io.Copy(w, file)
		return err
	})
}

// buildDistributions builds binaries and archives for all configured platforms.
// It returns the list of archive paths for upload.
func buildDistributions(cfg *Config, version string, tree *TreeLogger) ([]string, error) {
	// Clean and create dist directory
	if err := os.RemoveAll(cfg.DistDir); err != nil {
		return nil, fmt.Errorf("cleaning dist dir: %w", err)
	}
	if err := os.MkdirAll(cfg.DistDir, 0o755); err != nil {
		return nil, fmt.Errorf("creating dist dir: %w", err)
	}

	var archives []string

	for i, p := range cfg.Platforms {
		isLastPlatform := i == len(cfg.Platforms)-1

		// Build binary
		platformDir, err := buildBinary(cfg, p, version)
		if err != nil {
			tree.StepFail(fmt.Sprintf("%s/%s", p.OS, p.Arch), isLastPlatform)
			return nil, err
		}

		// Copy extra files into platform directory
		if err := copyExtraFiles(platformDir, cfg.ResolvedExtras); err != nil {
			tree.StepFail(fmt.Sprintf("%s/%s", p.OS, p.Arch), isLastPlatform)
			return nil, fmt.Errorf("copying extras for %s: %w", p, err)
		}

		// Create archive
		var archivePath string
		if p.OS == "windows" {
			archivePath = platformDir + ".zip"
			if err := createZip(archivePath, platformDir); err != nil {
				tree.StepFail(fmt.Sprintf("%s/%s", p.OS, p.Arch), isLastPlatform)
				return nil, fmt.Errorf("creating zip for %s: %w", p, err)
			}
		} else {
			archivePath = platformDir + ".tar.gz"
			if err := createTarGz(archivePath, platformDir); err != nil {
				tree.StepFail(fmt.Sprintf("%s/%s", p.OS, p.Arch), isLastPlatform)
				return nil, fmt.Errorf("creating tar.gz for %s: %w", p, err)
			}
		}

		// Print platform with archive as sub-step
		tree.BeginStep(fmt.Sprintf("%s/%s", p.OS, p.Arch), isLastPlatform)
		tree.Step(filepath.Base(archivePath), true)
		tree.EndStep()

		archives = append(archives, archivePath)
	}

	return archives, nil
}

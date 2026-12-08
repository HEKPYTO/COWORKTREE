package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

type FixtureConfig struct {
	Tracked      int
	Payload      int
	TrackedBytes int64
	PayloadBytes int64
	SparseBytes  int64
	DeepDepth    int
	Adds         int
	SizeMatrix   bool
}

func DefaultFixtureConfig() FixtureConfig {
	return FixtureConfig{
		Tracked:      300,
		Payload:      4000,
		TrackedBytes: 128 * 1024,
		PayloadBytes: 32 * 1024,
		SparseBytes:  50 * 1024 * 1024,
		Adds:         1,
	}
}

func trackedRelPath(idx int, depth int) string {
	parts := make([]string, 0, depth+1)
	n := idx
	for range depth {
		parts = append(parts, fmt.Sprintf("d%02d", n%100))
		n /= 100
	}
	parts = append(parts, fmt.Sprintf("tracked_%04d.bin", idx))
	return filepath.Join(parts...)
}

func fixtureFileSize(idx int, matrix bool, base int64) int64 {
	if !matrix {
		return base
	}
	switch idx % 5 {
	case 0:
		return 0
	case 1:
		return 1
	case 2:
		return 4096
	case 3:
		return 128 * 1024
	default:
		return 1024 * 1024
	}
}

func ExpectedPayloadRegular(cfg FixtureConfig) int64 {
	return int64(cfg.Payload) + 3
}

func fillBlock(block []byte) {
	for i := range block {
		block[i] = byte(i*31 + 7)
	}
}

func writeRepeated(path string, block []byte, size int64) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	remaining := size
	for remaining > 0 {
		chunk := block
		if int64(len(chunk)) > remaining {
			chunk = block[:remaining]
		}
		if _, err := f.Write(chunk); err != nil {
			return err
		}
		remaining -= int64(len(chunk))
	}
	return f.Close()
}

func setXattr(path string) {
	switch runtime.GOOS {
	case "darwin":
		_ = exec.Command("xattr", "-w", "user.fixture", "yes", path).Run()
	case "linux":
		_ = exec.Command("setfattr", "-n", "user.fixture", "-v", "yes", path).Run()
	}
}

func runGit(dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %v: %w: %s", args, err, out)
	}
	return nil
}

func GenerateFixture(root string, cfg FixtureConfig) error {
	srcDir := filepath.Join(root, "src")
	pkgDir := filepath.Join(root, "node_modules", "pkg")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		return err
	}
	block := make([]byte, 4096)
	fillBlock(block)
	for idx := range make([]struct{}, cfg.Tracked) {
		path := filepath.Join(srcDir, trackedRelPath(idx, cfg.DeepDepth))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := writeRepeated(path, block, fixtureFileSize(idx, cfg.SizeMatrix, cfg.TrackedBytes)); err != nil {
			return err
		}
	}
	for idx := range make([]struct{}, cfg.Payload) {
		name := fmt.Sprintf("f%05d.dat", idx)
		if err := writeRepeated(filepath.Join(pkgDir, name), block, fixtureFileSize(idx, cfg.SizeMatrix, cfg.PayloadBytes)); err != nil {
			return err
		}
	}
	first := filepath.Join(pkgDir, "f00000.dat")
	if err := os.Link(first, filepath.Join(pkgDir, "f00000_hardlink.dat")); err != nil {
		return err
	}
	if err := os.Symlink("f00000.dat", filepath.Join(pkgDir, "link_rel")); err != nil && runtime.GOOS != "windows" {
		return err
	}
	absTarget := filepath.Join(pkgDir, "f00001.dat")
	if err := os.Symlink(absTarget, filepath.Join(pkgDir, "link_abs")); err != nil && runtime.GOOS != "windows" {
		return err
	}
	sparse, err := os.Create(filepath.Join(pkgDir, "sparse.dat"))
	if err != nil {
		return err
	}
	if err := sparse.Truncate(cfg.SparseBytes); err != nil {
		sparse.Close()
		return err
	}
	if err := sparse.Close(); err != nil {
		return err
	}
	setXattr(filepath.Join(pkgDir, "f00003.dat"))
	execPath := filepath.Join(pkgDir, "exec.sh")
	if err := os.WriteFile(execPath, []byte("#!/bin/sh\necho fixture\n"), 0o755); err != nil {
		return err
	}
	venvBin := filepath.Join(root, "venv", "bin")
	if err := os.MkdirAll(venvBin, 0o755); err != nil {
		return err
	}
	tool := "#!" + filepath.Join(venvBin, "python") + "\nprint(1)\n"
	if err := os.WriteFile(filepath.Join(venvBin, "tool"), []byte(tool), 0o755); err != nil {
		return err
	}
	activate := "VIRTUAL_ENV=\"" + filepath.Join(root, "venv") + "\"\n"
	if err := os.WriteFile(filepath.Join(venvBin, "activate"), []byte(activate), 0o644); err != nil {
		return err
	}
	cfgText := "home = " + venvBin + "\n"
	if err := os.WriteFile(filepath.Join(root, "venv", "pyvenv.cfg"), []byte(cfgText), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("SECRET=fixture\n"), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("node_modules/\nvenv/\n.env\n"), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, ".worktreeinclude"), []byte("node_modules/\n"), 0o644); err != nil {
		return err
	}
	if err := runGit(root, "init", "-q"); err != nil {
		return err
	}
	if err := runGit(root, "config", "user.email", "bench@example.invalid"); err != nil {
		return err
	}
	if err := runGit(root, "config", "user.name", "Bench"); err != nil {
		return err
	}
	if err := runGit(root, "add", "src", ".gitignore", ".worktreeinclude"); err != nil {
		return err
	}
	return runGit(root, "commit", "-q", "-m", "fixture")
}

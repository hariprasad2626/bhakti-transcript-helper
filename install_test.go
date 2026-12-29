package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestIsManagedInstallDir(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, installFolderName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if isManagedInstallDir(dir) {
		t.Fatal("folder without marker must not count as managed")
	}
	if err := os.WriteFile(filepath.Join(dir, installMarkerName), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !isManagedInstallDir(dir) {
		t.Fatal("folder with marker must count as managed")
	}
	other := filepath.Join(root, "Downloads")
	_ = os.MkdirAll(other, 0o755)
	_ = os.WriteFile(filepath.Join(other, installMarkerName), []byte("ok"), 0o644)
	if isManagedInstallDir(other) {
		t.Fatal("a differently named folder must not count as managed")
	}
}

func TestPrepareInstallCreatesFolderAndCopiesFiles(t *testing.T) {
	srcDir := t.TempDir()
	exeName := "BhaktiTranscriptHelper.exe"
	if runtime.GOOS != "windows" {
		exeName = "bhakti-transcript-helper-linux"
	}
	srcExe := filepath.Join(srcDir, exeName)
	srcYtDlp := filepath.Join(srcDir, ytDlpName())
	if err := os.WriteFile(srcExe, []byte("helper-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcYtDlp, []byte("yt-dlp-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	target, dir, err := prepareInstall(parent, srcExe)
	if err != nil {
		t.Fatalf("prepareInstall: %v", err)
	}
	if want := filepath.Join(parent, installFolderName, exeName); target != want {
		t.Fatalf("target = %q, want %q", target, want)
	}
	if dir != filepath.Join(parent, installFolderName) {
		t.Fatalf("dir = %q", dir)
	}
	if !isManagedInstallDir(dir) {
		t.Fatal("new folder must be marked as managed")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "helper-binary" {
		t.Fatalf("helper copy = %q, %v", got, err)
	}
	gotYt, err := os.ReadFile(filepath.Join(dir, ytDlpName()))
	if err != nil || string(gotYt) != "yt-dlp-binary" {
		t.Fatalf("yt-dlp copy = %q, %v", gotYt, err)
	}
	// A second call is idempotent (keeps the existing managed copy).
	if err := os.WriteFile(srcExe, []byte("newer-download"), 0o755); err != nil {
		t.Fatal(err)
	}
	target2, _, err := prepareInstall(parent, srcExe)
	if err != nil || target2 != target {
		t.Fatalf("second prepareInstall: %q, %v", target2, err)
	}
	got2, _ := os.ReadFile(target)
	if string(got2) != "helper-binary" {
		t.Fatalf("existing managed copy was overwritten: %q", got2)
	}
}

func TestPrepareInstallRejectsMissingParent(t *testing.T) {
	if _, _, err := prepareInstall(filepath.Join(t.TempDir(), "does-not-exist"), "x"); err == nil {
		t.Fatal("expected an error for a missing parent folder")
	}
	if _, _, err := prepareInstall("", "x"); err == nil {
		t.Fatal("expected an error for an empty folder")
	}
}

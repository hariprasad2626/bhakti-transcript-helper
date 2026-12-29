package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestIsManagedInstallDir(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{installFolderName, legacyInstallFolderName} {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if !isManagedInstallDir(dir) {
			t.Fatalf("%q must count as the helper's folder (no marker file needed)", name)
		}
	}
	for _, name := range []string{"Downloads", "BhaktiTranscriptHelper-old", ""} {
		dir := filepath.Join(root, name)
		if name == "" {
			dir = root
		}
		_ = os.MkdirAll(dir, 0o755)
		if isManagedInstallDir(dir) {
			t.Fatalf("%q must not count as managed", name)
		}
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
	wantDir := filepath.Join(parent, "Bhakti Transcript Helper")
	if dir != wantDir {
		t.Fatalf("dir = %q, want %q", dir, wantDir)
	}
	if !isManagedInstallDir(dir) {
		t.Fatal("new folder must count as managed")
	}
	if _, err := os.Stat(filepath.Join(dir, legacyMarkerName)); !os.IsNotExist(err) {
		t.Fatal("v1.3.0 must not create the old marker file")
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

func TestPrepareInstallRemovesLegacyMarker(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, installFolderName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, legacyMarkerName)
	if err := os.WriteFile(marker, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	srcExe := filepath.Join(t.TempDir(), "BhaktiTranscriptHelper.exe")
	if err := os.WriteFile(srcExe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := prepareInstall(parent, srcExe); err != nil {
		t.Fatalf("prepareInstall: %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("the leftover v1.2.0 marker must be removed")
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

func TestSourceFilesToRemove(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()
	exe := filepath.Join(srcDir, "BhaktiTranscriptHelper.exe")
	if err := os.WriteFile(exe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	yt := filepath.Join(srcDir, ytDlpName())
	if err := os.WriteFile(yt, []byte("yt"), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dstDir, "BhaktiTranscriptHelper.exe")
	got := sourceFilesToRemove(exe, target, srcDir, dstDir)
	if len(got) != 2 {
		t.Fatalf("expected helper + yt-dlp leftovers, got %v", got)
	}
	// Same directory: nothing to clean.
	if same := sourceFilesToRemove(target, target, dstDir, dstDir); len(same) != 0 {
		t.Fatalf("same folder must not queue deletes, got %v", same)
	}
	// A random file never qualifies for removal.
	if bad := parseRemoveFiles(filepath.Join(srcDir, "holiday-photo.jpg"), ""); len(bad) != 0 {
		t.Fatalf("unrelated files must never be removed, got %v", bad)
	}
}

func TestParseRemoveFiles(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "BhaktiTranscriptHelper.exe")
	yt := filepath.Join(dir, "yt-dlp.exe")
	other := filepath.Join(dir, "notes.txt")
	raw := exe + "|" + yt + "|" + other
	got := parseRemoveFiles(raw, exe)
	if len(got) != 1 || filepath.Base(got[0]) != "yt-dlp.exe" {
		t.Fatalf("parseRemoveFiles = %v, want only yt-dlp.exe", got)
	}
}

func TestRemoveFilesWithRetryDeletes(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.tmp")
	b := filepath.Join(dir, "b.tmp")
	_ = os.WriteFile(a, []byte("a"), 0o644)
	_ = os.WriteFile(b, []byte("b"), 0o644)
	removeFilesWithRetry([]string{a, b, filepath.Join(dir, "missing.tmp")}, 2, 1)
	if _, err := os.Stat(a); !os.IsNotExist(err) {
		t.Fatal("a.tmp should be deleted")
	}
	if _, err := os.Stat(b); !os.IsNotExist(err) {
		t.Fatal("b.tmp should be deleted")
	}
}

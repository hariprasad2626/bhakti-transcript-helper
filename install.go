// Phase 83 (helper v1.2.0) + Phase 85 (v1.3.0) - "choose where the helper lives".
//
// The org's request (2026-12-29): keep the helper, yt-dlp and every update
// together in ONE clean folder. The website (Phase 85) already writes the
// helper straight into "Bhakti Transcript Helper" when the browser supports
// choosing a folder; this installer is the fallback for browsers that cannot
// (and the cleanup path for older downloads):
//
//   - a first run from Downloads asks for a parent folder (unless
//     BHAKTI_HELPER_INSTALL_DIR is set),
//   - creates <chosen>/Bhakti Transcript Helper,
//   - copies the helper and any already-downloaded yt-dlp there,
//   - starts that copy and exits,
//   - the new copy deletes the leftover download files (Downloads stays clean).
//
// v1.3.0 - the old hidden marker file (.bhakti-transcript-helper) is GONE.
// A folder is recognised by its name ("Bhakti Transcript Helper", or the
// legacy "BhaktiTranscriptHelper"), so the only visible files are the helper
// itself and yt-dlp. Old marker files are removed on start.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	installFolderName       = "Bhakti Transcript Helper"
	legacyInstallFolderName = "BhaktiTranscriptHelper"
	legacyMarkerName        = ".bhakti-transcript-helper"

	installedEnv   = "BHAKTI_HELPER_INSTALLED"
	removeFilesEnv = "BHAKTI_HELPER_REMOVE_FILES"
)

// isInstallFolderName reports whether name is the helper's dedicated folder
// (the current friendly name or the v1.2.0 legacy name).
func isInstallFolderName(name string) bool {
	return name == installFolderName || name == legacyInstallFolderName
}

// isManagedInstallDir reports whether dir is a helper folder (created by the
// website's folder flow or by this installer). No marker file is needed: the
// folder name itself is the marker.
func isManagedInstallDir(dir string) bool {
	clean := filepath.Clean(dir)
	return isInstallFolderName(filepath.Base(clean))
}

// targetInstallDir is the dedicated subfolder created under the user's
// chosen parent folder.
func targetInstallDir(parent string) string {
	return filepath.Join(strings.TrimSpace(parent), installFolderName)
}

// cleanupLegacyMarker removes the v1.2.0 marker file from dir, if present
// (best-effort). v1.3.0 no longer creates it.
func cleanupLegacyMarker(dir string) {
	if dir == "" {
		return
	}
	_ = os.Remove(filepath.Join(dir, legacyMarkerName))
}

// copyFile copies src to dst (creating dst's parent) with the given mode.
func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// prepareInstall creates <parent>/Bhakti Transcript Helper, puts the helper
// executable there (if it is not already there), copies any already
// downloaded yt-dlp next to it, and returns the executable path to launch and
// the folder path.
func prepareInstall(parent, exePath string) (string, string, error) {
	parent = strings.TrimSpace(parent)
	if parent == "" {
		return "", "", errors.New("no folder chosen")
	}
	info, err := os.Stat(parent)
	if err != nil {
		return "", "", fmt.Errorf("chosen folder is not available: %w", err)
	}
	if !info.IsDir() {
		return "", "", errors.New("chosen path is not a folder")
	}
	exeAbs, err := filepath.Abs(exePath)
	if err != nil {
		return "", "", err
	}
	dir := targetInstallDir(parent)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	target := filepath.Join(dir, filepath.Base(exeAbs))
	if filepath.Clean(exeAbs) != filepath.Clean(target) {
		if _, statErr := os.Stat(target); errors.Is(statErr, os.ErrNotExist) {
			if err := copyFile(exeAbs, target, 0o755); err != nil {
				return "", "", fmt.Errorf("copying the helper: %w", err)
			}
		} else if statErr != nil {
			return "", "", statErr
		}
		// Copy an already downloaded yt-dlp if one sits beside the source
		// helper and the destination does not have one yet.
		srcYtDlp := filepath.Join(filepath.Dir(exeAbs), ytDlpName())
		dstYtDlp := filepath.Join(dir, ytDlpName())
		if _, e := os.Stat(dstYtDlp); errors.Is(e, os.ErrNotExist) {
			if _, s := os.Stat(srcYtDlp); s == nil {
				_ = copyFile(srcYtDlp, dstYtDlp, 0o755)
			}
		}
	}
	cleanupLegacyMarker(dir)
	return target, dir, nil
}

// isRemovableSourceName whitelists the only files the installer may delete
// from the original download folder: a helper binary or yt-dlp. Nothing else
// in Downloads is ever touched.
func isRemovableSourceName(name string) bool {
	switch name {
	case "BhaktiTranscriptHelper.exe",
		"bhakti-transcript-helper-linux",
		"bhakti-transcript-helper-linux-arm64",
		"bhakti-transcript-helper-macos-arm64",
		"bhakti-transcript-helper-macos-amd64",
		"yt-dlp.exe",
		"yt-dlp":
		return true
	}
	return false
}

// parseRemoveFiles turns the BHAKTI_HELPER_REMOVE_FILES value into the list of
// safe leftover files to delete. selfPath is never deleted.
func parseRemoveFiles(raw, selfPath string) []string {
	selfAbs := ""
	if selfPath != "" {
		if abs, err := filepath.Abs(selfPath); err == nil {
			selfAbs = filepath.Clean(abs)
		}
	}
	var out []string
	for _, part := range strings.Split(raw, "|") {
		p := strings.TrimSpace(part)
		if p == "" || !isRemovableSourceName(filepath.Base(p)) {
			continue
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		p = filepath.Clean(p)
		if selfAbs != "" && strings.EqualFold(p, selfAbs) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// sourceFilesToRemove lists the leftover files in the original download
// folder that should disappear once the installed copy is running.
func sourceFilesToRemove(exeAbs, target, srcDir, dstDir string) []string {
	srcAbs, _ := filepath.Abs(exeAbs)
	srcAbs = filepath.Clean(srcAbs)
	tgtAbs, _ := filepath.Abs(target)
	tgtAbs = filepath.Clean(tgtAbs)
	if strings.EqualFold(filepath.Clean(srcDir), filepath.Clean(dstDir)) {
		return nil
	}
	var out []string
	if !strings.EqualFold(srcAbs, tgtAbs) && isRemovableSourceName(filepath.Base(srcAbs)) {
		out = append(out, srcAbs)
	}
	srcYt := filepath.Join(srcDir, ytDlpName())
	if _, err := os.Stat(srcYt); err == nil {
		if abs, err := filepath.Abs(srcYt); err == nil {
			out = append(out, filepath.Clean(abs))
		}
	}
	return out
}

// removeFilesWithRetry deletes the leftover files, retrying briefly because
// the original helper may still be exiting on Windows (an exe cannot be
// deleted while it is still running).
func removeFilesWithRetry(targets []string, attempts int, delay time.Duration) {
	for i := 0; i < attempts; i++ {
		remaining := false
		for _, p := range targets {
			if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				remaining = true
			}
		}
		if !remaining {
			return
		}
		time.Sleep(delay)
	}
}

// cleanupSourceFilesSoon reads the installer's leftover-file list and removes
// it in the background. The env var is consumed (unset) so self-update
// restarts do not repeat it.
func cleanupSourceFilesSoon() {
	raw := os.Getenv(removeFilesEnv)
	if raw == "" {
		return
	}
	_ = os.Unsetenv(removeFilesEnv)
	self, _ := os.Executable()
	targets := parseRemoveFiles(raw, self)
	if len(targets) == 0 {
		return
	}
	go removeFilesWithRetry(targets, 20, 500*time.Millisecond)
}

// launchInstalled starts the helper copy that lives in the chosen folder.
func launchInstalled(target string, args []string, removeFiles []string) error {
	cmd := exec.Command(target, args...)
	cmd.Dir = filepath.Dir(target)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	env := append(os.Environ(), installedEnv+"=1")
	if len(removeFiles) > 0 {
		env = append(env, removeFilesEnv+"="+strings.Join(removeFiles, "|"))
	}
	cmd.Env = env
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// maybeInstallToFolder asks for a folder (unless BHAKTI_HELPER_INSTALL_DIR
// is set), prepares the dedicated folder, and launches the helper from it.
// Returns installed=true when a new copy was started and this process should
// exit quietly. A cancelled folder picker (or an unsupported platform)
// returns false, nil so the helper simply runs in place as before.
func maybeInstallToFolder(logf func(string, ...any)) (bool, error) {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	exe, err := os.Executable()
	if err != nil {
		return false, nil
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return false, nil
	}
	if isManagedInstallDir(filepath.Dir(exe)) {
		cleanupLegacyMarker(filepath.Dir(exe))
		return false, nil
	}
	parent := strings.TrimSpace(os.Getenv("BHAKTI_HELPER_INSTALL_DIR"))
	if parent == "" {
		picked, err := pickFolder()
		if err != nil || strings.TrimSpace(picked) == "" {
			return false, nil
		}
		parent = picked
	}
	target, dir, err := prepareInstall(parent, exe)
	if err != nil {
		return false, err
	}
	removeFiles := sourceFilesToRemove(exe, target, filepath.Dir(exe), dir)
	logf("Helper folder ready: %s", dir)
	logf("The helper, yt-dlp and future updates will all stay in this folder.")
	logf("Starting Bhakti Transcript Helper from that folder...")
	logf("It does not open the site; open the Bhakti Grantha Seva app or website yourself and it will connect automatically.")
	if err := launchInstalled(target, os.Args[1:], removeFiles); err != nil {
		return false, err
	}
	return true, nil
}

// ---------------------------------------------------------------------------
// Folder pickers per platform (no external dependencies).
// ---------------------------------------------------------------------------

const windowsFolderScript = `
Add-Type -AssemblyName System.Windows.Forms
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$dialog = New-Object System.Windows.Forms.FolderBrowserDialog
$dialog.Description = 'Choose where Bhakti Transcript Helper should create its folder'
$dialog.ShowNewFolderButton = $true
if ($dialog.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) {
  Write-Output $dialog.SelectedPath
}
`

func pickFolder() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	switch runtime.GOOS {
	case "windows":
		out, err := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-STA", "-Command", windowsFolderScript).Output()
		if err != nil {
			return "", err
		}
		return firstOutputLine(string(out)), nil
	case "darwin":
		out, err := exec.CommandContext(ctx, "osascript", "-e",
			`POSIX path of (choose folder with prompt "Choose where Bhakti Transcript Helper should create its folder")`).Output()
		if err != nil {
			return "", err
		}
		return firstOutputLine(string(out)), nil
	default:
		if path, err := exec.LookPath("zenity"); err == nil {
			out, err := exec.CommandContext(ctx, path, "--file-selection", "--directory",
				"--title=Choose where Bhakti Transcript Helper should create its folder").Output()
			if err != nil {
				return "", err
			}
			return firstOutputLine(string(out)), nil
		}
		if path, err := exec.LookPath("kdialog"); err == nil {
			out, err := exec.CommandContext(ctx, path, "--getexistingdirectory",
				".", "--title", "Choose where Bhakti Transcript Helper should create its folder").Output()
			if err != nil {
				return "", err
			}
			return firstOutputLine(string(out)), nil
		}
		return "", errors.New("no folder picker is available on this system")
	}
}

func firstOutputLine(out string) string {
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

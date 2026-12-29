// Phase 83 (helper v1.2.0) - "choose where the helper lives".
//
// The org's request (2026-12-29): when the helper file is downloaded,
// ask the volunteer which folder it should be kept in, create a dedicated
// folder there, keep the helper (and every file it generates - yt-dlp,
// updates) together in that folder, and start the helper from there.
// Double-clicking the helper in that folder then starts everything directly.
//
// The prompt happens once: a marker file inside the dedicated folder tells
// later starts (and self-updates) that the helper already lives there.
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
	installFolderName = "BhaktiTranscriptHelper"
	installMarkerName = ".bhakti-transcript-helper"
)

// isManagedInstallDir reports whether dir is a helper folder created by
// this installer (correct name + marker file).
func isManagedInstallDir(dir string) bool {
	clean := filepath.Clean(dir)
	if filepath.Base(clean) != installFolderName {
		return false
	}
	info, err := os.Stat(filepath.Join(clean, installMarkerName))
	return err == nil && !info.IsDir()
}

// targetInstallDir is the dedicated subfolder created under the user's
// chosen parent folder.
func targetInstallDir(parent string) string {
	return filepath.Join(strings.TrimSpace(parent), installFolderName)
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

// prepareInstall creates <parent>/BhaktiTranscriptHelper, puts the helper
// executable there (if it is not already there), copies any already
// downloaded yt-dlp next to it, and writes the marker file. It returns the
// executable path to launch and the folder path.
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
	marker := filepath.Join(dir, installMarkerName)
	if err := os.WriteFile(marker, []byte("Bhakti Transcript Helper folder\r\n"), 0o644); err != nil {
		return "", "", fmt.Errorf("writing the folder marker: %w", err)
	}
	return target, dir, nil
}

// launchInstalled starts the helper copy that lives in the chosen folder.
func launchInstalled(target string, args []string) error {
	cmd := exec.Command(target, args...)
	cmd.Dir = filepath.Dir(target)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), "BHAKTI_HELPER_INSTALLED=1")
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
	logf("Helper folder ready: %s", dir)
	logf("The helper, yt-dlp and future updates will all stay in this folder.")
	logf("Opening Bhakti Transcript Helper from that folder...")
	if err := launchInstalled(target, os.Args[1:]); err != nil {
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

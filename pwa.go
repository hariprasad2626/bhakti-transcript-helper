// Phase 77 (helper v1.0.5) — open the volunteer's INSTALLED app, not a
// second browser window.
//
// The tagging site is a PWA ("Bhakti Grantha Sevā"), so many volunteers
// keep it installed as a desktop app (Edge or Chrome: "Install this site
// as an app") and tag from that app window all day. Since v1.0.4 the
// helper opens the connect page in the OS default browser on start —
// which could be a different browser/window than the app they actually
// use (and, if it is a different browser, the one-time Allow given there
// would not even apply to their app).
//
// v1.0.5: on Windows the helper looks for the installed app's own
// Start-Menu / Desktop / taskbar shortcut (a .lnk launching
// chrome_proxy.exe / msedge_proxy.exe with --app-id=… --profile-directory=…)
// and opens THAT app window at the connect URL, with Chromium's
// --app-launch-url-for-shortcuts-menu-item switch (the same mechanism the
// app's own jump-list shortcuts use). No installed app → exactly the old
// behaviour: the default browser. Best-effort throughout: any failure
// silently falls back to the browser.
package main

import (
        "context"
        "os"
        "os/exec"
        "runtime"
        "strings"
        "time"
)

// pwaShortcut is one installed Chromium web-app shortcut on Windows.
type pwaShortcut struct {
        Name   string // shortcut name (the app name, e.g. "Bhakti Grantha Sevā")
        Target string // chrome_proxy.exe / msedge_proxy.exe (or chrome.exe / msedge.exe)
        Args   string // Windows command-line tail: --profile-directory=… --app-id=…
}

// shortcutLooksLikeOurs matches the manifest name "Bhakti Grantha Sevā"
// (or a renamed/annotated variant such as "… (Profile 1)"): lower-case
// a–z only, so case, spacing, punctuation and the ā accent do not matter.
func shortcutLooksLikeOurs(name string) bool {
        var b strings.Builder
        for _, r := range strings.ToLower(name) {
                if r >= 'a' && r <= 'z' {
                        b.WriteRune(r)
                }
        }
        return strings.Contains(b.String(), "bhaktigranth")
}

// splitShortcutArgs splits a Windows shortcut's argument string on spaces,
// keeping double-quoted runs together (e.g. --profile-directory="Profile 1").
func splitShortcutArgs(s string) []string {
        var out []string
        var cur strings.Builder
        inQuote := false
        flush := func() {
                if cur.Len() > 0 {
                        out = append(out, cur.String())
                        cur.Reset()
                }
        }
        for _, r := range s {
                switch {
                case r == '"':
                        inQuote = !inQuote
                case r == ' ' || r == '\t':
                        if inQuote {
                                cur.WriteRune(r)
                        } else {
                                flush()
                        }
                default:
                        cur.WriteRune(r)
                }
        }
        flush()
        return out
}

// pwaLaunchArgs appends the URL-override switch to the shortcut's own
// arguments (dropping any previous override). The proxy/browser then
// launches the installed app window AT url instead of its start page.
func pwaLaunchArgs(args []string, url string) []string {
        out := make([]string, 0, len(args)+1)
        for i := 0; i < len(args); i++ {
                a := args[i]
                switch {
                case a == "--app-launch-url-for-shortcuts-menu-item" || a == "--app-url":
                        if i+1 < len(args) {
                                i++
                        }
                        continue
                case strings.HasPrefix(a, "--app-launch-url-for-shortcuts-menu-item=") ||
                        strings.HasPrefix(a, "--app-url="):
                        continue
                }
                out = append(out, a)
        }
        return append(out, "--app-launch-url-for-shortcuts-menu-item="+url)
}

// parsePwaShortcuts reads the tab-separated lines printed by the
// PowerShell shortcut scan: name<TAB>target<TAB>arguments.
func parsePwaShortcuts(out string) []pwaShortcut {
        var list []pwaShortcut
        for _, line := range strings.Split(out, "\n") {
                line = strings.TrimRight(line, "\r")
                parts := strings.Split(line, "\t")
                if len(parts) != 3 {
                        continue
                }
                sc := pwaShortcut{
                        Name:   strings.TrimSpace(parts[0]),
                        Target: strings.TrimSpace(parts[1]),
                        Args:   strings.TrimSpace(parts[2]),
                }
                if sc.Name == "" || sc.Target == "" || !strings.Contains(sc.Args, "--app-id=") {
                        continue
                }
                list = append(list, sc)
        }
        return list
}

// choosePwaShortcut picks the first shortcut for our installed app whose
// target still exists (a stale shortcut for an uninstalled browser is
// skipped). exists is injected for tests; real callers pass os.Stat.
func choosePwaShortcut(list []pwaShortcut, exists func(string) bool) *pwaShortcut {
        for i := range list {
                sc := list[i]
                if !shortcutLooksLikeOurs(sc.Name) || !strings.Contains(sc.Args, "--app-id=") {
                        continue
                }
                if exists != nil && !exists(sc.Target) {
                        continue
                }
                return &sc
        }
        return nil
}

// pwaShortcutScript lists Chromium web-app shortcuts from the usual
// per-user locations. BHAKTI_HELPER_PWA_ROOTS (a '|'-separated list of
// directories) overrides the locations — used only by the tests.
const pwaShortcutScript = `
$ErrorActionPreference = 'SilentlyContinue'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$roots = @()
if ($env:BHAKTI_HELPER_PWA_ROOTS) {
  $roots = $env:BHAKTI_HELPER_PWA_ROOTS -split '\|'
} else {
  # GetFolderPath respects redirected folders (e.g. a OneDrive Desktop),
  # where a plain $env:USERPROFILE\Desktop would be the wrong place.
  $roots = @(
    [Environment]::GetFolderPath('Programs'),
    [Environment]::GetFolderPath('StartMenu'),
    [Environment]::GetFolderPath('Desktop'),
    [Environment]::GetFolderPath('CommonDesktopDirectory'),
    (Join-Path $env:APPDATA 'Microsoft\Internet Explorer\Quick Launch\User Pinned\TaskBar')
  ) | Where-Object { $_ }
}
$shell = New-Object -ComObject WScript.Shell
foreach ($root in $roots) {
  if (-not (Test-Path -LiteralPath $root)) { continue }
  Get-ChildItem -LiteralPath $root -Recurse -Filter *.lnk -ErrorAction SilentlyContinue | ForEach-Object {
    $l = $shell.CreateShortcut($_.FullName)
    if ($l.Arguments -match '--app-id=') {
      Write-Output ($_.BaseName + [char]9 + $l.TargetPath + [char]9 + $l.Arguments)
    }
  }
}
`

// listPwaShortcutsIn runs the scan (bounded: 6 s) and returns what it found.
func listPwaShortcutsIn(ctx context.Context) []pwaShortcut {
        cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", pwaShortcutScript)
        out, _ := cmd.Output()
        if len(out) == 0 {
                return nil
        }
        return parsePwaShortcuts(string(out))
}

// findInstalledPwa returns the shortcut of the volunteer's installed
// Bhakti Grantha Sevā app, or nil when there is none (or on non-Windows).
func findInstalledPwa() *pwaShortcut {
        if runtime.GOOS != "windows" {
                return nil
        }
        ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
        defer cancel()
        list := listPwaShortcutsIn(ctx)
        if len(list) == 0 {
                return nil
        }
        return choosePwaShortcut(list, func(target string) bool {
                _, err := os.Stat(target)
                return err == nil
        })
}

// openSite opens url for the volunteer: in their installed Bhakti Grantha
// Sevā app window when there is one, otherwise in the default browser.
func openSite(url string) error {
        if sc := findInstalledPwa(); sc != nil {
                args := pwaLaunchArgs(splitShortcutArgs(sc.Args), url)
                if err := exec.Command(sc.Target, args...).Start(); err == nil {
                        return nil
                }
        }
        return openBrowser(url)
}

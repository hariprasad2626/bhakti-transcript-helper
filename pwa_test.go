package main

import (
        "context"
        "os/exec"
        "runtime"
        "strings"
        "testing"
)

// v1.0.5 — opening the volunteer's INSTALLED desktop app (PWA) rather
// than a browser tab: name matching, argument handling, shortcut choice,
// and the real Windows shortcut scan (creates real .lnk files in a temp
// folder and runs the same PowerShell script the helper uses).

func TestShortcutLooksLikeOurs(t *testing.T) {
        yes := []string{
                "Bhakti Grantha Sevā",
                "Bhakti Grantha Seva",
                "bhakti grantha seva (Profile 1)",
                "Bhakti Granth Seva - Shortcut",
        }
        for _, name := range yes {
                if !shortcutLooksLikeOurs(name) {
                        t.Errorf("should match our app: %q", name)
                }
        }
        no := []string{"Other App", "YouTube Music", "Bhakti", "Chrome Apps", ""}
        for _, name := range no {
                if shortcutLooksLikeOurs(name) {
                        t.Errorf("must not match: %q", name)
                }
        }
}

func TestSplitShortcutArgs(t *testing.T) {
        got := splitShortcutArgs(`--profile-directory="Profile 1" --app-id=abcdefghijklmnopabcdefghijklmnop`)
        want := []string{"--profile-directory=Profile 1", "--app-id=abcdefghijklmnopabcdefghijklmnop"}
        if strings.Join(got, "|") != strings.Join(want, "|") {
                t.Errorf("split = %v, want %v", got, want)
        }
        if len(splitShortcutArgs("")) != 0 {
                t.Error("empty args must stay empty")
        }
}

func TestPwaLaunchArgs(t *testing.T) {
        url := "https://bhaktigranthaseva.vercel.app/#connect-helper"
        got := pwaLaunchArgs([]string{"--profile-directory=Default", "--app-id=abc"}, url)
        want := []string{"--profile-directory=Default", "--app-id=abc",
                "--app-launch-url-for-shortcuts-menu-item=" + url}
        if strings.Join(got, "|") != strings.Join(want, "|") {
                t.Errorf("launch args = %v, want %v", got, want)
        }
        // A previous override (with = or as a separate value) is replaced, not doubled.
        got = pwaLaunchArgs([]string{"--app-id=abc", "--app-launch-url-for-shortcuts-menu-item", "https://old", "--app-url=https://old2"}, url)
        for _, a := range got {
                if a == "https://old" || strings.Contains(a, "old2") {
                        t.Errorf("stale override survived: %v", got)
                }
        }
        if got[len(got)-1] != "--app-launch-url-for-shortcuts-menu-item="+url {
                t.Errorf("override must be last: %v", got)
        }
        if n := strings.Count(strings.Join(got, " "), "--app-launch-url-for-shortcuts-menu-item="); n != 1 {
                t.Errorf("exactly one override expected, got %d in %v", n, got)
        }
}

func TestChoosePwaShortcut(t *testing.T) {
        list := []pwaShortcut{
                {Name: "YouTube Music", Target: `C:\x\chrome_proxy.exe`, Args: "--app-id=yt"},
                {Name: "Bhakti Grantha Sevā", Target: `C:\missing\msedge_proxy.exe`, Args: "--app-id=stale"},
                {Name: "Bhakti Grantha Sevā", Target: `C:\edge\msedge_proxy.exe`, Args: "--profile-directory=Default --app-id=ours"},
        }
        sc := choosePwaShortcut(list, func(target string) bool { return !strings.Contains(target, "missing") })
        if sc == nil {
                t.Fatal("the installed app shortcut must be chosen")
        }
        if sc.Args != "--profile-directory=Default --app-id=ours" {
                t.Errorf("wrong shortcut chosen: %+v", *sc)
        }
        // No installed app (only other apps / stale shortcuts) → nil → browser fallback.
        other := []pwaShortcut{
                {Name: "Other App", Target: `C:\x\chrome_proxy.exe`, Args: "--app-id=other"},
                {Name: "Bhakti Grantha Sevā", Target: `C:\missing\msedge_proxy.exe`, Args: "--app-id=stale"},
        }
        if got := choosePwaShortcut(other, func(target string) bool { return !strings.Contains(target, "missing") }); got != nil {
                t.Errorf("must not choose another app's/stale shortcut, got %+v", *got)
        }
        if got := choosePwaShortcut(nil, nil); got != nil {
                t.Error("no shortcuts must answer nil")
        }
}

func TestParsePwaShortcuts(t *testing.T) {
        out := "Bhakti Grantha Sevā\tC:\\x\\msedge_proxy.exe\t--profile-directory=Default --app-id=abc\r\n" +
                "garbage line without tabs\n" +
                "No Args\tC:\\x\\chrome_proxy.exe\t--profile-directory=Default\n" +
                "Other App\tC:\\x\\chrome_proxy.exe\t--app-id=other\n"
        list := parsePwaShortcuts(out)
        if len(list) != 2 {
                t.Fatalf("want 2 shortcuts with an --app-id, got %d: %+v", len(list), list)
        }
        if list[0].Name != "Bhakti Grantha Sevā" || !strings.Contains(list[0].Args, "--app-id=abc") {
                t.Errorf("first shortcut parsed wrong: %+v", list[0])
        }
}

func TestListPwaShortcutsReadsRealShortcuts(t *testing.T) {
        if runtime.GOOS != "windows" {
                t.Skip("Windows-only shortcut scan")
        }
        dir := t.TempDir()
        // Create two real .lnk files: ours (with the ā in its name) and a decoy.
        mk := `$sh = New-Object -ComObject WScript.Shell
$p = Join-Path ` + psQuote(dir) + ` ('Bhakti Grantha Sev' + [char]0x0101 + '.lnk')
$l = $sh.CreateShortcut($p)
$l.TargetPath = 'C:\Windows\System32\cmd.exe'
$l.Arguments = '--profile-directory=Default --app-id=abcdefghijklmnopabcdefghijklmnop'
$l.Save()
$p2 = Join-Path ` + psQuote(dir) + ` 'Other App.lnk'
$l2 = $sh.CreateShortcut($p2)
$l2.TargetPath = 'C:\Windows\System32\cmd.exe'
$l2.Arguments = '--app-id=zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz'
$l2.Save()`
        if out, err := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", mk).CombinedOutput(); err != nil {
                t.Fatalf("creating test shortcuts: %v: %s", err, out)
        }
        t.Setenv("BHAKTI_HELPER_PWA_ROOTS", dir)
        ctx, cancel := context.WithCancel(context.Background())
        defer cancel()
        list := listPwaShortcutsIn(ctx)
        if len(list) != 2 {
                t.Fatalf("the scan must find both shortcuts, got %d: %+v", len(list), list)
        }
        sc := choosePwaShortcut(list, func(target string) bool { return true })
        if sc == nil {
                t.Fatal("the scan must surface our app's shortcut")
        }
        if !strings.Contains(sc.Name, "Bhakti Grantha") || !strings.Contains(sc.Args, "--app-id=abcdefghijklmnopabcdefghijklmnop") {
                t.Errorf("chosen shortcut wrong: %+v", *sc)
        }
        if !strings.HasSuffix(strings.ToLower(sc.Target), "cmd.exe") {
                t.Errorf("target not read from the shortcut: %q", sc.Target)
        }
}

func psQuote(s string) string {
        return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

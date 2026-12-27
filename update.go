package main

// Phase 79 (v1.1.0) — the helper updates ITSELF from GitHub Releases.
//
// A volunteer may have saved BhaktiTranscriptHelper.exe anywhere (Desktop,
// Downloads, a folder they chose) and double-clicks it every day. They do
// not know or care where it lives. So the running helper asks the OS for
// its own path (os.Executable), reads the latest GitHub release of this
// repository, compares versions, downloads the release asset for this OS
// into the SAME folder, verifies the SHA-256 digest GitHub publishes for
// that asset, swaps it in at the exact same path (on Windows by renaming
// the running exe aside first — Windows allows renaming a running exe,
// only deleting it is refused), starts the new copy and exits.
//
// Nothing about the volunteer's setup moves: their double-click or
// shortcut still points to the same file name in the same place, and the
// new copy is what runs. A failed CHECK is silent (offline, rate limit);
// a failed INSTALL after finding an update prints ONE line and the old
// helper keeps running, trying again next start.
//
// No auth token, no prompt, no installer. -no-update or BHAKTI_HELPER_NO_UPDATE
// switches it off for scripts; BHAKTI_HELPER_RELEASE_API overrides the
// GitHub API URL (internal testing knob for the update end-to-end test).

import (
        "context"
        "crypto/sha256"
        "encoding/hex"
        "encoding/json"
        "fmt"
        "io"
        "net"
        "net/http"
        "os"
        "os/exec"
        "path/filepath"
        "runtime"
        "strconv"
        "strings"
        "time"
)

const (
        releaseAPIURL      = "https://api.github.com/repos/hariprasad2626/bhakti-transcript-helper/releases/latest"
        updateAPITimeout   = 20 * time.Second
        selfUpdateTimeout  = 5 * time.Minute
        updateAssetMaxSize = 64 << 20 // 64 MB — the real exe is ~8 MB

        // updateStartDelay lets the browser/app open and the first page
        // load finish before the update check starts in the background.
        updateStartDelay = 3 * time.Second

        restartedEnv  = "BHAKTI_HELPER_RESTARTED"
        noUpdateEnv   = "BHAKTI_HELPER_NO_UPDATE"
        releaseAPIEnv = "BHAKTI_HELPER_RELEASE_API"
)

// The GitHub Releases API gives us just what is needed: the tag, and the
// assets with their GitHub-computed SHA-256 digest and download URL.
type releaseAsset struct {
        Name               string `json:"name"`
        BrowserDownloadURL string `json:"browser_download_url"`
        Digest             string `json:"digest"`
}

type releaseInfo struct {
        TagName    string         `json:"tag_name"`
        Draft      bool           `json:"draft"`
        Prerelease bool           `json:"prerelease"`
        Assets     []releaseAsset `json:"assets"`
}

// parseVersion accepts "1.2.3", "v1.2.3" (suffixes like -rc1 / +build are
// ignored). Anything else is not a version we will compare or install.
func parseVersion(v string) ([3]int, bool) {
        var out [3]int
        v = strings.TrimSpace(v)
        v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
        if i := strings.IndexAny(v, "-+"); i >= 0 {
                v = v[:i]
        }
        parts := strings.Split(v, ".")
        if len(parts) != 3 {
                return out, false
        }
        for i, p := range parts {
                if p == "" {
                        return [3]int{}, false
                }
                n, err := strconv.Atoi(p)
                if err != nil || n < 0 {
                        return [3]int{}, false
                }
                out[i] = n
        }
        return out, true
}

// isNewerVersion is true only when latest is strictly newer than current.
// Unparseable versions are never treated as newer (never install on a
// version we do not understand).
func isNewerVersion(latest, current string) bool {
        a, okA := parseVersion(latest)
        b, okB := parseVersion(current)
        if !okA || !okB {
                return false
        }
        for i := 0; i < 3; i++ {
                if a[i] != b[i] {
                        return a[i] > b[i]
                }
        }
        return false
}

// updateAssetName is the GitHub release asset for this OS ("" = unsupported).
func updateAssetName(goos string) string {
        switch goos {
        case "windows":
                return "BhaktiTranscriptHelper.exe"
        case "linux":
                return "bhakti-transcript-helper-linux"
        default:
                return ""
        }
}

// parseSHA256Digest reads GitHub's "sha256:<64 hex>" asset digest.
func parseSHA256Digest(d string) (string, bool) {
        d = strings.TrimSpace(d)
        const prefix = "sha256:"
        if len(d) < len(prefix) || !strings.EqualFold(d[:len(prefix)], prefix) {
                return "", false
        }
        sum := strings.ToLower(strings.TrimSpace(d[len(prefix):]))
        if len(sum) != sha256.Size*2 {
                return "", false
        }
        if _, err := hex.DecodeString(sum); err != nil {
                return "", false
        }
        return sum, true
}

// selectUpdateAsset picks the asset for this OS that carries a verifiable
// SHA-256 digest. An asset without a digest is skipped: we never install a
// download we cannot verify.
func selectUpdateAsset(rel releaseInfo, goos string) (releaseAsset, string, bool) {
        name := updateAssetName(goos)
        if name == "" {
                return releaseAsset{}, "", false
        }
        for _, a := range rel.Assets {
                if a.Name != name || a.BrowserDownloadURL == "" {
                        continue
                }
                sum, ok := parseSHA256Digest(a.Digest)
                if !ok {
                        continue
                }
                return a, sum, true
        }
        return releaseAsset{}, "", false
}

// fetchLatestRelease reads the "latest" release JSON from GitHub.
func fetchLatestRelease(ctx context.Context, client *http.Client, apiURL string) (releaseInfo, error) {
        var rel releaseInfo
        req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
        if err != nil {
                return rel, err
        }
        req.Header.Set("Accept", "application/vnd.github+json")
        req.Header.Set("User-Agent", appName+"/"+appVersion)
        resp, err := client.Do(req)
        if err != nil {
                return rel, err
        }
        defer resp.Body.Close()
        if resp.StatusCode != http.StatusOK {
                return rel, fmt.Errorf("release API: status %s", resp.Status)
        }
        if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
                return rel, err
        }
        return rel, nil
}

// availableUpdate asks GitHub whether a newer release exists for this OS
// and returns the verified asset chosen for download.
func availableUpdate(ctx context.Context, client *http.Client, apiURL, goos, currentVersion string) (releaseInfo, releaseAsset, string, bool, error) {
        apiCtx, cancel := context.WithTimeout(ctx, updateAPITimeout)
        defer cancel()
        rel, err := fetchLatestRelease(apiCtx, client, apiURL)
        if err != nil {
                return releaseInfo{}, releaseAsset{}, "", false, err
        }
        if rel.Draft || rel.Prerelease || !isNewerVersion(rel.TagName, currentVersion) {
                return rel, releaseAsset{}, "", false, nil
        }
        asset, sum, ok := selectUpdateAsset(rel, goos)
        if !ok {
                // The release IS newer; the caller logs one line about the
                // unusable asset (newer=true + err).
                return rel, releaseAsset{}, "", true, fmt.Errorf("release %s has no verifiable %s asset", rel.TagName, updateAssetName(goos))
        }
        return rel, asset, sum, true, nil
}

// downloadVerified downloads url to dest and checks its SHA-256 BEFORE the
// file is ever used. On any failure dest is removed.
func downloadVerified(ctx context.Context, client *http.Client, url, wantSum, dest string) error {
        req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
        if err != nil {
                return err
        }
        req.Header.Set("User-Agent", appName+"/"+appVersion)
        resp, err := client.Do(req)
        if err != nil {
                return err
        }
        defer resp.Body.Close()
        if resp.StatusCode != http.StatusOK {
                return fmt.Errorf("download: status %s", resp.Status)
        }
        out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
        if err != nil {
                return err
        }
        hasher := sha256.New()
        written, copyErr := io.Copy(io.MultiWriter(out, hasher), io.LimitReader(resp.Body, updateAssetMaxSize+1))
        closeErr := out.Close()
        if copyErr != nil || closeErr != nil {
                _ = os.Remove(dest)
                if copyErr != nil {
                        return copyErr
                }
                return closeErr
        }
        if written > updateAssetMaxSize {
                _ = os.Remove(dest)
                return fmt.Errorf("download: file is larger than %d bytes", updateAssetMaxSize)
        }
        got := hex.EncodeToString(hasher.Sum(nil))
        if !strings.EqualFold(got, wantSum) {
                _ = os.Remove(dest)
                return fmt.Errorf("download: checksum mismatch (got %s…, want %s…)", got[:12], wantSum[:12])
        }
        return nil
}

// applyStagedUpdate puts the verified staged file at exePath. On Windows
// the running exe cannot be overwritten but CAN be renamed aside first, so:
//
//      BhaktiTranscriptHelper.exe            (running, old)
//        → BhaktiTranscriptHelper.exe.old    (renamed, old)
//        → BhaktiTranscriptHelper.exe        (new, in the same place)
//
// Returns the path of the old copy ("" when none); the caller/new process
// deletes it once the old process has exited. On failure the old file is
// put back and the staged file is left for the caller to remove.
func applyStagedUpdate(goos, exePath, stagedPath string) (string, error) {
        if goos != "windows" {
                // POSIX rename replaces the directory entry atomically even
                // while the old inode is still executing.
                if err := os.Rename(stagedPath, exePath); err != nil {
                        return "", err
                }
                return "", nil
        }
        oldPath := exePath + ".old"
        if err := os.Remove(oldPath); err != nil && !os.IsNotExist(err) {
                // Kept open by an earlier copy that is still exiting: use a
                // fresh name so the swap can proceed.
                oldPath = exePath + ".old." + strconv.FormatInt(time.Now().UnixNano(), 36)
        }
        if err := os.Rename(exePath, oldPath); err != nil {
                return "", err
        }
        if err := os.Rename(stagedPath, exePath); err != nil {
                _ = os.Rename(oldPath, exePath) // put the original back
                return "", err
        }
        return oldPath, nil
}

// cleanupUpdateLeftovers removes staged (.update) and old (.old*) copies
// next to exePath. The old copy cannot be removed while the previous
// process is still exiting, hence the short background retry (best-effort).
func cleanupUpdateLeftovers(exePath string) {
        _ = os.Remove(exePath + ".update")
        matches, _ := filepath.Glob(exePath + ".old*")
        for _, m := range matches {
                _ = os.Remove(m)
        }
}

func cleanupUpdateLeftoversSoon(exePath string) {
        cleanupUpdateLeftovers(exePath)
        go func() {
                for i := 0; i < 12; i++ {
                        matches, _ := filepath.Glob(exePath + ".old*")
                        if len(matches) == 0 {
                                return
                        }
                        time.Sleep(500 * time.Millisecond)
                        for _, m := range matches {
                                _ = os.Remove(m)
                        }
                }
        }()
}

// selfUpdate checks GitHub, downloads + verifies + swaps a newer release in
// place, and returns ("vX.Y.Z", true) when the file at exePath was replaced.
// Any failure before a newer release is found is silent; a failure after
// that is logged with one actionable line.
func selfUpdate(ctx context.Context, exePath, goos, currentVersion, apiURL string, client *http.Client, logf func(string, ...any)) (string, bool) {
        rel, asset, sum, newer, err := availableUpdate(ctx, client, apiURL, goos, currentVersion)
        if !newer {
                // No release, same version, check failed (offline/rate limit):
                // stay silent.
                return "", false
        }
        if logf == nil {
                logf = func(string, ...any) {}
        }
        if err != nil {
                logf("[update] %s is available but could not be installed automatically (%v) - the helper keeps working and will try again next start.", rel.TagName, err)
                return "", false
        }
        logf("[update] %s is available (this is v%s) - downloading...", rel.TagName, currentVersion)
        staged := exePath + ".update"
        if err := downloadVerified(ctx, client, asset.BrowserDownloadURL, sum, staged); err != nil {
                _ = os.Remove(staged)
                logf("[update] could not update automatically (%v) - the helper keeps working and will try again next start.", err)
                return "", false
        }
        if _, err := applyStagedUpdate(goos, exePath, staged); err != nil {
                _ = os.Remove(staged)
                logf("[update] could not replace this file (%v) - the helper keeps working. If this repeats, save a fresh download from the site's connect page to a normal folder such as Desktop.", err)
                return "", false
        }
        return rel.TagName, true
}

// restartHelper starts the new copy at exePath with the same arguments and
// the same console, flagged as a restart so it does not open the browser a
// second time or check for updates again immediately.
func restartHelper(exePath string) error {
        cmd := exec.Command(exePath, os.Args[1:]...)
        cmd.Dir = filepath.Dir(exePath)
        cmd.Stdin = os.Stdin
        cmd.Stdout = os.Stdout
        cmd.Stderr = os.Stderr
        cmd.Env = append(os.Environ(), restartedEnv+"=1")
        if err := cmd.Start(); err != nil {
                return err
        }
        _ = cmd.Process.Release()
        return nil
}

// helperHealthURL is the /health address of a helper listening on port.
func helperHealthURL(port int) string {
        return fmt.Sprintf("http://127.0.0.1:%d/health", port)
}

// helperAnswersAt reports whether healthURL belongs to a Bhakti transcript
// helper (of any version).
func helperAnswersAt(healthURL string) bool {
        client := &http.Client{Timeout: 3 * time.Second}
        resp, err := client.Get(healthURL)
        if err != nil {
                return false
        }
        defer resp.Body.Close()
        if resp.StatusCode != http.StatusOK {
                return false
        }
        var body struct {
                App string `json:"app"`
        }
        if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&body); err != nil {
                return false
        }
        return body.App == appName
}

// helperAlreadyRunning reports whether a helper is already listening on the
// port. v1.1.1 — a second double-click then opens the tagging site instead
// of exiting with a "port in use" error, so the helper exe always doubles as
// "bring the site back".
func helperAlreadyRunning(port int) bool {
        return helperAnswersAt(helperHealthURL(port))
}

// listenLocal binds 127.0.0.1:port. A RESTARTED helper may start a moment
// before the previous copy's listener is released, so it retries briefly
// instead of exiting with "port in use". A normal second double-click
// keeps the immediate "another copy is running" behaviour.
func listenLocal(port int, retry bool) (net.Listener, error) {
        addr := fmt.Sprintf("127.0.0.1:%d", port)
        ln, err := net.Listen("tcp", addr)
        if err == nil || !retry {
                return ln, err
        }
        deadline := time.Now().Add(8 * time.Second)
        for time.Now().Before(deadline) {
                time.Sleep(150 * time.Millisecond)
                if ln, err = net.Listen("tcp", addr); err == nil {
                        return ln, nil
                }
        }
        return nil, err
}

// waitForFetchesIdle gives an in-flight transcript fetch time to finish so
// a self-update restart never cuts one in half (a fetch is bounded to 42 s).
func waitForFetchesIdle(max time.Duration) {
        deadline := time.Now().Add(max)
        for activeFetches.Load() > 0 && time.Now().Before(deadline) {
                time.Sleep(100 * time.Millisecond)
        }
}

// startSelfUpdateLoop runs the update check in the background. When the exe
// was replaced it waits for any in-flight fetch, starts the new copy (which
// retries the port while this one lets go), then closes the server so main
// returns and the old process exits.
func startSelfUpdateLoop(srv *http.Server) {
        go func() {
                time.Sleep(updateStartDelay)
                if os.Getenv(noUpdateEnv) != "" || os.Getenv(restartedEnv) != "" {
                        return
                }
                exePath, err := os.Executable()
                if err != nil {
                        return
                }
                exePath, _ = filepath.Abs(exePath)
                apiURL := releaseAPIURL
                if override := os.Getenv(releaseAPIEnv); override != "" {
                        apiURL = override
                }
                ctx, cancel := context.WithTimeout(context.Background(), selfUpdateTimeout)
                defer cancel()
                newVersion, updated := selfUpdate(ctx, exePath, runtime.GOOS, appVersion, apiURL, http.DefaultClient, func(format string, args ...any) {
                        fmt.Printf(format+"\n", args...)
                })
                if !updated {
                        return
                }
                waitForFetchesIdle(60 * time.Second)
                fmt.Printf("[update] updated to %s - restarting the helper...\n", newVersion)
                if err := restartHelper(exePath); err != nil {
                        fmt.Printf("[update] could not restart automatically (%v) - close and open the helper again to use %s.\n", err, newVersion)
                        return
                }
                _ = srv.Close()
        }()
}

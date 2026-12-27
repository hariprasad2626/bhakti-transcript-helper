package main

import (
        "context"
        "crypto/sha256"
        "encoding/hex"
        "encoding/json"
        "fmt"
        "net/http"
        "net/http/httptest"
        "os"
        "path/filepath"
        "runtime"
        "strconv"
        "strings"
        "testing"
        "time"
)

func testSHA256(b []byte) string {
        s := sha256.Sum256(b)
        return hex.EncodeToString(s[:])
}

// Phase 79 (v1.1.0) — helper self-update: version comparison, asset and
// digest selection, verified download, in-place swap, and the full flow.
func TestParseVersionAndIsNewerVersion(t *testing.T) {
        for _, tc := range []struct {
                latest, current string
                want            bool
        }{
                {"v1.1.0", "1.1.0", false},
                {"v1.1.1", "1.1.0", true},
                {"v1.2.0", "1.1.9", true},
                {"v1.10.0", "1.9.9", true}, // numeric, not string compare
                {"v2.0.0", "v1.99.99", true},
                {"v1.0.9", "1.0.10", false},
                {"v1.1.0-rc1", "1.1.0", false},
                {"1.1.1", "v1.1.0", true},
                {"garbage", "1.1.0", false},
                {"v1.2", "1.1.0", false},
                {"v1.2.3.4", "1.1.0", false},
                {"v1.1.0", "garbage", false},
        } {
                if got := isNewerVersion(tc.latest, tc.current); got != tc.want {
                        t.Errorf("isNewerVersion(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
                }
        }
        if _, ok := parseVersion(appVersion); !ok {
                t.Errorf("appVersion %q must parse as a 3-part version", appVersion)
        }
}

func TestParseSHA256DigestAndSelectAsset(t *testing.T) {
        sum := strings.Repeat("a", 64)
        if got, ok := parseSHA256Digest("sha256:" + sum); !ok || got != sum {
                t.Errorf("valid digest: got (%q, %v)", got, ok)
        }
        if got, ok := parseSHA256Digest("SHA256:" + strings.ToUpper(sum)); !ok || got != sum {
                t.Errorf("digest should be case-insensitive: got (%q, %v)", got, ok)
        }
        for _, bad := range []string{"", "sha256:", "sha256:xyz", "sha256:" + strings.Repeat("a", 63), "md5:" + sum, "sha256:" + strings.Repeat("z", 64)} {
                if _, ok := parseSHA256Digest(bad); ok {
                        t.Errorf("digest %q must be rejected", bad)
                }
        }

        rel := releaseInfo{TagName: "v9.9.9", Assets: []releaseAsset{
                {Name: "BhaktiTranscriptHelper.exe", BrowserDownloadURL: "https://example.test/no-digest.exe"},
                {Name: "BhaktiTranscriptHelper.exe", BrowserDownloadURL: "https://example.test/good.exe", Digest: "sha256:" + sum},
                {Name: "bhakti-transcript-helper-linux", BrowserDownloadURL: "https://example.test/good-linux", Digest: "sha256:" + sum},
        }}
        asset, gotSum, ok := selectUpdateAsset(rel, "windows")
        if !ok || asset.BrowserDownloadURL != "https://example.test/good.exe" || gotSum != sum {
                t.Errorf("windows asset wrong: (%+v, %q, %v)", asset, gotSum, ok)
        }
        asset, _, ok = selectUpdateAsset(rel, "linux")
        if !ok || asset.BrowserDownloadURL != "https://example.test/good-linux" {
                t.Errorf("linux asset wrong: (%+v, %v)", asset, ok)
        }
        if _, _, ok := selectUpdateAsset(rel, "darwin"); ok {
                t.Error("unsupported OS must not select an asset")
        }
        // No asset carries a verifiable digest → never install anything.
        relBad := releaseInfo{TagName: "v9.9.9", Assets: []releaseAsset{
                {Name: "BhaktiTranscriptHelper.exe", BrowserDownloadURL: "https://example.test/x.exe", Digest: ""},
                {Name: "BhaktiTranscriptHelper.exe", BrowserDownloadURL: "https://example.test/y.exe", Digest: "sha256:short"},
        }}
        if _, _, ok := selectUpdateAsset(relBad, "windows"); ok {
                t.Error("asset without a valid sha256 digest must be skipped")
        }
}

func TestAvailableUpdateReadsGitHubRelease(t *testing.T) {
        sum := strings.Repeat("b", 64)
        current := releaseInfo{TagName: "v1.2.0", Assets: []releaseAsset{
                {Name: "BhaktiTranscriptHelper.exe", BrowserDownloadURL: "https://example.test/new.exe", Digest: "sha256:" + sum},
                {Name: "bhakti-transcript-helper-linux", BrowserDownloadURL: "https://example.test/new-linux", Digest: "sha256:" + sum},
        }}
        var gotUA, gotAccept string
        ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                gotUA = r.Header.Get("User-Agent")
                gotAccept = r.Header.Get("Accept")
                json.NewEncoder(w).Encode(current)
        }))
        defer ts.Close()
        client := ts.Client()

        _, asset, gotSum, newer, err := availableUpdate(context.Background(), client, ts.URL, "windows", "1.1.0")
        if err != nil || !newer {
                t.Fatalf("newer release should be found: newer=%v err=%v", newer, err)
        }
        if asset.BrowserDownloadURL != "https://example.test/new.exe" || gotSum != sum {
                t.Errorf("asset wrong: %+v sum=%s", asset, gotSum)
        }
        if !strings.HasPrefix(gotUA, appName+"/") {
                t.Errorf("User-Agent = %q, want prefix %q", gotUA, appName+"/")
        }
        if gotAccept != "application/vnd.github+json" {
                t.Errorf("Accept = %q", gotAccept)
        }

        // Same version → no update.
        if _, _, _, newer, err := availableUpdate(context.Background(), client, ts.URL, "windows", "1.2.0"); err != nil || newer {
                t.Errorf("same version: newer=%v err=%v", newer, err)
        }
        // Draft / prerelease → never offered (even if the tag is newer).
        for _, mut := range []func(*releaseInfo){func(r *releaseInfo) { r.Draft = true }, func(r *releaseInfo) { r.Prerelease = true }} {
                rel := current
                mut(&rel)
                current = rel
                if _, _, _, newer, err := availableUpdate(context.Background(), client, ts.URL, "windows", "1.1.0"); err != nil || newer {
                        t.Errorf("draft/prerelease must be ignored: newer=%v err=%v", newer, err)
                }
                current = releaseInfo{TagName: "v1.2.0", Assets: []releaseAsset{
                        {Name: "BhaktiTranscriptHelper.exe", BrowserDownloadURL: "https://example.test/new.exe", Digest: "sha256:" + sum},
                }}
        }

        // Newer tag but no verifiable asset → an error (so the caller logs one line).
        current = releaseInfo{TagName: "v1.2.0", Assets: []releaseAsset{{Name: "BhaktiTranscriptHelper.exe", BrowserDownloadURL: "https://example.test/x"}}}
        if _, _, _, newer, err := availableUpdate(context.Background(), client, ts.URL, "windows", "1.1.0"); err == nil || !newer {
                t.Errorf("missing digest: want newer=true and an error, got newer=%v err=%v", newer, err)
        }

        // Non-200 from GitHub → error.
        bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                http.Error(w, "rate limited", http.StatusForbidden)
        }))
        defer bad.Close()
        if _, _, _, newer, err := availableUpdate(context.Background(), bad.Client(), bad.URL, "windows", "1.1.0"); err == nil || newer {
                t.Errorf("non-200: want error and newer=false, got newer=%v err=%v", newer, err)
        }
}

func TestDownloadVerifiedChecksChecksum(t *testing.T) {
        payload := []byte("new-helper-binary-contents")
        sum := testSHA256(payload)
        ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                w.Write(payload)
        }))
        defer ts.Close()
        dir := t.TempDir()

        dest := filepath.Join(dir, "helper.update")
        if err := downloadVerified(context.Background(), ts.Client(), ts.URL, sum, dest); err != nil {
                t.Fatalf("valid download failed: %v", err)
        }
        if got, err := os.ReadFile(dest); err != nil || string(got) != string(payload) {
                t.Fatalf("downloaded bytes wrong: %q err=%v", got, err)
        }

        // A single changed byte must fail and leave NOTHING staged.
        badDest := filepath.Join(dir, "bad.update")
        wrong := testSHA256([]byte("something else"))
        err := downloadVerified(context.Background(), ts.Client(), ts.URL, wrong, badDest)
        if err == nil || !strings.Contains(err.Error(), "checksum") {
                t.Fatalf("checksum mismatch must be reported, got %v", err)
        }
        if _, err := os.Stat(badDest); !os.IsNotExist(err) {
                t.Error("a download that failed verification must be deleted")
        }

        // Non-200 → error, nothing left.
        notFound := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                http.NotFound(w, r)
        }))
        defer notFound.Close()
        nfDest := filepath.Join(dir, "nf.update")
        if err := downloadVerified(context.Background(), notFound.Client(), notFound.URL, sum, nfDest); err == nil {
                t.Error("404 must fail")
        }
        if _, err := os.Stat(nfDest); !os.IsNotExist(err) {
                t.Error("failed download must not leave a file")
        }
}

func TestApplyStagedUpdateInPlace(t *testing.T) {
        for _, goos := range []string{"windows", "linux"} {
                t.Run(goos, func(t *testing.T) {
                        dir := t.TempDir()
                        exePath := filepath.Join(dir, "BhaktiTranscriptHelper.exe")
                        staged := exePath + ".update"
                        if err := os.WriteFile(exePath, []byte("old"), 0o755); err != nil {
                                t.Fatal(err)
                        }
                        if err := os.WriteFile(staged, []byte("new"), 0o755); err != nil {
                                t.Fatal(err)
                        }
                        oldPath, err := applyStagedUpdate(goos, exePath, staged)
                        if err != nil {
                                t.Fatalf("applyStagedUpdate: %v", err)
                        }
                        if got, _ := os.ReadFile(exePath); string(got) != "new" {
                                t.Errorf("exePath must hold the new bytes, got %q", got)
                        }
                        if _, err := os.Stat(staged); !os.IsNotExist(err) {
                                t.Error("staged file must be moved, not copied")
                        }
                        if goos == "windows" {
                                if oldPath == "" {
                                        t.Fatal("Windows swap must return the old copy's path")
                                }
                                if got, err := os.ReadFile(oldPath); err != nil || string(got) != "old" {
                                        t.Errorf("old copy must keep the old bytes: %q err=%v", got, err)
                                }
                        } else if oldPath != "" {
                                t.Errorf("non-Windows swap replaces atomically, oldPath=%q", oldPath)
                        }
                })
        }
}

// If the staged file cannot be put in place after the running exe was
// renamed aside, the original exe must be put back.
func TestApplyStagedUpdateRollsBackOnWindows(t *testing.T) {
        if runtime.GOOS != "windows" {
                t.Skip("exercises the Windows rename-aside branch")
        }
        dir := t.TempDir()
        exePath := filepath.Join(dir, "BhaktiTranscriptHelper.exe")
        staged := exePath + ".update"
        if err := os.WriteFile(exePath, []byte("old"), 0o755); err != nil {
                t.Fatal(err)
        }
        if _, err := applyStagedUpdate("windows", exePath, staged); err == nil {
                t.Fatal("expected failure when the staged file is missing")
        }
        if got, err := os.ReadFile(exePath); err != nil || string(got) != "old" {
                t.Fatalf("original exe must be restored, got %q err=%v", got, err)
        }
        if leftovers, _ := filepath.Glob(exePath + ".old*"); len(leftovers) != 0 {
                t.Errorf("rollback left stale files: %v", leftovers)
        }
}

func TestCleanupUpdateLeftovers(t *testing.T) {
        dir := t.TempDir()
        exePath := filepath.Join(dir, "BhaktiTranscriptHelper.exe")
        for _, name := range []string{
                "BhaktiTranscriptHelper.exe",
                "BhaktiTranscriptHelper.exe.old",
                "BhaktiTranscriptHelper.exe.old.abc123",
                "BhaktiTranscriptHelper.exe.update",
                "yt-dlp.exe",
        } {
                if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
                        t.Fatal(err)
                }
        }
        cleanupUpdateLeftovers(exePath)
        for _, gone := range []string{"BhaktiTranscriptHelper.exe.old", "BhaktiTranscriptHelper.exe.old.abc123", "BhaktiTranscriptHelper.exe.update"} {
                if _, err := os.Stat(filepath.Join(dir, gone)); !os.IsNotExist(err) {
                        t.Errorf("%s should have been removed", gone)
                }
        }
        for _, kept := range []string{"BhaktiTranscriptHelper.exe", "yt-dlp.exe"} {
                if _, err := os.Stat(filepath.Join(dir, kept)); err != nil {
                        t.Errorf("%s must be kept", kept)
                }
        }
}

func TestSelfUpdateFlow(t *testing.T) {
        dir := t.TempDir()
        exePath := filepath.Join(dir, "BhaktiTranscriptHelper.exe")
        if err := os.WriteFile(exePath, []byte("old-version"), 0o755); err != nil {
                t.Fatal(err)
        }
        newBytes := []byte("new-version-binary")
        sum := testSHA256(newBytes)
        serveTampered := false
        var ts *httptest.Server
        ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                switch r.URL.Path {
                case "/latest":
                        json.NewEncoder(w).Encode(releaseInfo{
                                TagName: "v9.9.9",
                                Assets: []releaseAsset{{
                                        Name:               updateAssetName(runtime.GOOS),
                                        BrowserDownloadURL: ts.URL + "/asset",
                                        Digest:             "sha256:" + sum,
                                }},
                        })
                case "/asset":
                        if serveTampered {
                                w.Write([]byte("tampered-bytes"))
                                return
                        }
                        w.Write(newBytes)
                default:
                        http.NotFound(w, r)
                }
        }))
        defer ts.Close()

        var logs []string
        logf := func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }

        version, updated := selfUpdate(context.Background(), exePath, runtime.GOOS, "1.1.0", ts.URL+"/latest", ts.Client(), logf)
        if !updated || version != "v9.9.9" {
                t.Fatalf("selfUpdate = (%q, %v), want (v9.9.9, true); logs=%v", version, updated, logs)
        }
        if got, err := os.ReadFile(exePath); err != nil || string(got) != string(newBytes) {
                t.Fatalf("exePath must hold the new bytes, got %q err=%v", got, err)
        }
        if _, err := os.Stat(exePath + ".update"); !os.IsNotExist(err) {
                t.Error("no staged .update file may remain")
        }
        if runtime.GOOS == "windows" {
                if _, err := os.Stat(exePath + ".old"); err != nil {
                        t.Errorf("the old copy should be kept as .old until the old process exits: %v", err)
                }
        }
        if len(logs) == 0 || !strings.Contains(logs[0], "v9.9.9 is available") {
                t.Errorf("expected an update log line, got %v", logs)
        }

        // A tampered download must NOT replace the exe; one warning line is logged.
        serveTampered = true
        _ = os.Remove(exePath + ".old")
        if err := os.WriteFile(exePath, []byte("old-version-2"), 0o755); err != nil {
                t.Fatal(err)
        }
        logs = nil
        version, updated = selfUpdate(context.Background(), exePath, runtime.GOOS, "1.1.0", ts.URL+"/latest", ts.Client(), logf)
        if updated || version != "" {
                t.Fatalf("tampered update must be rejected, got (%q, %v)", version, updated)
        }
        if got, _ := os.ReadFile(exePath); string(got) != "old-version-2" {
                t.Errorf("exe must be untouched after a failed update, got %q", got)
        }
        if _, err := os.Stat(exePath + ".update"); !os.IsNotExist(err) {
                t.Error("failed update must remove its staged file")
        }
        if len(logs) == 0 || !strings.Contains(strings.Join(logs, "\n"), "could not update automatically") {
                t.Errorf("failed install should log one warning line, got %v", logs)
        }

        // Already on the latest version → nothing happens, nothing is logged.
        logs = nil
        version, updated = selfUpdate(context.Background(), exePath, runtime.GOOS, "9.9.9", ts.URL+"/latest", ts.Client(), logf)
        if updated || version != "" || len(logs) != 0 {
                t.Errorf("up-to-date helper must stay silent, got (%q, %v) logs=%v", version, updated, logs)
        }

        // GitHub unreachable → silent (an offline volunteer sees no error).
        offline := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
        offlineURL := offline.URL
        offline.Close()
        logs = nil
        version, updated = selfUpdate(context.Background(), exePath, runtime.GOOS, "1.1.0", offlineURL, &http.Client{Timeout: 2 * time.Second}, logf)
        if updated || version != "" || len(logs) != 0 {
                t.Errorf("offline check must be silent, got (%q, %v) logs=%v", version, updated, logs)
        }
}

func TestHelperAnswersAt(t *testing.T) {
        good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                if r.URL.Path != "/health" {
                        http.NotFound(w, r)
                        return
                }
                json.NewEncoder(w).Encode(map[string]any{"app": appName, "ok": true})
        }))
        defer good.Close()
        if !helperAnswersAt(good.URL + "/health") {
                t.Error("a helper /health answer must be recognised")
        }
        if !helperAlreadyRunning(testPortFromURL(t, good.URL)) {
                t.Error("helperAlreadyRunning(port) must be true for a helper /health answer")
        }

        other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                json.NewEncoder(w).Encode(map[string]any{"app": "some-other-local-app"})
        }))
        defer other.Close()
        if helperAnswersAt(other.URL + "/health") {
                t.Error("another local app answering /health must NOT be mistaken for the helper")
        }

        bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                http.Error(w, "not json", http.StatusInternalServerError)
        }))
        defer bad.Close()
        if helperAnswersAt(bad.URL + "/health") {
                t.Error("a non-200 /health answer must not count")
        }

        closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
        closedURL := closed.URL
        closed.Close()
        if helperAnswersAt(closedURL + "/health") {
                t.Error("a dead port must not count")
        }
        if helperAlreadyRunning(testPortFromURL(t, closedURL)) {
                t.Error("a free port must not report a running helper")
        }
}

func testPortFromURL(t *testing.T, raw string) int {
        t.Helper()
        // httptest URLs look like http://127.0.0.1:PORT
        idx := strings.LastIndex(raw, ":")
        if idx < 0 {
                t.Fatalf("no port in %q", raw)
        }
        n, err := strconv.Atoi(raw[idx+1:])
        if err != nil {
                t.Fatalf("port in %q: %v", raw, err)
        }
        return n
}

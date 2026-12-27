// Bhakti Grantha Seva — Transcript Helper (Phase 74).
//
// A tiny localhost program the volunteer runs on their own computer while
// tagging statements. The tagging website (https://bhaktigranthaseva
// .vercel.app) detects it and asks it to fetch a lecture's YouTube
// auto-captions through yt-dlp — from the volunteer's own residential
// IP, the one thing YouTube blocks on servers (the Phase 72 wall).
//
// THE CONTRACT (the org's words):
//
//      · "We are not going to store the transcripts on the server or on the
//        database… a clean approach, beginning to end."
//        → this helper keeps captions in MEMORY only, capped at 20 videos
//          (oldest evicted), never writes a transcript to disk, deletes
//          every temp file it makes, and forgets everything on exit.
//      · "Whichever device doesn't have the facility… they will not even get
//        to know what is happening; everything looks very normal."
//        → the site probes /health; no answer = the site behaves exactly as
//          before. No errors anywhere.
//      · The helper never sees auth tokens and never sees AI keys: it only
//        receives a YouTube video id and returns caption text.
//
// Endpoints (all on 127.0.0.1 only):
//
//      GET  /health     → {"app":"bhakti-transcript-helper","version":…}
//      POST /transcript → {"youtube_id":"…" } → {"ok":true,"cues":[{start,dur,text}],…}
//      GET  /           → a small self-test page ("Run a test fetch")
//
// yt-dlp is downloaded from its OFFICIAL releases on first run and
// self-updates on start (best-effort) — when YouTube changes something,
// an update already exists within days.
package main

import (
        "context"
        "encoding/json"
        "errors"
        "flag"
        "fmt"
        "io"
        "net/http"
        "os"
        "os/exec"
        "path/filepath"
        "regexp"
        "runtime"
        "sort"
        "strings"
        "sync"
        "sync/atomic"
        "time"
)

const (
        appName     = "bhakti-transcript-helper"
        defaultPort = 8765

        fetchTimeout    = 42 * time.Second
        downloadTimeout = 10 * time.Minute
        cacheMaxVideos  = 20
        cacheTTL        = 6 * time.Hour
        updateTimeout   = 60 * time.Second
)

// appVersion is a var (not a const) so the update end-to-end test can stamp
// a "newer" build with -ldflags "-X main.appVersion=…".
var appVersion = "1.1.1"

// activeFetches counts transcript fetches in progress so a self-update
// restart can wait for them instead of cutting one in half.
var activeFetches atomic.Int32

// The official yt-dlp release assets (never a fork, never a mirror).
const ytDlpLatestWin = "https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp.exe"
const ytDlpLatestUnix = "https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp"

// Where the helper sends the volunteer on start (v1.0.4): the tagging
// site's one-time connect panel. Clicking "Allow & connect helper" there
// lets the browser raise the Local Network Access Allow prompt. Opened in
// the volunteer's installed "Bhakti Grantha Sevā" app when there is one
// (v1.0.5, see pwa.go), otherwise in the default browser.
const connectSiteURL = "https://bhaktigranthaseva.vercel.app/#connect-helper"

// The permanent download link for a new computer (latest release asset).
const downloadURL = "https://github.com/hariprasad2626/bhakti-transcript-helper/releases/latest/download/BhaktiTranscriptHelper.exe"

// browserCommand is the pure half of openBrowser (exported for tests):
// the default-browser launcher for each OS and its arguments.
func browserCommand(goos, url string) (string, []string) {
        switch goos {
        case "windows":
                return "rundll32", []string{"url.dll,FileProtocolHandler", url}
        case "darwin":
                return "open", []string{url}
        default:
                return "xdg-open", []string{url}
        }
}

// openBrowser opens url in the OS default browser. Best-effort: a failure
// is ignored (the helper still runs; the console prints the site link).
func openBrowser(url string) error {
        name, args := browserCommand(runtime.GOOS, url)
        return exec.Command(name, args...).Start()
}

// The origins allowed to call this helper from a browser (CORS + Origin
// check). The production site plus the usual local dev servers.
var allowedOrigins = map[string]bool{
        "https://bhaktigranthaseva.vercel.app":        true,
        "https://lecture-tagging-platform.vercel.app": true,
        "http://localhost:5173":                       true,
        "http://127.0.0.1:5173":                       true,
        "http://localhost:4173":                       true,
        "http://127.0.0.1:4173":                       true,
        "http://localhost:3000":                       true,
        "http://127.0.0.1:3000":                       true,
}

// The org's own unlisted English class — the self-test page's default video.
// (Almost all the org's lectures are in English; the Hindi fallback in the
// language plan stays dormant for the rare Hindi class.)
const selfTestVideo = "hYQ2IQHJABY"

var youtubeIDRe = regexp.MustCompile(`^[\w-]{11}$`)

// ---------------------------------------------------------------------------
// yt-dlp management
// ---------------------------------------------------------------------------

func ytDlpName() string {
        if isWindows() {
                return "yt-dlp.exe"
        }
        return "yt-dlp"
}

func isWindows() bool { return os.PathSeparator == '\\' }

func ytDlpPath() string {
        exe, err := os.Executable()
        if err != nil {
                return ytDlpName()
        }
        return filepath.Join(filepath.Dir(exe), ytDlpName())
}

// ensureYtDlp downloads the OFFICIAL yt-dlp binary next to this program
// when missing (first run). It never touches anything else on disk.
func ensureYtDlp() error {
        path := ytDlpPath()
        if _, err := os.Stat(path); err == nil {
                return nil
        }
        url := ytDlpLatestUnix
        if isWindows() {
                url = ytDlpLatestWin
        }
        fmt.Println("First run: downloading yt-dlp (the official build, ~17 MB)…")
        if err := download(url, path); err != nil {
                return fmt.Errorf("downloading yt-dlp: %w", err)
        }
        fmt.Println("yt-dlp ready.")
        return nil
}

func download(url, dest string) error {
        ctx, cancel := context.WithTimeout(context.Background(), downloadTimeout)
        defer cancel()
        req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
        if err != nil {
                return err
        }
        resp, err := http.DefaultClient.Do(req)
        if err != nil {
                return err
        }
        defer resp.Body.Close()
        if resp.StatusCode != http.StatusOK {
                return fmt.Errorf("status %s", resp.Status)
        }
        out, err := os.Create(dest)
        if err != nil {
                return err
        }
        _, copyErr := io.Copy(out, resp.Body)
        closeErr := out.Close()
        if !isWindows() {
                os.Chmod(dest, 0o755)
        }
        if copyErr != nil {
                return copyErr
        }
        return closeErr
}

// ytDlpVersion returns the companion binary's version (best-effort).
// Spawned ONCE and cached: on Windows with real-time antivirus each
// yt-dlp.exe launch costs 1–3 s, and /health is polled by every page load
// and connect check — a live health answer must be instant.
var (
        ytDlpVersionOnce sync.Once
        ytDlpVersionVal  string
)

func ytDlpVersion() string {
        ytDlpVersionOnce.Do(func() { ytDlpVersionVal = readYtDlpVersion() })
        return ytDlpVersionVal
}

// readYtDlpVersion is the one actual spawn (swapped in tests).
var readYtDlpVersion = func() string {
        ctx, cancel := context.WithTimeout(context.Background(), updateTimeout)
        defer cancel()
        out, err := exec.CommandContext(ctx, ytDlpPath(), "--version").Output()
        if err != nil {
                return "?"
        }
        return strings.TrimSpace(string(out))
}

// updateYtDlp best-effort self-update in the background (yt-dlp -U keeps
// the YouTube protocol knowledge current; failures are ignored — the
// running version still works until the next restart).
func updateYtDlp() {
        go func() {
                ctx, cancel := context.WithTimeout(context.Background(), updateTimeout)
                defer cancel()
                cmd := exec.CommandContext(ctx, ytDlpPath(), "-U")
                cmd.Output() // best-effort; ignore errors
        }()
}

// ---------------------------------------------------------------------------
// the transcript fetch + parse
// ---------------------------------------------------------------------------

type cue struct {
        Start float64 `json:"start"`
        Dur   float64 `json:"dur"`
        Text  string  `json:"text"`
}

type transcript struct {
        Cues     []cue
        Language string
        At       time.Time
}

var (
        cacheMu sync.Mutex
        cache   = map[string]transcript{}
)

func cacheGet(id string) (transcript, bool) {
        cacheMu.Lock()
        defer cacheMu.Unlock()
        t, ok := cache[id]
        if ok && time.Since(t.At) > cacheTTL {
                delete(cache, id)
                return transcript{}, false
        }
        return t, ok
}

func cachePut(id string, t transcript) {
        cacheMu.Lock()
        defer cacheMu.Unlock()
        // The org's rule: never accumulate. Bounded shelf, oldest evicted.
        for len(cache) >= cacheMaxVideos {
                var oldestID string
                var oldestAt time.Time
                for k, v := range cache {
                        if oldestID == "" || v.At.Before(oldestAt) {
                                oldestID, oldestAt = k, v.At
                        }
                }
                delete(cache, oldestID)
        }
        cache[id] = t
}

// json3 is YouTube's timedtext JSON shape: {"events":[{"tStartMs":…,
// "dDurationMs":…, "segs":[{"utf8":"…"}]}]}.
type json3 struct {
        Events []struct {
                TStartMs    int64 `json:"tStartMs"`
                DDurationMs int64 `json:"dDurationMs"`
                Segs        []struct {
                        UTF8 string `json:"utf8"`
                } `json:"segs"`
        } `json:"events"`
}

// parseJSON3 turns the caption file into normalized cues. Pure —
// unit-tested.
func parseJSON3(data []byte) []cue {
        var doc json3
        if err := json.Unmarshal(data, &doc); err != nil {
                return nil
        }
        var cues []cue
        for _, event := range doc.Events {
                if len(event.Segs) == 0 {
                        continue // formatting-only event
                }
                var b strings.Builder
                for _, seg := range event.Segs {
                        b.WriteString(seg.UTF8)
                }
                text := strings.NewReplacer("\n", " ", "\r", " ", "\u2028", " ", "\u2029", " ").
                        Replace(b.String())
                text = strings.Join(strings.Fields(text), " ")
                if text == "" {
                        continue
                }
                cues = append(cues, cue{
                        Start: float64(event.TStartMs) / 1000.0,
                        Dur:   float64(event.DDurationMs) / 1000.0,
                        Text:  text,
                })
        }
        if len(cues) == 0 {
                return nil
        }
        sort.SliceStable(cues, func(i, j int) bool { return cues[i].Start < cues[j].Start })
        return cues
}

// pickSubtitleFile prefers English (the original "en-orig" before
// ASR "en"), then Hindi, then whatever arrived.
func pickSubtitleFile(files []string) (string, string) {
        if len(files) == 0 {
                return "", ""
        }
        score := func(name string) int {
                base := filepath.Base(name)
                switch {
                case strings.Contains(base, ".en"):
                        return 0
                case strings.Contains(base, ".hi"):
                        return 1
                default:
                        return 2
                }
        }
        sort.SliceStable(files, func(i, j int) bool { return score(files[i]) < score(files[j]) })
        pick := files[0]
        lang := "auto"
        if stem := strings.TrimSuffix(filepath.Base(pick), ".json3"); stem != pick {
                if i := strings.LastIndex(stem, "."); i >= 0 && i+1 < len(stem) {
                        lang = stem[i+1:] // cap.en-orig.json3 → "en-orig"
                }
        }
        return pick, lang
}

// runYtDlp runs one caption fetch into dir under ctx. extraArgs allow
// the cookie-fallback attempt. Returns yt-dlp's stderr and run error.
func runYtDlp(ctx context.Context, dir, url string, subLangs []string, extraArgs ...string) (string, error) {
        args := append([]string{
                "--skip-download",
                "--write-auto-subs",
                "--sub-langs", strings.Join(subLangs, ","),
                "--sub-format", "json3",
                "--no-playlist",
                "--no-warnings",
                "-o", filepath.Join(dir, "cap"),
        }, extraArgs...)
        args = append(args, url)
        cmd := exec.CommandContext(ctx, ytDlpPath(), args...)
        stderr := &strings.Builder{}
        cmd.Stderr = stderr
        err := cmd.Run()
        return stderr.String(), err
}

// subLangsPlans — the caption-language requests, in order (v1.0.2).
//
// The v1.0.1 single request "en.*,hi.*" asked YouTube for EVERY English
// and Hindi auto-caption track at once. Auto-TRANSLATED tracks are
// rate-limited hard (HTTP 429) even on a clean home IP, and yt-dlp
// aborts the whole download when any requested track fails — a Hindi
// lecture with perfect hi-orig captions still answered "fetch-failed"
// because the en machine-translation 429'd (live-caught 2026-12-27 on
// the self-test video xUqsf6YQkgc). So:
//
//   1. "en-orig,hi-orig" — the ORIGINAL spoken-language auto track only
//      (YouTube marks it -orig). This is what we actually want, and it
//      is never a translation. One request, one track.
//   2. "en.*" — videos captioned in English without an -orig label.
//   3. "hi.*" — the same for Hindi.
//
// Each plan is a separate yt-dlp run, so one language's refusal can
// never poison another's answer. The whole fetch shares ONE 42s budget
// (below the website's 45s client timeout).
var subLangsPlans = [][]string{
        {"en-orig", "hi-orig"},
        {"en.*"},
        {"hi.*"},
}

// trySubLangsPlans runs the plans in order until one produces caption
// files. Stops early on the bot-check wall (the cookie fallback's job).
// Returns the last stderr/error, the files found, and whether the last
// attempt was the bot check.
func trySubLangsPlans(ctx context.Context, dir, url string, extraArgs ...string) (string, error, []string, bool) {
        var stderr string
        var runErr error
        for _, langs := range subLangsPlans {
                if ctx.Err() != nil {
                        return stderr, runErr, nil, false
                }
                stderr, runErr = runYtDlp(ctx, dir, url, langs, extraArgs...)
                matches, _ := filepath.Glob(filepath.Join(dir, "*.json3"))
                if len(matches) > 0 {
                        return stderr, runErr, matches, false
                }
                if botChecked(stderr) {
                        return stderr, runErr, nil, true
                }
        }
        return stderr, runErr, nil, false
}

// botChecked — YouTube's "Sign in to confirm you're not a bot" wall. On a
// home IP it is rare; when it happens, the volunteer's own signed-in
// browser cookies (read LOCALLY by yt-dlp, never leaving this computer)
// answer it.
func botChecked(stderr string) bool {
        return strings.Contains(strings.ToLower(stderr), "sign in to confirm")
}

// fetchTranscript runs yt-dlp on the video, parses the auto-captions and
// returns the cues. Errors are REASONS (never raw panics), because the
// browser only surfaces [] — the member never sees any of this.
func fetchTranscript(id string) (transcript, string, error) {
        if !youtubeIDRe.MatchString(id) {
                return transcript{}, "bad-id", nil
        }
        if t, ok := cacheGet(id); ok {
                return t, "", nil
        }

        dir, err := os.MkdirTemp("", appName+"-")
        if err != nil {
                return transcript{}, "temp-failed", err
        }
        // The clean approach: whatever happens, the temp dir is GONE.
        defer os.RemoveAll(dir)

        url := "https://www.youtube.com/watch?v=" + id
        // One budget for the whole fetch (all language plans + any
        // browser-cookie fallback), comfortably inside the website's
        // 45s client timeout.
        ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
        defer cancel()

        stderrText, runErr, matches, bot := trySubLangsPlans(ctx, dir, url)
        firstStderr := stderrText
        firstBot := bot

        // The cookie fallback: only when the plain attempt hit YouTube's bot
        // check, try the volunteer's signed-in browsers (cookies are read
        // LOCALLY by yt-dlp and never leave this computer). Stops at the
        // first browser that answers captions.
        if len(matches) == 0 && bot {
                for _, browser := range []string{"chrome", "edge", "firefox"} {
                        if ctx.Err() != nil {
                                break
                        }
                        stderrText, runErr, matches, _ = trySubLangsPlans(ctx, dir, url, "--cookies-from-browser", browser)
                        if len(matches) > 0 {
                                break
                        }
                }
        }

        if len(matches) == 0 {
                // Classify from the ROOT cause: when the plain attempt hit the
                // bot check and every browser fallback also failed, the wall is
                // still the bot check (a missing browser cookie store is just
                // the fallback's own noise). A budget that ran out mid-fallback
                // is a timeout, not whatever the last partial error said.
                useStderr := stderrText
                if firstBot {
                        useStderr = firstStderr
                }
                reason, detail := classifyYtDlpError(runErr, useStderr)
                if ctx.Err() == context.DeadlineExceeded {
                        reason, detail = "timeout", "yt-dlp took too long"
                }
                return transcript{}, reason, errors.New(detail)
        }

        file, lang := pickSubtitleFile(matches)
        data, err := os.ReadFile(file)
        if err != nil {
                return transcript{}, "read-failed", err
        }
        cues := parseJSON3(data)
        if cues == nil {
                return transcript{}, "no-captions", nil
        }
        t := transcript{Cues: cues, Language: lang, At: time.Now()}
        cachePut(id, t)
        return t, "", nil
}

// classifyYtDlpError maps a failed run to a short reason + detail.
func classifyYtDlpError(err error, stderr string) (string, string) {
        low := strings.ToLower(stderr)
        detail := strings.TrimSpace(stderr)
        if len(detail) > 200 {
                detail = detail[:200]
        }
        if err != nil && ctxErr(err) == context.DeadlineExceeded {
                return "timeout", "yt-dlp took too long"
        }
        switch {
        case strings.Contains(low, "no subtitles"), strings.Contains(low, "no automatic captions"):
                return "no-captions", detail
        case strings.Contains(low, "429"), strings.Contains(low, "too many requests"):
                return "rate-limited", detail
        case botChecked(stderr), strings.Contains(low, "private video"), strings.Contains(low, "video unavailable"), strings.Contains(low, "does not exist"):
                return "video-unavailable", detail
        case strings.Contains(low, "requested format is not available"):
                return "no-captions", detail
        }
        return "fetch-failed", detail
}

func ctxErr(err error) error {
        var exitErr *exec.ExitError
        if errors.As(err, &exitErr) {
                return nil
        }
        return err
}

// ---------------------------------------------------------------------------
// the HTTP server
// ---------------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, body any) {
        w.Header().Set("Content-Type", "application/json")
        w.WriteHeader(status)
        json.NewEncoder(w).Encode(body)
}

// loopbackOrigin — this computer's own pages. Browsers attach an
// Origin header even to SAME-ORIGIN POSTs (but not to GETs), which is
// exactly why v1.0.0's self-test page broke: its own POST /transcript
// arrived with Origin http://127.0.0.1:8765, that origin was not in the
// allowlist, and the 403 the page got back carried no reason — rendered
// as a bare "failed in 0.0s". Loopback origins are the helper's own
// self-test page or another local program — never a website (the
// BROWSER sets Origin, a page cannot fake it), so this stays inside the
// "only this computer" promise.
func loopbackOrigin(origin string) bool {
        return strings.HasPrefix(origin, "http://127.0.0.1:") ||
                strings.HasPrefix(origin, "http://localhost:") ||
                strings.HasPrefix(origin, "http://[::1]:")
}

// cors applies the CORS rules ONLY for allowlisted origins.
func cors(w http.ResponseWriter, r *http.Request) bool {
        origin := r.Header.Get("Origin")
        if origin == "" {
                return true // same-origin GET (the self-test page) or curl
        }
        if !allowedOrigins[origin] && !loopbackOrigin(origin) {
                return false
        }
        w.Header().Set("Access-Control-Allow-Origin", origin)
        w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
        w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
        w.Header().Add("Vary", "Origin")
        return true
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
        if r.Method == http.MethodOptions {
                cors(w, r)
                w.WriteHeader(http.StatusNoContent)
                return
        }
        if r.Method != http.MethodGet {
                writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "reason": "get-only"})
                return
        }
        if !cors(w, r) {
                writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "reason": "not-allowed"})
                return
        }
        writeJSON(w, http.StatusOK, map[string]any{
                "app":     appName,
                "version": appVersion,
                "ytdlp":   ytDlpVersion(),
                "ok":      true,
        })
}

func handleTranscript(w http.ResponseWriter, r *http.Request) {
        if r.Method == http.MethodOptions {
                cors(w, r)
                w.WriteHeader(http.StatusNoContent)
                return
        }
        if r.Method != http.MethodPost {
                writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "reason": "post-only"})
                return
        }
        if !cors(w, r) {
                writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "reason": "not-allowed"})
                return
        }
        r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
        var req struct {
                YouTubeID string `json:"youtube_id"`
        }
        if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
                writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "reason": "bad-request"})
                return
        }
        start := time.Now()
        activeFetches.Add(1)
        t, reason, err := fetchTranscript(req.YouTubeID)
        activeFetches.Add(-1)
        elapsed := time.Since(start).Seconds()
        // The console window is the pilot's diagnostic surface: one line
        // per fetch — what the member asked for, how it ended, how long.
        if err == nil && reason == "" {
                fmt.Printf("[fetch] %s -> ok · %d cues · %s · %.1fs\n",
                        req.YouTubeID, len(t.Cues), t.Language, elapsed)
        } else {
                fmt.Printf("[fetch] %s -> %s · %.1fs\n", req.YouTubeID, reason, elapsed)
        }
        if err == nil && reason != "" {
                writeJSON(w, http.StatusOK, map[string]any{"ok": false, "reason": reason})
                return
        }
        if err != nil {
                writeJSON(w, http.StatusOK, map[string]any{
                        "ok": false, "reason": reason, "detail": err.Error(),
                })
                return
        }
        writeJSON(w, http.StatusOK, map[string]any{
                "ok":        true,
                "cues":      t.Cues,
                "language":  t.Language,
                "cached":    elapsed < 0.1,
                "elapsed_s": mathRound1(elapsed),
                "cue_count": len(t.Cues),
        })
}

func mathRound1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }

func handleStatusPage(w http.ResponseWriter, r *http.Request) {
        if r.URL.Path != "/" {
                http.NotFound(w, r)
                return
        }
        w.Header().Set("Content-Type", "text/html; charset=utf-8")
        // v1.0.4 — the self-test page also offers the download link for a
        // new computer; one source of truth for the asset URL.
        fmt.Fprint(w, strings.Replace(statusPageHTML, "{{DOWNLOAD_URL}}", downloadURL, 1))
}

func main() {
        port := flag.Int("port", defaultPort, "the localhost port to serve on")
        noBrowser := flag.Bool("no-browser", false, "do not open the tagging site on start")
        noUpdate := flag.Bool("no-update", false, "do not check GitHub for a newer helper on start")
        flag.Parse()

        if err := ensureYtDlp(); err != nil {
                fmt.Println("WARNING:", err)
                fmt.Println("The helper will keep trying to download yt-dlp on the next start.")
                os.Exit(1)
        }
        updateYtDlp()

        mux := http.NewServeMux()
        mux.HandleFunc("/health", handleHealth)
        mux.HandleFunc("/transcript", handleTranscript)
        mux.HandleFunc("/", handleStatusPage)

        // v1.1.0 — when this process was started by the old copy after a
        // self-update, it waits briefly for the old listener to be released
        // and does not open the browser a second time.
        restarted := os.Getenv(restartedEnv) != ""
        addr := fmt.Sprintf("127.0.0.1:%d", *port)
        ln, err := listenLocal(*port, restarted)
        if err != nil {
                // v1.1.1 — a second double-click while the helper is already
                // running used to print "port in use" and exit, leaving the
                // volunteer staring at a closing window. Now it opens the
                // tagging site (installed app first, as on start) so the
                // helper is always a reliable way back to the site.
                if helperAlreadyRunning(*port) {
                        fmt.Println("Bhakti Transcript Helper is already running - opening the tagging site.")
                        if !*noBrowser {
                                _ = openSite(connectSiteURL)
                        }
                        return
                }
                fmt.Println("Could not start on port", *port, "-", err)
                fmt.Println("Another program is using this port. Close it and start the helper again.")
                os.Exit(1)
        }
        // Remove the previous update's old copy / any leftover staged .update
        // next to this exe (the old process may still be exiting; best-effort).
        if exePath, err := os.Executable(); err == nil {
                exePath, _ = filepath.Abs(exePath)
                cleanupUpdateLeftoversSoon(exePath)
        }

        fmt.Println("==============================================================")
        fmt.Println(" Bhakti Grantha Seva — Transcript Helper v" + appVersion)
        fmt.Println("==============================================================")
        fmt.Println("")
        fmt.Println(" RUNNING. Keep this window open while you tag statements.")
        fmt.Println("")
        fmt.Printf(" Self-test page : http://127.0.0.1:%d\n", *port)
        fmt.Printf(" yt-dlp        : %s (%s)\n", ytDlpVersion(), ytDlpPath())
        fmt.Println(" Updates       : automatic from GitHub on start (no need to")
        fmt.Println("                 download the helper again).")
        fmt.Println("")
        fmt.Println(" The tagging site connects to this helper with one click —")
        fmt.Println(" the helper opened the site's connect page for you (in your")
        fmt.Println(" installed Bhakti Grantha Sevā app if you have one, otherwise")
        fmt.Println(" in your browser): press 'Allow & connect helper' and choose")
        fmt.Println(" Allow once. (Only needed the first time on this computer.)")
        fmt.Println(" Close this window when you are done; everything it fetched is")
        fmt.Println(" discarded on exit.")
        fmt.Println("")
        fmt.Printf(" Serving on http://%s (this computer only)\n", addr)

        srv := &http.Server{Handler: mux}
        serveErr := make(chan error, 1)
        go func() { serveErr <- srv.Serve(ln) }()

        // v1.0.4/1.0.5 — open the site's connect panel for the volunteer:
        // in their installed "Bhakti Grantha Sevā" app window when there is
        // one (v1.0.5), else their default browser. Launched after the
        // listener is up; -no-browser disables it (scripts). A restarted
        // copy (after a self-update) skips it: the site is already open.
        if !*noBrowser && !restarted {
                go func() {
                        time.Sleep(350 * time.Millisecond)
                        _ = openSite(connectSiteURL)
                }()
        }
        // v1.1.0 — background self-update from GitHub Releases. On a newer
        // release it replaces this exe in place, starts the new copy and
        // closes srv, which ends Serve cleanly and exits the old process.
        if !*noUpdate {
                startSelfUpdateLoop(srv)
        }

        if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
                fmt.Println("server stopped:", err)
        }
}

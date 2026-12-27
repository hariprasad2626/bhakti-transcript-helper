package main

import (
        "encoding/json"
        "net/http"
        "net/http/httptest"
        "strings"
        "sync"
        "testing"
        "time"
)

// parseJSON3 — the whole caption pipeline's pure core.
func TestParseJSON3(t *testing.T) {
        raw := `{
          "events": [
            {"tStartMs": 1000, "dDurationMs": 2000, "segs": [{"utf8": "So this shraddha "}, {"utf8": "is explained"}]},
            {"tStartMs": 3000, "dDurationMs": 0, "segs": []},
            {"tStartMs": 4000, "dDurationMs": 1500, "segs": [{"utf8": "\n"}, {"utf8": "as the seed"}]},
            {"tStartMs": 6000, "dDurationMs": 900, "segs": [{"utf8": "   "}]},
            {"tStartMs": 2500, "dDurationMs": 500, "segs": [{"utf8": "of bhakti."}]}
          ]
        }`
        cues := parseJSON3([]byte(raw))
        if len(cues) != 3 {
                t.Fatalf("want 3 cues, got %d", len(cues))
        }
        if cues[0].Start != 1.0 || cues[0].Dur != 2.0 {
                t.Errorf("first cue timing wrong: %+v", cues[0])
        }
        if cues[0].Text != "So this shraddha is explained" {
                t.Errorf("joined text wrong: %q", cues[0].Text)
        }
        // Sorted by start even though the input was shuffled: 1.0, 2.5, 4.0.
        if cues[1].Start != 2.5 || cues[1].Text != "of bhakti." {
                t.Errorf("second cue (sort) wrong: %+v", cues[1])
        }
        if cues[2].Text != "as the seed" { // newline-only segs collapsed away
                t.Errorf("newline collapse wrong: %q", cues[2].Text)
        }
        if parseJSON3([]byte(`{"events": []}`)) != nil {
                t.Error("empty events must answer nil (→ no-captions)")
        }
        if parseJSON3([]byte(`not json`)) != nil {
                t.Error("garbage must answer nil, never panic")
        }
}

func TestPickSubtitleFilePrefersEnglishThenHindi(t *testing.T) {
        files := []string{
                "/tmp/x/cap.hi.json3",
                "/tmp/x/cap.en-orig.json3",
                "/tmp/x/cap.ta.json3",
        }
        pick, lang := pickSubtitleFile(files)
        if !strings.Contains(pick, "en-orig") {
                t.Errorf("English must win, got %s", pick)
        }
        if lang != "en-orig" {
                t.Errorf("language extracted wrong: %q", lang)
        }
        // Hindi wins when no English exists.
        pick2, lang2 := pickSubtitleFile([]string{"/tmp/x/cap.hi.json3", "/tmp/x/cap.ta.json3"})
        if !strings.Contains(pick2, ".hi.") || lang2 != "hi" {
                t.Errorf("Hindi fallback wrong: %s %s", pick2, lang2)
        }
        if _, lang3 := pickSubtitleFile(nil); lang3 != "" {
                t.Error("no files must answer empty")
        }
}

func TestCacheBoundedAndExpiring(t *testing.T) {
        cache = map[string]transcript{}
        for i := 0; i < cacheMaxVideos+5; i++ {
                id := "aaaaaaaaaa" + string(rune('a'+i))
                cachePut(id, transcript{At: time.Now().Add(time.Duration(i) * time.Minute)})
        }
        if len(cache) != cacheMaxVideos {
                t.Fatalf("the shelf must stay capped at %d, got %d", cacheMaxVideos, len(cache))
        }
        // The oldest entries were evicted, the newest survive.
        if _, ok := cache["aaaaaaaaaaa"]; ok { // i == 0 → evicted
                t.Error("the oldest video must be evicted")
        }
        // TTL expiry.
        cachePut("bbbbbbbbbbb", transcript{At: time.Now().Add(-cacheTTL - time.Minute)})
        if _, ok := cacheGet("bbbbbbbbbbb"); ok {
                t.Error("expired entries must be dropped")
        }
}

func TestClassifyYtDlpError(t *testing.T) {
        reason, _ := classifyYtDlpError(nil, "ERROR: [youtube] xyz: There are no subtitles for this video")
        if reason != "no-captions" {
                t.Errorf("no-captions reason wrong: %s", reason)
        }
        reason, _ = classifyYtDlpError(nil, "ERROR: [youtube] xyz: Private video. Sign in to confirm your age")
        if reason != "video-unavailable" {
                t.Errorf("unavailable reason wrong: %s", reason)
        }
        reason, _ = classifyYtDlpError(nil, "ERROR: unable to download video data: HTTP Error 403: Forbidden")
        if reason != "fetch-failed" {
                t.Errorf("generic reason wrong: %s", reason)
        }
        reason, _ = classifyYtDlpError(nil, "ERROR: Unable to download video subtitles for 'en': HTTP Error 429: Too Many Requests")
        if reason != "rate-limited" {
                t.Errorf("429 must map to rate-limited, got: %s", reason)
        }
}

// v1.0.2: the language plans. The first attempt must ask ONLY for the
// ORIGINAL auto-caption tracks (never the machine-translated ones that
// 429 and abort yt-dlp), and the fallbacks must be SEPARATE single-language
// requests so one language's refusal cannot poison the other.
func TestSubLangsPlans(t *testing.T) {
        if len(subLangsPlans) < 2 {
                t.Fatal("expected an original-track plan plus fallbacks")
        }
        first := strings.Join(subLangsPlans[0], ",")
        if first != "en-orig,hi-orig" {
                t.Errorf("first plan must be the -orig tracks only, got %q", first)
        }
        for i, plan := range subLangsPlans {
                joined := strings.Join(plan, ",")
                if strings.Contains(joined, ".*") && strings.Contains(joined, ",") {
                        t.Errorf("plan %d mixes wildcard languages (%q) — one 429 would abort the other", i, joined)
                }
        }
        if strings.Join(subLangsPlans[len(subLangsPlans)-1], ",") != "hi.*" {
                t.Errorf("last fallback must be hi.*, got %v", subLangsPlans[len(subLangsPlans)-1])
        }
        if !youtubeIDRe.MatchString(selfTestVideo) {
                t.Errorf("self-test video id is invalid: %q", selfTestVideo)
        }
        if selfTestVideo != "hYQ2IQHJABY" {
                t.Errorf("self-test video should be the org's English class video hYQ2IQHJABY, got %q", selfTestVideo)
        }
        if !strings.Contains(statusPageHTML, "https://bhaktigranthaseva.vercel.app/#connect-helper") {
                t.Error("self-test page must link to the site's #connect-helper panel")
        }
        if !strings.Contains(statusPageHTML, selfTestVideo) {
                t.Error("self-test page must use the same selfTestVideo constant")
        }
}

// v1.0.4 — one-click onboarding: the helper opens the site's connect
// panel itself on start, and the self-test page offers the same latest
// release asset as a download link (resolved from the constant).
func TestConnectSiteAndDownloadLink(t *testing.T) {
        if connectSiteURL != "https://bhaktigranthaseva.vercel.app/#connect-helper" {
                t.Errorf("connectSiteURL changed: %q", connectSiteURL)
        }
        if downloadURL != "https://github.com/hariprasad2626/bhakti-transcript-helper/releases/latest/download/BhaktiTranscriptHelper.exe" {
                t.Errorf("downloadURL changed: %q", downloadURL)
        }
        if !strings.Contains(statusPageHTML, "{{DOWNLOAD_URL}}") {
                t.Error("self-test page should carry the download placeholder")
        }
        rec := httptest.NewRecorder()
        handleStatusPage(rec, httptest.NewRequest("GET", "/", nil))
        body := rec.Body.String()
        if !strings.Contains(body, `href="`+downloadURL+`"`) {
                t.Error("served self-test page must resolve the download link to the latest release asset")
        }
        if strings.Contains(body, "{{DOWNLOAD_URL}}") {
                t.Error("served self-test page must not leave the placeholder unresolved")
        }
        // The default-browser launcher per OS carries the connect URL as
        // one argument (so the #connect-helper hash arrives intact).
        for _, tc := range []struct{ goos, name, arg string }{
                {"windows", "rundll32", "url.dll,FileProtocolHandler"},
                {"darwin", "open", ""},
                {"linux", "xdg-open", ""},
        } {
                name, args := browserCommand(tc.goos, connectSiteURL)
                if name != tc.name {
                        t.Errorf("%s launcher = %q, want %q", tc.goos, name, tc.name)
                }
                if tc.arg != "" {
                        if len(args) != 2 || args[0] != tc.arg || args[1] != connectSiteURL {
                                t.Errorf("%s args = %v", tc.goos, args)
                        }
                } else if len(args) != 1 || args[0] != connectSiteURL {
                        t.Errorf("%s args = %v", tc.goos, args)
                }
        }
}

// The bot-check wall (the Phase-72 cloud-IP wall) triggers the
// cookies-from-browser fallback; every other failure does not.
func TestBotChecked(t *testing.T) {
        if !botChecked("ERROR: [youtube] xUqsf6YQkgc: Sign in to confirm you’re not a bot") {
                t.Error("the bot check must be detected (note: smart quote)")
        }
        if !botChecked("ERROR: Sign in to confirm you're not a bot.") {
                t.Error("the bot check must be detected (plain quote)")
        }
        if botChecked("ERROR: HTTP Error 429: Too Many Requests") {
                t.Error("a rate limit must not look like the bot check")
        }
        if botChecked("no subtitles") {
                t.Error("no-captions must not look like the bot check")
        }
}

// The HTTP surface: CORS allowlist + the endpoints' contracts.
// v1.0.3: /health must answer instantly. The yt-dlp version is spawned
// ONCE and cached — spawning it per health probe cost 1–3 s on Windows
// (antivirus scanning yt-dlp.exe), which timed out the site's detection.
func TestYtDlpVersionIsCached(t *testing.T) {
        ytDlpVersionOnce = sync.Once{}
        ytDlpVersionVal = ""
        calls := 0
        orig := readYtDlpVersion
        readYtDlpVersion = func() string {
                calls++
                return "2099.01.01"
        }
        defer func() {
                readYtDlpVersion = orig
                ytDlpVersionOnce = sync.Once{}
                ytDlpVersionVal = ""
        }()
        for i := 0; i < 3; i++ {
                if got := ytDlpVersion(); got != "2099.01.01" {
                        t.Fatalf("ytDlpVersion() = %q, want cached 2099.01.01", got)
                }
        }
        if calls != 1 {
                t.Fatalf("yt-dlp version was probed %d times, want exactly 1 (cached)", calls)
        }
}

func TestHealthAndTranscriptHandlers(t *testing.T) {
        // A disallowed origin is refused on /transcript (some other website
        // must never drive the volunteer's helper).
        req := httptest.NewRequest(http.MethodPost, "/transcript", strings.NewReader(`{"youtube_id":"xUqsf6YQkgc"}`))
        req.Header.Set("Origin", "https://evil.example.com")
        rec := httptest.NewRecorder()
        handleTranscript(rec, req)
        if rec.Code != http.StatusForbidden {
                t.Fatalf("disallowed origin: want 403, got %d", rec.Code)
        }
        // …and the refusal must carry a structured reason (v1.0.0 answered a
        // bare {"error":…} the self-test page could only render as "failed").
        var refused struct {
                OK     bool   `json:"ok"`
                Reason string `json:"reason"`
        }
        json.Unmarshal(rec.Body.Bytes(), &refused)
        if refused.OK || refused.Reason != "not-allowed" {
                t.Errorf("refusal body wrong: %s", rec.Body.String())
        }

        // THE v1.0.1 REGRESSION: the self-test page's own POST. Browsers
        // attach an Origin header even to SAME-ORIGIN POSTs, so the helper's
        // own page (127.0.0.1:8765) must be allowed through — in v1.0.0 it was
        // not, and the self-test died as "failed in 0.0s". The bad id keeps
        // this test network-free: it answers "bad-id" without spawning
        // yt-dlp.
        for _, ownOrigin := range []string{
                "http://127.0.0.1:8765",
                "http://localhost:8765",
                "http://[::1]:8765",
                "http://localhost:5173", // a local dev server, also loopback
        } {
                req = httptest.NewRequest(http.MethodPost, "/transcript", strings.NewReader(`{"youtube_id":"short"}`))
                req.Header.Set("Origin", ownOrigin)
                rec = httptest.NewRecorder()
                handleTranscript(rec, req)
                if rec.Code != http.StatusOK {
                        t.Fatalf("own origin %s: want 200 (bad-id body), got %d", ownOrigin, rec.Code)
                }
                var body struct {
                        OK     bool   `json:"ok"`
                        Reason string `json:"reason"`
                }
                json.Unmarshal(rec.Body.Bytes(), &body)
                if body.OK || body.Reason != "bad-id" {
                        t.Errorf("own origin %s: body wrong: %s", ownOrigin, rec.Body.String())
                }
                if rec.Header().Get("Access-Control-Allow-Origin") != ownOrigin {
                        t.Errorf("own origin %s: CORS header missing", ownOrigin)
                }
        }

        // The production site's origin gets CORS headers.
        req = httptest.NewRequest(http.MethodGet, "/health", nil)
        req.Header.Set("Origin", "https://bhaktigranthaseva.vercel.app")
        rec = httptest.NewRecorder()
        handleHealth(rec, req)
        if rec.Code != http.StatusOK {
                t.Fatalf("health: want 200, got %d", rec.Code)
        }
        var health struct {
                App string `json:"app"`
                OK  bool   `json:"ok"`
        }
        json.Unmarshal(rec.Body.Bytes(), &health)
        if health.App != appName || !health.OK {
                t.Errorf("health body wrong: %s", rec.Body.String())
        }
        if rec.Header().Get("Access-Control-Allow-Origin") != "https://bhaktigranthaseva.vercel.app" {
                t.Error("CORS header missing for the allowed origin")
        }

        // A bad id answers a structured reason, never a 500.
        req = httptest.NewRequest(http.MethodPost, "/transcript", strings.NewReader(`{"youtube_id":"short"}`))
        rec = httptest.NewRecorder()
        handleTranscript(rec, req)
        var body struct {
                OK     bool   `json:"ok"`
                Reason string `json:"reason"`
        }
        json.Unmarshal(rec.Body.Bytes(), &body)
        if body.OK || body.Reason != "bad-id" {
                t.Errorf("bad-id body wrong: %s", rec.Body.String())
        }
}

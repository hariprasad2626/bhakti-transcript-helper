# Bhakti Grantha Seva — Transcript Helper

A tiny program for Windows (Mac later) that a volunteer runs **on their own
computer** while tagging statements. The tagging website
(https://bhaktigranthaseva.vercel.app) detects it automatically and uses it
for one thing: fetching a YouTube lecture's **auto-captions from the
volunteer's own internet connection** — the one thing that works for the
org's **unlisted** classes (YouTube blocks every server; a home connection
is trusted).

The result appears in the website's statement chooser as the
**"From video transcript"** suggestions (Suggestions 4/5), alongside the
usual AI-polished versions of the member's own statement.

## For the volunteer (Windows)

1. Download **`BhaktiTranscriptHelper.exe`** from
   [Releases](https://github.com/hariprasad2626/bhakti-transcript-helper/releases/latest).
2. Double-click it. The first run downloads the official **yt-dlp**
   (~17 MB) next to itself, then shows `RUNNING`.
3. **Check it works:** open <http://127.0.0.1:8765> and press
   **"Run a test fetch"**. Green means this computer can fetch the org's
   class captions.
4. Keep the window open while tagging. That's all — the website picks it
   up automatically. Close it when done.

Notes:

- Windows may show a blue "Windows protected your PC" warning the first
  time (the program is unsigned). Click **More info → Run anyway**.
- If the self-test says `video-unavailable` with "Sign in to confirm":
  sign in to YouTube in Chrome, Edge or Firefox on that computer, then run
  the test again. The helper uses that sign-in **only** when YouTube asks
  for it, and the cookies never leave the computer.
- Every fetch — self-test or website request — is logged as one line in
  the helper's console window (e.g. `[fetch] xUqsf6YQkgc -> ok · 412 cues
  · en · 2.8s`). When something misbehaves, that line is the report.
- Phone and other computer users are **never affected**: the site simply
  behaves exactly as before for them. Nothing is visible, nothing errors.

## Changelog

- **1.0.1** — fixed the self-test page: v1.0.0 answered its OWN page's
  test POST with a CORS refusal (browsers attach an `Origin` header even
  to same-origin POSTs, but not to GETs — so `/health` worked while the
  test died instantly as "failed in 0.0s"). Loopback origins are now
  allowed; every error answer now carries a `reason` the page can show;
  each fetch is logged in the console; the yt-dlp path is printed at
  startup. The helper↔website protocol is unchanged — v1.0.0 helpers keep
  working with the site; only the self-test was broken.

## What it does — and deliberately does NOT do

- Serves **only this computer** (127.0.0.1:8765). Only the tagging
  website's origin may call it; every other website is refused.
- Receives **only a YouTube video id**. It never sees logins, tokens or
  API keys — the AI work happens on the platform's server.
- Keeps captions **in memory only**, capped at 20 videos (oldest
  evicted), 6-hour expiry. **No transcript is ever written to disk or to
  any database** — the org's rule: *"a clean approach, beginning to
  end."* Everything is discarded on exit; the one temp directory per
  fetch is deleted immediately after parsing.
- yt-dlp is the OFFICIAL release binary, downloaded from
  `github.com/yt-dlp/yt-dlp` on first run and self-updated (best-effort)
  on each start — when YouTube changes something, an update already
  exists within days.

## For the developer

```
go test ./...          # the pure logic (json3 parse, CORS, cache, reasons)
go build -o helper .   # local build
./build.sh             # cross-compile Windows + Linux + run tests
```

The protocol the website uses:

```
GET  /health     → {"app":"bhakti-transcript-helper","version":"…","ytdlp":"…"}
POST /transcript {"youtube_id":"…" }
                 → {"ok":true,"cues":[{"start":12.34,"dur":2.1,"text":"…"}],
                    "language":"en","cached":false,"elapsed_s":3.2}
                   …or {"ok":false,"reason":"no-captions"|"video-unavailable"|
                    "fetch-failed"|"timeout"|"bad-id"}
```

## License

MIT — see [LICENSE](LICENSE).

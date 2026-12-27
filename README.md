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

1. Download **`BhaktiTranscriptHelper.exe`** —
   [one click](https://github.com/hariprasad2626/bhakti-transcript-helper/releases/latest/download/BhaktiTranscriptHelper.exe)
   (or from [Releases](https://github.com/hariprasad2626/bhakti-transcript-helper/releases/latest)).
   You can also send a new volunteer the tagging site's connect page:
   <https://bhaktigranthaseva.vercel.app/#connect-helper> — it has the same
   download button.
2. Double-click it. The first run downloads the official **yt-dlp**
   (~17 MB) next to itself. When it is ready it **opens the tagging site's
   connect page for you automatically** — in your installed **Bhakti Grantha
   Sevā** app window if you have it (install the site as an app in Edge/Chrome
   and use that as usual), otherwise in your default browser. Keep the black
   helper window open.
3. On the page that opened, press **"Allow & connect helper"**, then choose
   **Allow** when the browser asks (Edge/Chrome call it loopback / local
   network access). That is a one-time step per computer; the browser
   remembers it.
4. Press **"Continue to the site"** (or sign in if asked) and start tagging.
   That's all — the website picks the helper up automatically on every
   later visit while the helper window is open. Close it when done.
5. Optional check: open <http://127.0.0.1:8765> and press **"Run a test
   fetch (English class video)"** — green means this computer can fetch the
   org's class captions. `BhaktiTranscriptHelper.exe -no-browser` skips
   opening the browser on start.

Notes:

- **Updates are automatic.** Each time the helper starts it checks GitHub for a
  newer release. If one exists it downloads it, verifies its SHA-256 checksum,
  replaces **this exact file where you saved it** (Desktop, Downloads, anywhere
  — the name and location never change, so your shortcut keeps working) and
  restarts itself. Nothing to re-download. Keep the exe in a normal folder, not
  inside a zip. If the update cannot be installed (offline, or a read-only
  folder), the helper keeps working and simply tries again next start.
- **Lost it or not sure what is wrong?** Open the tagging site on the
  computer and click the small **monitor icon** next to the Refresh button
  (desktop only). It shows whether the helper is connected, needs an update,
  or is not running, and opens the same panel with **Download** / **Try
  again**. Nothing on the site needs to be set up again - downloading the
  helper again is always safe.
- Windows may show a blue "Windows protected your PC" warning the first
  time (the program is unsigned). Click **More info → Run anyway**.
- If the self-test says `video-unavailable` with "Sign in to confirm":
  sign in to YouTube in Chrome, Edge or Firefox on that computer, then run
  the test again. The helper uses that sign-in **only** when YouTube asks
  for it, and the cookies never leave the computer.
- If the self-test says `rate-limited` (HTTP 429): YouTube is briefly
  throttling caption downloads from that connection — wait a minute and
  run the test again. The helper already avoids the translated tracks
  that trigger most of these limits.
- If the tagging site shows "browser blocked access to the helper": open
  the site's permissions (icon next to the address bar → Site settings)
  and allow **Loopback network** / **Local network**, then open
  <https://bhaktigranthaseva.vercel.app/#connect-helper> again and press
  **Allow & connect helper**. Chrome/Edge 142+ require this permission
  (Local Network Access) for any public site talking to a program on the
  computer; the site itself never asks for it automatically.
- Every fetch — self-test or website request — is logged as one line in
  the helper's console window (e.g. `[fetch] xUqsf6YQkgc -> ok · 412 cues
  · en · 2.8s`). When something misbehaves, that line is the report.
- Phone and other computer users are **never affected**: the site simply
  behaves exactly as before for them. Nothing is visible, nothing errors.

## Changelog

- **1.1.1** - **double-clicking the helper again brings the site back.**
  If a helper is already running when the exe is opened a second time (for
  example the browser or app window was closed, or the volunteer forgot
  whether it was running), the new copy now opens the tagging site / connect
  page in the installed app or default browser and exits quietly, instead of
  printing a "port in use" error. A different program owning the port still
  gets a clear message. No protocol change - v1.1.0 helpers already update
  themselves to this release on their next start.
- **1.1.0** - **the helper updates itself.** On start (a few seconds after the
  site opens) it asks GitHub for the latest release; when a newer one exists it
  downloads the Windows build, checks the SHA-256 digest GitHub publishes for
  it, replaces the running `BhaktiTranscriptHelper.exe` **in place wherever the
  volunteer saved it** (on Windows by renaming the running file to `.old`
  first, since a running exe cannot be overwritten), starts the new copy with
  the same arguments and closes the old one. A restart never opens the browser
  a second time, waits for an in-flight transcript fetch (up to 42 s) instead
  of cutting it off, and the new copy deletes the `.old` file. Offline or
  rate-limited checks are silent; a failed install logs one line and the old
  version keeps running. `-no-update` (or `BHAKTI_HELPER_NO_UPDATE=1`) switches
  it off for scripts. Automatic updates start with this version — volunteers
  on v1.0.5 or older need to download v1.1.0 once from the connect page; after
  that, no more manual downloads. Protocol and CORS unchanged.
- **1.0.5** — opens the volunteer's **installed app**, not a second browser
  window. Many volunteers installed the tagging site as a desktop app
  ("Bhakti Grantha Sevā", Edge or Chrome). On Windows the helper now finds
  that app's own Start-Menu / Desktop / taskbar shortcut and opens the app
  window at the connect page (`--app-launch-url-for-shortcuts-menu-item`,
  the same switch Chromium uses for the app's jump-list shortcuts). No
  installed app → the default browser exactly as in v1.0.4. Because the
  connect page then opens in the app's own browser profile, the one-time
  Allow applies to the very window the volunteer tags in — even if the
  default browser is a different one. Best-effort: any failure falls back
  to the browser. Protocol and CORS unchanged.
- **1.0.4** — one-click onboarding. When the helper starts it now
  **opens `https://bhaktigranthaseva.vercel.app/#connect-helper` in the
  default browser by itself**, so a new volunteer only runs the exe and
  presses **Allow & connect helper** → **Allow** once. The self-test page
  and README link the latest `BhaktiTranscriptHelper.exe` directly
  (`/releases/latest/download/…`) for a one-click download. Protocol and
  CORS unchanged; v1.0.3 helpers keep working. `-no-browser` disables the
  auto-open for scripts.
- **1.0.3** — Local Network Access compatibility (no protocol change).
  Chrome/Edge 142+ gate a public website's calls to `127.0.0.1` behind a
  per-site permission prompt, so the site can no longer detect a helper
  silently until the volunteer allows it once. The self-test page now
  links to **Open the tagging site & connect**
  (`https://bhaktigranthaseva.vercel.app/#connect-helper`) and the
  self-test now fetches the org's **English** class video
  `hYQ2IQHJABY` (most org lectures are English; the Hindi plan stays as
  a dormant fallback). The helper protocol is unchanged — v1.0.2 helpers
  keep working once the site is connected. `/health` now answers
  instantly: the yt-dlp version is read once at startup and cached
  instead of launching `yt-dlp --version` on every health probe
  (1–3 s each on Windows with antivirus), which had caused the site's
  detection probe to time out.
- **1.0.2** — caption-language fix found on a real home connection:
  v1.0.1 asked YouTube for **all** English and Hindi auto-captions in
  one yt-dlp run. Machine-translated tracks are rate-limited (HTTP 429)
  even on a clean home IP, and one refused track aborted the whole
  download, so a Hindi lecture with perfect `hi-orig` captions still
  answered `fetch-failed`. Now the helper asks for the **original
  spoken-language track only** first (`en-orig`, `hi-orig`), then falls
  back to single-language `en.*` and `hi.*` requests in separate runs.
  The self-test video (`xUqsf6YQkgc`, Hindi) now fetches `hi-orig` in
  ~8s; English lectures fetch `en-orig` in ~12s. HTTP 429 is reported
  as `rate-limited` with clear advice. Whole fetch shares one 42s
  budget (inside the website's 45s timeout).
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
- The helper **updates itself** from its own GitHub Releases
  (`github.com/hariprasad2626/bhakti-transcript-helper`) on start: it
  downloads the latest `BhaktiTranscriptHelper.exe` from GitHub, verifies
  its SHA-256 digest, replaces its own file in place and restarts. It
  never touches other files; the only files it writes next to itself are
  the update staging file (`.update`) and the briefly kept old copy
  (`.old`), both removed automatically.

## For the developer

```
go test ./...          # the pure logic (json3 parse, CORS, cache, reasons, self-update)
go build -o helper .   # local build
./build.sh             # cross-compile Windows + Linux + run tests
```

Flags: `-port 8765`, `-no-browser` (do not open the tagging site on start),
`-no-update` (do not check GitHub for a newer helper on start). Internal test
knobs: `BHAKTI_HELPER_NO_UPDATE=1`, `BHAKTI_HELPER_RELEASE_API=<url>`,
`BHAKTI_HELPER_RESTARTED=1` (set by the helper itself on its restarted copy).

The protocol the website uses:

```
GET  /health     → {"app":"bhakti-transcript-helper","version":"…","ytdlp":"…"}
POST /transcript {"youtube_id":"…" }
                 → {"ok":true,"cues":[{"start":12.34,"dur":2.1,"text":"…"}],
                    "language":"en","cached":false,"elapsed_s":3.2}
                   …or {"ok":false,"reason":"no-captions"|"video-unavailable"|
                    "fetch-failed"|"rate-limited"|"timeout"|"bad-id"}
```

## License

MIT — see [LICENSE](LICENSE).

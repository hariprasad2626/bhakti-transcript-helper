# Bhakti Grantha Seva — Transcript Helper

A tiny program for **Windows, macOS and Linux** that a volunteer runs **on their own
computer** while tagging statements. The tagging website
(https://bhaktigranthaseva.vercel.app) detects it automatically and uses it
for one thing: fetching a YouTube lecture's **auto-captions from the
volunteer's own internet connection** — the one thing that works for the
org's **unlisted** classes (YouTube blocks every server; a home connection
is trusted).

The result appears in the website's statement chooser as the
**"From video transcript"** suggestions (Suggestions 4/5), alongside the
usual AI-polished versions of the member's own statement.

**Phase 83 routing rule (29 Dec 2026):** computers use **only** this local
helper for transcript summaries — the website's server/cloud caption cache is
switched off for computers. Phones and tablets use **only** the cloud
(summaries served from the server's 24-hour caption cache) and never probe
the helper.

## For the volunteer

### Windows

1. Download **`BhaktiTranscriptHelper.exe`** —
   [one click](https://github.com/hariprasad2626/bhakti-transcript-helper/releases/latest/download/BhaktiTranscriptHelper.exe)
   (or from [Releases](https://github.com/hariprasad2626/bhakti-transcript-helper/releases/latest)).
   You can also send a new volunteer the tagging site's connect page:
   <https://bhaktigranthaseva.vercel.app/#connect-helper> — it has the same
   download button.
2. Double-click it. **On first run it asks you to pick a folder** (for example
   Desktop). It creates `BhaktiTranscriptHelper\` inside that folder, copies
   itself (and any yt-dlp already downloaded) there, starts that copy, and
   closes the original. From then on **everything stays in that one folder**:
   the helper, the official **yt-dlp** (~17 MB, downloaded on first start), and
   every future update. Use the helper from inside `BhaktiTranscriptHelper\`
   from now on; you can delete the downloaded copy in Downloads.
3. When the helper is ready it **opens the tagging site's connect page for you
   automatically** — in your installed **Bhakti Grantha Seva** app window if you
   have it (install the site as an app in Edge/Chrome and use that as usual),
   otherwise in your default browser. Keep the helper window open.
4. On the page that opened, press **"Allow & connect helper"**, then choose
   **Allow** when the browser asks (Edge/Chrome call it loopback / local
   network access). That is a one-time step per computer; the browser
   remembers it.
5. Press **"Continue to the site"** (or sign in if asked) and start tagging.
   That's all — the website picks the helper up automatically on every later
   visit while the helper window is open. Close it when done.
6. Optional check: open <http://127.0.0.1:8765> and press **"Run a test
   fetch (English class video)"** — green means this computer can fetch the
   org's class captions.

Double-clicking the helper again while it is already running simply brings the
tagging site / connect page back (installed app first, otherwise the browser).

### macOS (helper v1.2.0+)

1. Download the build for your Mac from the connect page or from Releases:
   - Apple silicon (M1/M2/M3/M4):
     [`bhakti-transcript-helper-macos-arm64`](https://github.com/hariprasad2626/bhakti-transcript-helper/releases/latest/download/bhakti-transcript-helper-macos-arm64)
   - Intel:
     [`bhakti-transcript-helper-macos-amd64`](https://github.com/hariprasad2626/bhakti-transcript-helper/releases/latest/download/bhakti-transcript-helper-macos-amd64)
2. The file is not signed or notarized (it is built from the same Go source as
   the Windows build), so macOS Gatekeeper blocks the first double-click. Open
   it once with **right-click → Open → Open**, or allow it in **System Settings
   → Privacy & Security → Open Anyway**. If Finder will not run it at all, open
   Terminal and run:
   `chmod +x ~/Downloads/bhakti-transcript-helper-macos-arm64 && ~/Downloads/bhakti-transcript-helper-macos-arm64`
   (use the `amd64` file on an Intel Mac).
3. On first run it shows a macOS folder picker, creates
   `~/<chosen folder>/BhaktiTranscriptHelper/`, moves itself there together
   with yt-dlp and future updates, and starts that copy. **Use the copy inside
   that folder from then on.**
4. The helper opens the connect page in your default browser (installed-PWA
   detection is currently Windows-only), and you press **"Allow & connect
   helper"** exactly as on Windows.

### Linux

Download `bhakti-transcript-helper-linux`, `chmod +x` it, and run it from a
terminal. The first run asks for a folder (via `zenity` or `kdialog` if
installed; otherwise it keeps running in place), downloads yt-dlp next to
itself, and opens the connect page with `xdg-open`.

## Notes

- **Updates are automatic.** Each time the helper starts it checks GitHub for a
  newer release. If one exists it downloads the asset for this OS/architecture,
  verifies its SHA-256 checksum, replaces **this exact file where it lives**
  and restarts itself. Nothing to re-download. If the update cannot be
  installed (offline, or a read-only folder), the helper keeps working and
  simply tries again next start.
- **Lost it or not sure what is wrong?** Open the tagging site on the computer
  and click the small **monitor icon** next to the Refresh button (desktop
  only). It shows whether the helper is connected, needs an update, or is not
  running, and opens the same panel with **Download** / **Try again**.
- Windows may show a blue "Windows protected your PC" warning the first time
  (the program is unsigned). Click **More info → Run anyway**. On macOS the
  equivalent step is right-click → Open the first time.
- If the self-test says `video-unavailable` with "Sign in to confirm": sign in
  to YouTube in Chrome, Edge or Firefox on that computer, then run the test
  again. The helper uses that sign-in **only** when YouTube asks for it, and
  the cookies never leave the computer.
- If the self-test says `rate-limited` (HTTP 429): YouTube is briefly
  throttling caption downloads from that connection — wait a minute and run the
  test again.
- If the tagging site shows "browser blocked access to the helper": open the
  site's permissions (icon next to the address bar → Site settings) and allow
  **Loopback network** / **Local network**, then open
  <https://bhaktigranthaseva.vercel.app/#connect-helper> again and press
  **Allow & connect helper**.
- Every fetch is logged as one line in the helper's console window.
- Phones and tablets never use the helper; they use the cloud transcript
  summary. Computers never fall back to the cloud caption cache.

## Changelog

- **1.2.0** — **one folder for everything + macOS builds + device routing.**
  - First run asks the volunteer which folder to use, creates
    `<chosen>/BhaktiTranscriptHelper/`, copies the helper (and yt-dlp if
    already present) into it, and restarts from that folder. A marker file
    makes later runs skip the prompt. `-no-install` / `-no-browser` skips the
    prompt for scripts/headless use; `BHAKTI_HELPER_INSTALL_DIR` pre-answers it.
  - New macOS release assets: `bhakti-transcript-helper-macos-arm64` and
    `bhakti-transcript-helper-macos-amd64`. Self-update now picks the asset
    matching `runtime.GOOS` + `runtime.GOARCH` (including Windows/Linux/macOS).
  - On macOS the folder picker uses `osascript`; the panel opens in the default
    browser (PWA shortcut detection remains Windows-only). Builds are unsigned,
    so the first launch needs right-click → Open / Open Anyway.
  - Works with the Phase 83 website routing: computers = helper only (server
    caption cache disabled for them); mobiles/tablets = cloud summary only.
- **1.1.1** — **double-clicking the helper again brings the site back.**
  If a helper is already running when the exe is opened a second time, the new
  copy opens the tagging site / connect page in the installed app or default
  browser and exits quietly, instead of printing a "port in use" error. A
  different program owning the port still gets a clear message. No protocol
  change.
- **1.1.0** — **the helper updates itself.** On start it asks GitHub for the
  latest release; when a newer one exists it downloads the build for its OS,
  checks the SHA-256 digest GitHub publishes for it, replaces itself in place
  (on Windows by renaming the running file to `.old` first), starts the new
  copy with the same arguments and closes the old one. A restart never opens
  the browser a second time, waits for an in-flight transcript fetch (up to
  42 s), and the new copy deletes the `.old` file. Offline or rate-limited
  checks are silent; a failed install logs one line and the old version keeps
  running. `-no-update` (or `BHAKTI_HELPER_NO_UPDATE=1`) switches it off for
  scripts. Automatic updates start with this version — volunteers on v1.0.5
  or older need to download v1.1.0 once from the connect page.
- **1.0.5** — opens the volunteer's **installed app**, not a second browser
  window. On Windows the helper finds the app's Start-Menu / Desktop / taskbar
  shortcut and opens the app window at the connect page
  (`--app-launch-url-for-shortcuts-menu-item`). No installed app → the default
  browser exactly as in v1.0.4.
- **1.0.4** — one-click onboarding. When the helper starts it opens
  `https://bhaktigranthaseva.vercel.app/#connect-helper` in the browser (or
  installed app) by itself. The self-test page and README link the latest
  `BhaktiTranscriptHelper.exe` directly.
- **1.0.3** — Local Network Access compatibility (no protocol change).
  Chrome/Edge 142+ gate a public website's calls to `127.0.0.1` behind a
  per-site permission prompt; the connect page asks for it once. `/health`
  answers instantly (yt-dlp version cached at startup). Self-test video is the
  English class video `hYQ2IQHJABY`.
- **1.0.2** — caption-language fix: ask for the original spoken-language track
  only (`en-orig`, `hi-orig`) first, then single-language fallbacks in
  separate runs; HTTP 429 is reported as `rate-limited`. Whole fetch shares
  one 42 s budget.
- **1.0.1** — fixed the self-test page's CORS refusal; loopback origins allowed;
  errors carry a `reason`; each fetch is logged; yt-dlp path printed at start.
- **1.0.0** — first Windows helper: localhost API, in-memory caption cache
  (20 videos, 6-hour TTL), official yt-dlp auto-download.

## What it does — and deliberately does NOT do

- Serves **only this computer** (127.0.0.1:8765). Only the tagging website's
  origin may call it; every other website is refused.
- Receives **only a YouTube video id**. It never sees logins, tokens or API
  keys — the AI work happens on the platform's server.
- Keeps captions **in memory only**, capped at 20 videos (oldest evicted),
  6-hour expiry. **No transcript is ever written to disk or to any database** —
  the org's rule: *"a clean approach, beginning to end."* Everything is
  discarded on exit; the one temp directory per fetch is deleted immediately
  after parsing.
- yt-dlp is the OFFICIAL release binary, downloaded from
  `github.com/yt-dlp/yt-dlp` on first run into the helper folder and
  self-updated (best-effort) on each start.
- The helper **updates itself** from its own GitHub Releases
  (`github.com/hariprasad2626/bhakti-transcript-helper`) on start: it
  downloads the matching OS/architecture asset, verifies its SHA-256 digest,
  replaces its own file in place and restarts. It never touches other files;
  the only files it writes next to itself are the update staging file
  (`.update`) and the briefly kept old copy (`.old`), both removed
  automatically. The only other file it writes is the install-folder marker
  `.bhakti-transcript-helper` created during first-run setup.

## For the developer

```
go test ./...          # pure logic (json3 parse, CORS, cache, reasons, self-update, install)
go build -o helper .   # local build
./build.sh             # cross-compile Windows + Linux + macOS (arm64/amd64) + run tests
```

Flags: `-port 8765`, `-no-browser` (do not open the tagging site on start),
`-no-update` (do not check GitHub for a newer helper on start), `-no-install`
(do not ask for a helper folder on first run). Internal test knobs:
`BHAKTI_HELPER_NO_UPDATE=1`, `BHAKTI_HELPER_RELEASE_API=<url>`,
`BHAKTI_HELPER_RESTARTED=1`, `BHAKTI_HELPER_INSTALL_DIR=<folder>`.

The protocol the website uses:

```
GET  /health     -> {"app":"bhakti-transcript-helper","version":"...","ytdlp":"..."}
POST /transcript {"youtube_id":"..." }
                 -> {"ok":true,"cues":[{"start":12.34,"dur":2.1,"text":"..."}],
                    "language":"en","cached":false,"elapsed_s":3.2}
                 or {"ok":false,"reason":"no-captions"|"video-unavailable"|
                    "fetch-failed"|"rate-limited"|"timeout"|"bad-id"}
```

## License

MIT — see [LICENSE](LICENSE).

package main

// The self-test page — the pilot's one-stop check: is the helper alive,
// is yt-dlp current, and can this COMPUTER actually fetch the org's own
// unlisted class' auto-captions? (The last question is the one thing the
// sandbox can never answer — the sandbox is itself a cloud IP.)
const statusPageHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Bhakti Grantha Seva — Transcript Helper</title>
<style>
  :root { color-scheme: dark; }
  body {
    margin: 0; min-height: 100vh; display: grid; place-items: center;
    background: #12131a; color: #e9e4d8;
    font-family: "Segoe UI", system-ui, sans-serif;
  }
  .card { max-width: 560px; width: 92%; padding: 32px; }
  h1 { font-size: 20px; margin: 0 0 4px; letter-spacing: .3px; }
  .sub { color: #9b9484; font-size: 13px; margin: 0 0 22px; }
  .row { display: flex; gap: 10px; align-items: center; padding: 10px 14px;
         background: #1b1d27; border-radius: 10px; margin-bottom: 10px;
         font-size: 14px; }
  .ok  { color: #7ddba6; font-weight: 600; }
  .bad { color: #e2846d; font-weight: 600; }
  button {
    width: 100%; padding: 12px; font-size: 15px; border: 0; cursor: pointer;
    border-radius: 10px; background: #c9a45c; color: #20180b; font-weight: 700;
  }
  button:disabled { opacity: .55; cursor: wait; }
  a.connect {
    display: block; margin-top: 10px; padding: 12px; font-size: 14px;
    border-radius: 10px; background: #1b1d27; border: 1px solid #3a3d4a;
    color: #e9e4d8; font-weight: 600; text-decoration: none; text-align: center;
  }
  a.connect:hover { border-color: #c9a45c; }
  .note { color: #9b9484; font-size: 12.5px; line-height: 1.5; margin: 12px 0 0; }
  #out {
    margin-top: 14px; padding: 14px; border-radius: 10px; display: none;
    background: #1b1d27; font-size: 13px; line-height: 1.5; white-space: pre-wrap;
  }
  code { color: #c9a45c; }
</style>
</head>
<body>
<div class="card">
  <h1>Bhakti Grantha Seva — Transcript Helper</h1>
  <p class="sub">Runs on this computer only. The tagging website detects it
     automatically; phone users are never affected.</p>
  <div class="row" id="health">Helper status: checking…</div>
  <div class="row" id="version">Version: …</div>
  <div class="row" id="ytdlp">yt-dlp: …</div>
  <button id="test">Run a test fetch (English class video)</button>
  <a class="connect" href="https://bhaktigranthaseva.vercel.app/#connect-helper" target="_blank" rel="noopener">Open the tagging site &amp; connect</a>
  <p class="note">The helper never opens a browser or website by itself. Open the
     Bhakti Grantha Seva app or website yourself (or click
     <strong>Open the tagging site &amp; connect</strong> above) — it finds this helper
     automatically. On that page click <strong>Allow &amp; connect helper</strong>, then choose
     <strong>Allow</strong> when your browser asks (Edge/Chrome call it loopback / local network
     access). That is a one-time step per computer: after it, the site finds the helper
     automatically whenever it is running; phones and other computers are never affected.
     Updates are automatic too: when the helper starts it checks GitHub for a newer version,
     replaces this exact file where you saved it and restarts itself (nothing to download again).
     New computer? <a href="{{DOWNLOAD_URL}}" style="color:#c9a45c">Download the helper for Windows</a>.</p>
  <div id="out"></div>
</div>
<script>
  const out = document.getElementById('out')
  const show = (html) => { out.style.display = 'block'; out.innerHTML = html }

  fetch('/health').then(r => r.json()).then(b => {
    if (b.app !== 'bhakti-transcript-helper') {
      document.getElementById('health').innerHTML = '<span class="bad">Unexpected answer on this port.</span>'
      return
    }
    document.getElementById('health').innerHTML =
      '<span class="ok">Helper running ✓</span>'
    document.getElementById('version').innerHTML = 'Version: <code>' + b.version + '</code>'
    document.getElementById('ytdlp').innerHTML = 'yt-dlp: <code>' + (b.ytdlp || '?') + '</code>'
  }).catch(() => {
    document.getElementById('health').innerHTML = '<span class="bad">Not reachable.</span>'
  })

  document.getElementById('test').addEventListener('click', async (e) => {
    const btn = e.currentTarget
    btn.disabled = true
    btn.textContent = 'Fetching… (up to a minute on first use)'
    const t0 = performance.now()
    try {
      const r = await fetch('/transcript', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ youtube_id: 'hYQ2IQHJABY' })
      })
      const b = await r.json()
      const seconds = ((performance.now() - t0) / 1000).toFixed(1)
      if (b.ok) {
        show('<span class="ok">SUCCESS ✓</span> in ' + seconds + 's — ' + b.cue_count +
             ' caption lines, language <code>' + b.language + '</code>.\n\n' +
             'First lines of what the helper heard:\n' +
             b.cues.slice(0, 6).map(c => c.text).join(' '))
      } else {
        show('<span class="bad">' + (b.reason || b.error || 'failed') + '</span> in ' + seconds + 's\n' +
             (b.detail ? '\n' + b.detail : '') +
             '\nno-captions → the video has no auto-captions.\n' +
             'video-unavailable → sign in to YouTube in Chrome, Edge or\n' +
             'Firefox on this computer, then run this test again (the\n' +
             'helper uses that sign-in only when YouTube asks for it).\n' +
             'fetch-failed → run this test again; if it persists, restart the helper.\n' +
             'rate-limited → YouTube is briefly throttling caption downloads from this\n' +
             'connection (HTTP 429) — wait a minute, then run the test again.\n\n' +
             'Every test is also logged in the helper\u2019s black window with\n' +
             'the exact outcome — that line tells us what really happened.')
      }
    } catch (err) {
      show('<span class="bad">The helper did not answer.</span> ' + err)
    } finally {
      btn.disabled = false
      btn.textContent = 'Run a test fetch again'
    }
  })
</script>
</body>
</html>
`

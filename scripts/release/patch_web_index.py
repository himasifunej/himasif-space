#!/usr/bin/env python3
"""Harden the page that `mygo build -platform web` writes.

MyGo generates index.html without a hook to customize it. The WebAssembly is
large, so a dropped connection on a phone used to leave "The app did not
load: TypeError: Failed to fetch". This retries the download a few times,
shows the opening of the app's splash with the download's progress in
Indonesian from the first paint, lets the page fit phones with notches,
and makes it installable (a PWA: manifest.webmanifest, written beside it).

Usage: patch_web_index.py app/build/web/index.html
"""
import hashlib
import json
import os
import re
import sys

# MyGo's canvas takes touches as a mouse: a finger dragging over a list
# presses the row under it and scrolls nothing. This turns a touch that moves
# past a few pixels into wheel scrolling of the container under where it
# started, locked to the axis it began along, with a fling after the finger
# lifts; the press is released off screen so nothing is clicked. A long press
# stays a press, and an element the app drags (a clock face, a resize edge)
# sets space_pan_hold while pressed so the touch keeps dragging it.
TOUCH_PAN = '''      ;(() => {
        const SLOP = 8, HOLD_MS = 450, SETTLE_MS = 40
        let t = null, fling = 0
        const wheel = (p, dx, dy) => p.el.dispatchEvent(new WheelEvent("wheel", { clientX: p.x0, clientY: p.y0, deltaX: dx, deltaY: dy, deltaMode: 0, bubbles: true, cancelable: true }))
        const stop = () => { cancelAnimationFrame(fling); fling = 0 }
        window.addEventListener("pointerdown", (e) => {
          if (!e.isTrusted || e.pointerType !== "touch" || !(e.target instanceof HTMLCanvasElement)) return
          if (t) { t.dead = true; return }
          const swallow = fling !== 0
          stop()
          window.space_pan_hold = false
          t = { id: e.pointerId, el: e.target, x0: e.clientX, y0: e.clientY, lx: e.clientX, ly: e.clientY, t0: e.timeStamp, lt: e.timeStamp, vx: 0, vy: 0, axis: "", pan: false, dead: false, swallow }
          if (swallow) e.stopImmediatePropagation()
        }, true)
        window.addEventListener("pointermove", (e) => {
          if (!e.isTrusted || !t || e.pointerId !== t.id) return
          if (t.swallow) { e.stopImmediatePropagation(); return }
          if (t.dead) return
          if (!t.pan) {
            const mx = e.clientX - t.x0, my = e.clientY - t.y0
            if (Math.hypot(mx, my) < SLOP || e.timeStamp - t.t0 < SETTLE_MS) return
            if (window.space_pan_hold || e.timeStamp - t.t0 > HOLD_MS) { t.dead = true; return }
            t.pan = true
            t.axis = Math.abs(mx) > Math.abs(my) ? "x" : "y"
            t.el.dispatchEvent(new PointerEvent("pointercancel", { pointerId: t.id, pointerType: "touch", clientX: -9999, clientY: -9999, bubbles: true }))
            t.lx = t.x0; t.ly = t.y0
          }
          e.stopImmediatePropagation()
          const dx = t.axis === "x" ? e.clientX - t.lx : 0, dy = t.axis === "y" ? e.clientY - t.ly : 0
          const dt = Math.max(1, e.timeStamp - t.lt)
          t.vx = 0.7 * (dx / dt) + 0.3 * t.vx; t.vy = 0.7 * (dy / dt) + 0.3 * t.vy
          t.lx = e.clientX; t.ly = e.clientY; t.lt = e.timeStamp
          if (dx || dy) wheel(t, -dx, -dy)
        }, true)
        const end = (e) => {
          if (!e.isTrusted || !t || e.pointerId !== t.id) return
          const was = t
          if (was.swallow || was.pan) e.stopImmediatePropagation()
          if (was.pan && e.type === "pointerup" && e.timeStamp - was.lt < 80) {
            let vx = was.vx, vy = was.vy, last = performance.now()
            const step = (now) => {
              const dt = Math.min(32, now - last); last = now
              wheel(was, -vx * dt, -vy * dt)
              const k = Math.pow(0.95, dt / 16); vx *= k; vy *= k
              fling = Math.hypot(vx, vy) > 0.02 ? requestAnimationFrame(step) : 0
            }
            if (Math.hypot(vx, vy) > 0.15) fling = requestAnimationFrame(step)
          }
          t = null
        }
        window.addEventListener("pointerup", end, true)
        window.addEventListener("pointercancel", end, true)
      })()
'''

# The opening of the page, until the app draws: the desktop splash's first
# act (internal/appui/splash.go) in HTML, so it shows at first paint, before
# the 8 MB of WebAssembly arrive. Sarang (direction B of canvas
# 50a3046c12de): the honeycomb, one small SVG tile faded around Ace's
# island, with a dozen cells lighting up in a ripple (opacity only, no
# blur); Ace, the black pill with two eyes, at the top where the front
# door's island is (on a phone as the Dynamic Island), fades in and
# blinks; while the download is still running after 1.1 s it stretches
# into the track and its fill is the download, the eyes riding the tip,
# or runs the track in a loop when the size is unknown. Once the app runs
# it runs the track in a loop saying "Menyambungkan…" while the app
# confirms the session and loads the first page, and fades out when the
# app says a frame shows content (space_ready, appui.App.ContentShown): the
# web's one loader, the app's own opening is off there. Colours and
# sizes are the splash's; the theme is the one saved in the browser
# (space.appearance), dark by default. Less motion: no animation, the
# honeycomb still.
HEX_DARK = ("url(\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='84' height='144'%3E"
            "%3Cpath d='M42 0 84 24v48L42 96 0 72V24zM42 96v48' fill='none' stroke='%23302d26'/%3E%3C/svg%3E\")")
HEX_LIGHT = HEX_DARK.replace("%23302d26", "%23e2dccf")
STYLE = '''    <style>
      html { background: #11110f; color: #aaa294; }
      html.sb-light { background: #f7f5ef; color: #6d6c60; }
      body { color: inherit; }
      #space-boot { position: fixed; inset: 0; z-index: 2147483646; overflow: hidden; background: #11110f; transition: opacity .3s ease-out; }
      .sb-light #space-boot { background: #f7f5ef; }
      #space-boot.sb-gone { opacity: 0; pointer-events: none; }
      .sb-hex { position: absolute; inset: 0; background-image: @HEX_DARK@; background-size: 84px 144px;
        -webkit-mask-image: radial-gradient(ellipse 70% 80% at 50% 20%, #000 0, rgba(0, 0, 0, .35) 55%, transparent 85%);
        mask-image: radial-gradient(ellipse 70% 80% at 50% 20%, #000 0, rgba(0, 0, 0, .35) 55%, transparent 85%); }
      .sb-light .sb-hex { background-image: @HEX_LIGHT@; }
      .sb-cell { position: absolute; width: 84px; height: 96px; background: #d7c3a0; opacity: 0;
        clip-path: polygon(50% 0, 100% 25%, 100% 75%, 50% 100%, 0 75%, 0 25%); animation: sb-cell 9s ease-in-out infinite; }
      .sb-ace { position: absolute; left: 50%; top: 96px; width: 160px; height: 52px; box-sizing: border-box; overflow: hidden;
        transform: translateX(-50%); border-radius: 26px; background: #000; border: 1px solid #2b2821;
        transition: width .5s cubic-bezier(.65, 0, .35, 1); animation: sb-in .4s cubic-bezier(.33, 1, .68, 1) both; }
      .sb-fill { position: absolute; left: -1px; top: -1px; height: 52px; width: 0; border-radius: 26px; background: rgb(215 195 160 / .2);
        transition: width .25s linear, opacity .3s ease-out; }
      .sb-eyes { position: absolute; top: 15px; left: 60px; display: flex; gap: 14px; transition: left .25s linear; }
      .sb-eyes i { width: 12px; height: 19px; border-radius: 6px; background: #fff; animation: sb-open .25s .5s cubic-bezier(.33, 1, .68, 1) both, sb-blink .16s .9s ease-in-out; }
      .sb-ace.sb-track { width: 420px; }
      .sb-ace.sb-busy .sb-fill { animation: sb-run 1.4s cubic-bezier(.65, 0, .35, 1) infinite; }
      .sb-ace.sb-busy .sb-eyes { animation: sb-ride 1.4s cubic-bezier(.65, 0, .35, 1) infinite; }
      .sb-status { position: absolute; left: 0; right: 0; top: 162px; margin: 0; text-align: center;
        font: 12px/16px system-ui, -apple-system, "Segoe UI", Roboto, sans-serif; font-variant-numeric: tabular-nums;
        animation: sb-in .4s .6s cubic-bezier(.33, 1, .68, 1) both; }
      @media (max-width: 719px) {
        .sb-hex { -webkit-mask-image: radial-gradient(ellipse 95% 70% at 50% 8%, #000 0, rgba(0, 0, 0, .4) 60%, transparent 90%);
          mask-image: radial-gradient(ellipse 95% 70% at 50% 8%, #000 0, rgba(0, 0, 0, .4) 60%, transparent 90%); }
        .sb-ace { top: 10px; width: 120px; height: 38px; border-radius: 19px; }
        .sb-ace.sb-track { width: 300px; }
        .sb-fill { height: 38px; border-radius: 19px; }
        .sb-eyes { top: 11px; left: 45px; gap: 10px; }
        .sb-eyes i { width: 9px; height: 14px; border-radius: 5px; }
        .sb-status { top: 62px; }
      }
      @keyframes sb-in { from { opacity: 0; } }
      @keyframes sb-open { from { transform: scaleY(.1); } }
      @keyframes sb-blink { 50% { transform: scaleY(.1); } }
      @keyframes sb-run { from { width: 0; } to { width: 100%; } }
      @keyframes sb-ride { from, 16% { left: 13px; } to { left: calc(100% - 52px); } }
      @keyframes sb-cell { 0%, 36%, 100% { opacity: 0; } 18% { opacity: .09; } }
      @media (prefers-reduced-motion: reduce) {
        #space-boot, .sb-ace, .sb-fill, .sb-eyes { transition: none; }
        .sb-ace, .sb-eyes i, .sb-status, .sb-ace.sb-busy .sb-fill, .sb-ace.sb-busy .sb-eyes, .sb-cell { animation: none; }
        .sb-cell { opacity: .05; }
      }
    </style>
    <script>
      try {
        const p = JSON.parse(localStorage.getItem("space.appearance") || "{}")
        if (p.theme === "light" || p.theme === "system" && matchMedia("(prefers-color-scheme: light)").matches) {
          document.documentElement.className = "sb-light"
          document.querySelector('meta[name="theme-color"]').content = "#f7f5ef"
        }
      } catch (e) {}
    </script>
'''.replace("@HEX_DARK@", HEX_DARK).replace("@HEX_LIGHT@", HEX_LIGHT)

BOOT = '''    <div id="space-boot" role="progressbar" aria-label="Memuat Space">
      <div class="sb-hex" aria-hidden="true"></div>
      <div class="sb-ace"><div class="sb-fill"></div><div class="sb-eyes"><i></i><i></i></div></div>
      <p class="sb-status">Memuat Space…</p>
    </div>
'''

# The cells that light up: the dozen nearest Ace's island, as the app's
# (sarangCells), each later in the ripple as it is farther.
CELLS = '''      ;(() => {
        const el = document.getElementById("space-boot"), w = innerWidth, h = innerHeight
        const cx = w / 2, cy = w < 720 ? 29 : 122, cs = []
        for (let j = -1; j <= h / 144 + 1; j++) for (let i = -1; i <= w / 84 + 1; i++) cs.push([42 + 84 * i, 48 + 144 * j], [84 * i, 120 + 144 * j])
        cs.sort((a, b) => Math.hypot(a[0] - cx, a[1] - cy) - Math.hypot(b[0] - cx, b[1] - cy))
        for (const n of [1, 2, 4, 6, 9, 11, 15, 19, 24, 30, 37, 45]) {
          const [x, y] = cs[n], c = document.createElement("i")
          c.className = "sb-cell"
          c.setAttribute("aria-hidden", "true")
          c.style.cssText = "left:" + (x - 42) + "px;top:" + (y - 48) + "px;animation-delay:" + (Math.hypot(x - cx, y - cy) / 140).toFixed(2) + "s"
          el.insertBefore(c, el.children[1])
        }
      })()
'''

# What an installed Space (PWA) needs from the page: the safe-area insets
# of a phone with a notch, measured from CSS env() (the app draws on a
# canvas and cannot read them), and the browser's install prompt, kept
# for "Pasang Space". The app reads both (app/web_platform_js.go).
PWA = '''      ;(() => {
        const probe = document.createElement("div")
        probe.setAttribute("aria-hidden", "true")
        probe.style.cssText = "position:fixed;left:0;top:0;visibility:hidden;pointer-events:none;padding:env(safe-area-inset-top) env(safe-area-inset-right) env(safe-area-inset-bottom) env(safe-area-inset-left)"
        document.documentElement.appendChild(probe)
        const measure = () => {
          const s = getComputedStyle(probe)
          window.space_safe = { top: parseFloat(s.paddingTop) || 0, right: parseFloat(s.paddingRight) || 0, bottom: parseFloat(s.paddingBottom) || 0, left: parseFloat(s.paddingLeft) || 0 }
        }
        measure()
        addEventListener("resize", measure)
        window.space_install = null
        addEventListener("beforeinstallprompt", (e) => { e.preventDefault(); window.space_install = e })
        addEventListener("appinstalled", () => { window.space_install = null })
      })()
'''

# The web app manifest, written beside index.html: installed, Space opens
# without the browser's bars, in its dark colors.
MANIFEST = {
    "name": "Space — Ruang Kerja HIMASIF",
    "short_name": "Space",
    "lang": "id",
    "start_url": "./",
    "scope": "./",
    "display": "standalone",
    "background_color": "#11110f",
    "theme_color": "#11110f",
    "icons": [{"src": "icon.png", "sizes": "1024x1024", "type": "image/png", "purpose": "any"}],
}

HEAD_PWA = ('<link rel="manifest" href="manifest.webmanifest">\n'
            '    <meta name="mobile-web-app-capable" content="yes">\n'
            '    <meta name="apple-mobile-web-app-capable" content="yes">\n'
            '    <meta name="apple-mobile-web-app-status-bar-style" content="black-translucent">\n'
            '    <meta name="apple-mobile-web-app-title" content="Space">\n'
            '    <link rel="apple-touch-icon" href="icon.png">\n    ')

LOADER = TOUCH_PAN + CELLS + PWA + '''      const go = new Go()
      const space_wasm = @WASM@
      // The WebAssembly's size before compression: the server and
      // Cloudflare send it compressed, and fetch counts what it unpacks.
      const space_wasm_size = @SIZE@
      const space_boot = (() => {
        const el = document.getElementById("space-boot")
        const ace = el.querySelector(".sb-ace"), fill = el.querySelector(".sb-fill"), eyes = el.querySelector(".sb-eyes"), status = el.querySelector(".sb-status")
        const t0 = performance.now()
        const phone = matchMedia("(max-width: 719px)").matches
        const PILL = phone ? 120 : 160, TRACK = phone ? 300 : 420, EYES = phone ? 28 : 38
        let phase = "pill", part = 0, frame = 0, grow = 0
        const draw = () => {
          frame = 0
          const track = phase !== "pill"
          ace.classList.toggle("sb-track", track)
          ace.classList.toggle("sb-busy", track && part < 0)
          const w = track ? TRACK : PILL, fw = track && part >= 0 ? w * part : 0
          fill.style.width = fw + "px"
          eyes.style.left = (track && part >= 0 ? Math.max(14, fw - EYES - 10) : (w - EYES) / 2) - 1 + "px"
          if (part >= 0) el.setAttribute("aria-valuenow", Math.floor(part * 100)); else el.removeAttribute("aria-valuenow")
        }
        const later = () => { if (!frame) frame = requestAnimationFrame(draw) }
        return {
          // progress: the part downloaded, 0 to 1, or -1 when the size is unknown.
          progress(p) {
            part = p
            if (phase === "pill") {
              // A cached download takes no time: Ace stays a pill unless
              // there is something to wait for.
              const wait = 1100 - (performance.now() - t0)
              if (wait > 0) { if (!grow) grow = setTimeout(() => { if (phase === "pill") { phase = "load"; later() } }, wait) }
              else phase = "load"
            }
            if (phase === "load") status.textContent = p < 0 ? "Memuat Space…" : "Memuat Space… " + Math.floor(p * 100) + "%"
            later()
          },
          prepared() {
            if (phase === "load") { part = Math.max(part, 1); status.textContent = "Menyiapkan…" }
            phase = phase === "load" ? "prep" : phase
            later()
          },
          retry(text) { status.textContent = text; part = 0; later() },
          // ran: the app runs. Ace keeps running the track until the app
          // draws a frame with content (space_ready), then fades out over
          // it; 30 s at the most, so a page that never settles still shows.
          ran() {
            clearTimeout(grow)
            phase = "run"
            part = -1
            status.textContent = "Menyambungkan…"
            later()
            let left = false
            const leave = () => {
              if (left) return
              left = true
              clearTimeout(cap)
              requestAnimationFrame(() => requestAnimationFrame(() => {
                el.classList.add("sb-gone")
                setTimeout(() => el.remove(), matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : 320)
              }))
            }
            const cap = setTimeout(leave, 30000)
            window.space_ready = leave
          },
        }
      })()
      const space_status = (text) => space_boot.retry(text)
      // space_fetch fetches the WebAssembly, counting what arrives for the
      // progress; the compiler still reads it as it streams. A WebAssembly
      // loaded before is in the browser's cache, where the browser also
      // keeps it compiled, only for the response fetch gave: that one goes
      // to the compiler as it is.
      const space_seen = () => { try { return localStorage.getItem("space.wasm") === space_wasm } catch (e) { return false } }
      const space_fetch = async () => {
        const res = await fetch(space_wasm)
        if (!res.ok) throw new Error("HTTP " + res.status)
        const total = space_wasm_size || (!res.headers.get("content-encoding") && Number(res.headers.get("content-length"))) || 0
        if (space_seen() || !res.body || typeof TransformStream !== "function") { space_boot.progress(-1); return res }
        let got = 0
        space_boot.progress(total ? 0 : -1)
        const counted = res.body.pipeThrough(new TransformStream({
          transform(chunk, out) { got += chunk.byteLength; if (total) space_boot.progress(Math.min(got / total, 1)); out.enqueue(chunk) },
          flush() { space_boot.prepared() },
        }))
        return new Response(counted, { headers: { "Content-Type": "application/wasm" } })
      }
      const space_load = async () => {
        for (let attempt = 1; ; attempt++) {
          try {
            return await WebAssembly.instantiateStreaming(space_fetch(), go.importObject)
          } catch (e) {
            if (attempt >= 4) throw e
            space_status("Koneksi terputus, mencoba lagi (" + attempt + "/3)…")
            await new Promise((r) => setTimeout(r, 1500 * attempt))
          }
        }
      }
      space_load()
        .then((r) => {
          try { localStorage.setItem("space.wasm", space_wasm) } catch (e) {}
          space_boot.ran()
          go.run(r.instance)
        })
        .catch((e) => {
          const p = document.createElement("p")
          p.className = "error"
          p.textContent = "Space belum dapat dimuat. Periksa koneksi lalu muat ulang halaman. (" + e + ")"
          document.body.replaceChildren(p)
        })
'''

SPINNER = re.compile(r'    <svg class="spinner"[^>]*>\n(?:.*\n)*?    </svg>\n')
GO_LOADER = re.compile(r'      const go = new Go\(\)\n      WebAssembly\.instantiateStreaming\(fetch\(("[^"]+\.wasm")\), go\.importObject\)\n(?:.*\n)*?        \}\)\n')


def patch(html, wasm_size, exec_version):
    """Returns MyGo's page with Space's loader. wasm_size is the
    WebAssembly's size in bytes (0 if unknown), exec_version a tag of
    wasm_exec.js's content ("" if unknown)."""
    if "space_load" in html:
        return html
    m = GO_LOADER.search(html)
    if not m:
        raise ValueError("loader not found; MyGo changed its page")
    html = html[:m.start()] + LOADER.replace("@WASM@", m.group(1)).replace("@SIZE@", str(int(wasm_size))) + html[m.end():]
    html, spinners = SPINNER.subn(BOOT, html, 1)
    if not spinners:
        raise ValueError("spinner not found; MyGo changed its page")
    html = html.replace('content="width=device-width, initial-scale=1"', 'content="width=device-width, initial-scale=1, viewport-fit=cover, interactive-widget=resizes-content"')
    html = html.replace("<title>", '<meta name="theme-color" content="#11110f">\n    ' + HEAD_PWA + '<title>', 1)
    html = html.replace("  </head>", STYLE + "  </head>", 1)
    # wasm_exec.js must match the Go that built the WebAssembly: naming its
    # version in the URL lets browsers keep it for good and fetch the new
    # one with a release that changes it.
    if exec_version:
        html = html.replace('<script src="wasm_exec.js"></script>', '<script src="wasm_exec.js?v=' + exec_version + '"></script>', 1)
    return html


def main(path):
    folder = os.path.dirname(path)
    with open(path, encoding="utf-8") as f:
        html = f.read()
    m = GO_LOADER.search(html)
    size = 0
    if m:
        wasm = os.path.join(folder, json.loads(m.group(1)))
        size = os.path.getsize(wasm) if os.path.isfile(wasm) else 0
    version = ""
    exec_js = os.path.join(folder, "wasm_exec.js")
    if os.path.isfile(exec_js):
        with open(exec_js, "rb") as f:
            version = hashlib.sha256(f.read()).hexdigest()[:12]
    try:
        patched = patch(html, size, version)
    except ValueError as e:
        sys.exit("patch_web_index: " + str(e))
    if patched != html:
        with open(path, "w", encoding="utf-8") as f:
            f.write(patched)
    with open(os.path.join(folder, "manifest.webmanifest"), "w", encoding="utf-8") as f:
        json.dump(MANIFEST, f, ensure_ascii=False, indent=2)
        f.write("\n")


if __name__ == "__main__":
    main(sys.argv[1])

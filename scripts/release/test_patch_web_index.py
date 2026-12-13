import hashlib
import os
import re
import shutil
import subprocess
import tempfile
import unittest

import patch_web_index as web

# The page MyGo v0.7.1 writes with `mygo build -platform web`.
SPINNER_LINES = ''.join('        <line y1="-5.5" y2="-10" opacity="%.2f" transform="rotate(%d)" />\n'
                        % (max(1 - 0.08 * i, 0.2), -30 * i) for i in range(12))
MYGO_PAGE = '''<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>Space</title>
    <link rel="icon" href="icon.png" />
    <style>
      :root { color-scheme: light dark; }
      html, body { margin: 0; height: 100%; }
      .error { max-width: 80%; white-space: pre-wrap; font: 12px ui-monospace, Menlo, monospace; }
    </style>
  </head>
  <body>
    <svg class="spinner" viewBox="0 0 24 24" role="progressbar" aria-label="Loading">
      <g transform="translate(12 12)">
''' + SPINNER_LINES + '''      </g>
    </svg>
    <script src="wasm_exec.js"></script>
    <script>
      const go = new Go()
      WebAssembly.instantiateStreaming(fetch("space.0123456789ab.wasm"), go.importObject)
        .then((r) => go.run(r.instance))
        .catch((e) => {
          const p = document.createElement("p")
          p.className = "error"
          p.textContent = "The app did not load: " + e
          document.body.replaceChildren(p)
        })
    </script>
  </body>
</html>
'''


class PatchWebIndex(unittest.TestCase):
    def test_installable_with_safe_areas(self):
        page = web.patch(MYGO_PAGE, 33384513, '0c949f4996f9')
        head = page[:page.index('</head>')]
        self.assertIn('viewport-fit=cover', head)
        self.assertIn('<link rel="manifest" href="manifest.webmanifest">', head)
        self.assertIn('apple-mobile-web-app-capable', head)
        self.assertIn('<link rel="apple-touch-icon" href="icon.png">', head)
        self.assertIn('env(safe-area-inset-bottom)', page)
        self.assertIn('beforeinstallprompt', page)
        self.assertEqual(web.MANIFEST['display'], 'standalone')
        self.assertEqual(web.MANIFEST['start_url'], './')

    def test_splash_replaces_the_spinner_at_first_paint(self):
        page = web.patch(MYGO_PAGE, 33384513, '0c949f4996f9')
        self.assertNotIn('class="spinner"', page)
        self.assertNotIn('The app did not load', page)
        body = page[page.index('<body>'):]
        # The splash is markup before any script, styled in the head, so
        # it paints before wasm_exec.js and the WebAssembly arrive.
        self.assertLess(body.index('id="space-boot"'), body.index('<script'))
        self.assertLess(page.index('.sb-ace'), page.index('</head>'))
        self.assertIn('class="sb-eyes"><i></i><i></i>', page)
        self.assertIn('role="progressbar" aria-label="Memuat Space"', page)
        for text in ('Memuat Space…', 'Menyiapkan…', 'Menyambungkan…', 'mencoba lagi ('):
            self.assertIn(text, page)
        # The splash's colours and sizes.
        for style in ('#11110f', '#f7f5ef', '#2b2821', 'rgb(215 195 160 / .2)', 'width: 420px', 'width: 160px', 'width: 300px', 'width: 120px'):
            self.assertIn(style, page)
        # Sarang: the honeycomb tile, its cells changing only opacity, the
        # island at the top, as the Dynamic Island on a phone.
        self.assertIn('class="sb-hex"', page)
        self.assertIn('background-size: 84px 144px', page)
        self.assertIn('@keyframes sb-cell { 0%, 36%, 100% { opacity: 0; } 18% { opacity: .09; } }', page)
        self.assertIn('@media (max-width: 719px)', page)
        self.assertLess(len(web.HEX_DARK), 1024)
        self.assertNotIn('blur(', page)
        self.assertIn('@media (prefers-reduced-motion: reduce)', page)
        self.assertIn('localStorage.getItem("space.appearance")', page)

    def test_download_progress_and_retry(self):
        page = web.patch(MYGO_PAGE, 33384513, '0c949f4996f9')
        self.assertIn('const space_wasm = "space.0123456789ab.wasm"', page)
        self.assertIn('const space_wasm_size = 33384513', page)
        self.assertIn('pipeThrough(new TransformStream(', page)
        self.assertIn('WebAssembly.instantiateStreaming(space_fetch(), go.importObject)', page)
        self.assertIn('if (attempt >= 4) throw e', page)
        # Without the size, a compressed response's Content-Length is not
        # the WebAssembly's: the track runs without a number.
        self.assertIn('!res.headers.get("content-encoding") && Number(res.headers.get("content-length"))', page)
        self.assertIn('const space_wasm_size = 0', web.patch(MYGO_PAGE, 0, ''))
        # The app's first frame takes over from the splash.
        self.assertLess(page.index('space_boot.ran()'), page.index('go.run(r.instance)'))
        # Once loaded, the next visit hands the browser's own response to
        # the compiler, which keeps its compiled code only for that one.
        self.assertIn('localStorage.setItem("space.wasm", space_wasm)', page)
        self.assertIn('if (space_seen() || !res.body', page)
        # One loader: the splash stays until the app says a frame shows
        # content, not as soon as its window appears.
        self.assertIn('window.space_ready = leave', page)
        self.assertIn('setTimeout(leave, 30000)', page)
        self.assertNotIn('MutationObserver', page)
        # The app draws under it meanwhile: the splash is opaque.
        self.assertIn('#space-boot { position: fixed; inset: 0; z-index: 2147483646; overflow: hidden; background: #11110f;', page)
        self.assertIn('.sb-light #space-boot { background: #f7f5ef; }', page)
        # MyGo pans and flings what scrolls under a finger itself since
        # v0.10/v0.11; the page's own touch-to-wheel shim is gone.
        self.assertNotIn('space_pan_hold', page)
        self.assertNotIn('new WheelEvent', page)

    def test_wasm_exec_is_versioned(self):
        self.assertIn('<script src="wasm_exec.js?v=0c949f4996f9"></script>', web.patch(MYGO_PAGE, 1, '0c949f4996f9'))
        self.assertIn('<script src="wasm_exec.js"></script>', web.patch(MYGO_PAGE, 1, ''))

    def test_patching_twice_changes_nothing(self):
        once = web.patch(MYGO_PAGE, 10, 'abc')
        self.assertEqual(web.patch(once, 10, 'abc'), once)
        self.assertEqual(once.count('id="space-boot"'), 1)

    def test_unknown_page_is_refused(self):
        for page in (MYGO_PAGE.replace('const go = new Go()', 'const go = new Go(1)'),
                     re.sub(r'    <svg class="spinner".*?</svg>\n', '', MYGO_PAGE, flags=re.S)):
            with self.assertRaises(ValueError):
                web.patch(page, 1, '')

    def test_main_reads_size_and_version_from_the_build(self):
        with tempfile.TemporaryDirectory() as folder:
            index = os.path.join(folder, 'index.html')
            with open(index, 'w', encoding='utf-8') as f:
                f.write(MYGO_PAGE)
            with open(os.path.join(folder, 'space.0123456789ab.wasm'), 'wb') as f:
                f.write(b'\0asm' + b'\0' * 1000)
            with open(os.path.join(folder, 'wasm_exec.js'), 'wb') as f:
                f.write(b'// go')
            web.main(index)
            page = open(index, encoding='utf-8').read()
            self.assertIn('const space_wasm_size = 1004', page)
            self.assertIn('wasm_exec.js?v=' + hashlib.sha256(b'// go').hexdigest()[:12], page)

    @unittest.skipUnless(shutil.which('node'), 'node is not installed')
    def test_scripts_parse(self):
        page = web.patch(MYGO_PAGE, 10, 'abc')
        for script in re.findall(r'<script>\n(.*?)</script>', page, re.S):
            with tempfile.NamedTemporaryFile('w', suffix='.js', delete=False) as f:
                f.write(script)
            try:
                subprocess.run(['node', '--check', f.name], check=True, capture_output=True)
            finally:
                os.unlink(f.name)


if __name__ == '__main__':
    unittest.main()

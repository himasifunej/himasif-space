// Memotret gambar.html menjadi BMP 24-bit untuk installer NSIS, pada skala
// 100, 150, dan 200%: sisi-100.bmp ... kepala-200.bmp di folder ini.
// node scripts/release/installer/buat_gambar.mjs /jalur/ke/playwright/index.mjs
import fs from 'node:fs';
import path from 'node:path';
import zlib from 'node:zlib';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const { chromium } = await import(pathToFileURL(process.argv[2]).href);

// PNG 8-bit RGB/RGBA tanpa interlace (keluaran Chromium) menjadi piksel RGB.
function decodePNG(buf) {
  let p = 8, w = 0, h = 0, type = 0;
  const idat = [];
  while (p < buf.length) {
    const len = buf.readUInt32BE(p), kind = buf.toString('latin1', p + 4, p + 8);
    const data = buf.subarray(p + 8, p + 8 + len);
    if (kind === 'IHDR') {
      w = data.readUInt32BE(0); h = data.readUInt32BE(4); type = data[9];
      if (data[8] !== 8 || data[12] !== 0 || (type !== 2 && type !== 6)) throw new Error('PNG tak didukung');
    } else if (kind === 'IDAT') idat.push(data);
    p += 12 + len;
  }
  const bpp = type === 6 ? 4 : 3, stride = w * bpp, raw = zlib.inflateSync(Buffer.concat(idat));
  const out = Buffer.alloc(h * stride);
  for (let y = 0; y < h; y++) {
    const f = raw[y * (stride + 1)], src = raw.subarray(y * (stride + 1) + 1, (y + 1) * (stride + 1));
    for (let x = 0; x < stride; x++) {
      const a = x >= bpp ? out[y * stride + x - bpp] : 0, b = y ? out[(y - 1) * stride + x] : 0;
      const c = x >= bpp && y ? out[(y - 1) * stride + x - bpp] : 0;
      let v = src[x];
      if (f === 1) v += a; else if (f === 2) v += b; else if (f === 3) v += (a + b) >> 1;
      else if (f === 4) { const q = a + b - c, pa = Math.abs(q - a), pb = Math.abs(q - b), pc = Math.abs(q - c); v += pa <= pb && pa <= pc ? a : pb <= pc ? b : c; }
      out[y * stride + x] = v & 255;
    }
  }
  return { w, h, bpp, px: out };
}

function bmp({ w, h, bpp, px }) {
  const row = (w * 3 + 3) & ~3, size = 54 + row * h, b = Buffer.alloc(size);
  b.write('BM', 0, 'latin1'); b.writeUInt32LE(size, 2); b.writeUInt32LE(54, 10);
  b.writeUInt32LE(40, 14); b.writeInt32LE(w, 18); b.writeInt32LE(h, 22);
  b.writeUInt16LE(1, 26); b.writeUInt16LE(24, 28); b.writeUInt32LE(row * h, 34);
  b.writeInt32LE(2835, 38); b.writeInt32LE(2835, 42);
  for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) {
    const s = (y * w + x) * bpp, d = 54 + (h - 1 - y) * row + x * 3;
    b[d] = px[s + 2]; b[d + 1] = px[s + 1]; b[d + 2] = px[s];
  }
  return b;
}

const browser = await chromium.launch();
for (const scale of [100, 150, 200]) {
  const page = await browser.newPage({ deviceScaleFactor: scale / 100 });
  await page.goto(pathToFileURL(path.join(here, 'gambar.html')).href);
  await page.evaluate(() => document.fonts.ready);
  for (const name of ['sisi', 'kepala']) {
    const png = await page.locator('#' + name).screenshot();
    const img = decodePNG(png);
    fs.writeFileSync(path.join(here, `${name}-${scale}.bmp`), bmp(img));
    console.log(`${name}-${scale}.bmp ${img.w}x${img.h}`);
  }
  await page.close();
}
await browser.close();

import { fetchLatestWaWebVersion } from '@whiskeysockets/baileys';

// WhatsApp refuses outdated WA Web client versions with 405 "Connection
// Failure". Baileys ships a fixed version that ages out (rc14's did around
// 3 Dec 2026, leaving every connection "reconnecting" for good), so the
// bridge asks web.whatsapp.com, the host it connects to anyway, for the
// current revision. An operator can pin one with SPACE_WA_WEB_VERSION.
const PIN = /^2\.3000\.(\d{6,12})$/;
const MAX_AGE = 6 * 60 * 60_000;

export class WebVersion {
  constructor({ pin = process.env.SPACE_WA_WEB_VERSION ?? '', fetchLatest = fetchLatestWaWebVersion, now = Date.now, logger } = {}) {
    const match = PIN.exec(pin.trim());
    if (pin.trim() && !match) throw new Error('SPACE_WA_WEB_VERSION must look like 2.3000.1057620564');
    this.pinned = match ? [2, 3000, Number(match[1])] : null;
    this.fetchLatest = fetchLatest; this.now = now; this.logger = logger;
    this.cached = null; this.fetchedAt = -Infinity; this.inflight = null;
  }
  // The version for the next socket: the pin, a fresh fetch, the last good
  // fetch, or undefined (Baileys' own) when WhatsApp could not be asked.
  async get() {
    if (this.pinned) return this.pinned;
    if (this.cached && this.now() - this.fetchedAt < MAX_AGE) return this.cached;
    this.inflight ??= (async () => {
      try {
        const { version, isLatest, error } = await this.fetchLatest({ signal: AbortSignal.timeout(10_000) });
        if (isLatest && Array.isArray(version)) { this.cached = version; this.fetchedAt = this.now(); }
        else this.logger?.warn?.({ err: error?.message }, 'WA Web version lookup failed; keeping the last known version');
      } catch (err) { this.logger?.warn?.({ err: err?.message }, 'WA Web version lookup failed; keeping the last known version'); }
      finally { this.inflight = null; }
    })();
    await this.inflight;
    return this.cached ?? undefined;
  }
  // WhatsApp rejected the version: ask again before the next attempt.
  stale() { this.fetchedAt = -Infinity; }
}

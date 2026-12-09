import test from 'node:test';
import assert from 'node:assert/strict';
import { WebVersion } from '../src/version.mjs';

const latest = (revision, calls) => async () => { calls.n++; return { version: [2, 3000, revision], isLatest: true }; };

test('a pinned WA Web version wins and is never fetched', async () => {
  const calls = { n: 0 };
  const v = new WebVersion({ pin: '2.3000.1057620564', fetchLatest: latest(1, calls) });
  assert.deepEqual(await v.get(), [2, 3000, 1057620564]);
  assert.equal(calls.n, 0);
  assert.throws(() => new WebVersion({ pin: '2.2412.54' }));
});

test('the current version is fetched once, cached, and asked again after a 405', async () => {
  const calls = { n: 0 }; let clock = 0;
  const v = new WebVersion({ pin: '', fetchLatest: latest(1057620564, calls), now: () => clock });
  const [a, b] = await Promise.all([v.get(), v.get()]);
  assert.deepEqual(a, [2, 3000, 1057620564]); assert.deepEqual(b, a); assert.equal(calls.n, 1);
  clock += 60_000; await v.get(); assert.equal(calls.n, 1);
  v.stale(); await v.get(); assert.equal(calls.n, 2);
  clock += 7 * 60 * 60_000; await v.get(); assert.equal(calls.n, 3);
});

test('a failed lookup keeps the last good version, or leaves Baileys its own', async () => {
  let fail = false; const warnings = [];
  const v = new WebVersion({ pin: '', now: () => 0, logger: { warn: (o, m) => warnings.push(m) },
    fetchLatest: async () => { if (fail) throw new Error('offline'); return { version: [2, 3000, 7], isLatest: true }; } });
  const none = new WebVersion({ pin: '', fetchLatest: async () => ({ version: [2, 3000, 1], isLatest: false, error: { message: 'no revision' } }) });
  assert.equal(await none.get(), undefined);
  assert.deepEqual(await v.get(), [2, 3000, 7]);
  fail = true; v.stale();
  assert.deepEqual(await v.get(), [2, 3000, 7]);
  assert.equal(warnings.length, 1);
});

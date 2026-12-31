import test from 'node:test';
import assert from 'node:assert/strict';
import { DisconnectReason } from '@whiskeysockets/baileys';
import { needsPairingAfterClose } from '../src/connections.mjs';

test('only session failures need re-pairing; stream errors reconnect', () => {
  for (const code of [DisconnectReason.loggedOut, DisconnectReason.forbidden, DisconnectReason.connectionReplaced, DisconnectReason.multideviceMismatch]) {
    assert.equal(needsPairingAfterClose(code, true), true, `code ${code}`);
  }
  for (const code of [DisconnectReason.badSession, DisconnectReason.connectionLost, DisconnectReason.restartRequired, DisconnectReason.unavailableService, DisconnectReason.connectionClosed, 405, 500, undefined]) {
    assert.equal(needsPairingAfterClose(code, true), false, `code ${code}`);
  }
  assert.equal(needsPairingAfterClose(DisconnectReason.badSession, false), false);
  assert.equal(needsPairingAfterClose(DisconnectReason.timedOut, true), false);
  assert.equal(needsPairingAfterClose(DisconnectReason.timedOut, false), true);
});

// Staging retest f0cb905: the Help page logged "401 /api/v2/me". The 401 came
// from the session probe GET /me of a signed-out visitor (the sign-in page a
// signed-out visitor is sent to from /records/help), which the browser logs as
// a console error. With the server's hint cookie records_signed_in=0 the probe
// is skipped; a signed-in browser (hint "1", or no hint) still asks /me.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, apiCalls} from '../src/v2/testing/harness.js';
import {session, loadMe, signedOutByHint} from '../src/v2/api.js';

const setHint = v => { document.cookie = v === null ? 'records_signed_in=; Max-Age=0; path=/' : 'records_signed_in=' + v + '; path=/'; };
afterEach(() => { setHint(null); vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

test('signed-out visitor sent from /records/help to sign-in does not call /me when the hint says signed out', async () => {
  setHint('0');
  const {w, mock} = await mountAt('/records/help', {authed: false});
  expect(window.location.pathname).toBe('/records/sign-in');
  expect(apiCalls(mock, 'GET', '/me')).toHaveLength(0);
  expect(session.checked).toBe(true);
  expect(session.user).toBe(null);
  w.unmount();
});

test('signed-out visitor on a public page does not call /me when the hint says signed out', async () => {
  setHint('0');
  const {w, mock} = await mountAt('/records', {authed: false});
  expect(apiCalls(mock, 'GET', '/me')).toHaveLength(0);
  w.unmount();
});

test('signed-in user opening /records/help asks /me once and sees the signed-in Help', async () => {
  setHint('1');
  const {w, mock} = await mountAt('/records/help');
  expect(window.location.pathname).toBe('/records/help');
  expect(apiCalls(mock, 'GET', '/me')).toHaveLength(1);
  expect(session.user).toBeTruthy();
  w.unmount();
});

test('without the hint (Vite dev server) the probe runs as before', async () => {
  setHint(null);
  expect(signedOutByHint()).toBe(false);
  const {w, mock} = await mountAt('/records/help', {authed: false});
  expect(apiCalls(mock, 'GET', '/me')).toHaveLength(1);
  w.unmount();
});

test('hint parsing: only records_signed_in=0 counts as signed out', () => {
  document.cookie = 'other_records_signed_in=0; path=/';
  setHint(null);
  expect(signedOutByHint()).toBe(false);
  setHint('1');
  expect(signedOutByHint()).toBe(false);
  setHint('0');
  expect(signedOutByHint()).toBe(true);
  document.cookie = 'other_records_signed_in=0; Max-Age=0; path=/';
  session.user = null;
  expect(typeof loadMe).toBe('function');
});

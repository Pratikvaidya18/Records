// E-02 regression (staging 85c08f2): a signed-in user opening the retired
// builder at /records/app/layout-builder or /records/app/register-layouts landed
// on the public /records home. Behind the staging proxy only /records/* reaches
// the app shell, so the /records-prefixed legacy paths must redirect too.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt} from '../src/v2/testing/harness.js';
import {redirectFor, matchPath} from '../src/v2/router.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });

test('legacy builder paths, with or without /records, redirect to the Register editor', () => {
  for (const p of ['/app/layout-builder', '/app/register-layouts', '/records/app/layout-builder', '/records/app/register-layouts', '/records/app/layout-builder/']) {
    expect(redirectFor(p, '')).toBe('/records/workspace/builder');
  }
  expect(redirectFor('/records/app/register-layouts', '?x=1')).toBe('/records/workspace/builder?x=1');
  // other /records/app/… legacy routes follow their /app/… rule
  expect(redirectFor('/records/app/returns', '')).toBe('/records/workspace/returns/reminders');
  // unrelated /records paths are untouched
  expect(redirectFor('/records/application', '')).toBe(null);
  expect(redirectFor('/records/workspace/builder', '')).toBe(null);
  expect(matchPath('/records/workspace/builder')).toMatchObject({auth: true, unknown: false});
});

for (const path of ['/records/app/layout-builder', '/records/app/register-layouts']) {
  test(`signed-in ${path} lands on /records/workspace/builder, not the public home`, async () => {
    const {w} = await mountAt(path);
    expect(window.location.pathname).toBe('/records/workspace/builder');
    expect(w.text()).not.toContain('Statutory registers and returns');
    w.unmount();
  });
}

// Test harness for frontend/tests/v2-*.test.js. Not imported by the app.
import {mount, flushPromises} from '@vue/test-utils';
import {resetPackConfig} from '../myspace-packs.js';
import {vi} from 'vitest';
import Root from '../Root.vue';
import {session} from '../api.js';
import {resetStore} from '../store.js';
import {resetClientScope} from '../clientScope.js';
import {createMockApi} from './mockApi.js';

export async function settle(n = 12) { for (let i = 0; i < n; i++) await flushPromises(); }

export function resetApp() {
  resetPackConfig(); // MySpace packs back to the built-in defaults
  session.checked = false; session.user = null; session.org = null; session.csrf = ''; session.subscription = null; session.access = null;
  resetStore();
  resetClientScope(); // M-03 client scope gate
}

// A test that fails before its own w.unmount() would leave its app mounted and
// still polling or routing; the next mountAt then sees that app's requests too.
// Unmount whatever an earlier test left behind first.
const live = new Set();
function unmountLeftovers() {
  for (const w of live) { try { w.unmount(); } catch { /* already gone */ } }
  live.clear();
}

export async function mountAt(path, mockOpts = {}) {
  unmountLeftovers();
  resetApp();
  window.history.replaceState(null, '', path);
  const mock = createMockApi(mockOpts);
  vi.stubGlobal('fetch', vi.fn(mock.fetch));
  const w = mount(Root, {attachTo: document.body});
  live.add(w);
  const unmount = w.unmount.bind(w);
  w.unmount = () => { live.delete(w); unmount(); };
  await settle();
  return {w, mock};
}

export const btn = (w, label) => w.findAll('button').find(b => b.text().trim().includes(label));
export const link = (w, label) => w.findAll('a').find(a => a.text().trim().includes(label));
export const apiCalls = (mock, method, path) => mock.calls.filter(c => c.method === method && c.url.split('?')[0] === '/api/v2' + path);

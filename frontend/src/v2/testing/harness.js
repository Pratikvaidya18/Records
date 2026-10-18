// Test harness for frontend/tests/v2-*.test.js. Not imported by the app.
import {mount, flushPromises} from '@vue/test-utils';
import {vi} from 'vitest';
import Root from '../Root.vue';
import {session} from '../api.js';
import {resetStore} from '../store.js';
import {createMockApi} from './mockApi.js';

export async function settle(n = 12) { for (let i = 0; i < n; i++) await flushPromises(); }

export function resetApp() {
  session.checked = false; session.user = null; session.org = null; session.csrf = ''; session.subscription = null; session.access = null;
  resetStore();
}

export async function mountAt(path, mockOpts = {}) {
  resetApp();
  window.history.replaceState(null, '', path);
  const mock = createMockApi(mockOpts);
  vi.stubGlobal('fetch', vi.fn(mock.fetch));
  const w = mount(Root, {attachTo: document.body});
  await settle();
  return {w, mock};
}

export const btn = (w, label) => w.findAll('button').find(b => b.text().trim().includes(label));
export const link = (w, label) => w.findAll('a').find(a => a.text().trim().includes(label));
export const apiCalls = (mock, method, path) => mock.calls.filter(c => c.method === method && c.url.split('?')[0] === '/api/v2' + path);

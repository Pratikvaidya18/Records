// Hand-rolled history router (no dependency), in the style of src/EntryApp.vue.
// URL state is navigation only: it never grants identity, org or entitlement.
import {reactive} from 'vue';

const ROUTES = [
  ['/', 'landing', false],
  ['/coverage', 'coverage', false],
  ['/pricing', 'pricing', false],
  ['/signup', 'signup', false],
  ['/login', 'login', false],
  ['/app', 'myspace', true],
  ['/app/onboarding', 'onboarding', true],
  ['/app/records', 'records', true],
  ['/app/repository', 'repository', true],
  ['/app/returns', 'returns', true],
  ['/app/clients', 'clients', true],
  ['/app/service', 'service', true],
  ['/app/rules', 'rules', true],
  ['/app/locations', 'locations', true],
  ['/app/data', 'data', true],
  ['/app/library/:id', 'library-detail', true],
  // A bundle's own URL is the Records run at its Preview step.
  ['/app/bundles/:id', 'bundle-detail', true],
  ['/app/billing', 'billing', true],
  ['/app/classic', 'classic', true],
];

// Old screens folded into the guided Records run and the Repository. Query
// parameters (dataset, period, format, filters) are carried over.
const REDIRECTS = {
  '/app/validate': {to: '/app/records', set: {step: 'review'}},
  '/app/bundles': {to: '/app/records', set: {step: 'forms'}},
  '/app/library': {to: '/app/repository', set: {tab: 'library'}},
  '/app/dashboard': {to: '/app', set: {}},
};
export function redirectFor(pathname, search = '') {
  const path = pathname.length > 1 ? pathname.replace(/\/+$/, '') : pathname;
  const r = REDIRECTS[path];
  if (!r) return null;
  const q = new URLSearchParams(search);
  const out = new URLSearchParams(r.set);
  for (const [k, v] of q) if (!out.has(k)) out.set(k, v);
  const s = out.toString();
  return r.to + (s ? '?' + s : '');
}

export function matchPath(pathname) {
  const path = pathname.length > 1 ? pathname.replace(/\/+$/, '') : pathname;
  const parts = path.split('/');
  for (const [pattern, name, auth] of ROUTES) {
    const pp = pattern.split('/');
    if (pp.length !== parts.length) continue;
    const params = {};
    let ok = true;
    for (let i = 0; i < pp.length; i++) {
      if (pp[i].startsWith(':')) {
        if (!parts[i]) { ok = false; break; }
        try { params[pp[i].slice(1)] = decodeURIComponent(parts[i]); } catch { ok = false; break; }
      } else if (pp[i] !== parts[i]) { ok = false; break; }
    }
    if (ok) return {name, params, auth, path, unknown: false};
  }
  return {name: 'landing', params: {}, auth: false, path: '/', unknown: true};
}

function readLocation() {
  const to = redirectFor(window.location.pathname, window.location.search);
  if (to) window.history.replaceState(null, '', to);
  const m = matchPath(window.location.pathname);
  return {...m, query: Object.fromEntries(new URLSearchParams(window.location.search)), full: window.location.pathname + window.location.search};
}

export const route = reactive(readLocation());

function sync() { Object.assign(route, readLocation()); }

export function navigate(to, {replace = false} = {}) {
  if (typeof to !== 'string' || !to.startsWith('/') || to.startsWith('//')) return;
  if (replace) window.history.replaceState(null, '', to); else window.history.pushState(null, '', to);
  sync();
  if (!replace && !/jsdom/i.test(navigator.userAgent || '')) { try { window.scrollTo(0, 0); } catch { /* ignore */ } }
}

/** Only same-app paths are accepted as a post-login destination. */
export function safeNext(next) {
  if (typeof next !== 'string' || !next.startsWith('/app') || next.startsWith('//') || next.includes('\\')) return '/app';
  return next;
}

export function setQuery(params) {
  const q = new URLSearchParams(window.location.search);
  for (const [k, v] of Object.entries(params)) { if (v === undefined || v === null || v === '') q.delete(k); else q.set(k, v); }
  const s = q.toString();
  window.history.replaceState(null, '', window.location.pathname + (s ? '?' + s : ''));
  sync();
}

let listening = 0;
export function startRouter() {
  if (listening++ === 0) window.addEventListener('popstate', sync);
  sync();
}
export function stopRouter() {
  if (--listening === 0) window.removeEventListener('popstate', sync);
}

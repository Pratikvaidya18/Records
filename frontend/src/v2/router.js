// Hand-rolled history router (no dependency), in the style of src/EntryApp.vue.
// Routes are the owner's proposedRoute values (MENU_CONFIG.json); the route
// name is the screen id. URL state is navigation only: it never grants
// identity, org or entitlement.
import {reactive} from 'vue';
import {SCREENS, RUN_SLUGS} from './nav.js';
import {ORG_ROUTES, ORG_REDIRECTS} from './org/routes.js'; // phase 2 A

// Routes this build adds that are not screens in MENU_CONFIG.
const EXTRA = [
  ['/records/workspace/returns/evidence', 'returns-evidence', true], // phase 2 C: CL-RET-03
  ['/records/workspace/returns/summary', 'returns-summary', true], // phase 2 C: CL-RET-04
  ['/records/workspace/ops', 'ops', true], // phase 2 C: OPS-CC-01
  ['/records/workspace/ops/clients/:clientId', 'ops-client', true], // phase 2 C: OPS-CLIENT-01
  ['/records/workspace/ops/:queue', 'ops-queue', true], // phase 2 C: OPS queues and OPS-QA-01
  ['/records/sign-up', 'signup', false],
  ['/records/forgot-password', 'forgot', false],
  ['/records/reset-password', 'reset', false],
  ['/records/workspace/data', 'data', true],
  ['/records/workspace/library/:id', 'library-detail', true],
  ['/records/workspace/classic-mapping', 'classic', true],
  ['/records/workspace/runs/:runId', 'RUN01', true],
  ['/records/workspace/locations/:locationId/notice-data', 'notice-data', true],
  ['/records/workspace/minimum-wage-rates', 'mw-rates', true], // team gaps item 10
  ['/records/workspace/holiday-calendar', 'holiday-calendar', true], // Settings → Holiday calendar
  ['/records/shared/:token', 'shared', false], // phase 2 B: public delivery link
  ['/records/help/rules', 'rule-catalogue', false], // public rule catalogue
  ...ORG_ROUTES, // phase 2 A: owner sitemap onboarding screens (org/routes.js)
];
const segs = p => p.split('/').filter(Boolean);
const paramCount = p => segs(p).filter(s => s.startsWith(':')).length;
const ROUTES = [
  ...Object.values(SCREENS).map(s => [s.proposedRoute, s.id, s.scopePolicy !== 'public']),
  ...EXTRA,
].sort((a, b) => paramCount(a[0]) - paramCount(b[0])); // static segments win over parameters
// The help file (journeys, manuals, videos) is only for a signed-in person.
for (const r of ROUTES) {
  if (r[0] === '/records/help') r[2] = true;
}

function match(path, pattern) {
  const pp = pattern.split('/'), parts = path.split('/');
  if (pp.length !== parts.length) return null;
  const params = {};
  for (let i = 0; i < pp.length; i++) {
    if (pp[i].startsWith(':')) {
      if (!parts[i]) return null;
      try { params[pp[i].slice(1)] = decodeURIComponent(parts[i]); } catch { return null; }
    } else if (pp[i] !== parts[i]) return null;
  }
  return params;
}
const clean = p => p.length > 1 ? p.replace(/\/+$/, '') : p;

export function matchPath(pathname) {
  const path = clean(pathname);
  for (const [pattern, name, auth] of ROUTES) {
    const params = match(path, pattern);
    if (params) return {name, params, auth, path, unknown: false};
  }
  return {name: 'PUB01', params: {}, auth: false, path: '/records', unknown: true};
}

// ---- redirects from every earlier route ----
const OLD_STEP = {context: 'context', sources: 'sources', review: 'validation', forms: 'documents', preview: 'preview', package: 'delivery'};
const run = (slug, id) => `/records/workspace/runs/${encodeURIComponent(id || 'new')}/${slug}`;
const REDIRECTS = [
  ['/', () => '/records'],
  ['/pricing', () => '/records/pricing'],
  ['/coverage', () => '/records/coverage'],
  ['/login', () => '/records/sign-in'],
  ['/signup', () => '/records/sign-up'],
  ['/myspace', () => '/myspace/records'],
  ['/app', () => '/myspace/records'],
  ['/app/dashboard', () => '/records/workspace'],
  ['/app/onboarding', () => '/records/onboarding'],
  ['/app/records', (p, q) => { const s = OLD_STEP[q.get('step')] || 'context'; const b = q.get('bundle'); q.delete('step'); q.delete('bundle'); return run(s, b); }],
  ['/app/validate', () => run('validation')],
  ['/app/bundles', () => run('documents')],
  ['/app/bundles/:id', p => run('preview', p.id)],
  ['/app/library', (p, q) => { q.set('tab', 'library'); return '/records/workspace/repository'; }],
  ['/app/library/:id', p => '/records/workspace/library/' + encodeURIComponent(p.id)],
  ['/app/repository', () => '/records/workspace/repository'],
  ['/app/returns', () => '/records/workspace/returns/reminders'],
  ['/app/locations', () => '/records/workspace/locations'],
  ['/app/data', () => '/records/workspace/data'],
  ['/app/billing', () => '/records/workspace/billing'],
  ['/app/classic', () => '/records/workspace/classic-mapping'],
  ['/app/clients', () => '/records/workspace/clients'],
  ['/app/service', () => '/records/workspace/service'],
  ['/app/rules', () => '/records/workspace/governance/rules'],
  // D7: the legacy register-layout builder is retired; send it to the Register editor.
  ['/app/register-layouts', () => '/records/workspace/builder'],
  ['/app/layout-builder', () => '/records/workspace/builder'],
  ...ORG_REDIRECTS, // phase 2 A
];
/** New location for an old path (query carried over), or null. */
// The earlier app lived at /app/…; behind the staging proxy only /records/* reaches
// the shell, so a bookmarked /records/app/… (e.g. /records/app/layout-builder) must
// follow the same redirect as /app/… instead of falling through to the public home (E-02).
const LEGACY_PREFIXED = /^\/records(\/app(?:\/.*)?)$/;
export function redirectFor(pathname, search = '') {
  const path = clean(pathname);
  const legacy = LEGACY_PREFIXED.exec(path);
  if (legacy) return redirectFor(legacy[1], search);
  for (const [pattern, to] of REDIRECTS) {
    const params = match(path, pattern);
    if (!params) continue;
    const q = new URLSearchParams(search);
    const target = to(params, q);
    // a tab=library set by the rule goes first, the rest keep their order
    const s = q.toString();
    return target + (s ? '?' + s : '');
  }
  return null;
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

export const HOME_AFTER_SIGN_IN = '/myspace/records';
/** Only same-app signed-in paths are accepted as a post-login destination. */
export function safeNext(next) {
  if (typeof next !== 'string' || next.startsWith('//') || next.includes('\\') || !/^\/(app|myspace|records\/(workspace|onboarding))(\/|\?|$)/.test(next)) return HOME_AFTER_SIGN_IN;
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

export {RUN_SLUGS};

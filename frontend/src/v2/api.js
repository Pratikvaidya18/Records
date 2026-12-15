// Records v2 HTTP client. All calls go to /api/v2 with same-origin credentials
// (HttpOnly session cookie). Every mutating request carries X-CSRF-Token from
// the latest /me, login or register response. Errors surface as ApiError with
// the HTTP status and parsed {error, code} body: no 2xx-with-hidden-failure.
import {reactive} from 'vue';

export const BASE = '/api/v2';

export const session = reactive({
  checked: false,     // a /me round-trip has completed (success or 401)
  user: null,
  org: null,
  csrf: '',
  subscription: null,
  access: null,       // {role, role_label, workspace, capabilities, location_ids} from /me when the server sends them
  // phase 2 E: support access — the client org a support user acts in (admin_grants.go)
  acting: readActing(),
  actingInfo: null,
  actingEnded: false,
});

// phase 2 E: support access. While session.acting is set every request
// carries X-Records-Acting-Org; the server allows it only under an active grant.
function readActing() {
  try { const a = JSON.parse(globalThis.sessionStorage?.getItem('records.acting') || 'null'); return a && typeof a.org_id === 'string' ? a : null; } catch { return null; }
}
export function setActing(a) {
  session.acting = a && a.org_id ? {org_id: a.org_id, org_name: a.org_name || ''} : null;
  session.actingInfo = null;
  try { if (session.acting) globalThis.sessionStorage?.setItem('records.acting', JSON.stringify(session.acting)); else globalThis.sessionStorage?.removeItem('records.acting'); } catch { /* private mode */ }
}

// The client this browser tab works on. It lives in sessionStorage, which
// is per tab, and goes with every request as X-Records-Client, so two tabs
// on different clients do not move each other (the server keeps the
// session's own choice too). workContext.js keeps it in step with the
// context the server confirmed.
let tabClient = readTabClient();
function readTabClient() {
  try { const v = globalThis.sessionStorage?.getItem('records.client'); return typeof v === 'string' && v ? v : ''; } catch { return ''; }
}
export function getTabClient() { return tabClient; }
export function setTabClient(id) {
  tabClient = typeof id === 'string' ? id : '';
  try { if (tabClient) globalThis.sessionStorage?.setItem('records.client', tabClient); else globalThis.sessionStorage?.removeItem('records.client'); } catch { /* private mode */ }
}

export class ApiError extends Error {
  constructor(status, body, message) {
    super(message);
    this.status = status;
    this.body = body || null;
    this.code = body?.code || '';
  }
}

let unauthorizedHandler = null;
export function onUnauthorized(fn) { unauthorizedHandler = fn; }

function setSession(data) {
  if (!data) return;
  if ('user' in data) session.user = data.user;
  if ('org' in data) session.org = data.org;
  if (data.csrf) session.csrf = data.csrf;
  if ('subscription' in data) session.subscription = data.subscription;
  if ('acting' in data) session.actingInfo = data.acting || null; // phase 2 E
  if ('workspace' in data || 'capabilities' in data || 'role' in data) {
    session.access = {role: data.role || '', role_label: data.role_label || '', workspace: data.workspace || '', capabilities: data.capabilities, location_ids: data.location_ids || [], org_kind: data.org_kind || ''};
  }
  session.checked = true;
}
export function clearSession() {
  if (session.acting) setActing(null); // phase 2 E: signing out ends support access
  setTabClient('');
  session.user = null; session.org = null; session.csrf = ''; session.subscription = null; session.access = null; session.checked = true;
}

async function parseBody(res) {
  if (res.status === 204) return null;
  try { return await res.json(); } catch { return null; }
}

// Plain phrases for the right keys a 403 names (team gaps items 1 and 6,
// 9 Dec 2026). A key not listed keeps the raw "(key)" wording.
export const RIGHT_PHRASES = {
  'tenant.create': 'create a group',
  'location.manage': 'add or change locations',
  'organization.manage': 'manage companies',
  'client.manage': 'manage clients',
  'source.write': 'upload data',
  'mapping.write': 'map columns',
  'layout.write': 'edit register layouts',
};

/**
 * rightsMessage turns the backend's access refusals into one wording on
 * every screen (forbidden + capability, out_of_scope, not_assigned,
 * client_required); null for anything else.
 */
export function rightsMessage(status, body) {
  const code = body?.code;
  if (code === 'not_assigned' || code === 'out_of_scope') return String(body.error || '');
  if (code === 'client_required') return 'Choose a client at the top of the page first: this work is done for one client at a time.';
  if (status === 403 && code === 'forbidden') {
    const phrase = body?.capability ? RIGHT_PHRASES[body.capability] : '';
    if (phrase) return `Your role does not include the right to ${phrase}. Ask an administrator to add it under Access.`;
    return body?.capability
      ? `Your role does not include the right this needs (${body.capability}). Ask an administrator to add it under Access.`
      : 'Your role does not allow this action. Ask an administrator to change your role under Access.';
  }
  return null;
}

function messageFor(status, body) {
  const rights = rightsMessage(status, body);
  if (rights) return rights;
  if (body?.error) return String(body.error);
  if (status === 401) return 'Your session has ended. Please sign in again.';
  if (status === 402) return 'This needs a higher plan.';
  if (status === 403) return 'You do not have permission to do that.';
  if (status === 404) return 'Not found. It may have been removed or belong to another organisation.';
  if (status >= 500) return `The server reported an error (${status}). Nothing was changed on your side; please try again.`;
  return `Request failed (${status}).`;
}

/**
 * api(path, {method, body, form, headers, raw})
 * - body: JSON-serialised; form: FormData (multipart, browser sets boundary)
 * - raw: return the Response (for blobs) after checking res.ok
 */
export async function api(path, opts = {}) {
  const method = (opts.method || 'GET').toUpperCase();
  const headers = {Accept: 'application/json', ...(opts.headers || {})};
  const init = {method, credentials: 'same-origin', headers};
  if (session.acting?.org_id) headers['X-Records-Acting-Org'] = session.acting.org_id; // phase 2 E: support access
  if (tabClient && !session.acting?.org_id && !path.startsWith('/auth/')) headers['X-Records-Client'] = tabClient;
  // The Karma queue and ops routes act on the user's own org, never on the client's (phase 2 C).
  if (/^\/(service|ops)\//.test(path)) delete headers['X-Records-Acting-Org'];
  if (method !== 'GET' && method !== 'HEAD' && session.csrf) headers['X-CSRF-Token'] = session.csrf;
  if (opts.form) init.body = opts.form;
  else if (opts.body !== undefined) { headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(opts.body); }
  let res;
  try { res = await fetch(BASE + path, init); }
  catch { throw new ApiError(0, null, 'The server could not be reached. Check your connection and try again.'); }
  if (!res.ok) {
    const body = await parseBody(res);
    const err = new ApiError(res.status, body, messageFor(res.status, body));
    if (res.status === 403 && body?.code === 'no_active_grant' && session.acting) { setActing(null); session.actingEnded = true; } // phase 2 E
    if (res.status === 401 && !path.startsWith('/auth/') && path !== '/me' && unauthorizedHandler) unauthorizedHandler();
    throw err;
  }
  if (opts.raw) return res;
  return parseBody(res);
}

/** Accepts either a bare array or {key:[...]} / {items:[...]} list envelopes. */
export function asList(body, key) {
  if (Array.isArray(body)) return body;
  if (body && Array.isArray(body[key])) return body[key];
  if (body && Array.isArray(body.items)) return body.items;
  return [];
}

// The server sends the readable hint cookie records_signed_in with every SPA
// shell response: "0" when the browser holds no session cookie. A signed-out
// visitor then does not ask GET /me, whose 401 the browser would log as a
// console error (staging retest f0cb905, Help page). Without the hint (the
// Vite dev server) the probe runs as before.
export function signedOutByHint() {
  try { return /(?:^|;\s*)records_signed_in=0(?:;|$)/.test(globalThis.document?.cookie || ''); } catch { return false; }
}

export async function loadMe() {
  if (!session.user && signedOutByHint()) { clearSession(); return null; }
  try { const me = await api('/me'); setSession(me); return me; }
  catch (e) { if (e.status === 401) { clearSession(); return null; } session.checked = true; throw e; }
}
export async function login(email, password) {
  const r = await api('/auth/login', {method: 'POST', body: {email, password}});
  if (r.mfa_required) return r;
  setSession(r);
  if (!r.role_label) { try { return await loadMe(); } catch { return r; } }
  return r;
}
export async function loginMFA(token, code) {
  const r = await api('/auth/mfa', {method: 'POST', body: {token, code}});
  setSession(r); return r;
}
export async function register(payload) {
  const r = await api('/auth/register', {method: 'POST', body: payload});
  setSession({...r, subscription: r.subscription ?? null}); return r;
}
export async function logout() {
  try { await api('/auth/logout', {method: 'POST'}); } finally { clearSession(); }
}
export function refreshMe() { return loadMe(); }

/**
 * The file name in a Content-Disposition header (filename* first, then filename),
 * or '' when there is none. The bundle zip is named by the server
 * (<Client>_<Acts>_<Period>_<bdl....>.zip), so the page saves it under that name.
 */
export function filenameFromDisposition(header) {
  if (!header) return '';
  const star = /filename\*\s*=\s*(?:UTF-8|utf-8)''([^;]+)/.exec(header);
  if (star) { try { return decodeURIComponent(star[1].trim()); } catch { /* fall through */ } }
  const plain = /filename\s*=\s*"([^"]*)"/.exec(header) || /filename\s*=\s*([^;]+)/.exec(header);
  return plain ? plain[1].trim() : '';
}

/** Fetch a file through the API (so 402/404 are visible) and save it. With preferServerName the name the server sends wins over filename. */
export async function downloadFile(path, filename, {preferServerName = false} = {}) {
  const res = await api(path, {raw: true, headers: {Accept: '*/*'}});
  if (preferServerName) filename = filenameFromDisposition(res.headers?.get?.('Content-Disposition')) || filename;
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url; a.download = filename; a.rel = 'noopener';
  document.body.appendChild(a); a.click(); a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 30000);
}

export function newIdempotencyKey() {
  if (globalThis.crypto?.randomUUID) return globalThis.crypto.randomUUID();
  return 'idem-' + Date.now().toString(36) + '-' + Math.random().toString(36).slice(2, 12);
}

/**
 * Open a PDF from the API in a new tab, checking the response first so a 402
 * or 404 is shown in the page rather than as raw JSON. `href` stays on the
 * link for middle-click / copy; this handles a plain click.
 */
export async function openPdf(e, href) {
  if (e && (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey)) return;
  e?.preventDefault();
  const win = window.open('', '_blank');
  try {
    const res = await api(href.replace(/^\/api\/v2/, ''), {raw: true, headers: {Accept: 'application/pdf'}});
    const url = URL.createObjectURL(await res.blob());
    if (win) win.location.href = url; else window.location.assign(url);
    setTimeout(() => URL.revokeObjectURL(url), 60000);
  } catch (err) { if (win) win.close(); throw err; }
}

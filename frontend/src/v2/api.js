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
  acting: null,       // support access under a client's grant (/me "acting"); phase 2 C/E
  actingEnded: '',    // set when a grant ended while acting
});

// ---- acting in a client workspace under a support access grant (phase 2 C/E) ----
// The org id is kept for this browser tab only; the server checks the grant on
// every request (X-Records-Acting-Org) and refuses without an active one.
const ACTING_KEY = 'records.acting-org';
export function actingOrg() { try { return sessionStorage.getItem(ACTING_KEY) || ''; } catch { return ''; } }
export function setActingOrg(id) { try { if (id) sessionStorage.setItem(ACTING_KEY, id); else sessionStorage.removeItem(ACTING_KEY); } catch { /* private mode */ } }
const ownOrgPath = p => /^\/(service|ops|auth)\//.test(p);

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
  if ('acting' in data) session.acting = data.acting || null;
  if ('subscription' in data) session.subscription = data.subscription;
  if ('workspace' in data || 'capabilities' in data || 'role' in data) {
    session.access = {role: data.role || '', role_label: data.role_label || '', workspace: data.workspace || '', capabilities: data.capabilities, location_ids: data.location_ids || [], org_kind: data.org_kind || ''};
  }
  session.checked = true;
}
export function clearSession() {
  session.user = null; session.org = null; session.csrf = ''; session.subscription = null; session.access = null; session.acting = null; session.checked = true;
}

async function parseBody(res) {
  if (res.status === 204) return null;
  try { return await res.json(); } catch { return null; }
}

function messageFor(status, body) {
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
  if (method !== 'GET' && method !== 'HEAD' && session.csrf) headers['X-CSRF-Token'] = session.csrf;
  const acting = ownOrgPath(path) ? '' : actingOrg();
  if (acting) headers['X-Records-Acting-Org'] = acting;
  if (opts.form) init.body = opts.form;
  else if (opts.body !== undefined) { headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(opts.body); }
  let res;
  try { res = await fetch(BASE + path, init); }
  catch { throw new ApiError(0, null, 'The server could not be reached. Check your connection and try again.'); }
  if (!res.ok) {
    const body = await parseBody(res);
    if (acting && res.status === 403 && body?.code === 'no_active_grant') {
      // The grant expired or was revoked: leave the client workspace and retry as yourself.
      setActingOrg(''); session.acting = null; session.actingEnded = 'The client’s support access grant has ended; you are back in your own workspace.';
      return api(path, opts);
    }
    const err = new ApiError(res.status, body, messageFor(res.status, body));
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

export async function loadMe() {
  try { const me = await api('/me'); setSession(me); return me; }
  catch (e) { if (e.status === 401) { clearSession(); return null; } session.checked = true; throw e; }
}
export async function login(email, password) {
  const r = await api('/auth/login', {method: 'POST', body: {email, password}});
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

/** Fetch a file through the API (so 402/404 are visible) and save it. */
export async function downloadFile(path, filename) {
  const res = await api(path, {raw: true, headers: {Accept: '*/*'}});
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

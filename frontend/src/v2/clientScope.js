// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Client scope gate for the shared org lists (store.js refreshLocations /
// refreshDatasets). A consultant desk with no client chosen, or with a stored
// client it is not assigned to, gets nothing from GET /locations and
// GET /datasets: the server answers 409/403 (or an empty list), and the
// browser logs each refusal. The store asks here first and skips the call,
// leaving an empty list, so MySpace, Processing operations and every page in
// the shell stay quiet for that user. A role without location.read or
// source.read skips the matching call the same way.
//
// workContext.js reports what GET /me/context confirmed; this module holds
// no import of workContext.js or store.js, so there is no import cycle.
import {reactive} from 'vue';
import {session} from './api.js';

export const clientScope = reactive({
  loaded: false,   // a work context was confirmed (or the server has none)
  blocked: false,  // no client data is visible: choose (or be assigned) a client first
});

let pending = null;
let loader = null;

/** workContext.js registers loadContext so the store can ask for the context it needs. */
export function registerContextLoader(fn) { loader = fn; }

/** workContext.js: a GET /me/context is in flight. */
export function noteContextLoading(p) {
  pending = p;
  p.then(() => {}, () => {}).finally(() => { if (pending === p) pending = null; });
}

/** workContext.js: what the server confirmed. */
export function setClientScope({blocked}) {
  clientScope.loaded = true;
  clientScope.blocked = Boolean(blocked);
}

export function resetClientScope() {
  clientScope.loaded = false;
  clientScope.blocked = false;
  pending = null;
}

/** Workspaces that choose a client (or employer) at the top of the page. */
function choosesClient() {
  const kind = session.access?.workspace || session.org?.kind || '';
  return kind === 'consultant' || kind === 'karma';
}

/**
 * Resolves once the client scope is known for a user who picks clients; at
 * once for everyone else (and when nothing is loading), so a company user's
 * lists load exactly as before.
 */
export function clientScopeReady() {
  if (!pending && !clientScope.loaded && loader && session.user && choosesClient()) {
    try { loader(); } catch { /* the store then loads as before */ }
  }
  return pending ? pending.then(() => {}, () => {}) : null;
}

/** True when the confirmed context shows no client data at all. */
export const clientDataBlocked = () => clientScope.loaded && clientScope.blocked;

/** True unless /me lists capabilities and this one is missing (same fallback as nav.js access). */
export function hasCapability(cap) {
  const caps = session.access?.capabilities;
  return !Array.isArray(caps) || caps.includes(cap);
}

/**
 * O-7: the screens that read GET /locations themselves (Locations page,
 * location picker, holiday calendar) ask here first, like the store does for
 * the shared lists. Resolves false for a role without the capability, and for
 * a desk with no client chosen or assigned (the server would answer 403/409
 * and the browser would log it), so those users see an empty list quietly.
 */
export async function clientListAllowed(cap = 'location.read') {
  const wait = clientScopeReady();
  if (wait) await wait;
  return hasCapability(cap) && !clientDataBlocked();
}

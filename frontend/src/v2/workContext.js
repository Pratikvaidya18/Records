// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Header work context (phase 2, workstream A): the active entity (company,
// consultant client or contractor employer) → location scope → period,
// persisted per session on the server (GET/PUT /api/v2/me/context) and pinned
// per browser tab (X-Records-Client, api.js setTabClient). The server
// narrows every list to the active entity's locations; this module only
// mirrors what the server confirmed. Switching resets the org-scoped caches
// and the run selection, and pages re-mount (Root keys them on
// wctx.version), so no result from the previous context can paint the new
// one. Unsaved forms register here so a switch warns before discarding them.
import {reactive, computed, watch, onMounted, onUnmounted} from 'vue';
import {api, session, setTabClient, getTabClient} from './api.js';
import {navigate} from './router.js';
import {resetStore, refreshDatasets, refreshLocations, refreshBundles, run} from './store.js';
import {registerContextLoader, noteContextLoading, setClientScope, resetClientScope} from './clientScope.js'; // M-03

export const wctx = reactive({
  loaded: false,       // a GET /me/context answered (or failed)
  available: true,     // false when the server has no context API (older build)
  error: null,
  context: {entity_id: '', location_ids: [], period: ''},
  entity: null,
  entities: [],
  locations: [],
  periods: [],
  requiresClient: false,
  clientRequired: false,
  notAssigned: '',     // the stored client this preparer is not assigned to (GET /me/context not_assigned)
  orgKind: '',
  orgName: '',         // the org the context belongs to (the client org under support access)
  locationsPaged: false, // more than 500 locations: entities carry counts and pickers search the server
  version: 0,          // bumped on every confirmed switch
  switching: '',       // plain-language line while a client switch is in flight
  clientNotice: '',    // shown after a stale client header is refused
});

function apply(v) {
  wctx.context = {entity_id: v?.context?.entity_id || '', location_ids: v?.context?.location_ids || [], period: v?.context?.period || ''};
  wctx.entity = v?.entity || null;
  wctx.entities = v?.entities || [];
  wctx.locations = v?.locations || [];
  wctx.periods = v?.periods || [];
  wctx.requiresClient = Boolean(v?.requires_client);
  wctx.clientRequired = Boolean(v?.client_required);
  wctx.notAssigned = v?.not_assigned || '';
  wctx.orgKind = v?.org_kind || '';
  wctx.orgName = v?.org_name || '';
  wctx.locationsPaged = Boolean(v?.locations_paged);
  wctx.loaded = true; wctx.available = true; wctx.error = null;
  // M-03: a desk with no client (or an unassigned one) sees no client data;
  // the store skips /locations and /datasets instead of drawing 403s.
  setClientScope({blocked: wctx.clientRequired || Boolean(wctx.notAssigned)});
  // Pin this tab to the client the server confirmed (only for the user's own org).
  if (!session.acting?.org_id) setTabClient(wctx.context.entity_id);
}

let inflight = null;
export function loadContext({force = false} = {}) {
  if (wctx.loaded && !force) return Promise.resolve(wctx);
  if (inflight) return inflight;
  inflight = api('/me/context')
    .catch(e => {
      // This tab names a client the server does not know, or one this user
      // is not assigned to (404 / 403): leave it and read the session's own
      // context instead of failing every client screen.
      const stale = getTabClient() && (e.status === 404 || (e.status === 403 && ['not_assigned', 'out_of_scope'].includes(e.code)));
      if (!stale) throw e;
      setTabClient('');
      return api('/me/context');
    })
    .then(v => { apply(v); return wctx; })
    .catch(e => { wctx.loaded = true; if (e.status === 404 || e.status === 405) { wctx.available = false; setClientScope({blocked: false}); } else wctx.error = e; return wctx; })
    .finally(() => { inflight = null; });
  noteContextLoading(inflight);
  return inflight;
}

let switchInflight = null;

async function saveContextNow(next) {
  const body = {entity_id: next.entity_id || '', location_ids: next.entity_id ? [...(next.location_ids || [])] : [], period: next.period || ''};
  const v = await api('/me/context', {method: 'PUT', body});
  apply(v);
  discardUnsaved();
  resetStore();
  if (wctx.context.period) { run.periods = [wctx.context.period]; }
  // Refresh before remounting the page, so the clicked button stays in its
  // loading state for the whole wait and the new page does not paint stale lists.
  await Promise.allSettled([refreshDatasets(), refreshLocations(), refreshBundles()]);
  if (wctx.context.period) { run.periods = [wctx.context.period]; }
  wctx.version++;
  return wctx;
}

/** PUT the new context; on success reset every org-scoped cache and reload. A second call while one is running joins the first. note is the line shown while the switch runs. */
export function saveContext(next, note) {
  if (switchInflight) return switchInflight;
  const opening = Boolean(next?.entity_id) && next.entity_id !== wctx.context.entity_id;
  wctx.switching = note || (opening ? 'Opening this client…' : 'Updating your work…');
  switchInflight = saveContextNow(next).finally(() => {
    switchInflight = null;
    wctx.switching = '';
  });
  return switchInflight;
}

export function resetContext() {
  resetClientScope();
  Object.assign(wctx, {loaded: false, available: true, error: null, context: {entity_id: '', location_ids: [], period: ''}, entity: null,
    entities: [], locations: [], periods: [], requiresClient: false, clientRequired: false, notAssigned: '', orgKind: '', orgName: '', locationsPaged: false,
    switching: '', clientNotice: ''});
}
watch(() => session.user?.id, (id, old) => { if (id !== old) { resetContext(); if (old) setTabClient(''); } });
// Starting or ending support access (phase 2 E) switches the org every request
// acts in, so the context of the previous org must not stay on screen.
watch(() => session.acting?.org_id || '', (id, old) => {
  if (id === old) return;
  resetContext(); wctx.version++;
  if (session.user) loadContext().catch(() => {});
});

// ---- labels ----
export const entityNoun = computed(() => ({consultant: 'client', contractor: 'employer'})[wctx.orgKind || session.org?.kind] || 'company');
export const activeEntityName = computed(() => wctx.entity?.name || '');
export const scopeLocations = computed(() => {
  const e = wctx.entities.find(x => x.id === wctx.context.entity_id);
  if (wctx.locationsPaged) { // phase 2 A: large organisations get counts, not every id
    const all = e ? (e.location_count || 0) : wctx.entities.reduce((n, x) => n + (x.location_count || 0), 0);
    const chosen = wctx.context.location_ids?.length || all;
    return {all, chosen, ids: wctx.context.location_ids || []};
  }
  const ids = e ? e.location_ids : wctx.locations.map(l => l.id);
  const chosen = wctx.context.location_ids?.length ? wctx.context.location_ids.filter(id => ids.includes(id)) : ids;
  return {all: ids.length, chosen: chosen.length, ids: chosen};
});

// ---- unsaved work ----
// Each entry: key -> {label, discard?}. Pages register while a form is dirty.
export const unsaved = reactive({});
export const hasUnsaved = computed(() => Object.keys(unsaved).length > 0);
export function markUnsaved(key, label, discard) { unsaved[key] = {label, discard}; }
export function clearUnsaved(key) { delete unsaved[key]; }
export function discardUnsaved() {
  for (const k of Object.keys(unsaved)) { try { unsaved[k].discard?.(); } catch { /* ignore */ } delete unsaved[k]; }
}
/** Track a dirty flag (a function returning boolean) for the component's lifetime. */
export function useUnsaved(key, label, isDirty, discard) {
  const stop = watch(isDirty, d => { if (d) markUnsaved(key, label, discard); else clearUnsaved(key); }, {immediate: true});
  const before = e => { if (isDirty()) { e.preventDefault(); e.returnValue = ''; } };
  onMounted(() => window.addEventListener('beforeunload', before));
  onUnmounted(() => { stop(); clearUnsaved(key); window.removeEventListener('beforeunload', before); });
}

// Screens a consultant may open without a client (the spec gate covers scoped work only).
const NO_CLIENT_NEEDED = new Set(['CON01', 'CON02', 'ORG01', 'ORG02', 'ORG04', 'ADM01', 'ADM02', 'ADM03', 'ADM04', 'ADM05', 'PUB06', 'GOV01', 'GOV02', 'GOV03', 'GOV04', 'GOV05', 'KAR01', 'KAR02', 'HOME01']);
export const needsClientFor = name => wctx.available && wctx.clientRequired && !NO_CLIENT_NEEDED.has(name);

const PORTFOLIO = '/records/workspace/clients';

function requestPath(input) {
  const url = typeof input === 'string' ? input : (input?.url || '');
  try {
    return new URL(url, 'http://localhost').pathname.replace(/\/api\/v2/, '').replace(/\/$/, '') || '/';
  } catch { return ''; }
}

/**
 * A client header the server refused. 403 not_assigned carries client_id
 * (the preparer rule). 404 not_found on the dataset or location list is an
 * unknown client id: those lists do not 404 for a missing row.
 * Other 404s (a missing pack, a missing location) are left alone.
 */
export function isStaleClientResponse(status, body, input) {
  if (!body || typeof body !== 'object') return false;
  if (status === 403 && body.code === 'not_assigned' && body.client_id) return true;
  if (status === 404 && body.code === 'not_found' && body.error === 'not found') {
    const path = requestPath(input);
    return path === '/datasets' || path === '/locations';
  }
  return false;
}

registerContextLoader(() => loadContext().catch(() => {}));

/** Drop the tab's client, say why, and open the portfolio. */
export function clearStaleClient(status, body) {
  setTabClient('');
  wctx.context = {entity_id: '', location_ids: [], period: wctx.context.period || ''};
  wctx.entity = null;
  wctx.clientRequired = Boolean(wctx.requiresClient);
  wctx.notAssigned = '';
  setClientScope({blocked: wctx.clientRequired});
  wctx.clientNotice = status === 403
    ? `${body?.error || 'That client is not assigned to you.'} Choose a client from the portfolio.`
    : 'That client could not be found. Choose a client from the portfolio.';
  if (window.location.pathname === PORTFOLIO) wctx.version++;
  else navigate(PORTFOLIO);
}

export async function noteClientHeaderResponse(input, res) {
  if (!res || res.ok || !getTabClient()) return;
  if (res.status !== 403 && res.status !== 404) return;
  let body = null;
  try { body = await res.clone().json(); } catch { return; }
  if (!isStaleClientResponse(res.status, body, input)) return;
  clearStaleClient(res.status, body);
}

/** Wrap fetch once so every call sees a refused client header. */
export function installClientHeaderGuard() {
  const current = globalThis.fetch;
  if (!current || current.__recordsClientGuard) return;
  const wrapped = async function(input, init) {
    const res = await current.call(globalThis, input, init);
    try { await noteClientHeaderResponse(input, res); } catch { /* the caller's own error still surfaces */ }
    return res;
  };
  wrapped.__recordsClientGuard = true;
  globalThis.fetch = wrapped;
}

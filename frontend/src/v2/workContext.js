// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Header work context (phase 2, workstream A): the active entity (company,
// consultant client or contractor employer) → location scope → period,
// persisted per user on the server (GET/PUT /api/v2/me/context). The server
// narrows every list to the active entity's locations; this module only
// mirrors what the server confirmed. Switching resets the org-scoped caches
// and the run selection, and pages re-mount (Root keys them on
// wctx.version), so no result from the previous context can paint the new
// one. The run selection of the client being left is parked in this browser
// tab and put back when the person returns to that client, so a consultant
// switching between clients keeps each client's own selection and never
// sees another client's. Unsaved forms register here so a switch warns
// before discarding them.
import {reactive, computed, watch, onMounted, onUnmounted} from 'vue';
import {api, session} from './api.js';
import {resetStore, refreshDatasets, refreshLocations, refreshBundles, run, snapshotRun, restoreRun, normaliseRun} from './store.js';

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
  orgKind: '',
  orgName: '',         // the org the context belongs to (the client org under support access)
  locationsPaged: false, // more than 500 locations: entities carry counts and pickers search the server
  version: 0,          // bumped on every confirmed switch
});

function apply(v) {
  wctx.context = {entity_id: v?.context?.entity_id || '', location_ids: v?.context?.location_ids || [], period: v?.context?.period || ''};
  wctx.entity = v?.entity || null;
  wctx.entities = v?.entities || [];
  wctx.locations = v?.locations || [];
  wctx.periods = v?.periods || [];
  wctx.requiresClient = Boolean(v?.requires_client);
  wctx.clientRequired = Boolean(v?.client_required);
  wctx.orgKind = v?.org_kind || '';
  wctx.orgName = v?.org_name || '';
  wctx.locationsPaged = Boolean(v?.locations_paged);
  wctx.loaded = true; wctx.available = true; wctx.error = null;
}

let inflight = null;
export function loadContext({force = false} = {}) {
  if (wctx.loaded && !force) return Promise.resolve(wctx);
  if (inflight) return inflight;
  inflight = api('/me/context').then(v => { apply(v); return wctx; })
    .catch(e => { wctx.loaded = true; if (e.status === 404 || e.status === 405) wctx.available = false; else wctx.error = e; return wctx; })
    .finally(() => { inflight = null; });
  return inflight;
}

/** PUT the new context; on success reset every org-scoped cache and reload. */
export async function saveContext(next) {
  const body = {entity_id: next.entity_id || '', location_ids: next.entity_id ? [...(next.location_ids || [])] : [], period: next.period || ''};
  const left = parkKey(wctx.context.entity_id), parked = snapshotRun();
  const v = await api('/me/context', {method: 'PUT', body});
  apply(v);
  discardUnsaved();
  if (left) parkedRuns.set(left, parked);
  resetStore();
  const back = parkKey(wctx.context.entity_id);
  if (back && parkedRuns.has(back)) restoreRun(parkedRuns.get(back));
  if (wctx.context.period) { run.periods = [wctx.context.period]; }
  wctx.version++;
  await Promise.allSettled([refreshDatasets(), refreshLocations(), refreshBundles()]);
  normaliseRun();
  if (wctx.context.period) { run.periods = [wctx.context.period]; }
  return wctx;
}

// Run selections parked per org and entity for this browser tab only. They
// hold ids and choices, never data; the server re-checks every request.
const parkedRuns = new Map();
function parkKey(entityId) { return entityId ? (session.acting?.org_id || session.org?.id || '') + ':' + entityId : ''; }
export function forgetParkedRuns() { parkedRuns.clear(); }

export function resetContext() {
  Object.assign(wctx, {loaded: false, available: true, error: null, context: {entity_id: '', location_ids: [], period: ''}, entity: null,
    entities: [], locations: [], periods: [], requiresClient: false, clientRequired: false, orgKind: '', orgName: '', locationsPaged: false});
}
watch(() => session.user?.id, (id, old) => { if (id !== old) { resetContext(); forgetParkedRuns(); } });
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
const NO_CLIENT_NEEDED = new Set(['CON01', 'CON02', 'ORG01', 'ORG02', 'ORG04', 'ADM01', 'ADM02', 'ADM03', 'ADM04', 'ADM05', 'PUB06', 'GOV01', 'GOV02', 'GOV03', 'GOV04', 'GOV05', 'KAR01', 'KAR02', 'HOME01', 'OPS-CC-01', 'ops', 'ops-queue', 'ops-client', 'CL-OUTBOX-01', 'CL-SEC-01']);
export const needsClientFor = name => wctx.available && wctx.clientRequired && !NO_CLIENT_NEEDED.has(name);

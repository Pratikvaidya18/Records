// Org-scoped lists shared across app screens. Refreshed explicitly; no
// optimistic writes. Cleared on sign-out.
import {reactive, computed} from 'vue';
import {api, asList, session} from './api.js';
import {tierRank, sortPeriods, TERMINAL_BUNDLE} from './constants.js';
import {clientScopeReady, clientDataBlocked, hasCapability} from './clientScope.js'; // M-03: no calls a role or an unchosen client would refuse

export const store = reactive({
  datasets: null,   // null = not loaded yet
  locations: null,  // first page (up to 500, name order) of GET /locations?limit=500
  locationsTotal: 0, // every location in scope (phase 2 A: lists page past 500)
  locationIds: [],   // every in-scope id, for "all locations" selections
  locationFacets: {states: [], zones: [], types: []},
  bundles: null,    // GET /bundles summaries (no items)
  datasetsError: '',
  locationsError: '',
  bundlesError: '',
  bundleCache: {},  // id -> full GET /bundles/:id body (latest seen)
  lastValidation: null, // summary of the latest validation run in this browser session
  returnsVersion: 0,    // bumped when a return status changes (rail refresh)
});

/**
 * The Records run context: kept across the guided steps (Context → Sources →
 * Review → Forms → Preview → Package) so moving between steps keeps choices.
 * Navigation state only; the server re-checks everything.
 */
export const run = reactive({
  datasetId: '',
  periods: [],
  locationIds: [],
  locationsInit: false,
  scope: 'locations',
  zones: [],
  acts: [],
  inspection: '',
  printAnyway: false,
  combinedLocationPdf: false,
  formatIds: [],
  bundleId: '',
});

function resetRun() {
  Object.assign(run, {datasetId: '', periods: [], locationIds: [], locationsInit: false, scope: 'locations', zones: [], acts: [], inspection: '', printAnyway: false, combinedLocationPdf: false, formatIds: [], bundleId: ''});
}

let listGen = 0; // phase 2 A: bumped by resetStore so a late answer from a previous context is dropped
export async function refreshDatasets() {
  const g = listGen;
  const wait = clientScopeReady();
  if (wait) await wait;
  if (!hasCapability('source.read') || clientDataBlocked()) {
    if (g !== listGen) return store.datasets;
    store.datasets = []; store.datasetsError = '';
    normaliseRun();
    return store.datasets;
  }
  try { const v = asList(await api('/datasets'), 'datasets'); if (g !== listGen) return store.datasets; store.datasets = v; store.datasetsError = ''; }
  catch (e) { store.datasetsError = e.message; if (store.datasets === null) store.datasets = []; throw e; }
  normaliseRun();
  return store.datasets;
}
// Locations are paged (phase 2 A): an organisation may hold 10,000. The
// store keeps the first page for small screens, the total, every id (for an
// "all locations" run) and a name cache; pickers search the server
// (components/LocationPicker.vue).
export const LOCATION_PAGE = 500;
export const locationNames = reactive({});
export function rememberLocations(list) { for (const l of list || []) if (l?.id) locationNames[l.id] = l.name; }
export async function refreshLocations() {
  const g = listGen;
  const wait = clientScopeReady();
  if (wait) await wait;
  if (!hasCapability('location.read') || clientDataBlocked()) {
    if (g !== listGen) return store.locations;
    Object.assign(store, {locations: [], locationsTotal: 0, locationIds: [], locationFacets: {states: [], zones: [], types: []}, locationsError: ''});
    normaliseRun();
    return store.locations;
  }
  try {
    const v = await api(`/locations?limit=${LOCATION_PAGE}`);
    const page = asList(v, 'locations'), total = Number(v?.total ?? page.length);
    const ids = total > page.length ? asList(await api('/locations?fields=id'), 'ids') : page.map(l => l.id);
    if (g !== listGen) return store.locations;
    rememberLocations(page);
    Object.assign(store, {locations: page, locationsTotal: total, locationIds: ids, locationFacets: v?.facets || {states: [], zones: [], types: []}, locationsError: ''});
  } catch (e) { store.locationsError = e.message; if (store.locations === null) store.locations = []; throw e; }
  normaliseRun();
  return store.locations;
}
let nameQueue = new Set(), nameTimer = null;
/** Fetch names for ids not yet seen (e.g. a saved selection beyond the first page). */
export function ensureLocationNames(ids) {
  for (const id of ids || []) if (id && !(id in locationNames)) nameQueue.add(id);
  if (!nameQueue.size || nameTimer) return;
  nameTimer = setTimeout(async () => {
    const batch = [...nameQueue].slice(0, LOCATION_PAGE); nameTimer = null;
    batch.forEach(id => nameQueue.delete(id));
    try { rememberLocations(asList(await api(`/locations?limit=${LOCATION_PAGE}&ids=${batch.map(encodeURIComponent).join(',')}`), 'locations')); }
    catch { /* shown by id */ }
    for (const id of batch) if (!(id in locationNames)) locationNames[id] = id; // deleted or out of scope: never asked again
    if (nameQueue.size) ensureLocationNames([]);
  }, 30);
}
// Printed names of library formats (public GET /library), loaded once and
// shared, so screens show "Form T — Muster-Roll-cum-Wages Register" rather
// than a catalogue id. The id stays available for traceability.
export const formatNames = reactive({});
let formatNamesLoad = null;
export function loadFormatNames() {
  if (!formatNamesLoad) formatNamesLoad = api('/library').then(d => {
    for (const f of asList(d, 'formats')) formatNames[f.id] = [f.form_code, f.title].filter(Boolean).join(' — ');
  }).catch(() => { formatNamesLoad = null; });
  return formatNamesLoad;
}
export const formatLabel = id => formatNames[id] || id;

let bundlesInflight = null;
/** GET /bundles, de-duplicated while a request is in flight. */
export function refreshBundles() {
  if (bundlesInflight) return bundlesInflight;
  const g = listGen;
  bundlesInflight = (async () => {
    try { const v = asList(await api('/bundles'), 'bundles'); if (g !== listGen) return store.bundles; store.bundles = v; store.bundlesError = ''; }
    catch (e) { store.bundlesError = e.message; if (store.bundles === null) store.bundles = []; throw e; }
    return store.bundles;
  })().finally(() => { bundlesInflight = null; });
  return bundlesInflight;
}
/** Record a bundle body seen from GET /bundles/:id (cache + list status). */
export function noteBundle(b) {
  if (!b?.id) return;
  store.bundleCache[b.id] = b;
  const row = (store.bundles || []).find(x => x.id === b.id);
  if (row) Object.assign(row, {status: b.status, done: b.done, total: b.total, failed: b.failed});
}
/** Full bundle (with items): cached when terminal, fetched otherwise. */
// One request per bundle at a time: the repository and the right rail ask for
// the same bundle together on first load.
const bundleInflight = {};
export async function bundleDetail(id) {
  const c = store.bundleCache[id];
  if (c && TERMINAL_BUNDLE.has(c.status)) return c;
  if (!bundleInflight[id]) {
    bundleInflight[id] = api(`/bundles/${encodeURIComponent(id)}`)
      .then(b => { noteBundle(b); return b; })
      .finally(() => { delete bundleInflight[id]; });
  }
  return bundleInflight[id];
}

export function resetStore() {
  listGen++; bundlesInflight = null;
  store.datasets = null; store.locations = null; store.bundles = null; store.locationsTotal = 0; store.locationIds = [];
  store.datasetsError = ''; store.locationsError = ''; store.bundlesError = '';
  store.bundleCache = {}; store.lastValidation = null; store.returnsVersion = 0;
  resetRun();
}

export const hasSampleData = computed(() => (store.datasets || []).some(d => d.origin === 'sample'));
export const locationName = id => { if (!id) return '—'; if (!(id in locationNames)) ensureLocationNames([id]); return locationNames[id] || id; };
export const runningBundles = computed(() => (store.bundles || []).filter(b => b.status === 'queued' || b.status === 'running').length);
export const byNewest = list => [...(list || [])].sort((a, b) => String(b.created_at || '').localeCompare(String(a.created_at || '')));

// ---- run context helpers ----
export const runDataset = computed(() => (store.datasets || []).find(d => d.id === run.datasetId) || null);
export const runDatasetPeriods = computed(() => sortPeriods(runDataset.value?.periods));
export const runFrom = computed(() => sortPeriods(run.periods)[0] || '');
export const runTo = computed(() => sortPeriods(run.periods).at(-1) || '');

/** Seed the run from URL query (dataset, period, format, bundle). */
export function seedRun(q = {}) {
  if (typeof q.dataset === 'string' && q.dataset && q.dataset !== run.datasetId) { run.datasetId = q.dataset; run.periods = []; }
  if (typeof q.period === 'string' && q.period) run.periods = [q.period];
  if (typeof q.format === 'string' && q.format) run.formatIds = [q.format];
  if (typeof q.bundle === 'string' && q.bundle) run.bundleId = q.bundle;
  normaliseRun();
}

/** Keep the run consistent with what the org actually has. */
export function normaliseRun() {
  if (store.datasets !== null) {
    if (!run.datasetId || !store.datasets.some(d => d.id === run.datasetId)) { run.datasetId = store.datasets[0]?.id || ''; }
    const ps = runDatasetPeriods.value;
    if (!ps.length) {
      run.periods = run.periods.filter(p => /^\d{4}-\d{2}$/.test(p)).slice(0, 12);
    } else {
      const valid = run.periods.filter(p => ps.includes(p));
      if (valid.length !== run.periods.length || !valid.length) run.periods = valid.length ? valid : ps.slice(-1);
    }
  }
  if (store.locations !== null) {
    const ids = store.locationIds.length ? store.locationIds : store.locations.map(l => l.id);
    if (!run.locationsInit) { run.locationIds = ids; run.locationsInit = true; }
    else { const all = new Set(ids); const keep = run.locationIds.filter(id => all.has(id)); if (keep.length !== run.locationIds.length) run.locationIds = keep; }
  }
}
export function setRunDataset(id) {
  if (id === run.datasetId) return;
  run.datasetId = id; run.periods = [];
  normaliseRun();
}
/** Set the run's periods to every dataset period within from..to. */
export function setRunRange(from, to) {
  if (to < from) to = from;
  const ps = runDatasetPeriods.value.filter(p => p >= from && p <= to);
  run.periods = ps.length ? ps : [from];
}

/**
 * The POST /applicability and POST /bundles request for a selection. Shared by
 * BundleBuilder (the run's Forms step) and the MySpace assistant so both send
 * exactly the same shape.
 */
export function buildBundleRequest({datasetId, from, to, acts = [], scope = 'locations', locationIds = [], zones = [], inspection = '', formatIds = [], printAnyway = false, combinedLocationPdf = false}) {
  const r = {dataset_id: datasetId, period_from: from, period_to: to};
  if (acts.length) r.act_codes = [...acts];
  if (scope === 'locations') r.location_ids = [...locationIds]; else r.zones = [...zones];
  if (inspection) r.inspection = inspection;
  if (formatIds.length) r.format_ids = [...formatIds];
  if (printAnyway) r.print_anyway = true;
  if (combinedLocationPdf) r.combined_location_pdf = true;
  return r;
}

/** Subscription tier from /me. Missing or inactive subscription means Free. */
export const currentTier = computed(() => {
  const s = session.subscription;
  if (!s) return 'free';
  if (s.status && !['active', 'trial', 'trialing', 'paid_test'].includes(s.status)) return 'free';
  return s.tier || 'free';
});
export const hasTier = t => tierRank(currentTier.value) >= tierRank(t);

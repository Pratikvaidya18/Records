// Org-scoped lists shared across app screens. Refreshed explicitly; no
// optimistic writes. Cleared on sign-out.
import {reactive, computed} from 'vue';
import {api, asList, session} from './api.js';
import {tierRank, sortPeriods, TERMINAL_BUNDLE} from './constants.js';

export const store = reactive({
  datasets: null,   // null = not loaded yet
  locations: null,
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
  formatIds: [],
  bundleId: '',
});

function resetRun() {
  Object.assign(run, {datasetId: '', periods: [], locationIds: [], locationsInit: false, scope: 'locations', zones: [], acts: [], inspection: '', formatIds: [], bundleId: ''});
}

let listGen = 0; // phase 2 A: bumped by resetStore so a late answer from a previous context is dropped
export async function refreshDatasets() {
  const g = listGen;
  try { const v = asList(await api('/datasets'), 'datasets'); if (g !== listGen) return store.datasets; store.datasets = v; store.datasetsError = ''; }
  catch (e) { store.datasetsError = e.message; if (store.datasets === null) store.datasets = []; throw e; }
  normaliseRun();
  return store.datasets;
}
export async function refreshLocations() {
  const g = listGen;
  try { const v = asList(await api('/locations'), 'locations'); if (g !== listGen) return store.locations; store.locations = v; store.locationsError = ''; }
  catch (e) { store.locationsError = e.message; if (store.locations === null) store.locations = []; throw e; }
  normaliseRun();
  return store.locations;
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
  store.datasets = null; store.locations = null; store.bundles = null;
  store.datasetsError = ''; store.locationsError = ''; store.bundlesError = '';
  store.bundleCache = {}; store.lastValidation = null; store.returnsVersion = 0;
  resetRun();
}

export const hasSampleData = computed(() => (store.datasets || []).some(d => d.origin === 'sample'));
export const locationName = id => (store.locations || []).find(l => l.id === id)?.name || id || '—';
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
    const valid = run.periods.filter(p => ps.includes(p));
    if (valid.length !== run.periods.length || !valid.length) run.periods = valid.length ? valid : ps.slice(-1);
  }
  if (store.locations !== null) {
    const ids = store.locations.map(l => l.id);
    if (!run.locationsInit) { run.locationIds = ids; run.locationsInit = true; }
    else { const keep = run.locationIds.filter(id => ids.includes(id)); if (keep.length !== run.locationIds.length) run.locationIds = keep; }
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
export function buildBundleRequest({datasetId, from, to, acts = [], scope = 'locations', locationIds = [], zones = [], inspection = '', formatIds = []}) {
  const r = {dataset_id: datasetId, period_from: from, period_to: to};
  if (acts.length) r.act_codes = [...acts];
  if (scope === 'locations') r.location_ids = [...locationIds]; else r.zones = [...zones];
  if (inspection) r.inspection = inspection;
  if (formatIds.length) r.format_ids = [...formatIds];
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

<script setup>
import {ref, computed, onMounted, watch} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api, asList} from '../api.js';
import {route, navigate} from '../router.js';
import {store, refreshDatasets, refreshLocations, locationName} from '../store.js';
import {ACTS, actLabel, INSPECTIONS, APPLICABILITY, BUNDLE_STATUS, periodLabel, sortPeriods, dateLabel} from '../constants.js';

const q = route.query;
const datasetId = ref(typeof q.dataset === 'string' ? q.dataset : '');
const from = ref(typeof q.period === 'string' ? q.period : '');
const to = ref(typeof q.period === 'string' ? q.period : '');
const acts = ref([]);
const scope = ref('locations');
const locationIds = ref([]);
const zones = ref([]);
const inspection = ref('');
const formatIds = ref(typeof q.format === 'string' && q.format ? [q.format] : []);
const bundles = ref([]);
const listLoading = ref(true);
const applic = ref(null);
const checking = ref(false);
const creating = ref(false);
const error = ref(null);

onMounted(async () => {
  const r = await Promise.allSettled([refreshDatasets(), refreshLocations(), api('/bundles')]);
  if (r[2].status === 'fulfilled') bundles.value = asList(r[2].value, 'bundles');
  const bad = r.find(x => x.status === 'rejected'); if (bad) error.value = bad.reason;
  listLoading.value = false;
  if (!datasetId.value && store.datasets?.length) datasetId.value = store.datasets[0].id;
  fixPeriods();
  if (!locationIds.value.length) locationIds.value = (store.locations || []).map(l => l.id);
});
const dataset = computed(() => (store.datasets || []).find(d => d.id === datasetId.value));
const periods = computed(() => sortPeriods(dataset.value?.periods));
function fixPeriods() {
  if (!periods.value.includes(from.value)) from.value = periods.value.at(-1) || '';
  if (!periods.value.includes(to.value) || to.value < from.value) to.value = from.value;
}
watch(datasetId, fixPeriods);
watch(from, () => { if (to.value < from.value) to.value = from.value; });
const allZones = computed(() => [...new Set((store.locations || []).map(l => l.zone).filter(Boolean))].sort());

const request = computed(() => {
  const r = {dataset_id: datasetId.value, period_from: from.value, period_to: to.value};
  if (acts.value.length) r.act_codes = acts.value;
  if (scope.value === 'locations') r.location_ids = locationIds.value; else r.zones = zones.value;
  if (inspection.value) r.inspection = inspection.value;
  if (formatIds.value.length) r.format_ids = formatIds.value;
  return r;
});
watch(request, () => { applic.value = null; }, {deep: true});
const invalid = computed(() => !datasetId.value ? 'Choose a dataset.' : !from.value || !to.value ? 'Choose the period range.' : to.value < from.value ? 'The end period is before the start.'
  : scope.value === 'locations' && !locationIds.value.length ? 'Choose at least one location.' : scope.value === 'zones' && !zones.value.length ? 'Choose at least one zone.' : '');

async function check() {
  if (invalid.value) return;
  checking.value = true; error.value = null;
  try { applic.value = asList(await api('/applicability', {method: 'POST', body: request.value}), 'items'); }
  catch (e) { error.value = e; }
  finally { checking.value = false; }
}
async function generate() {
  if (invalid.value) return;
  creating.value = true; error.value = null;
  try {
    const r = await api('/bundles', {method: 'POST', body: request.value});
    navigate('/app/bundles/' + encodeURIComponent(r.id));
  } catch (e) { error.value = e; }
  finally { creating.value = false; }
}
const applicGroups = computed(() => {
  const g = {applicable: [], format_not_supplied: [], insufficient_evidence: [], not_applicable: []};
  for (const a of applic.value || []) (g[a.state] ||= []).push(a);
  return Object.entries(g).filter(([, l]) => l.length);
});
const applicableCount = computed(() => (applic.value || []).filter(a => a.state === 'applicable').length);
const togglePreset = v => { inspection.value = inspection.value === v ? '' : v; };
const sortedBundles = computed(() => [...bundles.value].sort((a, b) => String(b.created_at || '').localeCompare(String(a.created_at || ''))));
</script>

<template>
  <div>
    <div class="r-page-head"><div><h1>Bundles</h1><p>Generate the registers for a set of locations and periods, ready for an inspection. Each output is filled from your data; missing facts are listed, never invented.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />

    <form class="r-card r-raised" aria-labelledby="r-bb-h" @submit.prevent="generate">
      <h2 id="r-bb-h">Build a bundle</h2>
      <div class="r-form-grid">
        <label class="r-field"><span>Dataset</span>
          <select v-model="datasetId"><option v-if="!store.datasets?.length" value="">No datasets yet</option><option v-for="d in store.datasets || []" :key="d.id" :value="d.id">{{ d.name }}{{ d.origin === 'sample' ? ' (synthetic demo)' : '' }}</option></select>
          <small v-if="dataset?.origin === 'sample'"><span class="r-demo-chip">Synthetic demo data</span></small></label>
        <label class="r-field"><span>Period from</span><select v-model="from"><option v-for="p in periods" :key="p" :value="p">{{ periodLabel(p) }}</option></select></label>
        <label class="r-field"><span>Period to</span><select v-model="to"><option v-for="p in periods" :key="p" :value="p" :disabled="p < from">{{ periodLabel(p) }}</option></select></label>
      </div>

      <fieldset class="r-section-sm">
        <legend class="r-label">Inspection preset <small class="r-muted">— optional; leave off for all formats</small></legend>
        <div class="r-checks" role="group" aria-label="Inspection presets">
          <button v-for="i in INSPECTIONS" :key="i.value" type="button" class="r-chip" :aria-pressed="inspection === i.value" @click="togglePreset(i.value)">{{ i.label }}</button>
        </div>
      </fieldset>

      <fieldset class="r-section-sm">
        <legend class="r-label">Acts <small class="r-muted">— none ticked means every Act</small></legend>
        <div class="r-checks">
          <label v-for="(label, code) in ACTS" :key="code" class="r-check"><input type="checkbox" :value="code" v-model="acts" /> {{ label }}</label>
        </div>
      </fieldset>

      <fieldset class="r-section-sm">
        <legend class="r-label">Scope</legend>
        <div class="r-checks r-scope">
          <label class="r-check"><input type="radio" value="locations" v-model="scope" name="scope" /> By location</label>
          <label class="r-check"><input type="radio" value="zones" v-model="scope" name="scope" :disabled="!allZones.length" /> By zone<span v-if="!allZones.length" class="r-xs r-muted"> (no zones set)</span></label>
        </div>
        <div v-if="scope === 'locations'" class="r-checks">
          <label v-for="l in store.locations || []" :key="l.id" class="r-check"><input type="checkbox" :value="l.id" v-model="locationIds" /> {{ l.name }} <span class="r-xs r-muted">{{ l.state }}</span></label>
        </div>
        <div v-else class="r-checks">
          <label v-for="z in allZones" :key="z" class="r-check"><input type="checkbox" :value="z" v-model="zones" /> {{ z }}</label>
        </div>
      </fieldset>

      <p v-if="formatIds.length" class="r-small">Limited to format: <code>{{ formatIds.join(', ') }}</code> <button type="button" class="r-link-btn" @click="formatIds = []">Remove</button></p>

      <div class="r-form-actions">
        <button type="button" class="r-btn" :disabled="!!invalid || checking" @click="check">{{ checking ? 'Checking…' : 'Check applicability' }}</button>
        <button type="submit" class="r-btn r-primary" :disabled="!!invalid || creating">{{ creating ? 'Starting…' : 'Generate bundle' }}</button>
        <span v-if="invalid" class="r-small r-muted">{{ invalid }}</span>
      </div>
    </form>

    <section v-if="applic" class="r-card r-flush r-section" aria-labelledby="r-app-h">
      <div class="r-card-head"><h2 id="r-app-h">Applicability</h2><span class="r-small"><strong>{{ applicableCount }}</strong> of {{ applic.length }} format × location × period combinations will be generated</span></div>
      <div v-for="[state, list] in applicGroups" :key="state" class="r-app-group">
        <h3 class="r-card-body"><span class="r-badge" :class="APPLICABILITY[state]?.cls">{{ APPLICABILITY[state]?.label || state }}</span> {{ list.length }}</h3>
        <div class="r-table-wrap" tabindex="0" role="region" :aria-label="(APPLICABILITY[state]?.label || state) + ' list'">
          <table class="r-table">
            <thead><tr><th scope="col">Format</th><th scope="col">Location</th><th scope="col">Period</th><th scope="col">Reason</th></tr></thead>
            <tbody><tr v-for="a in list" :key="a.format_id + a.location_id + a.period">
              <td><RLink v-if="a.format_id" :to="'/app/library/' + encodeURIComponent(a.format_id)">{{ a.format_id }}</RLink><span v-else>—</span></td>
              <td>{{ locationName(a.location_id) }}</td><td>{{ a.period }}</td><td class="r-small">{{ a.reason }}</td></tr></tbody>
          </table>
        </div>
      </div>
      <p v-if="!applic.length" class="r-empty">No formats matched this request.</p>
    </section>

    <section class="r-card r-flush r-section" aria-labelledby="r-bl-h">
      <div class="r-card-head"><h2 id="r-bl-h">Your bundles</h2><span class="r-badge">{{ bundles.length }}</span></div>
      <p v-if="listLoading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Bundles list">
        <table class="r-table">
          <thead><tr><th scope="col">Bundle</th><th scope="col">Periods</th><th scope="col">Scope</th><th scope="col">Status</th><th scope="col" class="r-num">Done / total</th><th scope="col">Created</th></tr></thead>
          <tbody>
            <tr v-for="b in sortedBundles" :key="b.id">
              <td><RLink :to="'/app/bundles/' + encodeURIComponent(b.id)"><strong>{{ b.id }}</strong></RLink></td>
              <td>{{ b.request?.period_from || '—' }}{{ b.request?.period_to && b.request.period_to !== b.request.period_from ? ' → ' + b.request.period_to : '' }}</td>
              <td class="r-small">{{ b.request?.inspection ? 'Inspection: ' + b.request.inspection : 'All formats' }}<template v-if="b.request?.act_codes?.length"> · {{ b.request.act_codes.map(actLabel).join(', ') }}</template></td>
              <td><span class="r-badge" :class="BUNDLE_STATUS[b.status]?.cls">{{ BUNDLE_STATUS[b.status]?.label || b.status }}</span></td>
              <td class="r-num">{{ b.done ?? '—' }} / {{ b.total ?? '—' }}</td>
              <td class="r-small">{{ dateLabel(b.created_at) }}</td>
            </tr>
            <tr v-if="!bundles.length"><td colspan="6" class="r-empty">No bundles yet. Build one above.</td></tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

<style>
.r-section-sm{margin-top:18px}
.r-section-sm legend{margin-bottom:8px}
.r-scope{margin-bottom:10px}
.r-app-group h3{margin:0;display:flex;gap:8px;align-items:center;font-size:var(--r-fs-base)}
</style>

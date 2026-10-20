<script setup>
// Records run · Forms: applicability and bundle generation (POST
// /applicability, POST /bundles). Dataset, period range and locations come
// from the shared run; presets, Acts, zones and format limits are kept there
// too so returning to this step keeps them.
import LocationPicker from './LocationPicker.vue'; // phase 2 A: paged, searchable
import {ref, computed, watch} from 'vue';
import RLink from './RLink.vue';
import ApiAlert from './ApiAlert.vue';
import CreditEstimate from './admin/CreditEstimate.vue'; // phase 2 E: CL-RUN-18 credit gate
import QuickBundles from './QuickBundles.vue'; // phase 2 Q
import {REGISTER_INSPECTIONS, NOT_REGISTER_INSPECTIONS, PERIOD_RULES, savePreset} from '../quickBundles.js'; // phase 2 Q (PG-18)
import {api, asList} from '../api.js';
import {navigate} from '../router.js';
import {P, can} from '../nav.js';
import {store, run, runDataset, runDatasetPeriods, runFrom, runTo, setRunDataset, setRunRange, refreshBundles, locationName, buildBundleRequest, formatLabel, loadFormatNames} from '../store.js';
loadFormatNames();
import {ACTS, APPLICABILITY, periodLabel} from '../constants.js';

// mode: 'documents' (RUN11), 'applicability' (RUN02, no generation), 'inspection' (REP02, preset required)
const props = defineProps({mode: {type: String, default: 'documents'}});
const applic = ref(null);
const checking = ref(false);
const creating = ref(false);
const error = ref(null);

const datasetModel = computed({get: () => run.datasetId, set: v => setRunDataset(v)});
const fromModel = computed({get: () => runFrom.value, set: v => setRunRange(v, runTo.value < v ? v : runTo.value)});
const toModel = computed({get: () => runTo.value, set: v => setRunRange(runFrom.value, v)});
const allZones = computed(() => (store.locationFacets?.zones || []).map(z => z.value).length ? store.locationFacets.zones.map(z => z.value) : [...new Set((store.locations || []).map(l => l.zone).filter(Boolean))].sort());

const request = computed(() => buildBundleRequest({datasetId: run.datasetId, from: runFrom.value, to: runTo.value, acts: run.acts,
  scope: run.scope, locationIds: run.locationIds, zones: run.zones, inspection: run.inspection, formatIds: run.formatIds}));
watch(request, () => { applic.value = null; }, {deep: true});
const invalid = computed(() => props.mode === 'inspection' && !run.inspection ? 'Choose the inspection this pack is for.' : !run.datasetId ? 'Choose a dataset.' : !runFrom.value || !runTo.value ? 'Choose the period range.'
  : run.scope === 'locations' && !run.locationIds.length ? 'Choose at least one location.' : run.scope === 'zones' && !run.zones.length ? 'Choose at least one zone.' : '');

async function check() {
  if (invalid.value) return;
  checking.value = true; error.value = null;
  try { applic.value = asList(await api('/applicability', {method: 'POST', body: request.value}), 'items'); }
  catch (e) { error.value = e; }
  finally { checking.value = false; }
}
async function generate() {
  if (invalid.value || props.mode === 'applicability') return;
  creating.value = true; error.value = null;
  try {
    const r = await api('/bundles', {method: 'POST', body: request.value});
    run.bundleId = r.id;
    refreshBundles().catch(() => {});
    navigate(P.processing(r.id));
  } catch (e) { error.value = e; }
  finally { creating.value = false; }
}
const applicGroups = computed(() => {
  const g = {applicable: [], format_not_supplied: [], insufficient_evidence: [], not_applicable: []};
  for (const a of applic.value || []) (g[a.state] ||= []).push(a);
  return Object.entries(g).filter(([, l]) => l.length);
});
const applicableCount = computed(() => (applic.value || []).filter(a => a.state === 'applicable').length);
const togglePreset = v => { run.inspection = run.inspection === v ? '' : v; };
// phase 2 Q: save this selection as a preset (rerun in one click, optional monthly schedule)
const save = ref({open: false, name: '', rule: 'last_closed_month', schedule: false, day: 3, msg: '', ok: false, busy: false});
async function saveSelection() {
  const r = request.value, s = save.value;
  s.busy = true; s.msg = '';
  try {
    const body = {name: s.name, base: 'custom', inspection: r.inspection || '', act_codes: r.act_codes || [], location_ids: r.location_ids || [], zones: r.zones || [], period_rule: s.rule};
    if (s.rule === 'fixed') { body.period_from = r.period_from; body.period_to = r.period_to; }
    if (s.schedule && s.rule !== 'fixed') body.schedule = {monthly: true, day: Number(s.day)};
    await savePreset(body);
    Object.assign(s, {open: false, ok: true, msg: `Saved as “${body.name}”. Run it from Quick bundles.`});
  } catch (e) { Object.assign(s, {ok: false, msg: e.message}); }
  finally { s.busy = false; }
}
</script>

<template>
  <div>
    <QuickBundles v-if="mode !== 'applicability'" class="r-card" /><!-- phase 2 Q -->
    <ApiAlert :error="error" @dismiss="error = null" />
    <form class="r-card r-raised" aria-labelledby="r-bb-h" @submit.prevent="generate">
      <h2 id="r-bb-h">{{ mode === 'applicability' ? 'Which registers apply?' : mode === 'inspection' ? 'Build an inspection pack' : 'Choose registers and formats' }}</h2>
      <p class="r-small r-muted">{{ mode === 'applicability' ? 'Applicability is decided per format, location and period from each location’s state and establishment type and the regime of each wage period. Insufficient evidence and missing formats are listed, not guessed.' : 'Each output is filled from your data; missing facts are listed, never invented.' }}</p>
      <div class="r-form-grid">
        <label class="r-field"><span>Dataset</span>
          <select v-model="datasetModel"><option v-if="!store.datasets?.length" value="">No datasets yet</option><option v-for="d in store.datasets || []" :key="d.id" :value="d.id">{{ d.name }}{{ d.origin === 'sample' ? ' (synthetic demo)' : '' }}</option></select>
          <small v-if="runDataset?.origin === 'sample'"><span class="r-demo-chip">Synthetic demo data</span></small></label>
        <label class="r-field"><span>Period from</span><select v-model="fromModel"><option v-for="p in runDatasetPeriods" :key="p" :value="p">{{ periodLabel(p) }}</option></select></label>
        <label class="r-field"><span>Period to</span><select v-model="toModel"><option v-for="p in runDatasetPeriods" :key="p" :value="p" :disabled="p < runFrom">{{ periodLabel(p) }}</option></select></label>
      </div>

      <fieldset class="r-section-sm">
        <legend class="r-label">Inspection preset <small class="r-muted">{{ mode === 'inspection' ? '— required: the authority this pack is prepared for' : '— optional; leave off for all formats' }}</small></legend>
        <div class="r-checks" role="group" aria-label="Inspection presets">
          <button v-for="i in REGISTER_INSPECTIONS" :key="i.value" type="button" class="r-chip" :aria-pressed="run.inspection === i.value" @click="togglePreset(i.value)">{{ i.label }}</button>
        </div>
        <p class="r-xs r-muted" data-test="no-register-presets">{{ Object.values(NOT_REGISTER_INSPECTIONS).join(' ') }} <RLink to="/records/workspace/returns/reminders">Returns</RLink></p>
      </fieldset>

      <fieldset class="r-section-sm">
        <legend class="r-label">Acts <small class="r-muted">— none ticked means every Act</small></legend>
        <div class="r-checks">
          <label v-for="(label, code) in ACTS" :key="code" class="r-check"><input type="checkbox" :value="code" v-model="run.acts" /> {{ label }}</label>
        </div>
      </fieldset>

      <fieldset class="r-section-sm">
        <legend class="r-label">Scope</legend>
        <div class="r-checks r-scope">
          <label class="r-check"><input type="radio" value="locations" v-model="run.scope" name="scope" /> By location</label>
          <label class="r-check"><input type="radio" value="zones" v-model="run.scope" name="scope" :disabled="!allZones.length" /> By zone<span v-if="!allZones.length" class="r-xs r-muted"> (no zones set)</span></label>
        </div>
        <LocationPicker v-if="run.scope === 'locations'" v-model="run.locationIds" multiple label="Locations" />
        <div v-else class="r-checks">
          <label v-for="z in allZones" :key="z" class="r-check"><input type="checkbox" :value="z" v-model="run.zones" /> {{ z }}</label>
        </div>
        <p v-if="run.scope === 'locations'" class="r-xs r-muted r-mt-sm">{{ run.locationIds.length }} of {{ store.locationsTotal || store.locations?.length || 0 }} locations, shared with the Context step. <RLink to="/records/workspace/locations">Manage locations</RLink></p>
      </fieldset>

      <p v-if="run.formatIds.length" class="r-small">Limited to format: <code>{{ run.formatIds.join(', ') }}</code> <button type="button" class="r-link-btn" @click="run.formatIds = []">Remove</button></p>

      <CreditEstimate v-if="mode !== 'applicability'" :request="request" :ready="!invalid" />
      <div class="r-form-actions">
        <button type="button" class="r-btn" :disabled="!!invalid || checking" @click="check">{{ checking ? 'Checking…' : 'Check applicability' }}</button>
        <button v-if="mode !== 'applicability'" type="submit" class="r-btn r-primary" :disabled="!!invalid || creating || !can('output.create')">{{ creating ? 'Starting…' : mode === 'inspection' ? 'Generate inspection pack' : 'Generate bundle' }}</button>
        <span v-if="invalid" class="r-small r-muted">{{ invalid }}</span>
        <button v-if="mode !== 'applicability' && can('output.create') && !invalid" type="button" class="r-link-btn r-small" :aria-expanded="save.open" @click="save.open = !save.open">Save as preset</button>
      </div>
      <div v-if="save.open" class="r-bb-save" role="group" aria-label="Save this selection as a preset">
        <label class="r-field"><span>Preset name</span><input v-model="save.name" maxlength="120" /></label>
        <label class="r-field"><span>Period when run</span><select v-model="save.rule"><option v-for="(label, k) in PERIOD_RULES" :key="k" :value="k">{{ k === 'fixed' ? 'These months only' : label }}</option></select></label>
        <label class="r-check"><input v-model="save.schedule" type="checkbox" :disabled="save.rule === 'fixed'" /> Generate every month after it closes, on day <input v-model="save.day" type="number" min="1" max="28" class="r-qb-day" aria-label="Day of the month" :disabled="!save.schedule" /></label>
        <button type="button" class="r-btn r-sm r-primary" :disabled="!save.name.trim() || save.busy" @click="saveSelection">Save preset</button>
      </div>
      <p v-if="save.msg" class="r-xs" :class="save.ok ? 'r-qb-ok' : 'r-qb-err'" role="status">{{ save.msg }}</p>
    </form>

    <section v-if="applic" class="r-card r-flush r-section" aria-labelledby="r-app-h">
      <div class="r-card-head"><h2 id="r-app-h">Applicability</h2><span class="r-small"><strong>{{ applicableCount }}</strong> of {{ applic.length }} format × location × period combinations will be generated</span></div>
      <div v-for="[state, list] in applicGroups" :key="state" class="r-app-group">
        <h3 class="r-card-body"><span class="r-badge" :class="APPLICABILITY[state]?.cls">{{ APPLICABILITY[state]?.label || state }}</span> {{ list.length }}</h3>
        <div class="r-table-wrap" tabindex="0" role="region" :aria-label="(APPLICABILITY[state]?.label || state) + ' list'">
          <table class="r-table">
            <thead><tr><th scope="col">Format</th><th scope="col">Location</th><th scope="col">Period</th><th scope="col">Reason</th></tr></thead>
            <tbody><tr v-for="a in list" :key="a.format_id + a.location_id + a.period">
              <td><template v-if="a.format_id"><RLink :to="'/records/workspace/library/' + encodeURIComponent(a.format_id)">{{ formatLabel(a.format_id) }}</RLink><br><span class="r-mono r-xs r-muted">{{ a.format_id }}</span></template><span v-else>—</span></td>
              <td>{{ locationName(a.location_id) }}</td><td>{{ a.period }}</td><td class="r-small">{{ a.reason }}</td></tr></tbody>
          </table>
        </div>
      </div>
      <p v-if="!applic.length" class="r-empty">No formats matched this request.</p>
    </section>
  </div>
</template>

<style>
.r-section-sm{margin-top:18px}
.r-bb-save{display:flex;flex-wrap:wrap;gap:8px 14px;align-items:flex-end;margin-top:10px;padding-top:10px;border-top:1px solid var(--r-rule)}
.r-section-sm legend{margin-bottom:8px}
.r-scope{margin-bottom:10px}
.r-mt-sm{margin-top:8px}
.r-app-group h3{margin:0;display:flex;gap:8px;align-items:center;font-size:var(--r-fs-base)}
</style>

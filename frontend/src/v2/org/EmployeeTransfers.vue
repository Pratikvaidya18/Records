<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// EMP-TR-01 Employee transfer history (BRD R07.14): an employee's dated site
// assignments, which registers of each site and month include them and the
// dates those registers print, and a dated correction that saves a new
// dataset version (the uploaded data is never changed).
import {ref, reactive, computed, watch, onMounted} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import LocationPicker from '../components/LocationPicker.vue';
import {api} from '../api.js';
import {route, setQuery} from '../router.js';
import {can} from '../nav.js';
import {store, refreshDatasets, byNewest} from '../store.js';
import {periodLabel, dateLabel} from '../constants.js';
import {errorList} from './ui.js';

const datasetId = ref(route.query.dataset || ''), code = ref(route.query.employee || '');
const list = ref([]), h = ref(null), error = ref(null), errs = ref([]), saved = ref(''), busy = ref(false), editing = ref(false);
const draft = reactive({rows: [], reason: ''});
const datasets = computed(() => byNewest(store.datasets || []));

async function loadList() {
  list.value = []; h.value = null;
  if (!datasetId.value) return;
  try { list.value = (await api(`/datasets/${encodeURIComponent(datasetId.value)}/transfers`)).items || []; } catch (e) { error.value = e; }
}
async function open(c) {
  code.value = c; editing.value = false; errs.value = []; saved.value = '';
  setQuery({dataset: datasetId.value, employee: c});
  if (!c) { h.value = null; return; }
  try { h.value = await api(`/datasets/${encodeURIComponent(datasetId.value)}/employees/${encodeURIComponent(c)}/transfers`); }
  catch (e) { error.value = e; h.value = null; }
}
onMounted(async () => {
  try { await refreshDatasets(); } catch (e) { error.value = e; }
  if (!datasetId.value) datasetId.value = datasets.value[0]?.id || '';
  await loadList();
  if (code.value) open(code.value);
});
let keepOpen = false; // a saved correction switches to the new version without closing the employee
watch(datasetId, async () => { if (keepOpen) { keepOpen = false; return; } await loadList(); open(''); });

function startEdit() {
  draft.rows = h.value.assignments.map(a => ({location_id: a.location_id, from: a.from || '', to: a.to || '', reason: a.reason || ''}));
  if (!draft.rows.length) draft.rows = [{location_id: h.value.employee.location_id, from: h.value.employee.doj || '', to: '', reason: ''}];
  draft.reason = ''; errs.value = []; editing.value = true;
}
function addRow() { draft.rows.push({location_id: '', from: '', to: '', reason: 'Transfer'}); }
async function save() {
  errs.value = []; busy.value = true;
  try {
    const r = await api(`/datasets/${encodeURIComponent(datasetId.value)}/employees/${encodeURIComponent(code.value)}/transfers`, {method: 'POST', body: {assignments: draft.rows, reason: draft.reason}});
    await refreshDatasets().catch(() => {});
    keepOpen = true; datasetId.value = r.dataset.id; await loadList();
    h.value = r; editing.value = false; setQuery({dataset: r.dataset.id, employee: code.value});
    saved.value = 'Saved as a new dataset version. Registers prepared from it follow the corrected dates; the uploaded data is unchanged.';
  } catch (e) { errs.value = errorList(e); }
  finally { busy.value = false; }
}
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Sources</p><h1>Employee transfers</h1>
      <p>Each employee's dated site assignments, from the Transfers sheet of your workbook, and the registers of each site and month that include them.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <div class="r-row r-section-sm">
      <label class="r-field o-grow"><span>Dataset</span><select v-model="datasetId" data-test="tr-dataset"><option v-for="d in datasets" :key="d.id" :value="d.id">{{ d.name }}</option></select></label>
    </div>
    <div class="o-two">
      <section class="r-card r-flush" aria-labelledby="tr-list">
        <div class="r-card-head"><h2 id="tr-list">Transferred employees</h2></div>
        <p v-if="!list.length" class="r-empty">No transfers in this dataset. Add a Transfers sheet (employee code, site, effective date) to the input workbook.</p>
        <ul v-else class="o-list" data-test="tr-employees">
          <li v-for="x in list" :key="x.code"><button type="button" class="r-link-btn" :aria-current="x.code === code ? 'true' : null" @click="open(x.code)"><strong>{{ x.name }}</strong></button>
            <span class="o-sub"><span class="r-mono">{{ x.code }}</span> · {{ x.transfers }} transfer{{ x.transfers === 1 ? '' : 's' }} · now at {{ x.current_site }}</span></li>
        </ul>
      </section>
      <section v-if="h" class="r-card" aria-labelledby="tr-h" data-test="tr-detail">
        <h2 id="tr-h">{{ h.employee.name }} <span class="r-xs r-muted r-mono">{{ h.employee.code }}</span></h2>
        <p v-if="h.dataset.parent_id" class="r-xs r-muted">Corrected version: {{ h.dataset.provenance }}</p>
        <p v-if="saved" class="r-alert r-ok" role="status">{{ saved }}</p>
        <h3 class="r-label">Site assignments</h3>
        <div class="r-table-wrap"><table class="r-table" data-test="tr-assignments">
          <thead><tr><th scope="col">Site</th><th scope="col">From</th><th scope="col">To</th><th scope="col">Reason</th></tr></thead>
          <tbody><tr v-for="(a, i) in h.assignments" :key="i"><td>{{ a.location_name }}</td><td>{{ a.from ? dateLabel(a.from) : 'joining' }}</td><td>{{ a.to ? dateLabel(a.to) : 'now' }}</td><td class="r-small">{{ a.reason || '—' }}</td></tr></tbody>
        </table></div>
        <h3 class="r-label r-section">Registers that include this employee</h3>
        <p class="r-xs r-muted">Which dates a register prints is a property of its layout (register builder, page setup): site-based registers print the dates of deployment at the site, the others the dates of joining and leaving the establishment.</p>
        <div class="r-table-wrap"><table class="r-table" data-test="tr-registers">
          <thead><tr><th scope="col">Month</th><th scope="col">Site</th><th scope="col">Wage, attendance and event registers</th><th scope="col">Registers of employment (dates printed)</th></tr></thead>
          <tbody><template v-for="p in h.periods" :key="p.period"><tr v-for="(s, i) in p.sites" :key="s.location_id">
            <td v-if="i === 0" :rowspan="p.sites.length">{{ periodLabel(p.period) }}</td><td>{{ s.location_name }}</td>
            <td>{{ s.wages ? 'Yes' : 'No (no wage row here)' }}</td>
            <td><template v-if="s.employment_register">Yes<span class="o-sub">Site registers (CLRA, ISMW, BOCW): joined {{ s.register_doj ? dateLabel(s.register_doj) : '—' }}<template v-if="s.register_dol"> · left {{ dateLabel(s.register_dol) }}</template></span>
              <span class="o-sub">Establishment registers: joined {{ s.company_doj ? dateLabel(s.company_doj) : '—' }}<template v-if="s.company_dol"> · left {{ dateLabel(s.company_dol) }}</template></span></template><template v-else>No</template></td></tr></template></tbody>
        </table></div>
        <div v-if="can('source.write') && !editing" class="r-row r-section-sm"><button type="button" class="r-btn" data-test="tr-correct" @click="startEdit">Correct the dates</button></div>
        <form v-if="editing" class="r-section r-stack" novalidate aria-label="Correct transfers" @submit.prevent="save">
          <div v-if="errs.length" class="r-alert r-err" role="alert"><ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div>
          <fieldset v-for="(r, i) in draft.rows" :key="i" class="r-soft o-tr-row"><legend class="r-label">Stay {{ i + 1 }}</legend>
            <div class="r-field"><span>Site</span><LocationPicker v-model="r.location_id" :label="'Site of stay ' + (i + 1)" /></div>
            <label class="r-field"><span>From</span><input v-model="r.from" type="date" :data-test="'tr-from-' + i" /></label>
            <label class="r-field"><span>To <small>blank: still there</small></span><input v-model="r.to" type="date" :data-test="'tr-to-' + i" /></label>
            <button v-if="draft.rows.length > 1" type="button" class="r-link-btn r-xs" @click="draft.rows.splice(i, 1)">Remove this stay</button>
          </fieldset>
          <button type="button" class="r-btn r-sm" @click="addRow">Add a transfer</button>
          <label class="r-field"><span>Reason for the correction</span><input v-model="draft.reason" maxlength="300" placeholder="e.g. Transfer order dated 20 Aug" data-test="tr-reason" /></label>
          <div class="r-row"><button type="submit" class="r-btn r-primary" :disabled="busy" data-test="tr-save">{{ busy ? 'Saving…' : 'Save as a new dataset version' }}</button><button type="button" class="r-btn r-ghost" @click="editing = false">Cancel</button></div>
        </form>
      </section>
    </div>
  </div>
</template>

<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// RUN07 Facts and component classification, with the owner's middle-layer
// viewers (CL-RUN-08..11 employee, earnings, attendance/leave, accident)
// and derive state/location (CL-RUN-12). Values are shown exactly as
// stored; a blank is "not supplied", never zero. The classification table
// records the organisation's own decision per earning component under the
// Code on Wages s.2(y) and the owner's Component_Mapping_Master fields;
// nothing is inferred from a component's name.
import {ref, computed, watch, onMounted} from 'vue';
import AiClassifyHint from './AiClassifyHint.vue'; // workstream AI: allowance classification suggestions (D-026)
import ApiAlert from '../ApiAlert.vue';
import './review.css';
import {api, downloadFile} from '../../api.js';
import {can} from '../../nav.js';
import {route, setQuery} from '../../router.js';
import {run, runDataset, runDatasetPeriods} from '../../store.js';
import {periodLabel, dateLabel, money} from '../../constants.js';
import {q, CLASS_LABEL} from '../../review.js';
import BulkUploadCard from '../BulkUploadCard.vue'; // workstream U: bulk upload

const TABS = [
  {id: 'employee', label: 'Employee'}, {id: 'earnings', label: 'Earnings'}, {id: 'attleave', label: 'Attendance / leave'},
  {id: 'accident', label: 'Accident'}, {id: 'classification', label: 'Component classification'}, {id: 'locations', label: 'Derive state / location'},
];
const props = defineProps({initialTab: {type: String, default: ''}});
const tab = ref(TABS.some(t => t.id === route.query.tab) ? route.query.tab : props.initialTab || 'earnings');
const period = ref(route.query.period || '');
const missingOnly = ref(false);
const data = ref(null);
const error = ref(null);
const loading = ref(false);
const exportBusy = ref(false);

async function load() {
  if (!run.datasetId) { data.value = null; return; }
  loading.value = true; error.value = null;
  try {
    const base = {dataset_id: run.datasetId, period: period.value};
    if (tab.value === 'classification') data.value = await api('/facts/classification' + q(base));
    else if (tab.value === 'locations') data.value = await api('/facts/locations' + q({dataset_id: run.datasetId}));
    else data.value = await api(`/facts/views/${tab.value}` + q({...base, missing_required: missingOnly.value ? '1' : ''}));
  } catch (e) { error.value = e; data.value = null; }
  finally { loading.value = false; }
}
onMounted(load);
watch([tab, period, missingOnly, () => run.datasetId], () => { setQuery({tab: tab.value, period: period.value}); load(); });

async function exportXlsx() {
  exportBusy.value = true; error.value = null;
  try { await downloadFile(`/facts/views/${tab.value}/export.xlsx` + q({dataset_id: run.datasetId, period: period.value}), `records-${tab.value}.xlsx`); }
  catch (e) { error.value = e; } finally { exportBusy.value = false; }
}
const isView = computed(() => ['employee', 'earnings', 'attleave', 'accident'].includes(tab.value));
const cols = computed(() => data.value?.columns || []);
const lineageOpen = ref(-1);

// ---- classification editor ----
const editing = ref('');
const edit = ref({});
const saveError = ref(null);
const saving = ref(false);
const MASTER = ['is_regular', 'pf_includible', 'esi_includible', 'mw_includible', 'bonus_related', 'leave_encashment', 'ot_related'];
const YN = new Set(['is_regular', 'bonus_related', 'leave_encashment', 'ot_related']);
function startEdit(row, deduction) {
  editing.value = row.key;
  const m = row.master || {};
  edit.value = {deduction, class: row.decision?.class || '', clause: row.decision?.clause || '', note: '',
    salary_head: m.salary_head || row.label, head_type: m.head_type || (deduction ? 'Deduction' : 'Earning'), ...Object.fromEntries(MASTER.map(k => [k, m[k] || '']))};
}
// workstream AI: a reviewed suggestion fills the form; saving it is the decision.
const aiName = ref('');
function applyAI(x) {
  if (!edit.value.deduction && !data.value?.components?.find(c => c.key === editing.value)?.fixed) { edit.value.class = x.class; edit.value.clause = x.clause; }
  edit.value.pf_includible = x.pf_includible; edit.value.esi_includible = x.esi_includible;
  if (!edit.value.note.trim()) edit.value.note = x.note;
  aiName.value = x.name;
}
async function learnName(key) {
  const n = aiName.value.trim();
  aiName.value = '';
  if (!n || !can('mapping.write') || n.toLowerCase() === (edit.value.salary_head || '').toLowerCase()) return;
  try { await api('/mapping/synonyms', {method: 'POST', body: {label: n, target: 'earn_' + key}}); } catch { /* already known or ambiguous: nothing to learn */ }
}
async function saveEdit(key) {
  saving.value = true; saveError.value = null;
  try {
    const body = {note: edit.value.note.trim(), salary_head: edit.value.salary_head, head_type: edit.value.head_type, ...Object.fromEntries(MASTER.map(k => [k, edit.value[k]]))};
    if (!edit.value.deduction && edit.value.class) { body.class = edit.value.class; if (edit.value.class === 'excluded') body.clause = edit.value.clause; }
    await api('/facts/classification/' + encodeURIComponent(key), {method: 'PUT', body});
    await learnName(key);
    editing.value = '';
    await load();
  } catch (e) { saveError.value = e; } finally { saving.value = false; }
}
async function clearDecision(key) {
  if (!window.confirm('Remove this decision? The component goes back to "not classified" and the engine default applies.')) return;
  try { await api('/facts/classification/' + encodeURIComponent(key), {method: 'DELETE'}); await load(); } catch (e) { error.value = e; }
}
const enums = computed(() => data.value?.component_master?.enums || {head_type: [], includible: [], yn: ['Y', 'N']});
</script>

<template>
  <div class="r-stack" data-test="facts-step">
    <div class="rv-tabs" role="tablist" aria-label="Facts views">
      <button v-for="t in TABS" :key="t.id" type="button" role="tab" :aria-selected="tab === t.id" :data-tab="t.id" @click="tab = t.id">{{ t.label }}</button>
    </div>
    <div class="rv-filters">
      <span class="r-small">Dataset <strong>{{ runDataset?.name || 'none chosen' }}</strong><span v-if="runDataset?.provenance" class="r-xs r-muted"> · {{ runDataset.provenance }}</span></span>
      <label v-if="tab !== 'locations'" class="r-field"><span class="r-label">Wage period</span>
        <select v-model="period"><option value="">All periods</option><option v-for="p in runDatasetPeriods" :key="p" :value="p">{{ periodLabel(p) }}</option></select></label>
      <label v-if="isView" class="r-check r-small"><input type="checkbox" v-model="missingOnly" /> Show missing required only</label>
      <button v-if="isView" type="button" class="r-btn r-sm" :disabled="exportBusy || !run.datasetId" @click="exportXlsx">{{ exportBusy ? 'Exporting…' : 'Export standardised Excel' }}</button>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="!run.datasetId" class="r-card r-empty"><strong>No dataset chosen</strong>Choose one in Sources.</p>
    <p v-else-if="loading && !data" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading facts…</p>

    <!-- middle-layer views -->
    <template v-if="data && isView">
      <div class="rv-tiles">
        <div class="rv-tile"><strong>{{ data.tiles.rows }}</strong><span>{{ tab === 'employee' ? 'employees' : tab === 'accident' ? 'accidents' : 'employee-months' }}</span></div>
        <div class="rv-tile"><strong>{{ data.tiles.employees }}</strong><span>employees</span></div>
        <div class="rv-tile"><strong>{{ data.tiles.rows_missing_required }}</strong><span>rows missing a required value</span></div>
        <div class="rv-tile"><strong>{{ data.tiles.required_columns }}</strong><span>required columns</span></div>
      </div>
      <p class="r-xs r-muted">{{ data.note }}</p>
      <section class="r-card r-flush">
        <p v-if="!data.rows.length" class="r-card-body r-empty"><strong>{{ missingOnly ? 'No row misses a required value' : 'No rows' }}</strong>{{ tab === 'accident' ? 'The dataset records no accidents for this scope.' : '' }}</p>
        <div v-else class="r-table-wrap rv-scroll" tabindex="0" role="region" :aria-label="tab + ' facts'">
          <table class="r-table" :data-test="'facts-' + tab">
            <thead><tr><th v-for="c in cols" :key="c.id" scope="col" :title="c.owner_fields?.length ? 'Owner field: ' + c.owner_fields.join(', ') : ''">{{ c.id }}<span v-if="c.required" aria-label="required"> *</span></th><th scope="col">Lineage</th></tr></thead>
            <tbody>
              <tr v-for="(r, i) in data.rows" :key="i">
                <td v-for="c in cols" :key="c.id" :class="{'rv-miss': c.required && !r.values[c.id]}"><span v-if="r.values[c.id]">{{ r.values[c.id] }}</span><span v-else class="rv-blank">—</span></td>
                <td><button type="button" class="r-link-btn r-xs" :aria-expanded="lineageOpen === i" @click="lineageOpen = lineageOpen === i ? -1 : i">View lineage</button><div v-if="lineageOpen === i" class="r-xs r-muted">{{ r.lineage }}</div></td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-if="data.truncated" class="r-card-body r-xs r-muted">The first 500 rows are shown; the export has every row.</p>
      </section>
    </template>

    <!-- classification -->
    <template v-if="data && tab === 'classification'">
      <p class="r-alert r-warn r-small"><span class="r-alert-icon" aria-hidden="true">!</span><span>{{ data.note }}</span></p>
      <ApiAlert :error="saveError" @dismiss="saveError = null" />
      <section class="r-card r-flush" aria-labelledby="cl-e-h">
        <div class="r-card-head"><h2 id="cl-e-h">Earnings components</h2><span class="r-xs r-muted">Component master columns: owner supplied, unverified</span></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Earnings classification">
          <table class="r-table" data-test="classification-table">
            <thead><tr><th scope="col">Component</th><th scope="col" class="r-num">Paid in records</th><th scope="col">s.2(y) decision</th><th scope="col">Without a decision</th><th scope="col">PF / ESI / MW</th><th scope="col"></th></tr></thead>
            <tbody>
              <template v-for="c in data.components" :key="c.key">
                <tr :data-key="c.key">
                  <td><strong>{{ c.label }}</strong><br><span class="r-mono r-xs">{{ c.key }}</span></td>
                  <td class="r-num">{{ c.records ? c.records + ' · ' + money(c.total) : '—' }}</td>
                  <td><span v-if="c.decision?.class" class="r-badge r-ok">{{ CLASS_LABEL[c.decision.class] }}<template v-if="c.decision.clause"> ({{ c.decision.clause }})</template></span><span v-else class="r-badge r-outline">Not classified</span>
                    <div v-if="c.decision" class="r-xs r-muted">{{ c.decision.note }} — {{ c.decision.decided_by_name }}, {{ dateLabel(c.decision.decided_at) }}</div></td>
                  <td class="r-xs">{{ c.default_treatment }}</td>
                  <td class="r-xs">{{ c.master?.pf_includible || '—' }} / {{ c.master?.esi_includible || '—' }} / {{ c.master?.mw_includible || '—' }}</td>
                  <td><button v-if="can('fact.write')" type="button" class="r-btn r-sm" @click="startEdit(c, false)">{{ c.decision ? 'Change' : 'Decide' }}</button>
                    <button v-if="can('fact.write') && c.decision" type="button" class="r-link-btn r-xs" @click="clearDecision(c.key)">Clear</button></td>
                </tr>
                <tr v-if="editing === c.key"><td colspan="6">
                  <AiClassifyHint v-if="!c.fixed" :component-key="c.key" :name="edit.salary_head || c.label" :dataset-id="run.datasetId || ''" @apply="applyAI" /><!-- workstream AI -->
                  <form class="r-stack r-soft-card" @submit.prevent="saveEdit(c.key)" :aria-label="'Decision for ' + c.label">
                    <div class="rv-form-row">
                      <label class="r-field"><span class="r-label">s.2(y) treatment</span>
                        <select v-model="edit.class" :disabled="c.fixed"><option value="">Not classified (engine default applies)</option><option value="wages">Wages</option><option value="excluded">Excluded allowance</option><option value="not_wages">Not wages</option></select>
                        <small v-if="c.fixed">Basic pay and DA are wages by definition.</small></label>
                      <label v-if="edit.class === 'excluded'" class="r-field"><span class="r-label">Clause</span>
                        <select v-model="edit.clause" required><option value="" disabled>Choose</option><option v-for="x in data.clauses" :key="x.clause" :value="x.clause">({{ x.clause }}) {{ x.text.slice(0, 70) }}{{ x.counts_towards_50pct ? '' : ' — outside the 50% rule' }}</option></select></label>
                    </div>
                    <div class="rv-form-row">
                      <label class="r-field"><span class="r-label">salary_head</span><input v-model="edit.salary_head" maxlength="120" /></label>
                      <label v-for="k in MASTER" :key="k" class="r-field"><span class="r-label">{{ k }}</span>
                        <select v-model="edit[k]"><option value="">—</option><option v-for="o in (YN.has(k) ? enums.yn : enums.includible)" :key="o" :value="o">{{ o }}</option></select></label>
                    </div>
                    <label class="r-field"><span class="r-label">Why (policy or evidence, required)</span><textarea v-model="edit.note" rows="2" maxlength="1000" required></textarea></label>
                    <div class="r-row"><button type="submit" class="r-btn r-primary" :disabled="saving || !edit.note.trim()">Save decision</button><button type="button" class="r-btn r-ghost" @click="editing = ''">Cancel</button></div>
                  </form>
                </td></tr>
              </template>
            </tbody>
          </table>
        </div>
      </section>
      <section class="r-card r-flush" aria-labelledby="cl-d-h">
        <div class="r-card-head"><h2 id="cl-d-h">Deductions</h2><span class="r-xs r-muted">No s.2(y) treatment; component master fields only</span></div>
        <ul class="r-actions-list">
          <li v-for="d in data.deductions" :key="d.key"><span><strong>{{ d.label }}</strong> <span class="r-mono r-xs">{{ d.key }}</span><br><span class="r-xs r-muted">{{ d.master ? `${d.master.head_type || '—'} · PF ${d.master.pf_includible || '—'} · ESI ${d.master.esi_includible || '—'} · ${d.note}` : 'No component master entry' }}</span></span>
            <button v-if="can('fact.write')" type="button" class="r-btn r-sm" @click="startEdit(d, true)">Edit</button>
            <form v-if="editing === d.key" class="r-stack r-soft-card" style="flex-basis:100%" @submit.prevent="saveEdit(d.key)">
              <div class="rv-form-row"><label class="r-field"><span class="r-label">head_type</span><select v-model="edit.head_type"><option>Deduction</option><option>Statutory</option></select></label>
                <label v-for="k in MASTER" :key="k" class="r-field"><span class="r-label">{{ k }}</span><select v-model="edit[k]"><option value="">—</option><option v-for="o in (YN.has(k) ? enums.yn : enums.includible)" :key="o" :value="o">{{ o }}</option></select></label></div>
              <label class="r-field"><span class="r-label">Why (required)</span><input v-model="edit.note" maxlength="1000" /></label>
              <div class="r-row"><button type="submit" class="r-btn r-primary" :disabled="saving || !edit.note.trim()">Save</button><button type="button" class="r-btn r-ghost" @click="editing = ''">Cancel</button></div>
            </form>
          </li>
        </ul>
      </section>
    </template>

    <!-- derive state / location -->
    <template v-if="data && tab === 'locations'">
      <p v-if="data.run_blocked" class="r-alert r-err r-small" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><span>Run blocked: {{ data.blocked }} location(s) have no catalogue state. {{ data.hard_rule }}</span></p>
      <p v-else class="r-alert r-ok r-small"><span class="r-alert-icon" aria-hidden="true">✓</span><span>Every location has a state; state formats can be chosen.</span></p>
      <section class="r-card r-flush">
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Derived locations">
          <table class="r-table" data-test="derive-locations">
            <thead><tr><th scope="col">company_code</th><th scope="col">loc_code</th><th scope="col">Location</th><th scope="col">state</th><th scope="col">city</th><th scope="col">zone</th><th scope="col">source</th><th scope="col">remarks</th></tr></thead>
            <tbody><tr v-for="l in data.locations" :key="l.loc_code" :class="{'rv-miss': l.status === 'blocked'}">
              <td class="r-xs">{{ l.company_code }}</td><td class="r-mono r-xs">{{ l.loc_code }}</td><td>{{ l.location_name }}</td><td>{{ l.state || '—' }}</td><td>{{ l.city || '—' }}</td><td>{{ l.zone || '—' }}</td><td>{{ l.source }}</td><td class="r-xs">{{ l.remarks }}</td></tr></tbody>
          </table>
        </div>
        <p class="r-xs r-muted r-card-body">{{ data.source_note }}</p>
      </section>
    </template>
    <BulkUploadCard kind="classification" />
  </div>
</template>

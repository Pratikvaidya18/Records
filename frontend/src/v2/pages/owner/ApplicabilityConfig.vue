<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-RUN-03 Applicability config for a run: every in-scope row with the
// Config_Applicability columns; include or exclude each, then finalise.
import {ref, reactive, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import HDrawer from '../../components/owner/HDrawer.vue';
import HPill from '../../components/owner/HPill.vue';
import ScopeDataReq from './ScopeDataReq.vue';
import {api, HP, SCOPE_STATUS, uploadEvidence, ALLOWED_EVIDENCE} from '../../ownerH.js';
import {can, P} from '../../nav.js';
import {navigate} from '../../router.js';
import {store, refreshDatasets} from '../../store.js';

const COLS = [['register_key', 'register_key'], ['state_scope', 'state_scope'], ['applicable_act', 'applicable_act'], ['register_name', 'register_name'], ['form_id', 'form_id'],
  ['appropriate_government', 'appropriate_government'], ['establishment_type_inferred', 'establishment_type_inferred'], ['scenario_type_inferred', 'scenario_type_inferred'],
  ['frequency', 'frequency'], ['format_type', 'format_type'], ['maintained_by', 'maintained_by'], ['sla_days', 'sla_days'], ['retention_period', 'retention_period'],
  ['labour_code_ready', 'labour_code_ready'], ['auto_generation_pro', 'auto_generation_pro'], ['template_status', 'template_status'], ['template_file', 'template_file'],
  ['data_domains_required', 'data_domains_required'], ['remarks', 'remarks'], ['effective_from', 'effective_from'], ['effective_to', 'effective_to']];
const shownCols = reactive(new Set(['register_name', 'form_id', 'applicable_act', 'frequency', 'template_status', 'auto_generation_pro', 'data_domains_required']));
const data = ref(null), error = ref(null), loading = ref(true), result = ref(null), busy = ref(false), drawer = ref(null), datasetPeriod = ref('');
const f = reactive({location: '', scope: '', template: '', frequency: '', act: '', domain: '', auto: ''});
const decisions = reactive({}); // item_id → {include: bool, reason, notes, evidence_id}
const ex = reactive({reason: '', notes: '', file: null});
async function load() {
  loading.value = true;
  try { data.value = await api('/scope/applicability'); if (store.datasets === null) await refreshDatasets().catch(() => {}); }
  catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(load);
const rows = computed(() => (data.value?.rows || []).filter(r => !r.override));
const opt = k => [...new Set(rows.value.map(r => r[k]).filter(Boolean))].sort();
const shown = computed(() => rows.value.filter(r => (!f.location || r.location_id === f.location) && (!f.scope || (f.scope === 'State' ? !['Common', 'Central'].includes(r.state_scope) : r.state_scope === f.scope))
  && (!f.template || r.template_status === f.template) && (!f.frequency || r.frequency === f.frequency) && (!f.act || r.act_code === f.act)
  && (!f.domain || (r.data_domains_required || []).includes(f.domain)) && (!f.auto || r.auto_generation_pro === f.auto)));
const included = r => decisions[r.item_id] ? decisions[r.item_id].include : r.status === 'applicable';
const unresolved = computed(() => rows.value.filter(r => r.status !== 'applicable' && !decisions[r.item_id]));
const locs = computed(() => [...new Map(rows.value.map(r => [r.location_id, r.location_name])).entries()]);
function toggle(r) { if (included(r)) drawer.value = {kind: 'exclude', row: r}; else decisions[r.item_id] = {include: true}; }
async function confirmExclude() {
  try {
    let evidence_id = '';
    if (ex.file) evidence_id = (await uploadEvidence({file: ex.file, subjectType: 'override', subjectId: drawer.value.row.item_id, evidenceType: 'scan_copy'})).id;
    decisions[drawer.value.row.item_id] = {include: false, reason: ex.reason, notes: ex.notes, evidence_id};
    Object.assign(ex, {reason: '', notes: '', file: null}); drawer.value = null;
  } catch (e) { error.value = e; }
}
const exMissing = computed(() => !ex.reason ? 'Choose a reason.' : !ex.notes.trim() ? 'Notes are required.' : ex.reason === 'exempt' && !ex.file ? 'Attachment required for Exempt.' : '');
async function finalize() {
  busy.value = true; error.value = null;
  const include = [], exclude = [];
  for (const [id, d] of Object.entries(decisions)) { if (d.include) include.push(id); else exclude.push({item_id: id, reason: d.reason, notes: d.notes, evidence_id: d.evidence_id}); }
  try { result.value = await api('/scope/applicability', {method: 'POST', body: {scope_version_id: data.value.version.id, location_ids: f.location ? [f.location] : [], include, exclude}}); }
  catch (e) { error.value = e; } finally { busy.value = false; }
}
const ds = computed(() => (store.datasets || []).slice(-1)[0]);
async function generate() {
  busy.value = true;
  try {
    const b = await api('/bundles', {method: 'POST', body: {dataset_id: ds.value.id, period_from: datasetPeriod.value, period_to: datasetPeriod.value, location_ids: result.value.location_ids, format_ids: result.value.format_ids}});
    navigate(P.bundle(b.id));
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
const cell = v => Array.isArray(v) ? v.join(', ') : (v === '' || v === undefined || v === null ? '—' : v);
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Prepare · Run</p><h1>Applicability config</h1><p>Every in-scope row for this run with the Config_Applicability columns. Include or exclude rows, then finalise the register list.</p></div>
      <RLink :to="HP.matrix" class="r-btn">Scope matrix</RLink></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <div v-else-if="!data?.version" class="r-card r-empty"><strong>No scope generated yet</strong>Generate it in the <RLink :to="HP.build">Scope builder</RLink>.</div>
    <template v-else>
      <form class="r-card h-toolbar" role="search" aria-label="Filter applicability" @submit.prevent>
        <label class="r-field"><span>Location</span><select v-model="f.location" aria-label="Location"><option value="">All locations</option><option v-for="[id, n] in locs" :key="id" :value="id">{{ n }}</option></select></label>
        <label class="r-field"><span>State scope</span><select v-model="f.scope" aria-label="State scope"><option value="">Any</option><option>Common</option><option>Central</option><option>State</option></select></label>
        <label class="r-field"><span>Template status</span><select v-model="f.template" aria-label="Template status"><option value="">Any</option><option>HIGH</option><option>NOT_FOUND</option></select></label>
        <label class="r-field"><span>Frequency</span><select v-model="f.frequency" aria-label="Frequency"><option value="">Any</option><option v-for="x in opt('frequency')" :key="x">{{ x }}</option></select></label>
        <label class="r-field"><span>Act</span><select v-model="f.act" aria-label="Act"><option value="">Any</option><option v-for="x in opt('act_code')" :key="x">{{ x }}</option></select></label>
        <label class="r-field"><span>Domain required</span><select v-model="f.domain" aria-label="Domain required"><option value="">Any</option><option>Employee</option><option>Earnings</option><option>AttLeave</option><option>Accident</option></select></label>
        <label class="r-field"><span>Auto-gen Pro</span><select v-model="f.auto" aria-label="Auto-gen Pro"><option value="">Any</option><option>Y</option><option>N</option></select></label>
      </form>
      <details class="r-card r-section"><summary>Columns ({{ shownCols.size }} of {{ COLS.length }} shown)</summary>
        <div class="r-checks"><label v-for="[k, l] in COLS" :key="k" class="r-check r-small"><input type="checkbox" :checked="shownCols.has(k)" @change="shownCols.has(k) ? shownCols.delete(k) : shownCols.add(k)" /> {{ l }}</label></div></details>
      <p class="r-small">{{ shown.length }} rows · <strong>{{ unresolved.length }}</strong> need a decision</p>
      <div class="r-card r-flush r-table-wrap" tabindex="0" role="region" aria-label="Applicability rows">
        <table class="r-table"><thead><tr><th scope="col">Include</th><th scope="col">Location</th><th v-for="[k, l] in COLS.filter(c => shownCols.has(c[0]))" :key="k" scope="col">{{ l }}</th><th scope="col">Status</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
          <tbody><tr v-for="r in shown" :key="r.item_id">
            <td><label class="r-check"><input type="checkbox" :checked="included(r)" :disabled="!can('scope.request')" :aria-label="'Include ' + r.register_name + ' at ' + r.location_name" @change="toggle(r)" /><span v-if="decisions[r.item_id] && !decisions[r.item_id].include" class="r-xs">excluded</span></label></td>
            <td class="r-small">{{ r.location_name }}</td>
            <td v-for="[k] in COLS.filter(c => shownCols.has(c[0]))" :key="k" class="r-small">{{ cell(r[k]) }}</td>
            <td><HPill :map="SCOPE_STATUS" :value="r.status" /></td>
            <td><button type="button" class="r-btn r-sm" :aria-label="'View requirements of ' + r.register_name" @click="drawer = {kind: 'req', row: r}">Requirements</button></td>
          </tr></tbody></table>
      </div>
      <div class="r-card r-section h-row-actions">
        <button type="button" class="r-btn r-primary" :disabled="unresolved.length > 0 || busy || !can('scope.request')" :title="unresolved.length ? 'Decide the rows that need facts first.' : ''" @click="finalize">Finalize applicability</button>
        <span v-if="unresolved.length" class="r-xs r-muted">{{ unresolved.length }} row(s) need a decision: include or exclude them.</span>
      </div>
      <section v-if="result" class="r-card r-section" aria-labelledby="ac-r"><h2 id="ac-r">Applicability finalised</h2>
        <p class="r-small">{{ result.counts.included }} included, {{ result.counts.excluded }} excluded, {{ result.counts.overridden || 0 }} skipped by scope overrides; {{ result.format_ids.length }} library formats to generate.</p>
        <div v-if="ds && result.format_ids.length" class="h-toolbar">
          <label class="r-field"><span>Wage period from {{ ds.name }}</span><select v-model="datasetPeriod" aria-label="Wage period"><option value="">Choose</option><option v-for="p in ds.periods" :key="p">{{ p }}</option></select></label>
          <button type="button" class="r-btn r-primary" :disabled="!datasetPeriod || busy || !can('output.create')" @click="generate">Generate these registers</button>
        </div>
      </section>
    </template>
    <ScopeDataReq v-if="drawer?.kind === 'req'" :item-id="drawer.row.item_id" @close="drawer = null" />
    <HDrawer v-if="drawer?.kind === 'exclude'" title="Exclude from this run" modal @close="drawer = null">
      <p>{{ drawer.row.register_name }} · {{ drawer.row.location_name }}</p>
      <label class="r-field"><span>Reason *</span><select v-model="ex.reason" aria-label="Reason"><option value="">Choose</option><option v-for="(l, k) in data.reasons" :key="k" :value="k">{{ l }}</option></select></label>
      <label class="r-field"><span>Notes *</span><textarea v-model="ex.notes" rows="3" aria-label="Notes"></textarea></label>
      <label class="r-field"><span>Attachment {{ ex.reason === 'exempt' ? '*' : '(optional)' }}</span><input type="file" :accept="ALLOWED_EVIDENCE" aria-label="Attachment" @change="ex.file = $event.target.files[0] || null" /></label>
      <template #actions><span class="r-xs r-muted">{{ exMissing }}</span><button type="button" class="r-btn r-ghost" @click="drawer = null">Cancel</button><button type="button" class="r-btn r-primary" :disabled="Boolean(exMissing)" @click="confirmExclude">Confirm exclude</button></template>
    </HDrawer>
  </div>
</template>

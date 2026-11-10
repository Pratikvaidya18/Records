<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// RET02 standalone return workbench and the return workspace (owner sitemap
// CL-RET-02). /records/workspace/returns/:returnId
//   new          choose a form, location and period → POST /workbench/drafts
//   wbd_…        the workbench draft: fields from the owner's template,
//                prefilled from data, validated, saved as versions, generated
//   ret_…        one calendar item: inputs, generation, filing details,
//                evidence and "mark as filed"
// Prepared from your data; Records does not file returns.
import LocationPicker from '../components/LocationPicker.vue'; // phase 2 A: typeahead
import {computed, onMounted, reactive, ref, watch} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import RLink from '../components/RLink.vue';
import ReturnFile from '../components/ReturnFile.vue';
import {api, downloadFile, session} from '../api.js';
import {can, P} from '../nav.js';
import {route, navigate} from '../router.js';
import {store, refreshLocations} from '../store.js';
import {SVC, when, day} from '../managed.js';

const rid = computed(() => route.params.returnId || 'new');
const mode = computed(() => rid.value.startsWith('wbd_') ? 'draft' : rid.value.startsWith('ret_') ? 'item' : 'new');
const error = ref(null);
const notice = ref('');
const loading = ref(false);
const missing = ref(false);

// ---------- new ----------
const forms = ref([]);
const drafts = ref([]);
const pick = reactive({form: route.query.form || '', location: route.query.location || '', period: route.query.period || ''});
const pickErr = ref({});
const refRows = ref([]);
const refQ = ref('');
const formOf = id => forms.value.find(f => f.id === id);
async function loadNew() {
  loading.value = true; error.value = null;
  try {
    const [f, d] = await Promise.all([api('/workbench/forms'), api('/workbench/drafts').catch(() => ({items: []}))]);
    forms.value = f.items || []; drafts.value = d.items || [];
    if (!store.locations) await refreshLocations().catch(() => {});
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
async function searchRef() {
  try { refRows.value = (await api('/workbench/reference?q=' + encodeURIComponent(refQ.value))).items || []; } catch (e) { error.value = e; }
}
const isStatement = computed(() => formOf(pick.form)?.kind === 'statement');
async function openDraft() {
  pickErr.value = {}; error.value = null;
  if (isStatement.value) { // PT statement: resolve the PT calendar item, then generate there
    try {
      const it = await api('/workbench/statements', {method: 'POST', body: {form_id: pick.form, location_id: pick.location, period: pick.period}});
      navigate(SVC.workbench(it.return_id), {replace: true});
    } catch (e) { pickErr.value = e.body?.fields || {}; error.value = e; }
    return;
  }
  try {
    const d = await api('/workbench/drafts', {method: 'POST', body: {form_id: pick.form, location_id: pick.location, period: pick.period, return_id: route.query.item || ''}});
    navigate(SVC.workbench(d.id), {replace: true});
  } catch (e) { pickErr.value = e.body?.fields || {}; error.value = e; }
}

// ---------- draft ----------
const d = ref(null);
const values = reactive({});
const rows = reactive({});
const saveNote = ref('');
const busy = ref('');
const dirty = ref(false);
const gen = ref(null);
const viewing = ref(0);
function take(x) {
  d.value = x;
  for (const k of Object.keys(values)) delete values[k];
  Object.assign(values, x.values || {});
  for (const k of Object.keys(rows)) delete rows[k];
  for (const t of x.tables || []) rows[t.id] = (x.table_rows?.[t.id] || []).map(r => t.columns.map((_, j) => r[j] ?? ''));
  dirty.value = false; viewing.value = 0;
}
async function loadDraft() {
  loading.value = true; error.value = null; missing.value = false;
  try { take(await api('/workbench/drafts/' + encodeURIComponent(rid.value))); }
  catch (e) { if (e.status === 404) missing.value = true; else error.value = e; }
  finally { loading.value = false; }
}
const sections = computed(() => {
  const out = [];
  const idx = {};
  for (const f of d.value?.fields || []) {
    const key = f.section || 'Return';
    if (!(key in idx)) { idx[key] = out.length; out.push({title: key, groups: []}); }
    const sec = out[idx[key]];
    const g = f.group ? sec.groups.find(x => x.id === f.group) : null;
    if (g) g.fields.push(f); else sec.groups.push({id: f.group || f.id, grid: !!f.group, line: f.group ? f.line : '', fields: [f]});
  }
  return out;
});
const issues = computed(() => {
  const m = {};
  for (const x of d.value?.validation?.missing || []) if (!x.table) m[x.field] = x.guidance || x.message;
  for (const x of d.value?.validation?.errors || []) if (!x.table) m[x.field] = x.message;
  return m;
});
const secIssues = s => s.groups.flatMap(g => g.fields).filter(f => issues.value[f.id]).length;
const prefilled = id => d.value?.prefill?.[id];
const edited = id => (d.value?.edited || []).includes(id);
function changed() { dirty.value = true; }
function addRow(t) { rows[t.id].push(t.columns.map(() => '')); dirty.value = true; }
function delRow(t, i) { rows[t.id].splice(i, 1); dirty.value = true; }
async function save() {
  busy.value = 'save'; error.value = null; notice.value = '';
  try {
    const x = await api('/workbench/drafts/' + encodeURIComponent(rid.value), {method: 'PUT', body: {values: {...values}, table_rows: {...rows}, base_version: d.value.version, note: saveNote.value}});
    take(x); saveNote.value = '';
    notice.value = x.unchanged ? 'Nothing changed since the last version.' : `Saved as version ${x.version}.`;
  } catch (e) { error.value = e; }
  finally { busy.value = ''; }
}
async function refreshPrefill() {
  busy.value = 'prefill'; error.value = null;
  try { take(await api(`/workbench/drafts/${encodeURIComponent(rid.value)}/prefill`, {method: 'POST', body: {}})); notice.value = 'Prefilled values refreshed from your data; values you changed were kept.'; }
  catch (e) { error.value = e; } finally { busy.value = ''; }
}
async function generate() {
  busy.value = 'gen'; error.value = null; gen.value = null;
  try { const x = await api(`/workbench/drafts/${encodeURIComponent(rid.value)}/generate`, {method: 'POST', body: {}}); take(x); gen.value = x.generated; notice.value = `Generated ${x.generated.name} from version ${x.generated.version}.`; }
  catch (e) { error.value = e; if (e.body?.validation) d.value = {...d.value, validation: e.body.validation}; } finally { busy.value = ''; }
}
async function download(g) {
  error.value = null;
  try { await downloadFile(g.download_url.replace(/^\/api\/v2/, ''), g.name); } catch (e) { error.value = e; }
}
async function showVersion(n) {
  try { const v = await api(`/workbench/drafts/${encodeURIComponent(rid.value)}/versions/${n}`); for (const k of Object.keys(values)) delete values[k]; Object.assign(values, v.values || {}); for (const t of d.value.tables || []) rows[t.id] = (v.table_rows?.[t.id] || []).map(r => t.columns.map((_, j) => r[j] ?? '')); viewing.value = n; dirty.value = n !== d.value.version; }
  catch (e) { error.value = e; }
}
const canWrite = computed(() => d.value?.can?.write);
const canGen = computed(() => d.value?.can?.generate);
const complete = computed(() => d.value?.validation?.complete);

// ---------- calendar item ----------
const w = ref(null);
const filing = reactive({filing_date: '', filed_by_id: '', reference: '', notes: ''});
const ev = reactive({kind: 'acknowledgement'});
const evFile = ref(null);
const members = ref([]);
async function loadItem() {
  loading.value = true; error.value = null; missing.value = false;
  try {
    w.value = await api(`/returns/${encodeURIComponent(rid.value)}/workspace`);
    const f = w.value.filing || {};
    Object.assign(filing, {filing_date: f.filing_date || '', filed_by_id: f.filed_by_id || '', reference: f.reference || '', notes: f.notes || ''});
    if (!members.value.length) members.value = (await api('/members').catch(() => ({items: []}))).items || [];
  } catch (e) { if (e.status === 404) missing.value = true; else error.value = e; }
  finally { loading.value = false; }
}
async function file(action) {
  busy.value = action; error.value = null; notice.value = '';
  try {
    w.value = action === 'verify'
      ? await api(`/returns/${encodeURIComponent(rid.value)}/verify`, {method: 'POST', body: {}})
      : await api(`/returns/${encodeURIComponent(rid.value)}/filing`, {method: 'PUT', body: {action, ...filing}});
    notice.value = {save: 'Filing details saved.', ready: 'Marked ready to file.', mark_filed: 'Marked as filed. The calendar now shows it filed with your reference.', reopen: 'Reopened.', verify: 'Evidence verified.'}[action];
  } catch (e) { error.value = e; } finally { busy.value = ''; }
}
async function upload() {
  const f = evFile.value?.files?.[0];
  if (!f) { error.value = 'Evidence file required.'; return; }
  busy.value = 'upload'; error.value = null;
  const form = new FormData(); form.append('kind', ev.kind); form.append('file', f);
  try { w.value = await api(`/returns/${encodeURIComponent(rid.value)}/evidence`, {method: 'POST', form}); notice.value = 'Evidence uploaded.'; evFile.value.value = ''; }
  catch (e) { error.value = e; } finally { busy.value = ''; }
}
async function askKarma() {
  busy.value = 'karma'; error.value = null;
  const it = w.value.return;
  try {
    const r = await api('/service/requests', {method: 'POST', body: {type: 'prepare_returns', title: `Verify filing: ${it.obligation}`.slice(0, 140),
      notes: `Please verify the filing evidence for ${it.obligation}, ${it.location_name}, period ${it.period} (due ${it.due_date}).`, subject: {location_id: it.location_id, period: it.period}}});
    notice.value = `Request ${r.reference} sent to Karma. Follow it under Help → Managed service requests.`;
  } catch (e) { error.value = e; } finally { busy.value = ''; }
}
const path = ref('');
const sign = reactive({checked: false, noValidation: false, responsible: false});
const signed = computed(() => path.value === 'registers' || (path.value === 'direct' && sign.checked && sign.noValidation && sign.responsible));
const regime = computed(() => (w.value?.reference?.master || [])[0] || null);
const filingPath = computed(() => {
  const m = (w.value?.reference?.master || [])[0] || {};
  const online = String(m.online_filing_available || '').toUpperCase();
  const portal = m.portal_url && m.portal_url !== '-' ? m.portal_url : '';
  const isOnline = online.startsWith('Y') || (portal && !online.startsWith('N'));
  const isOffline = online.startsWith('N');
  if (isOnline) return {mode: 'Online', portal, note: 'This return is filed on the government portal for ' + (w.value?.return?.state || 'this jurisdiction') + '.', steps: ['Prepare the file here, from Registers data or by direct entry.', 'Open the portal and sign in with the establishment credentials.', 'Upload the file we prepared and submit it there.', 'Paste the acknowledgement number here and upload the receipt.']};
  if (isOffline) return {mode: 'Offline', portal: '', note: 'This return is filed by hand for ' + (w.value?.return?.state || 'this jurisdiction') + '.', steps: ['Prepare and print the file here.', 'Submit it at the office named by the authority, with the enclosures they ask for.', 'Take the stamped acknowledgement.', 'Enter the date and reference here and upload a scan of the acknowledgement.']};
  return {mode: 'Check the jurisdiction', portal, note: 'Whether this is online or offline varies by state. Confirm on the authority site before you file.', steps: ['Prepare the file here.', 'Confirm with the authority whether this period is filed online or by hand.', 'If online, use the portal and keep the acknowledgement. If by hand, submit the print and keep the stamped copy.', 'Record the date, the reference and the proof here.']};
});
const STEPS = [['draft', 'Draft'], ['ready', 'Ready'], ['filed', 'Filed'], ['verified', 'Evidence verified']];
const stepIdx = computed(() => STEPS.findIndex(s => s[0] === (w.value?.filing?.state || 'draft')));
const locked = computed(() => ['filed', 'verified'].includes(w.value?.filing?.state));

function load() { gen.value = null; notice.value = ''; if (mode.value === 'draft') loadDraft(); else if (mode.value === 'item') loadItem(); else loadNew(); }
onMounted(load);
watch(rid, load);
</script>

<template>
  <div class="r-wb">
    <p class="r-small"><RLink to="/records/workspace/returns">← Returns overview</RLink> · <RLink :to="SVC.vault">Evidence vault</RLink> · <RLink :to="SVC.summary">Returns summary</RLink></p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <div v-if="missing" class="r-card r-empty"><strong>Not found</strong>This return does not exist in your organisation or is outside your locations. <RLink to="/records/workspace/returns/new">Open the return workbench</RLink></div>

    <!-- new: choose a form -->
    <template v-if="mode === 'new' && !loading">
      <div class="r-page-head"><div><p class="r-eyebrow">Returns</p><h1>Standalone return workbench</h1>
        <p>Annual and half-yearly returns prepared field by field from the owner’s templates, prefilled from your data where it holds the fact. The PT statement (any state) is computed from the wage rows of a location and month. Prepared from your data; Records does not file returns.</p></div></div>
      <form class="r-card r-form-grid" aria-label="Open a return" @submit.prevent="openDraft">
        <label class="r-field"><span>Return form</span><select v-model="pick.form" :aria-invalid="pickErr.form_id ? 'true' : null"><option value="">Choose…</option>
          <option v-for="f in forms" :key="f.id" :value="f.id" :disabled="!f.supported">{{ f.form }} — {{ f.title.slice(0, 70) }} ({{ f.frequency }}){{ f.supported ? '' : ' — unsupported format' }}{{ f.kind === 'statement' ? ' — prepared from wage rows' : '' }}</option></select>
          <span v-if="pickErr.form_id" class="r-field-error">{{ pickErr.form_id }}</span></label>
        <div class="r-field"><span>Location</span><LocationPicker v-model="pick.location" label="Location" />
          <span v-if="pickErr.location_id" class="r-field-error">{{ pickErr.location_id }}</span></div>
        <label class="r-field"><span>Last month of the return period</span><input v-model="pick.period" type="month" :aria-invalid="pickErr.period ? 'true' : null" />
          <small>{{ isStatement ? 'the wage month the PT was deducted in' : formOf(pick.form)?.frequency === 'half-yearly' ? 'June or December' : formOf(pick.form)?.calendar_year ? 'December (year ending 31 December)' : 'the year-end month' }}</small>
          <span v-if="pickErr.period" class="r-field-error">{{ pickErr.period }}</span></label>
        <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="!can('return.write')">{{ isStatement ? 'Open PT statement' : 'Open workbench' }}</button>
          <span v-if="!can('return.write')" class="r-small r-muted">Your role reads returns; opening a new one needs return.write.</span></div>
        <p v-if="isStatement" class="r-xs r-muted" data-test="wb-statement-note">{{ formOf(pick.form).note }}</p>
        <p v-else-if="formOf(pick.form)" class="r-xs r-muted">{{ formOf(pick.form).reference }} · due {{ formOf(pick.form).due }} · filed by {{ formOf(pick.form).filed_by }} · {{ formOf(pick.form).required }} required of {{ formOf(pick.form).fields }} fields{{ formOf(pick.form).unsupported_reason ? ' · ' + formOf(pick.form).unsupported_reason : '' }}</p>
      </form>
      <section class="r-card r-flush r-section" aria-label="Your workbench returns">
        <div class="r-card-head"><h2>Your returns in the workbench</h2></div>
        <p v-if="!drafts.length" class="r-empty">None yet. Choose a form above, or open one from a returns calendar item.</p>
        <div v-else class="r-table-wrap"><table class="r-table"><thead><tr><th>Return</th><th>Location</th><th>Period</th><th>Version</th><th>Updated</th></tr></thead>
          <tbody><tr v-for="x in drafts" :key="x.id"><td><RLink :to="SVC.workbench(x.id)">{{ x.form }}</RLink> <span class="r-xs r-muted">{{ x.title.slice(0, 60) }}</span></td><td class="r-small">{{ x.location_name }}</td><td class="r-small">{{ x.period_label }}</td><td class="r-small">{{ x.version || 'not saved' }}<span v-if="x.generated" class="r-badge r-ok">generated</span></td><td class="r-small">{{ day(x.updated_at) }}</td></tr></tbody></table></div>
      </section>
      <section class="r-card r-section" aria-labelledby="h-universe"><h2 id="h-universe">Other returns in the owner’s returns universe</h2>
        <p class="r-small r-muted">Reference only (owner_supplied_unverified): due-date formula and penalty from the owner’s Engine Repository. Only the forms above have a template to fill.</p>
        <form class="r-row" @submit.prevent="searchRef"><input v-model="refQ" type="search" aria-label="Search the returns universe" placeholder="Act, return or form" /><button type="submit" class="r-btn r-sm">Search</button></form>
        <ul v-if="refRows.length" class="r-small r-section-sm"><li v-for="r in refRows.slice(0, 40)" :key="r.row"><strong>{{ r.return_name }}</strong> ({{ r.form_id }}) — {{ r.applicable_act }}, {{ r.state_scope }} · {{ r.filing_frequency }} · due: {{ r.due_date_formula }} · penalty: {{ r.penalty_for_late_filing }}
          <template v-for="fid in r.workbench_forms || []" :key="fid"> · <a href="#" @click.prevent="pick.form = fid">use {{ fid }}</a></template></li></ul>
      </section>
    </template>

    <!-- draft -->
    <template v-if="mode === 'draft' && d">
      <div class="r-page-head">
        <div><p class="r-eyebrow">Return workbench · {{ d.form.reference || d.form.form }}</p><h1>{{ d.form.form }} — {{ d.location_name }}</h1>
          <p>{{ d.form.title }} · {{ d.period_label }} · {{ d.form.frequency }} · filed by {{ d.form.filed_by }}</p></div>
        <div class="r-row"><span class="r-badge r-outline">Version {{ d.version || 'not saved' }}</span>
          <span class="r-badge" :class="complete ? 'r-ok' : 'r-warn'" data-test="wb-complete">{{ complete ? 'All required fields valid' : (d.validation.missing.length + ' missing · ' + d.validation.errors.length + ' to correct') }}</span></div>
      </div>
      <div class="r-alert r-warn" role="note"><span class="r-alert-icon" aria-hidden="true">!</span><div><strong>{{ d.label }}</strong> Due {{ d.form.due }}; mode: {{ d.form.mode }}. Check every value against your records before you sign.</div></div>
      <div v-if="d.stale" class="r-alert r-warn r-section-sm" role="status"><span class="r-alert-icon" aria-hidden="true">↻</span><div>Your data changed since these fields were prefilled<template v-if="d.stale_fields.length"> ({{ d.stale_fields.length }} fields differ)</template>.
        <button v-if="canWrite" type="button" class="r-btn r-sm" :disabled="busy === 'prefill'" @click="refreshPrefill">Refresh prefill</button></div></div>
      <p class="r-small r-muted r-section-sm">Data: {{ d.dataset.name || 'no dataset for this location' }} ({{ d.dataset.records }} month records in the period). <span class="r-badge r-teal">From your data</span> marks a prefilled value; change it if your records say otherwise.</p>

      <div class="r-wb-grid">
        <div>
          <details v-for="s in sections" :key="s.title" class="r-card r-wb-sec" :open="secIssues(s) > 0 || sections.length < 6">
            <summary><strong>{{ s.title }}</strong> <span v-if="secIssues(s)" class="r-badge r-warn">{{ secIssues(s) }} to complete</span></summary>
            <div v-for="g in s.groups" :key="g.id" :class="g.grid ? 'r-wb-gridrow' : 'r-wb-line'">
              <p v-if="g.grid" class="r-small r-m0 r-wb-gl">{{ g.line }}</p>
              <label v-for="f in g.fields" :key="f.id" class="r-field r-wb-f" :data-field="f.id">
                <span>{{ g.grid ? (f.column || f.label) : f.label }}<small v-if="!f.required"> · optional</small></span>
                <input v-model="values[f.id]" :disabled="!canWrite" :inputmode="f.kind === 'number' ? 'decimal' : null" :placeholder="f.kind === 'date' ? 'DD-MM-YYYY' : f.kind === 'year' ? 'YYYY' : f.kind === 'yesno' ? 'Yes / No / N.A. (details)' : ''"
                  :list="f.kind === 'yesno' ? 'wb-yesno' : null" :aria-invalid="issues[f.id] ? 'true' : null" :aria-label="f.label" @input="changed" />
                <small v-if="prefilled(f.id)" class="r-wb-src"><span class="r-badge r-teal">From your data</span><span v-if="edited(f.id)" class="r-badge r-outline">changed</span> {{ prefilled(f.id).source }}</small>
                <small v-if="f.hint && !g.grid" class="r-muted">{{ f.hint }}</small>
                <span v-if="issues[f.id]" class="r-field-error">{{ issues[f.id] }}</span>
              </label>
            </div>
          </details>
          <datalist id="wb-yesno"><option value="Yes" /><option value="No" /><option value="N.A." /></datalist>

          <section v-for="t in d.tables" :key="t.id" class="r-card r-flush r-section" :aria-label="'Table: ' + t.title">
            <div class="r-card-head"><h2>{{ t.title }}</h2><span class="r-xs r-muted">{{ t.optional_reason || (t.capacity + ' rows printed; more are added to the file') }}</span></div>
            <div class="r-table-wrap"><table class="r-table r-wb-table"><thead><tr><th v-for="col in t.columns" :key="col.col" scope="col">{{ col.label }}</th><th></th></tr></thead>
              <tbody><tr v-for="(r, i) in rows[t.id]" :key="i"><td v-for="(col, j) in t.columns" :key="col.col"><input v-model="r[j]" :disabled="!canWrite" :aria-label="col.label + ' row ' + (i + 1)" :placeholder="col.kind === 'serial' ? String(i + 1) : col.kind === 'date' ? 'DD-MM-YYYY' : ''" @input="changed" /></td>
                <td><button v-if="canWrite" type="button" class="r-link-btn r-xs" @click="delRow(t, i)">Remove</button></td></tr>
                <tr v-if="!rows[t.id]?.length"><td :colspan="t.columns.length + 1" class="r-small r-muted">No rows.</td></tr></tbody></table></div>
            <p v-if="canWrite" class="r-card-body r-m0"><button type="button" class="r-btn r-sm" @click="addRow(t)">Add row</button></p>
          </section>
        </div>

        <aside class="r-stack" aria-label="Checks, versions and generation">
          <section class="r-card"><h2>Checks</h2>
            <p class="r-small">{{ d.validation.filled }} of {{ d.validation.required }} required fields filled.</p>
            <ul v-if="d.validation.missing.length || d.validation.errors.length" class="r-small r-wb-issues">
              <li v-for="(x, i) in d.validation.errors" :key="'e' + i" class="r-err-text">{{ x.label }}<template v-if="x.row"> (row {{ x.row }})</template>: {{ x.message }}</li>
              <li v-for="(x, i) in d.validation.missing.slice(0, 30)" :key="'m' + i">{{ x.label }}<template v-if="x.row"> (row {{ x.row }})</template> — {{ x.guidance || x.message }}</li>
              <li v-if="d.validation.missing.length > 30" class="r-muted">and {{ d.validation.missing.length - 30 }} more</li>
            </ul>
            <p v-else class="r-small"><span class="r-badge r-ok">Complete</span> Every required field is filled and valid.</p>
            <p class="r-xs r-muted">Checks run on the last saved version. A return with missing or invalid fields cannot be generated.</p>
          </section>
          <section v-if="canWrite" class="r-card"><h2>Save</h2>
            <label class="r-field"><span>Version note <small>optional</small></span><input v-model="saveNote" maxlength="200" /></label>
            <button type="button" class="r-btn r-primary r-section-sm" :disabled="busy === 'save'" @click="save">{{ busy === 'save' ? 'Saving…' : 'Save version' }}</button>
            <p v-if="dirty" class="r-xs r-warn">Unsaved changes.</p>
          </section>
          <section class="r-card"><h2>Generate</h2>
            <button v-if="canGen" type="button" class="r-btn r-primary" :disabled="busy === 'gen' || dirty || !d.version" @click="generate">{{ busy === 'gen' ? 'Generating…' : 'Generate return (Excel)' }}</button>
            <p class="r-xs r-muted">Fills the owner’s template with the saved version (text cells, no formulas). Downloading is charged like other return files.</p>
            <ul class="r-actions-list"><li v-for="g in d.generations" :key="g.id"><span class="r-small">{{ g.name }}<br><span class="r-xs r-muted">v{{ g.version }} · {{ when(g.created_at) }}</span></span><button type="button" class="r-btn r-sm" @click="download(g)">Download</button></li></ul>
          </section>
          <section class="r-card"><h2>Versions</h2>
            <p v-if="!d.versions.length" class="r-small r-muted">Not saved yet: the values shown are the prefill.</p>
            <ul class="r-small r-wb-versions"><li v-for="v in d.versions" :key="v.n"><button type="button" class="r-link-btn" @click="showVersion(v.n)">v{{ v.n }}</button> {{ when(v.saved_at) }} · {{ v.saved_by }}<template v-if="v.note"> — {{ v.note }}</template><span v-if="viewing === v.n" class="r-badge r-outline">shown</span></li></ul>
            <p v-if="viewing && viewing !== d.version" class="r-xs r-muted">Showing version {{ viewing }}; saving makes it the newest version.</p>
          </section>
          <section v-if="d.reference" class="r-card"><h2>Owner reference</h2>
            <p class="r-xs r-muted">{{ d.reference.note }}</p>
            <ul class="r-xs"><li v-for="m in d.reference.master" :key="m.row">{{ m.return_name }} ({{ m.form_id }}, {{ m.state_scope }}): due {{ m.due_date_formula }}; penalty {{ m.penalty_for_late_filing }}</li>
              <li v-for="m in d.reference.logic" :key="'l' + m.row">Fields the owner lists: {{ m.data_fields_required }}</li></ul>
          </section>
        </aside>
      </div>
    </template>

    <!-- calendar item: return workspace -->
    <template v-if="mode === 'item' && w">
      <div class="r-page-head">
        <div><p class="r-eyebrow">Return workspace</p><h1>{{ w.return.obligation }}</h1>
          <p>{{ w.return.location_name }} · {{ w.return.state }} · period {{ w.return.period }} · due {{ day(w.return.due_date) }} · {{ w.return.authority || 'authority not recorded' }}</p></div>
        <span class="r-badge" :class="{'Overdue': 'r-err', 'Filed': 'r-ok', 'Evidence verified': 'r-ok', 'Evidence pending': 'r-warn'}[w.status] || 'r-info'" data-test="rw-status">{{ w.status }}</span>
      </div>
      <ol class="r-rw-steps" aria-label="Steps"><li v-for="(s, i) in STEPS" :key="s[0]" :class="{done: i < stepIdx, cur: i === stepIdx}">{{ s[1] }}</li></ol>
      <section class="r-card r-section" aria-labelledby="rw-file-h">
        <h2 id="rw-file-h">How to file this</h2>
        <p class="r-small">{{ filingPath.note }}</p>
        <p class="r-small"><strong>{{ filingPath.mode }}</strong> · {{ w.return.state || 'jurisdiction not recorded' }} · {{ w.return.authority || 'authority not recorded' }}</p>
        <p v-if="regime" class="r-small"><strong>{{ regime.regime }}</strong><template v-if="regime.applicable_from"> · from {{ regime.applicable_from }}</template><template v-if="regime.applicable_to"> · up to {{ regime.applicable_to }}</template></p>
        <p v-if="regime?.supersedes" class="r-small r-muted">{{ regime.supersedes }}</p>
        <ol class="r-small">
          <li v-for="(s, i) in filingPath.steps" :key="i">{{ s }}</li>
        </ol>
        <p v-if="filingPath.portal && filingPath.portal !== '-'" class="r-small">Portal: <a :href="filingPath.portal" target="_blank" rel="noopener">{{ filingPath.portal }}</a></p>
        <p class="r-small r-muted">Records prepares the file and keeps the acknowledgement. It does not log in to a government portal and it does not file.</p>
      </section>
      <section class="r-card r-section" aria-labelledby="rw-path-h">
        <h2 id="rw-path-h">How will this return be prepared?</h2>
        <p class="r-small">The checks (about 130) run in Registers, not here. A return made from direct entries is only as good as what you type.</p>
        <div class="r-row r-section-sm">
          <button type="button" class="r-btn" :class="{'r-primary': path === 'registers'}" @click="path = 'registers'">From Registers data</button>
          <button type="button" class="r-btn" :class="{'r-primary': path === 'direct'}" @click="path = 'direct'">I will enter it here</button>
        </div>
        <template v-if="path === 'registers'">
          <p class="r-small">Upload the full file in Registers, map it, and run the checks. The advisory lists what is missing. Produce the return from that dataset so the figures have been checked.</p>
          <RLink class="r-btn r-primary" :to="P.run('sources')">Open Registers and run the checks</RLink>
        </template>
        <template v-if="path === 'direct'">
          <p class="r-small">You are entering figures that Records will not check. Confirm each point before you save or generate.</p>
          <label class="r-check"><input type="checkbox" v-model="sign.checked" /> I have checked these figures at my end.</label>
          <label class="r-check"><input type="checkbox" v-model="sign.noValidation" /> I understand the validations run in Registers, not on this screen.</label>
          <label class="r-check"><input type="checkbox" v-model="sign.responsible" /> I accept that Records is not responsible for figures I enter here. This is not a filing.</label>
          <p class="r-small r-muted">Prefer the checked path? <RLink :to="P.run('sources')">Upload the full file in Registers</RLink> and produce the return from that data.</p>
        </template>
      </section>
      <div class="r-wb-grid" v-if="signed">
        <div class="r-stack">
          <section class="r-card"><h2>Inputs</h2>
            <ul class="r-small"><li v-for="x in w.inputs" :key="x.domain">{{ x.ok ? '✓' : '✗' }} {{ x.domain }} — {{ x.detail }}</li></ul>
          </section>
          <section class="r-card"><h2>Prepare</h2>
            <p class="r-small r-muted">Generated return is a draft. Filing must be done on the portal or as per process.</p>
            <ReturnFile v-if="w.generator" :item="w.return" />
            <p v-for="fid in w.workbench_forms" :key="fid"><RLink class="r-btn" :to="SVC.newWorkbench(fid, w.return.location_id, w.return.period, w.return.id)">Open workbench ({{ fid }})</RLink></p>
            <p v-if="!w.generator && !w.workbench_forms.length" class="r-small">No generated file or workbench template for this return yet: prepare it yourself and upload it as a prepared return file.</p>
          </section>
          <section class="r-card"><h2>Filing details</h2>
            <div class="r-form-grid">
              <label class="r-field"><span>Filing date</span><input v-model="filing.filing_date" type="date" :disabled="locked || !can('return.write')" /></label>
              <label class="r-field"><span>Filed by</span><select v-model="filing.filed_by_id" :disabled="locked || !can('return.write')"><option value="">Me</option><option v-for="m in members" :key="m.id" :value="m.id">{{ m.name || m.email }}</option></select></label>
              <label class="r-field"><span>Portal reference / acknowledgment number</span><input v-model="filing.reference" maxlength="120" :disabled="locked || !can('return.write')" /></label>
              <label class="r-field"><span>Notes <small>optional</small></span><input v-model="filing.notes" maxlength="1000" :disabled="locked || !can('return.write')" /></label>
            </div>
            <div class="r-form-actions r-section-sm">
              <template v-if="can('return.write') && !locked">
                <button type="button" class="r-btn" :disabled="!!busy" @click="file('save')">Save draft</button>
                <button type="button" class="r-btn" :disabled="!!busy" @click="file('ready')">Mark ready to file</button>
                <button type="button" class="r-btn r-primary" :disabled="!!busy" @click="file('mark_filed')">Mark as filed</button>
              </template>
              <button v-if="can('return.write') && locked" type="button" class="r-btn" :disabled="!!busy" @click="file('reopen')">Reopen</button>
              <button v-if="can('approval.decide') && w.filing?.state === 'filed'" type="button" class="r-btn r-primary" :disabled="!!busy" @click="file('verify')">Verify evidence</button>
              <button v-if="can('service.request')" type="button" class="r-btn r-ghost" :disabled="!!busy" @click="askKarma">Request verification by Karma</button>
            </div>
            <p class="r-xs r-muted">{{ w.note }}</p>
          </section>
          <section v-if="w.reference" class="r-card"><h2>Owner reference</h2><p class="r-xs r-muted">{{ w.reference.note }}</p>
            <ul class="r-xs"><li v-for="m in w.reference.master" :key="m.row">{{ m.return_name }} ({{ m.form_id }}): due {{ m.due_date_formula }}; penalty {{ m.penalty_for_late_filing }}</li>
              <li v-for="m in w.reference.checklist" :key="'c' + m.row">Filing checklist: {{ [m['Document 1'], m['Document 2'], m['Document 3'], m['Document 4']].filter(Boolean).join('; ') }}</li></ul></section>
        </div>
        <aside class="r-stack" aria-label="Evidence">
          <section class="r-card"><h2>Evidence</h2>
            <form v-if="can('return.write')" class="r-stack" aria-label="Upload evidence" @submit.prevent="upload">
              <label class="r-field"><span>Type</span><select v-model="ev.kind"><option value="acknowledgement">Acknowledgment PDF (required to mark filed)</option><option value="challan">Challan / payment proof</option><option value="email">Email confirmation</option><option value="prepared_return">Prepared return file</option></select></label>
              <label class="r-field"><span>File (PDF, PNG, JPEG or XLSX, up to 10 MB)</span><input ref="evFile" type="file" accept=".pdf,.png,.jpg,.jpeg,.xlsx" /></label>
              <button type="submit" class="r-btn" :disabled="busy === 'upload'">Upload</button>
            </form>
            <ul class="r-actions-list"><li v-for="e in w.filing?.evidence || []" :key="e.id"><span class="r-small">{{ e.name }}<br><span class="r-xs r-muted">{{ e.kind }} · {{ e.uploaded_by }} · {{ when(e.uploaded_at) }}</span></span>
              <button type="button" class="r-btn r-sm" @click="downloadFile(`/returns/${w.return.id}/evidence/${e.id}`, e.name).catch(x => error = x)">Download</button></li></ul>
            <p v-if="!(w.filing?.evidence || []).length" class="r-small r-muted">No evidence yet.</p>
          </section>
          <section v-if="w.filing?.history?.length" class="r-card"><h2>History</h2>
            <ul class="r-xs"><li v-for="h in [...w.filing.history].reverse()" :key="h.id">{{ when(h.at) }} · {{ h.actor_name }}: {{ h.text }}</li></ul></section>
        </aside>
      </div>
    </template>
  </div>
</template>

<style>
.r-wb-grid{display:grid;grid-template-columns:minmax(0,1fr) 320px;gap:16px;margin-top:16px;align-items:start}
@media (max-width:1000px){.r-wb-grid{grid-template-columns:1fr}}
.r-wb-sec{margin-bottom:12px}
.r-wb-sec>summary{font-size:15px;padding:2px 0 10px}
.r-wb-line{padding:10px 0;border-top:1px solid var(--r-rule)}
.r-wb-gridrow{display:grid;grid-template-columns:repeat(auto-fill,minmax(140px,1fr));gap:10px;padding:10px 0;border-top:1px solid var(--r-rule)}
.r-wb-gl{grid-column:1/-1;font-weight:600}
.r-wb-src{display:flex;flex-wrap:wrap;gap:6px;align-items:center}
.r-wb-table input{min-width:110px}
.r-wb-issues{max-height:340px;overflow:auto;padding-left:1.1em}
.r-wb-versions{list-style:none;padding:0}
.r-rw-steps{display:flex;flex-wrap:wrap;gap:8px;list-style:none;padding:0;margin:12px 0}
.r-rw-steps li{padding:6px 14px;border-radius:999px;border:1px solid var(--r-rule);font-size:13.5px}
.r-rw-steps li.done{background:var(--r-ok-bg);color:var(--r-ok)}
.r-rw-steps li.cur{background:var(--r-orange-tint);border-color:var(--r-orange);font-weight:700}
.r-section-sm{margin-top:14px}
</style>

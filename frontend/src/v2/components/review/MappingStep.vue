<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// RUN05 Map fields and review overrides — "map your own file" — with the
// owner's CL-RUN-05 upload intake. Upload one or more XLSX/CSV files in any
// layout; each is classified (employee, earnings, attendance/leave,
// accident) and recognised against the owner's column fingerprints. For
// each file: source columns and sample values (left), the proposed field
// with its source, rationale and confidence (centre), and your decision
// (right). Saved mappings, org synonyms, field names, the owner's synonym
// dictionary and rule-based suggestions are distinct sources; nothing is
// committed until you convert, and conversion runs the same template parser
// so every upload check applies. Search, keyboard selection (↑ ↓, Enter to
// accept, U for unused, Ctrl+Z to undo), bulk decisions and undo.
import LocationPicker from '../LocationPicker.vue'; // phase 2 A: typeahead
import {ref, computed, onMounted, nextTick} from 'vue';
import ApiAlert from '../ApiAlert.vue';
import RLink from '../RLink.vue';
import './review.css';
import {api} from '../../api.js';
import {can, P} from '../../nav.js';
import {refreshDatasets, setRunDataset, store} from '../../store.js';
import {SOURCE_LABEL, SOURCE_CLASS, DATA_TYPE_LABEL} from '../../review.js';
import BulkUploadCard from '../BulkUploadCard.vue'; // workstream U: bulk upload
import AiMappingHint from './AiMappingHint.vue'; // workstream AI: suggestions for unmatched columns (D-026)
import {aiFeatureOn, aiSuggestMapping} from '../../ai.js';
import OcrReview from '../OcrReview.vue'; // workstream U: confirm values read by OCR

const emit = defineEmits(['converted']);
const batch = ref('');
const files = ref([]);           // intake rows (GET /mapping/batches/:id)
const packStatus = ref(null);
const waive = ref([]);
const sel = ref(null);           // the open file's mapping view
const decisions = ref({});       // header → {target, origin, transform}
const history = ref([]);         // undo stack
const defaults = ref({period: '', location_name: ''});
const search = ref('');
const show = ref('all');
const cursor = ref(0);
const templates = ref([]);
const tplId = ref('');
const uploading = ref(false);
const busy = ref(false);
const error = ref(null);
const issues = ref([]);
const notice = ref('');
const result = ref(null);
const fileInput = ref(null);
const tplForm = ref({name: '', mode: 'new', effective_from: '', note: ''});
const transformFor = ref('');

const targets = computed(() => sel.value?.targets || []);
const targetById = computed(() => Object.fromEntries(targets.value.map(t => [t.id, t])));
const groups = computed(() => {
  const g = {};
  for (const t of targets.value) (g[t.data_type] ||= []).push(t);
  return g;
});

async function loadTemplates() { try { templates.value = (await api('/mapping/templates')).templates || []; } catch { templates.value = []; } }
async function loadBatch() {
  if (!batch.value) return;
  try { const b = await api('/mapping/batches/' + batch.value + (waive.value.length ? '?waive=' + waive.value.join(',') : '')); files.value = b.files; packStatus.value = b.pack_status; }
  catch (e) { error.value = e; }
}
onMounted(() => { loadTemplates(); loadAttCodes(); });

// PG-L01, PG-L03: optional sheet and header row for the upload; the header
// row can be changed afterwards on the mapping step.
const uploadOpts = ref({sheet: '', header_row: ''});
const headerBusy = ref(false);
async function setHeaderRow(row) {
  if (!sel.value || Number(row) === sel.value.header_row) return;
  headerBusy.value = true; error.value = null;
  try { openView(await api('/mapping/uploads/' + sel.value.id + '/header', {method: 'POST', body: {header_row: Number(row)}})); await loadBatch(); }
  catch (e) { error.value = e; } finally { headerBusy.value = false; }
}
// PG-L11: the file of each staged upload, so another sheet can be staged
// from the switcher without choosing the file again.
const uploadedFiles = new Map();
const sheetBusy = ref(false);
async function switchSheet(sheet) {
  const f = uploadedFiles.get(sel.value?.id);
  if (!f || !sheet || sheet === sel.value.sheet) return;
  sheetBusy.value = true; error.value = null;
  try {
    const form = new FormData();
    form.append('file', f);
    if (batch.value) form.append('batch_id', batch.value);
    form.append('sheet', sheet);
    const v = await api('/mapping/uploads', {method: 'POST', form});
    uploadedFiles.set(v.id, f);
    openView({...v, sheet_choices: sel.value.sheet_choices});
    await loadBatch();
  } catch (e) { error.value = e; } finally { sheetBusy.value = false; }
}
// PG-L13: the organisation's attendance code table.
const attCodes = ref(null);
const attNew = ref({code: '', to: 'P'});
async function loadAttCodes() { try { attCodes.value = await api('/mapping/attendance-codes'); } catch { attCodes.value = null; } }
async function saveAttCodes(own) {
  error.value = null;
  try { attCodes.value = await api('/mapping/attendance-codes', {method: 'PUT', body: {codes: own}}); attNew.value = {code: '', to: 'P'}; }
  catch (e) { error.value = e; }
}
function addAttCode() {
  const code = attNew.value.code.trim().toUpperCase();
  if (code) saveAttCodes({...(attCodes.value?.organisation || {}), [code]: attNew.value.to});
}
async function upload() {
  const list = [...(fileInput.value?.files || [])];
  if (!list.length) return;
  uploading.value = true; error.value = null; issues.value = []; notice.value = '';
  try {
    for (const f of list) {
      const form = new FormData();
      form.append('file', f);
      if (batch.value) form.append('batch_id', batch.value);
      if (uploadOpts.value.sheet.trim()) form.append('sheet', uploadOpts.value.sheet.trim());
      if (uploadOpts.value.header_row) form.append('header_row', String(uploadOpts.value.header_row));
      const v = await api('/mapping/uploads', {method: 'POST', form});
      uploadedFiles.set(v.id, f);
      batch.value = v.batch_id;
      if (!sel.value) openView(v);
    }
    fileInput.value.value = '';
    await loadBatch();
  } catch (e) { error.value = e; issues.value = e.body?.errors || []; }
  finally { uploading.value = false; }
}

function initialDecisions(v) {
  const d = {};
  const draft = v.draft?.mappings || {};
  for (const c of v.columns) {
    if (c.header in draft) d[c.header] = {target: draft[c.header], origin: draft[c.header] ? 'saved' : 'unused', transform: v.draft?.transforms?.[draft[c.header]] || null};
    else d[c.header] = {target: '', origin: '', transform: null};
  }
  return d;
}
// ---- AI suggestions for unresolved columns (workstream AI) ----
const aiSugg = ref({});          // header → suggestion
const aiNote = ref('');
async function loadAISuggestions(v) {
  aiSugg.value = {}; aiNote.value = '';
  if (!v?.columns?.some(c => c.status === 'unresolved') || !(await aiFeatureOn('mapping'))) return;
  try {
    const r = await aiSuggestMapping(v.id);
    if (sel.value?.id !== v.id) return;
    aiSugg.value = Object.fromEntries((r.suggestions || []).map(x => [x.header, x]));
    aiNote.value = r.warming ? r.note : (r.suggestions?.length ? r.note : '');
  } catch (e) { aiNote.value = e.code === 'ai_rate_limited' ? e.message : ''; }
}
function openView(v) {
  loadAISuggestions(v);
  sel.value = v; decisions.value = initialDecisions(v); history.value = []; result.value = null; issues.value = [];
  defaults.value = {period: v.draft?.defaults?.period || '', location_name: v.draft?.defaults?.location_name || ''};
  tplId.value = v.template?.id || '';
  cursor.value = 0;
}
async function openFile(id) {
  error.value = null;
  try { openView(await api('/mapping/uploads/' + id)); } catch (e) { error.value = e; }
}
async function applyTemplate() {
  if (!sel.value) return;
  try {
    const v = await api('/mapping/uploads/' + sel.value.id + (tplId.value ? '?template_id=' + tplId.value : '?template_id='));
    snapshot(); sel.value = v;
    if (v.template?.defaults) defaults.value = {period: v.template.defaults.period || defaults.value.period, location_name: v.template.defaults.location_name || defaults.value.location_name};
  } catch (e) { error.value = e; }
}

// ---- decisions, bulk and undo ----
function snapshot() { history.value.push(JSON.stringify(decisions.value)); if (history.value.length > 100) history.value.shift(); }
function undo() { const s = history.value.pop(); if (s) decisions.value = JSON.parse(s); }
function accept(c) { if (!c.target) return; snapshot(); decisions.value[c.header] = {target: c.target, origin: 'accepted', transform: decisions.value[c.header]?.transform || null}; }
function pick(c, target) {
  snapshot();
  decisions.value[c.header] = {target, origin: target === '' ? 'unused' : target === c.target ? 'accepted' : 'override', transform: target ? decisions.value[c.header]?.transform || null : null};
}
function unused(c) { pick(c, ''); }
const shown = computed(() => {
  const s = search.value.trim().toLowerCase();
  return (sel.value?.columns || []).filter(c => {
    const d = decisions.value[c.header];
    if (show.value === 'open' && d?.origin) return false;
    if (show.value === 'decided' && !d?.origin) return false;
    return !s || [c.header, c.target, d?.target, ...(c.samples || [])].join(' ').toLowerCase().includes(s);
  });
});
function acceptAllProposed(min = 0.8) {
  snapshot();
  for (const c of shown.value) if (c.status === 'proposed' && c.confidence >= min && !decisions.value[c.header]?.origin) decisions.value[c.header] = {target: c.target, origin: 'accepted', transform: null};
}
function unusedUndecided() { snapshot(); for (const c of shown.value) if (!decisions.value[c.header]?.origin) decisions.value[c.header] = {target: '', origin: 'unused', transform: null}; }

function onKey(e) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'z') { e.preventDefault(); undo(); return; }
  if (['INPUT', 'SELECT', 'TEXTAREA'].includes(e.target.tagName)) return;
  const list = shown.value;
  if (!list.length) return;
  if (e.key === 'ArrowDown' || e.key === 'j') { e.preventDefault(); cursor.value = Math.min(list.length - 1, cursor.value + 1); focusRow(); }
  else if (e.key === 'ArrowUp' || e.key === 'k') { e.preventDefault(); cursor.value = Math.max(0, cursor.value - 1); focusRow(); }
  else if (e.key === 'Enter') { e.preventDefault(); accept(list[cursor.value]); }
  else if (e.key.toLowerCase() === 'u') { e.preventDefault(); unused(list[cursor.value]); }
}
async function focusRow() { await nextTick(); document.querySelector(`[data-row="${cursor.value}"]`)?.focus(); }

// ---- summary and gate ----
const mappings = computed(() => Object.fromEntries(Object.entries(decisions.value).filter(([, d]) => d.origin).map(([h, d]) => [h, d.target])));
const transforms = computed(() => Object.fromEntries(Object.values(decisions.value).filter(d => d.target && d.transform?.kind).map(d => [d.target, d.transform])));
const counts = computed(() => {
  const out = {accepted: 0, override: 0, unused: 0, saved: 0, open: 0};
  for (const d of Object.values(decisions.value)) out[d.origin || 'open']++;
  return out;
});
// PG-L04: several columns may add into one summable component; any other
// field mapped twice is a duplicate.
const repeated = computed(() => {
  const seen = {}; const dup = new Set();
  for (const d of Object.values(decisions.value)) if (d.target) { if (seen[d.target]) dup.add(d.target); seen[d.target] = true; }
  return dup;
});
const duplicates = computed(() => new Set([...repeated.value].filter(t => !targetById.value[t]?.summable)));
const sums = computed(() => new Set([...repeated.value].filter(t => targetById.value[t]?.summable)));
const mappedTargets = computed(() => new Set(Object.values(decisions.value).filter(d => d.target).map(d => d.target)));
const fileType = computed(() => files.value.find(f => f.id === sel.value?.id)?.data_type || sel.value?.detected_data_type);
const needed = computed(() => {
  const n = ['employee_code'];
  const t = fileType.value;
  if (t === 'combined' || t === 'earnings') n.push('gross', 'total_deductions', 'net_paid');
  if (t === 'combined' || t === 'employee') n.push('name');
  if (t !== 'employee') n.push('period');
  n.push('location_name');
  return n;
});
const neededMet = computed(() => needed.value.filter(k => mappedTargets.value.has(k) || defaults.value[k]));
const conflicts = computed(() => duplicates.value.size);
const multi = computed(() => files.value.filter(f => !f.ignored).length > 1);
const body = () => ({mappings: mappings.value, transforms: transforms.value, defaults: Object.fromEntries(Object.entries(defaults.value).filter(([k, v]) => v && !mappedTargets.value.has(k)))});

async function saveDraft() {
  busy.value = true; error.value = null; issues.value = [];
  try { await api('/mapping/uploads/' + sel.value.id, {method: 'PATCH', body: body()}); notice.value = 'Draft mapping saved for ' + sel.value.filename + '.'; await loadBatch(); }
  catch (e) { error.value = e; issues.value = e.body?.errors || []; } finally { busy.value = false; }
}
// Columns decided by hand are learned as synonyms on convert (mapping_learning.go).
const learnedNote = ref('');
const traceNote = ref('');
async function convert(dryRun) {
  busy.value = true; error.value = null; issues.value = []; notice.value = ''; result.value = null; learnedNote.value = '';
  try {
    let r;
    if (multi.value) {
      await api('/mapping/uploads/' + sel.value.id, {method: 'PATCH', body: body()});
      r = await api('/mapping/batches/' + batch.value + '/convert', {method: 'POST', body: {waive: waive.value, dry_run: dryRun, name: tplForm.value.datasetName || undefined}});
    } else {
      r = await api('/mapping/uploads/' + sel.value.id + '/convert', {method: 'POST', body: {...body(), dry_run: dryRun, template_id: tplId.value || undefined, name: tplForm.value.datasetName || undefined}});
    }
    const traces = [...(r.summary?.sums || []).map(x => x.trace), ...(r.summary?.derived || [])];
    traceNote.value = traces.length ? 'Computed: ' + traces.join('; ') + '.' : '';
    if (dryRun) notice.value = `Valid: ${r.summary.employees} employee(s), ${r.summary.month_records} wage record(s) for ${r.summary.periods.join(', ')}. Nothing saved yet.`;
    else {
      result.value = r.dataset;
      notice.value = `Dataset “${r.dataset.name}” created through the template parser: ${r.dataset.employee_count} employee(s), ${r.dataset.month_record_count} record(s).`;
      const n = r.learned?.new || 0;
      learnedNote.value = n ? `Saved ${n} new mapping${n === 1 ? '' : 's'} for next time` : '';
      await refreshDatasets().catch(() => {});
      setRunDataset(r.dataset.id);
      emit('converted', r.dataset);
      await loadBatch();
    }
  } catch (e) { error.value = e; issues.value = e.body?.errors || []; if (e.code === 'packs_missing') packStatus.value = e.body.pack_status; }
  finally { busy.value = false; }
}
async function saveTemplate() {
  busy.value = true; error.value = null;
  try {
    const b = {mappings: mappings.value, transforms: transforms.value, defaults: body().defaults, effective_from: tplForm.value.effective_from || undefined,
      note: tplForm.value.note, source_file: sel.value.filename, source_sheet: sel.value.sheet, header_row: sel.value.header_row, columns: sel.value.columns.map(c => c.header)};
    let t;
    if (tplForm.value.mode === 'replace' && tplId.value) {
      const cur = templates.value.find(x => x.id === tplId.value);
      if (!window.confirm(`Replace “${cur?.name}”? This saves version ${cur?.version + 1}; version ${cur?.version} stays available to restore.`)) { busy.value = false; return; }
      t = await api('/mapping/templates/' + tplId.value, {method: 'PUT', body: {...b, confirm: true, expected_version: cur?.version}});
    } else {
      t = await api('/mapping/templates', {method: 'POST', body: {...b, name: tplForm.value.name.trim()}});
    }
    tplId.value = t.id; notice.value = `Mapping template “${t.name}” saved as version ${t.version}.`;
    tplForm.value.note = '';
    await loadTemplates();
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
async function patchFile(f, patch) {
  try { await api('/mapping/uploads/' + f.id, {method: 'PATCH', body: patch}); await loadBatch(); } catch (e) { error.value = e; }
}
const pct = c => Math.round((c.confidence || 0) * 100);
const labelOf = id => targetById.value[id]?.label || id;
const statusLabel = o => ({accepted: 'Accepted suggestion', override: 'Your override', unused: 'Left unused', saved: 'Saved draft', '': 'Needs a decision'}[o || '']);
const TRANSFORMS = [['', 'None'], ['trim', 'Trim spaces'], ['date', 'Date parser'], ['split', 'Split'], ['merge', 'Merge with another column'], ['month_year', 'Month + year → period'], ['lookup', 'Lookup table']];
function setTransform(c, field, value) {
  const d = decisions.value[c.header];
  const t = {...(d.transform || {kind: ''}), [field]: value};
  if (field === 'kind' && value === 'lookup' && !t.table) t.table = {};
  d.transform = t.kind ? t : null;
}
function lookupText(d) { return Object.entries(d.transform?.table || {}).map(([k, v]) => `${k}=${v}`).join('; '); }
function setLookup(c, text) {
  const table = {};
  for (const part of text.split(';')) { const [k, v] = part.split('='); if (k?.trim() && v !== undefined) table[k.trim()] = v.trim(); }
  setTransform(c, 'table', table);
}
</script>

<template>
  <div class="r-stack" data-test="mapping-step" @keydown="onKey">
    <!-- CL-RUN-05 upload intake -->
    <section class="r-card r-raised" aria-labelledby="mp-in-h">
      <h2 id="mp-in-h">Upload and classify your own files</h2>
      <p class="r-small r-muted">Any XLSX or CSV export: payroll, employee master, attendance or accidents. Each file is classified and its columns are proposed for review. Files in the Records template can still be uploaded directly in Sources.</p>
      <div class="r-row">
        <input ref="fileInput" type="file" accept=".xlsx,.csv,.txt,.xls,.xlsb,.ods,.docx,.html,.htm,.pdf" multiple aria-label="Files to map" data-test="map-file" />
        <button type="button" class="r-btn r-primary" :disabled="uploading || !can('mapping.write')" @click="upload">{{ uploading ? 'Reading…' : 'Upload and classify' }}</button>
      </div>
      <details v-if="attCodes" class="r-small" data-test="att-codes"><summary>Attendance codes ({{ Object.keys(attCodes.codes).length }})</summary>
        <p class="r-xs r-muted">Every day column reads these codes. Records codes: {{ attCodes.records_codes.join(', ') }}.</p>
        <ul class="r-xs mp-codes"><li v-for="(to, code) in attCodes.codes" :key="code"><strong>{{ code }}</strong> → {{ to }}<template v-if="attCodes.organisation?.[code]"> (yours)</template></li></ul>
        <div v-if="can('mapping.write')" class="rv-form-row">
          <label class="r-field"><span class="r-label">Code</span><input v-model="attNew.code" type="text" maxlength="8" data-test="att-code"></label>
          <label class="r-field"><span class="r-label">Means</span><select v-model="attNew.to" data-test="att-to"><option v-for="c in attCodes.records_codes" :key="c" :value="c">{{ c }}</option></select></label>
          <button type="button" class="r-btn r-sm" :disabled="!attNew.code.trim()" @click="addAttCode">Add code</button>
        </div>
      </details>
      <details class="r-small" data-test="upload-options"><summary>Sheet and header row (optional)</summary>
        <div class="rv-form-row">
          <label class="r-field"><span class="r-label">Sheet name</span><input v-model="uploadOpts.sheet" type="text" maxlength="80" placeholder="Largest sheet" data-test="upload-sheet"></label>
          <label class="r-field"><span class="r-label">Header row</span><input v-model="uploadOpts.header_row" type="number" min="1" max="20" placeholder="Detected" data-test="upload-header-row"></label>
        </div>
        <p class="r-xs r-muted">Leave blank to detect: title and period rows above the column names are skipped. You can change the header row after upload.</p>
      </details>
      <div v-if="files.length" class="r-table-wrap r-section" tabindex="0" role="region" aria-label="Upload intake">
        <table class="r-table" data-test="intake-table">
          <thead><tr><th scope="col">file_path</th><th scope="col">file_type</th><th scope="col">detected_data_type</th><th scope="col">site_tags</th><th scope="col">auto_process_eligible</th><th scope="col">ocr_needed</th><th scope="col">notes</th><th scope="col"></th></tr></thead>
          <tbody><tr v-for="f in files" :key="f.id" :class="{'r-muted': f.ignored}">
            <td><strong>{{ f.file_name }}</strong><br><span class="r-xs r-muted">{{ f.file_path }} · {{ f.row_count }} rows</span></td>
            <td>{{ f.file_type }}</td>
            <td><select :value="f.data_type" :aria-label="'Data type of ' + f.file_name" @change="patchFile(f, {data_type: $event.target.value})">
              <option v-for="t in ['employee', 'earnings', 'attleave', 'accident', 'combined']" :key="t" :value="t">{{ DATA_TYPE_LABEL[t] }}</option><option v-if="f.data_type === 'unknown'" value="unknown">Unknown</option></select>
              <span v-if="f.data_type_overridden" class="r-xs r-muted"> (override of {{ DATA_TYPE_LABEL[f.detected_data_type] }})</span></td>
            <td><input :value="f.site_tags.join(', ')" :aria-label="'Site tags of ' + f.file_name" @change="patchFile(f, {site_tags: $event.target.value.split(',').map(s => s.trim()).filter(Boolean)})" /></td>
            <td>{{ f.auto_process_eligible }}</td><td>{{ f.ocr_needed }}</td><td class="r-xs">{{ f.notes || '—' }}<span v-if="f.draft_saved" class="r-badge r-ok">mapping saved</span></td>
            <td class="r-nowrap"><button type="button" class="r-btn r-sm" :disabled="f.ignored" @click="openFile(f.id)">Map</button>
              <button type="button" class="r-link-btn r-xs" @click="patchFile(f, {ignored: !f.ignored})">{{ f.ignored ? 'Include' : 'Ignore' }}</button></td>
          </tr></tbody>
        </table>
      </div>
      <div v-if="packStatus" class="r-row r-section r-small" data-test="pack-status">
        <span v-for="p in packStatus.packs" :key="p.data_type" class="r-badge" :class="p.status === 'missing' ? 'r-warn' : 'r-ok'">{{ DATA_TYPE_LABEL[p.data_type] }}: {{ p.status }}</span>
        <label v-for="t in ['attleave', 'accident']" :key="t" class="r-check r-xs"><input type="checkbox" :value="t" v-model="waive" @change="loadBatch" /> Waive {{ DATA_TYPE_LABEL[t].toLowerCase() }}</label>
      </div>
    </section>

    <ApiAlert :error="error" @dismiss="error = null" />
    <div v-if="issues.length" class="r-card" role="alert" data-test="map-issues">
      <h3 class="r-m0">Problems to fix ({{ issues.length }})</h3>
      <ul class="r-small"><li v-for="(x, i) in issues.slice(0, 50)" :key="i"><strong>{{ x.sheet }}<template v-if="x.row"> row {{ x.row }}</template><template v-if="x.column"> · {{ x.column }}</template></strong>: {{ x.message }}</li></ul>
    </div>
    <p v-if="notice" class="r-alert r-ok r-small" role="status"><span class="r-alert-icon" aria-hidden="true">✓</span><span>{{ notice }}</span></p>
    <p v-if="aiNote" class="r-alert r-info r-small" role="status" data-test="ai-mapping-note"><span>{{ aiNote }}</span></p>
    <p v-if="learnedNote" class="r-alert r-info r-small" role="status" data-test="learned-toast"><span>{{ learnedNote }} — <RLink :to="P.templates + '?tab=synonyms'">review</RLink></span></p>
    <p v-if="result" class="r-small">Next: <RLink :to="P.run('source-review')">review the dataset</RLink> or <RLink :to="P.run('validation')">run mandatory checks</RLink>.</p>

    <!-- mapping workspace -->
    <section v-if="sel" class="r-card r-flush" aria-labelledby="mp-ws-h">
      <div class="r-card-head">
        <h2 id="mp-ws-h">{{ sel.filename }} <span class="r-xs r-muted">sheet {{ sel.sheet }} · header row {{ sel.header_row }} · {{ sel.row_count }} rows</span></h2>
        <span class="r-badge r-accent">{{ DATA_TYPE_LABEL[fileType] || fileType }}</span>
      </div>
      <div class="r-card-body">
        <p v-if="sel.recognition?.matched" class="r-small r-muted">Recognised as <strong>{{ sel.recognition.register_type }}</strong> ({{ sel.recognition.act_category }}, {{ sel.recognition.match_pct }}% of its fingerprint columns; owner reference, unverified).</p>
        <div v-if="sel.sheet_choices?.length > 1" class="mp-toolbar" data-test="sheet-switch">
          <label class="r-field r-m0"><span class="r-label">Sheet</span>
            <select :value="sel.sheet" :disabled="sheetBusy || !uploadedFiles.has(sel.id)" aria-label="Sheet" @change="switchSheet($event.target.value)">
              <option v-for="c in sel.sheet_choices" :key="c.sheet" :value="c.sheet">{{ c.sheet.trim() || '(unnamed)' }} · {{ c.payroll_columns }} payroll / {{ c.matched_columns }} known columns · {{ c.rows }} rows</option>
            </select></label>
          <span class="r-xs r-muted">Chosen because its columns look most like a wage register, not because it is the largest.</span>
        </div>
        <div v-if="sel.header_candidates?.length" class="mp-toolbar" data-test="header-row">
          <label class="r-field r-m0"><span class="r-label">Header row</span>
            <select :value="sel.header_row" :disabled="headerBusy" aria-label="Header row" @change="setHeaderRow($event.target.value)">
              <option v-for="h in sel.header_candidates" :key="h.row" :value="h.row">Row {{ h.row }}: {{ h.preview.join(' · ') || '(empty)' }}</option>
            </select></label>
          <span class="r-xs r-muted">{{ sel.header_chosen ? 'Chosen' : 'Detected' }}; changing it re-reads the columns and clears the unsaved decisions.</span>
        </div>
        <div class="mp-toolbar">
          <label class="r-field r-m0"><span class="r-sr">Saved mapping</span>
            <select v-model="tplId" aria-label="Apply a saved mapping" @change="applyTemplate"><option value="">No saved mapping</option><option v-for="t in templates" :key="t.id" :value="t.id">{{ t.name }} v{{ t.version }}{{ t.approved ? ' ✓' : '' }}</option></select></label>
          <span v-for="m in sel.template_matches" :key="m.id" class="r-xs"><button type="button" class="r-link-btn" @click="tplId = m.id; applyTemplate()">Use “{{ m.name }}” ({{ m.overlap_pct }}% match)</button></span>
        </div>
        <p v-if="sel.template?.drift?.changed" class="r-alert r-warn r-small" data-test="drift"><span class="r-alert-icon" aria-hidden="true">!</span><span>This file differs from “{{ sel.template.name }}” v{{ sel.template.version }}: new columns {{ sel.template.drift.new_in_file.join(', ') || 'none' }}; missing {{ sel.template.drift.missing_in_file.join(', ') || 'none' }}<template v-if="sel.template.drift.renamed?.length">; renamed {{ sel.template.drift.renamed.map(r => r.from + ' → ' + r.to).join(', ') }}</template>. Review those columns; nothing is accepted silently.</span></p>
        <p v-if="sel.template?.drift?.new_empty_columns" class="r-xs r-muted" data-test="drift-empty">{{ sel.template.drift.new_empty_columns }} new column(s) have no values and are not counted as drift.</p>
        <p v-if="traceNote" class="r-small" data-test="trace-note">{{ traceNote }}</p>
        <div class="mp-toolbar">
          <input type="search" v-model="search" placeholder="Search columns, fields or values" aria-label="Search columns" />
          <select v-model="show" aria-label="Show"><option value="all">All columns</option><option value="open">Needs a decision</option><option value="decided">Decided</option></select>
          <button type="button" class="r-btn r-sm" @click="acceptAllProposed(0.8)">Accept all proposals ≥ 80%</button>
          <button type="button" class="r-btn r-sm r-ghost" @click="unusedUndecided">Leave undecided unused</button>
          <button type="button" class="r-btn r-sm r-ghost" :disabled="!history.length" @click="undo">Undo</button>
        </div>
        <p class="r-xs r-muted">Keyboard: ↑ ↓ select a column, Enter accepts its proposal, U leaves it unused, Ctrl+Z undoes. {{ counts.accepted }} accepted · {{ counts.override }} overrides · {{ counts.unused }} unused · {{ counts.open }} open.</p>
      </div>
      <div class="mp-row mp-head" aria-hidden="true"><span>Source column and values</span><span>Proposed field</span><span>Your decision</span></div>
      <div role="list" aria-label="Columns">
        <div v-for="(c, i) in shown" :key="c.header" role="listitem" class="mp-row" :class="{sel: i === cursor, done: decisions[c.header]?.origin}" :data-row="i" :data-header="c.header" tabindex="0" @focus="cursor = i">
          <div><strong>{{ c.header }}</strong> <span class="r-xs r-muted">{{ c.filled }}/{{ sel.row_count }} filled</span>
            <div class="mp-samples"><span v-for="s in c.samples" :key="s" :title="s">{{ s }}</span><span v-if="!c.samples.length" class="rv-blank">no values</span></div></div>
          <div>
            <span v-if="c.target" class="r-small"><strong>{{ labelOf(c.target) }}</strong> <span class="r-mono r-xs">{{ c.target }}</span></span>
            <span v-else-if="c.status === 'ambiguous'" class="r-small"><strong>Ambiguous</strong></span>
            <span v-else-if="c.status === 'conflict'" class="r-small"><strong>Conflict</strong></span>
            <span v-else-if="c.status === 'unused'" class="r-small">Left unused by the saved mapping</span>
            <span v-else class="r-small r-muted">No proposal</span>
            <AiMappingHint v-if="!c.target && aiSugg[c.header]" :sg="aiSugg[c.header]" :chosen="decisions[c.header]?.target || ''" @use="t => pick(c, t)" /><!-- workstream AI -->
            <div class="r-row r-xs"><span class="r-badge" :class="SOURCE_CLASS[c.source]">{{ SOURCE_LABEL[c.source] }}</span>
              <span v-if="c.confidence" :title="'Rule strength ' + pct(c) + '%'"><span class="mp-conf"><i :style="{width: pct(c) + '%'}"></i></span> {{ pct(c) }}%</span></div>
            <p class="r-xs r-muted r-m0">{{ c.rationale }}</p>
            <div v-if="c.candidates?.length" class="r-row r-xs">Candidates: <button v-for="t in c.candidates" :key="t" type="button" class="r-link-btn" @click="pick(c, t)">{{ t }}</button></div>
          </div>
          <div class="mp-decision">
            <select :value="decisions[c.header]?.origin ? decisions[c.header].target : '__open'" :aria-label="'Field for ' + c.header" :class="{'r-err-text': duplicates.has(decisions[c.header]?.target)}" @change="pick(c, $event.target.value === '__open' ? decisions[c.header].target : $event.target.value)">
              <option value="__open" disabled>Choose…</option>
              <option value="">Leave unused</option>
              <optgroup v-for="(list, g) in groups" :key="g" :label="DATA_TYPE_LABEL[g] || g"><option v-for="t in list" :key="t.id" :value="t.id">{{ t.label }} ({{ t.id }}){{ t.required || t.owner_mandatory ? ' *' : '' }}</option></optgroup>
            </select>
            <div class="r-row r-xs">
              <button v-if="c.target && decisions[c.header]?.target !== c.target" type="button" class="r-btn r-sm" @click="accept(c)">Accept proposal</button>
              <span :class="decisions[c.header]?.origin === 'override' ? 'r-badge r-warn' : decisions[c.header]?.origin ? 'r-badge r-ok' : 'r-badge r-outline'">{{ statusLabel(decisions[c.header]?.origin) }}</span>
              <span v-if="duplicates.has(decisions[c.header]?.target)" class="r-badge r-err">Duplicate field</span>
              <span v-if="sums.has(decisions[c.header]?.target)" class="r-badge r-info" data-test="sum-badge" :title="'Added with the other columns mapped to ' + decisions[c.header].target">Adds into {{ decisions[c.header].target }} (sum)</span>
              <button v-if="decisions[c.header]?.target" type="button" class="r-link-btn" :aria-expanded="transformFor === c.header" @click="transformFor = transformFor === c.header ? '' : c.header">Transform{{ decisions[c.header]?.transform?.kind ? ': ' + decisions[c.header].transform.kind : '' }}</button>
            </div>
            <div v-if="transformFor === c.header && decisions[c.header]?.target" class="r-soft-card r-stack r-xs">
              <label class="r-field"><span class="r-label">Transform</span><select :value="decisions[c.header].transform?.kind || ''" @change="setTransform(c, 'kind', $event.target.value)"><option v-for="[k, l] in TRANSFORMS" :key="k" :value="k">{{ l }}</option></select></label>
              <label v-if="decisions[c.header].transform?.kind === 'date'" class="r-field"><span class="r-label">Format</span><select :value="decisions[c.header].transform.format || ''" @change="setTransform(c, 'format', $event.target.value)"><option value="" disabled>Choose</option><option v-for="f in ['DD-MM-YYYY', 'DD/MM/YYYY', 'DD.MM.YYYY', 'MM/DD/YYYY', 'DD-Mon-YYYY', 'Mon-YYYY', 'MM/YYYY']" :key="f">{{ f }}</option></select></label>
              <template v-if="decisions[c.header].transform?.kind === 'split'"><label class="r-field"><span class="r-label">Separator</span><input :value="decisions[c.header].transform.sep || ''" @input="setTransform(c, 'sep', $event.target.value)" /></label><label class="r-field"><span class="r-label">Part</span><input type="number" min="1" :value="decisions[c.header].transform.part || 1" @input="setTransform(c, 'part', Number($event.target.value))" /></label></template>
              <label v-if="['merge', 'month_year'].includes(decisions[c.header].transform?.kind)" class="r-field"><span class="r-label">{{ decisions[c.header].transform.kind === 'merge' ? 'Merge with column' : 'Year column' }}</span><select :value="decisions[c.header].transform.with || ''" @change="setTransform(c, 'with', $event.target.value)"><option value="" disabled>Choose</option><option v-for="h in sel.columns" :key="h.header" :value="h.header">{{ h.header }}</option></select></label>
              <label v-if="decisions[c.header].transform?.kind === 'lookup'" class="r-field"><span class="r-label">Lookup (value=replacement; …)</span><input :value="lookupText(decisions[c.header])" placeholder="Male=M; Female=F" @change="setLookup(c, $event.target.value)" /></label>
            </div>
          </div>
        </div>
        <p v-if="!shown.length" class="r-card-body r-small r-muted">No column matches the search.</p>
      </div>
      <div class="r-card-body r-stack">
        <div class="rv-form-row">
          <label v-if="!mappedTargets.has('period')" class="r-field"><span class="r-label">Wage period for every row</span><input v-model="defaults.period" placeholder="YYYY-MM" pattern="\d{4}-\d{2}" /></label>
          <div v-if="!mappedTargets.has('location_name')" class="r-field"><span class="r-label">Location for every row</span>
            <LocationPicker v-model="defaults.location_name" value-key="name" label="Location for every row" /></div>
        </div>
        <p class="r-small" data-test="map-gate"><strong>Mandatory mapped: {{ neededMet.length }}/{{ needed.length }}</strong> · Conflicts: {{ conflicts }}<template v-if="neededMet.length < needed.length"> · missing {{ needed.filter(k => !neededMet.includes(k)).join(', ') }}</template></p>
        <div class="r-row rv-sticky-actions">
          <button type="button" class="r-btn" :disabled="busy" @click="saveDraft">Save draft</button>
          <button type="button" class="r-btn" :disabled="busy || conflicts > 0" @click="convert(true)">Validate</button>
          <button type="button" class="r-btn r-primary" :disabled="busy || conflicts > 0 || !can('source.write')" @click="convert(false)">{{ multi ? 'Convert all files to a dataset' : 'Convert to a dataset' }}</button>
          <label class="r-field r-m0"><span class="r-sr">Dataset name</span><input v-model="tplForm.datasetName" placeholder="Dataset name (optional)" /></label>
        </div>
        <fieldset class="r-soft-card r-stack" aria-labelledby="mp-tpl-h">
          <legend id="mp-tpl-h" class="r-label">Save as a mapping template</legend>
          <div class="r-checks"><label class="r-check"><input type="radio" value="new" v-model="tplForm.mode" /> Save new</label><label class="r-check"><input type="radio" value="replace" v-model="tplForm.mode" :disabled="!tplId" /> Replace the applied template (new version)</label></div>
          <div class="rv-form-row">
            <label v-if="tplForm.mode === 'new'" class="r-field"><span class="r-label">Name</span><input v-model="tplForm.name" maxlength="120" /></label>
            <label class="r-field"><span class="r-label">Effective from</span><input v-model="tplForm.effective_from" placeholder="YYYY-MM" /></label>
            <label class="r-field"><span class="r-label">Version note</span><input v-model="tplForm.note" maxlength="500" /></label>
          </div>
          <div class="r-row"><button type="button" class="r-btn" :disabled="busy || !can('mapping.write') || (tplForm.mode === 'new' && !tplForm.name.trim())" @click="saveTemplate">{{ tplForm.mode === 'new' ? 'Save mapping template' : 'Replace with a new version' }}</button>
            <RLink :to="P.templates" class="r-small">Manage templates, versions and synonyms</RLink></div>
        </fieldset>
      </div>
    </section>
    <OcrReview />
    <BulkUploadCard kind="synonyms" />
  </div>
</template>

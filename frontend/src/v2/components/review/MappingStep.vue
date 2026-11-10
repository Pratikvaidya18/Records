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
import {refreshDatasets, refreshLocations, setRunDataset, store, run} from '../../store.js';
import {useUnsaved} from '../../workContext.js';
import {SOURCE_LABEL, SOURCE_CLASS, DATA_TYPE_LABEL, mappingHistory, undoMapping} from '../../review.js';
const saved = ref(null); // saved-change history of the open file (server side)

const emit = defineEmits(['converted']);
const batch = ref('');
const files = ref([]);           // intake rows (GET /mapping/batches/:id)
const packStatus = ref(null);
const waive = ref([]);
const sel = ref(null);           // the open file's mapping view
const decisions = ref({});       // header → {target, origin, transform}
const history = ref([]);         // undo stack
const defaults = ref({period: '', location_name: ''});
// Decisions not yet saved as a draft or converted: switching client or
// leaving asks first (DESIGN_SYSTEM: "Changes warn before discarding").
const baseline = ref('');
const fingerprint = () => JSON.stringify({d: decisions.value, defaults: defaults.value});
useUnsaved('mapping', 'Field mapping decisions not saved as a draft', () => Boolean(sel.value) && fingerprint() !== baseline.value);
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
onMounted(() => {
  loadTemplates(); refreshLocations().catch(() => {});
  // Coming back to this client: reopen the intake batch it was working on.
  if (run.mappingBatch && !batch.value) { batch.value = run.mappingBatch; loadBatch(); }
});

async function upload() {
  const list = [...(fileInput.value?.files || [])];
  if (!list.length) return;
  uploading.value = true; error.value = null; issues.value = []; notice.value = '';
  try {
    for (const f of list) {
      const form = new FormData();
      form.append('file', f);
      if (batch.value) form.append('batch_id', batch.value);
      const v = await api('/mapping/uploads', {method: 'POST', form});
      batch.value = v.batch_id; run.mappingBatch = v.batch_id;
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
function openView(v) {
  sel.value = v;
  const d = initialDecisions(v);
  // A heading the dictionary, a saved synonym or a template already knows
  // is taken. A weaker guess stays open so the person can confirm it.
  if (!Object.keys(v.draft?.mappings || {}).length) {
    for (const c of v.columns || []) {
      if (d[c.header]?.origin) continue;
      if (c.status === 'proposed' && c.target && Number(c.confidence) >= 0.8) d[c.header] = {target: c.target, origin: 'accepted', transform: null};
    }
  }
  decisions.value = d; history.value = []; result.value = null; issues.value = [];
  defaults.value = {period: v.draft?.defaults?.period || '', location_name: v.draft?.defaults?.location_name || ''};
  baseline.value = fingerprint();
  tplId.value = v.template?.id || '';
  cursor.value = 0;
  show.value = 'open';
  loadSaved();
}
async function loadSaved() {
  if (!sel.value) return;
  try { saved.value = await mappingHistory(sel.value.id); } catch { saved.value = null; }
}
async function undoSaved() {
  busy.value = true; error.value = null;
  try {
    const r = await undoMapping(sel.value.id);
    openView(await api('/mapping/uploads/' + sel.value.id));
    notice.value = 'Undid the saved change: ' + r.undone + '.';
    await loadBatch();
  } catch (e) { error.value = e; } finally { busy.value = false; }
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
async function askPerson(c) {
  const chosen = decisions.value[c.header]?.target || 'none';
  const notes = `Header “${c.header}” was suggested as ${c.target || 'nothing'} (${c.source || 'no source'}). I chose ${chosen}. Please confirm the right field before this is saved as a template.`;
  busy.value = true; error.value = null;
  try {
    await api('/service/requests', {method: 'POST', body: {type: 'other', title: ('Mapping help: ' + c.header).slice(0, 140), notes}});
    notice.value = 'A person on the Karma team has this question. You can keep mapping.';
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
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
const duplicates = computed(() => {
  const seen = {}; const dup = new Set();
  for (const d of Object.values(decisions.value)) if (d.target) { if (seen[d.target]) dup.add(d.target); seen[d.target] = true; }
  return dup;
});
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
  try { await api('/mapping/uploads/' + sel.value.id, {method: 'PATCH', body: body()}); baseline.value = fingerprint(); notice.value = 'Draft mapping saved for ' + sel.value.filename + '.'; await loadBatch(); await loadSaved(); }
  catch (e) { error.value = e; issues.value = e.body?.errors || []; } finally { busy.value = false; }
}
async function convert(dryRun) {
  busy.value = true; error.value = null; issues.value = []; notice.value = ''; result.value = null;
  try {
    let r;
    if (multi.value) {
      await api('/mapping/uploads/' + sel.value.id, {method: 'PATCH', body: body()});
      r = await api('/mapping/batches/' + batch.value + '/convert', {method: 'POST', body: {waive: waive.value, dry_run: dryRun, name: tplForm.value.datasetName || undefined}});
    } else {
      r = await api('/mapping/uploads/' + sel.value.id + '/convert', {method: 'POST', body: {...body(), dry_run: dryRun, template_id: tplId.value || undefined, name: tplForm.value.datasetName || undefined}});
    }
    if (dryRun) notice.value = `Valid: ${r.summary.employees} employee(s), ${r.summary.month_records} wage record(s) for ${r.summary.periods.join(', ')}. Nothing saved yet.`;
    else {
      result.value = r.dataset; baseline.value = fingerprint();
      notice.value = `Dataset “${r.dataset.name}” created through the template parser: ${r.dataset.employee_count} employee(s), ${r.dataset.month_record_count} record(s).`;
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
      note: tplForm.value.note, source_file: sel.value.filename, source_sheet: sel.value.sheet};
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
const knownLocations = computed(() => {
  const s = new Set();
  for (const l of store.locations || []) {
    if (l.name) s.add(String(l.name).trim().toLowerCase());
    if (l.code) s.add(String(l.code).trim().toLowerCase());
  }
  return s;
});
function unmatchedLocations(c) {
  const target = decisions.value[c.header]?.target;
  if (target !== 'location_name') return [];
  const table = decisions.value[c.header]?.transform?.kind === 'lookup' ? decisions.value[c.header].transform.table || {} : {};
  const replaced = new Map(Object.entries(table).map(([k, v]) => [String(k).trim().toLowerCase(), String(v || '').trim().toLowerCase()]));
  const vals = c.values?.length ? c.values : (c.samples || []);
  return vals.filter(v => {
    const key = String(v).trim().toLowerCase();
    if (!key) return false;
    if (knownLocations.value.has(key)) return false;
    const to = replaced.get(key);
    return !(to && knownLocations.value.has(to));
  });
}
function matchLocation(c, from, to) {
  snapshot();
  const d = decisions.value[c.header];
  if (!d) return;
  const table = {...(d.transform?.kind === 'lookup' ? d.transform.table : {})};
  if (to) table[from] = to; else delete table[from];
  d.transform = Object.keys(table).length ? {kind: 'lookup', table} : null;
}
const locationGaps = computed(() => (sel.value?.columns || []).reduce((n, c) => n + unmatchedLocations(c).length, 0));
const matchedRows = computed(() => (sel.value?.columns || []).filter(c => decisions.value[c.header]?.origin && decisions.value[c.header].origin !== 'override'));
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
      <h2 id="mp-in-h">Upload the file you already have</h2>
      <p class="r-small r-muted">Upload the payroll or attendance file you already have. Headings in the synonym list are matched. You only see the ones it does not know.</p>
      <div class="r-row">
        <input ref="fileInput" type="file" accept=".xlsx,.csv,.txt" multiple aria-label="Files to map" data-test="map-file" />
        <button type="button" class="r-btn r-primary" :disabled="uploading || !can('mapping.write')" @click="upload">{{ uploading ? 'Reading…' : 'Upload and match' }}</button>
      </div>
      <div v-if="files.length" class="r-stack r-section" data-test="intake-table">
        <article v-for="f in files" :key="f.id" class="r-soft-card" :class="{'r-muted': f.ignored}">
          <strong>{{ f.file_name }}</strong>
          <p class="r-small r-m0">Read as {{ DATA_TYPE_LABEL[f.data_type] || f.data_type }} · {{ f.row_count }} rows. <button type="button" class="r-btn r-sm" :disabled="f.ignored" @click="openFile(f.id)">Review columns</button>
            <button type="button" class="r-link-btn r-xs" @click="patchFile(f, {ignored: !f.ignored})">{{ f.ignored ? 'Include' : 'Ignore this file' }}</button></p>
        </article>
      </div>
      <div v-if="packStatus" class="r-section r-small" data-test="pack-status">
        <p class="r-muted r-m0">Attendance or accident sheets are optional. A missing one does not stop the wage file.</p>
        <div class="r-row">
          <span v-for="p in packStatus.packs" :key="p.data_type" class="r-badge" :class="p.status === 'missing' ? 'r-warn' : 'r-ok'">{{ DATA_TYPE_LABEL[p.data_type] }}: {{ p.status }}</span>
        </div>
      </div>
    </section>

    <ApiAlert :error="error" @dismiss="error = null" />
    <div v-if="issues.length" class="r-card" role="alert" data-test="map-issues">
      <h3 class="r-m0">Problems to fix ({{ issues.length }})</h3>
      <ul class="r-small"><li v-for="(x, i) in issues.slice(0, 50)" :key="i"><strong>{{ x.sheet }}<template v-if="x.row"> row {{ x.row }}</template><template v-if="x.column"> · {{ x.column }}</template></strong>: {{ x.message }}</li></ul>
    </div>
    <p v-if="notice" class="r-alert r-ok r-small" role="status"><span class="r-alert-icon" aria-hidden="true">✓</span><span>{{ notice }}</span></p>
    <p v-if="result" class="r-small">Next: <RLink :to="P.run('source-review')">review the dataset</RLink> or <RLink :to="P.run('validation')">run mandatory checks</RLink>.</p>

    <!-- mapping workspace -->
    <section v-if="sel" class="r-card r-flush" aria-labelledby="mp-ws-h">
      <div class="r-card-head">
        <h2 id="mp-ws-h">{{ sel.filename }} <span class="r-xs r-muted">sheet {{ sel.sheet }} · header row {{ sel.header_row }} · {{ sel.row_count }} rows</span></h2>
        <span class="r-badge r-accent">{{ DATA_TYPE_LABEL[fileType] || fileType }}</span>
      </div>
      <div class="r-card-body">
        <p v-if="sel.recognition?.matched" class="r-small r-muted">Recognised as <strong>{{ sel.recognition.register_type }}</strong> ({{ sel.recognition.act_category }}, {{ sel.recognition.match_pct }}% of its fingerprint columns; owner reference, unverified).</p>
        <p v-if="counts.accepted" class="r-alert r-ok r-small" role="status" data-test="map-auto">The synonym list matched {{ counts.accepted }} of {{ sel.columns.length }} headings. {{ counts.open ? 'Choose a field only for the ' + counts.open + ' below.' : 'Nothing is left to choose.' }}</p>
        <ul v-if="matchedRows.length" class="r-small r-matched">
          <li v-for="c in matchedRows" :key="c.header"><strong>{{ c.header }}</strong> → {{ labelOf(decisions[c.header].target) }}</li>
        </ul>
        <div class="mp-toolbar">
          <select v-model="show" aria-label="Show"><option value="open">Only unmatched</option><option value="all">All columns</option><option value="decided">Already matched</option></select>
          <button type="button" class="r-btn r-sm" @click="acceptAllProposed(0.8)">Accept all proposals ≥ 80%</button>
          <button type="button" class="r-btn r-sm r-ghost" :disabled="!history.length" @click="undo">Undo</button>
        </div>
      </div>
      <div role="list" aria-label="Columns">
        <div v-for="(c, i) in shown" :key="c.header" role="listitem" class="mp-row" :class="{sel: i === cursor, done: decisions[c.header]?.origin}" :data-row="i" :data-header="c.header" tabindex="0" @focus="cursor = i">
          <div><strong>{{ c.header }}</strong>
            <div class="mp-samples"><span v-for="s in c.samples" :key="s" :title="s">{{ s }}</span></div></div>
          <div>
            <span v-if="c.target" class="r-small">Suggested: <strong>{{ labelOf(c.target) }}</strong></span>
            <span v-else class="r-small r-muted">Not in the synonym list</span>
            <div class="r-row r-xs"><span class="r-badge" :class="SOURCE_CLASS[c.source]">{{ SOURCE_LABEL[c.source] }}</span></div>
            <div v-if="c.candidates?.length" class="r-row r-xs"><button v-for="t in c.candidates" :key="t" type="button" class="r-link-btn" @click="pick(c, t)">{{ t }}</button></div>
          </div>
          <div class="mp-decision">
            <select :value="decisions[c.header]?.origin ? decisions[c.header].target : '__open'" :aria-label="'Field for ' + c.header" :class="{'r-err-text': duplicates.has(decisions[c.header]?.target)}" @change="pick(c, $event.target.value === '__open' ? decisions[c.header].target : $event.target.value)">
              <option value="__open" disabled>Choose a field</option>
              <option value="">Do not use this column</option>
              <optgroup v-for="(list, g) in groups" :key="g" :label="DATA_TYPE_LABEL[g] || g"><option v-for="t in list" :key="t.id" :value="t.id">{{ t.label }}</option></optgroup>
            </select>
            <div class="r-row r-xs">
              <button v-if="c.target && decisions[c.header]?.target !== c.target" type="button" class="r-btn r-sm" @click="accept(c)">Accept proposal</button>
              <span :class="decisions[c.header]?.origin === 'override' ? 'r-badge r-warn' : decisions[c.header]?.origin ? 'r-badge r-ok' : 'r-badge r-outline'">{{ statusLabel(decisions[c.header]?.origin) }}</span>
              <button v-if="can('service.request')" type="button" class="r-link-btn r-xs" data-test="map-ask-karma" :disabled="busy" :title="'Ask a person on the Karma team which field ' + c.header + ' is'" @click="askPerson(c)">Ask Karma</button>
            </div>
            <div v-if="unmatchedLocations(c).length" class="r-stack r-xs">
              <p class="r-xs r-warn">These place names are not in your locations. Match each one.</p>
              <div v-for="v in unmatchedLocations(c)" :key="v">
                <LocationPicker :model-value="decisions[c.header]?.transform?.table?.[v] || ''" value-key="name" :label="'Match ' + v" @update:model-value="matchLocation(c, v, $event)" />
              </div>
            </div>
          </div>
        </div>
        <p v-if="!shown.length" class="r-card-body r-small r-muted">Nothing left to match.</p>
      </div>
      <div class="r-card-body r-stack">
        <div class="rv-form-row">
          <label v-if="!mappedTargets.has('period')" class="r-field"><span class="r-label">Wage month for every row</span><input v-model="defaults.period" type="month" aria-label="Wage month" /><span class="r-xs r-muted">Pick the month. You do not type a code.</span></label>
          <div v-if="!mappedTargets.has('location_name')" class="r-field"><span class="r-label">Location for every row</span>
            <LocationPicker v-model="defaults.location_name" value-key="name" label="Location for every row" /></div>
        </div>
        <p class="r-small" data-test="map-gate"><strong>Mandatory mapped: {{ neededMet.length }}/{{ needed.length }}</strong> · Conflicts: {{ conflicts }} · Locations still unmatched: {{ locationGaps }}<template v-if="neededMet.length < needed.length"> · missing {{ needed.filter(k => !neededMet.includes(k)).join(', ') }}</template></p>
        <div class="r-row rv-sticky-actions">
          <button type="button" class="r-btn" :disabled="busy" @click="saveDraft">Save draft</button>
          <button v-if="saved?.can_undo" type="button" class="r-btn r-ghost" :disabled="busy" data-test="map-undo-saved" :title="'Undo: ' + saved.changes[0]?.summary" @click="undoSaved">Undo last saved change</button>
          <button type="button" class="r-btn" :disabled="busy || conflicts > 0 || locationGaps > 0" @click="convert(true)">Validate</button>
          <button type="button" class="r-btn r-primary" :disabled="busy || conflicts > 0 || locationGaps > 0 || !can('source.write')" @click="convert(false)">{{ multi ? 'Convert all files to a dataset' : 'Convert to a dataset' }}</button>
          <label class="r-field r-m0"><span class="r-sr">Dataset name</span><input v-model="tplForm.datasetName" placeholder="Dataset name (optional)" /></label>
        </div>
        <details v-if="saved?.changes?.length" class="r-small" data-test="map-saved-history"><summary>Saved changes ({{ saved.changes.length }})</summary>
          <ol><li v-for="c in saved.changes" :key="c.step">{{ c.summary }} — {{ c.changed_by_name || 'someone' }}, {{ new Date(c.changed_at).toLocaleString() }}</li></ol>
        </details>
        <details class="r-soft-card">
          <summary>Save these headings for the next file</summary>
          <fieldset class="r-stack" aria-labelledby="mp-tpl-h">
          <legend id="mp-tpl-h" class="r-label">Save as a mapping template</legend>
          <p class="r-xs r-muted">Next time, choose this template after upload and the same headings map again. If the file no longer matches, save a second template or replace this one. The previous version stays and can be restored.</p>
          <div class="r-checks"><label class="r-check"><input type="radio" value="new" v-model="tplForm.mode" /> Save as a second template</label><label class="r-check"><input type="radio" value="replace" v-model="tplForm.mode" :disabled="!tplId" /> Replace the template you applied</label></div>
          <div class="rv-form-row">
            <label v-if="tplForm.mode === 'new'" class="r-field"><span class="r-label">Name</span><input v-model="tplForm.name" maxlength="120" /></label>
            <label class="r-field"><span class="r-label">Effective from</span><input v-model="tplForm.effective_from" placeholder="YYYY-MM" /></label>
            <label class="r-field"><span class="r-label">Version note</span><input v-model="tplForm.note" maxlength="500" /></label>
          </div>
          <div class="r-row"><button type="button" class="r-btn" :disabled="busy || !can('mapping.write') || (tplForm.mode === 'new' && !tplForm.name.trim())" @click="saveTemplate">{{ tplForm.mode === 'new' ? 'Save mapping template' : 'Replace with a new version' }}</button>
            <RLink :to="P.templates" class="r-small">Manage templates, versions and synonyms</RLink></div>
          </fieldset>
        </details>
      </div>
    </section>
  </div>
</template>

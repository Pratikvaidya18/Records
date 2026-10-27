<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// GOV01 Simple register and layout builder (also ADM-TPL-03 mapping studio).
// Guided steps for a non-technical authorised operator: start → scope →
// sections and columns → bind fields → safe calculations → page setup →
// preview (real statutory renderer, synthetic data) → tests and validation →
// submit for approval. Autosave with server revisions, undo/redo, draft
// history with compare and restore. No code is ever evaluated: fields come
// from the server's canonical grammar and calculations are typed operations.
import {computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import FieldPicker from '../../components/gov/FieldPicker.vue';
import {api, ApiError, newIdempotencyKey} from '../../api.js';
import {route, navigate, setQuery} from '../../router.js';
import {can} from '../../nav.js';
import {g, clone, describeBinding, DOC_TYPES, ISSUE_TONE, STATUS_TEXT, STATUS_TONE, fmtDate} from '../../gov.js';

const props = defineProps({studio: {type: Boolean, default: false}});
const BASE = props.studio ? '/records/workspace/governance/templates/studio' : '/records/workspace/builder';
const STEPS = [
  ['start', 'Start'], ['scope', 'Scope'], ['columns', 'Sections and columns'], ['bind', 'Bind fields'], ['calc', 'Calculations'],
  ['page', 'Page setup'], ['preview', 'Preview'], ['test', 'Test and validate'], ['submit', 'Submit for approval'],
];
const write = computed(() => can('layout.write'));

// ---------- reference data ----------
const ref_ = reactive({fields: [], blocks: [], ops: [], codes: [], scope: {acts: {}, states: [], kinds: [], frequencies: [], regimes: [], doc_types: [], establishment_types: [], languages: {}}, presets: [], margins: []});
const testData = reactive({datasets: [], locations: []});
const orgs = ref([]);
const byBinding = computed(() => Object.fromEntries(ref_.fields.map(f => [f.binding, f])));
const numericFields = computed(() => ref_.fields.filter(f => f.numeric));

// ---------- list / start ----------
const layouts = ref([]);
const loading = ref(true);
const error = ref(null);
const notice = ref('');
const start = reactive({mode: '', title: '', q: '', state: '', act: '', source: '', form: '', results: [], picked: '', file: null, sheets: null, sheet: '', heading: 0, group: 0, busy: false});

async function loadRefs() {
  const [f, t] = await Promise.all([g('/fields'), g('/test-datasets')]);
  Object.assign(ref_, {fields: f.fields, blocks: f.blocks, ops: f.operations, codes: f.attendance_codes, scope: f.scope, presets: f.header_presets, margins: f.standard_margins_mm});
  Object.assign(testData, t);
  g('/orgs').then(r => { orgs.value = r.items || []; }).catch(() => {});
}
async function loadList() {
  const r = await g('/layouts');
  layouts.value = r.items || [];
}
// The library is fetched once and filtered here so that every word counts
// ("Karnataka wages" finds Karnataka wage registers), not the exact phrase.
const allFormats = ref([]);
// SOURCE_TEXT names where a format comes from, for the "start from" picker.
const SOURCE_TEXT = {owner_template_v3: 'Owner template', researched_official: 'Researched official form', karma_pack_v1: 'Karma registers pack',
  records_builder: 'Published builder layout', verified_official: 'Verified official form', layout: 'Builder layout (draft or published)'};
const sourceOf = f => f.source?.origin === 'layout' ? 'layout' : (SOURCE_TEXT[f.source?.origin] ? f.source.origin : 'library');
async function searchFormats() {
  if (!allFormats.value.length) {
    const [lib, lay] = await Promise.all([api('/library'), g('/layouts').catch(() => ({items: []}))]);
    // builder layouts (any status) can be copied too; their drafts are not in the library
    const own = (lay.items || []).map(l => ({id: l.id, layout: true, form_code: l.form_code, title: l.title, state: l.state, act_code: l.act_code, column_count: l.columns, source: {origin: 'layout'}}));
    allFormats.value = [...own, ...(lib.formats || [])];
  }
  const words = start.q.toLowerCase().split(/\s+/).filter(Boolean);
  const fc = start.form.trim().toLowerCase();
  start.results = allFormats.value.filter(f => (!start.state || f.state === start.state) && (!start.act || f.act_code === start.act) && (!start.source || sourceOf(f) === start.source)
    && (!fc || (f.form_code || '').toLowerCase().includes(fc))
    && words.every(w => [f.id, f.form_code, f.title, f.state, f.act_code, f.act].join(' ').toLowerCase().includes(w))).slice(0, 60);
}
const pickStates = computed(() => [...new Set(allFormats.value.map(f => f.state).filter(Boolean))].sort());
const pickActs = computed(() => [...new Set(allFormats.value.map(f => f.act_code).filter(Boolean))].sort());
watch(() => [start.state, start.act, start.source, start.form], () => searchFormats().catch(() => {}));
watch(() => start.mode, m => { if (m === 'copy' && !start.results.length) searchFormats().catch(e => { error.value = e; }); });
let qTimer;
watch(() => start.q, () => { clearTimeout(qTimer); qTimer = setTimeout(() => searchFormats().catch(() => {}), 250); });

// Library formats with no data bindings (bundles block them): fix one by one.
const needs = reactive({open: false, items: [], total: 0, q: '', busy: ''});
async function loadNeeds() {
  const r = await g('/library/needs-bindings' + (needs.q ? '?q=' + encodeURIComponent(needs.q) : ''));
  needs.items = r.items || []; needs.total = r.total || 0;
}
async function fixFormat(f) {
  if (f.layout_id) { open(f.layout_id, 'bind'); return; }
  // replacing a library format is never the default: say so and ask first
  if (!window.confirm(`Fix ${f.id} itself? Your draft will replace this library format for every organisation once it is approved and published from a date. To make a separate register instead, use "Start from an existing format".`)) return;
  needs.busy = f.id; error.value = null;
  try { const l = await g('/layouts', {method: 'POST', body: {start: 'copy', format_id: f.id, replace: true, confirm_replace: f.id}}); open(l.id, 'columns'); }
  catch (e) { if (e.body?.layout_id) open(e.body.layout_id, 'bind'); else error.value = e; }
  finally { needs.busy = ''; }
}
async function editPublished(item) {
  error.value = null;
  try {
    const l = await g('/layouts/' + encodeURIComponent(item.id));
    const pub = [...l.publications].filter(p => p.status === 'active').sort((x, y) => y.version - x.version)[0];
    if (!pub) { open(item.id); return; }
    await g(`/layouts/${encodeURIComponent(item.id)}/edit-published`, {method: 'POST', body: {publication_id: pub.id, expected_revision: l.revision}});
    notice.value = `A new draft was started from published version ${pub.version}. Your changes stay a draft until they are approved and published.`;
    open(item.id, 'scope');
  } catch (e) { error.value = e; }
}
async function createFrom(mode) {
  start.busy = true; error.value = null;
  try {
    const picked = allFormats.value.find(f => f.id === start.picked);
    const body = mode !== 'copy' ? {start: 'blank', title: start.title}
      : picked?.layout ? {start: 'layout', layout_id: picked.id, title: start.title} : {start: 'copy', format_id: start.picked, title: start.title};
    const l = await g('/layouts', {method: 'POST', body});
    open(l.id, 'scope');
  } catch (e) { error.value = e; } finally { start.busy = false; }
}
async function importSheets() {
  if (!start.file) return;
  start.busy = true; error.value = null;
  try {
    const fd = new FormData(); fd.append('file', start.file);
    if (start.sheet) { fd.append('sheet', start.sheet); fd.append('heading_row', String(start.heading || '')); if (start.group) fd.append('group_row', String(start.group)); if (start.title) fd.append('title', start.title); }
    const r = await api('/gov/layouts/import', {method: 'POST', form: fd});
    if (r.sheets) { start.sheets = r.sheets; start.sheet = r.sheets[0]?.name || ''; start.heading = r.sheets[0]?.heading_row || 1; }
    else open(r.id, 'bind');
  } catch (e) { error.value = e; } finally { start.busy = false; }
}
watch(() => start.sheet, n => { const s = start.sheets?.find(x => x.name === n); if (s) start.heading = s.heading_row || 1; });

// ---------- editor state ----------
const L = ref(null);           // layout from the server (meta)
const draft = ref(null);       // editable draft
const step = ref('scope');
const save = reactive({state: 'saved', rev: 0, conflict: null, at: null});
const undo = ref([]); const redo = ref([]);
let lastSnap = '', snapTimer = null, saveTimer = null, applying = false;

async function open(id, s) { navigate(`${BASE}?layout=${encodeURIComponent(id)}&step=${s || 'scope'}`); }
async function loadLayout(id) {
  loading.value = true; error.value = null;
  try {
    const l = await g('/layouts/' + encodeURIComponent(id));
    setLayout(l);
  } catch (e) { error.value = e; L.value = null; }
  finally { loading.value = false; }
}
function setLayout(l) {
  L.value = l; applying = true;
  draft.value = clone(l.draft);
  draft.value.local_labels = draft.value.local_labels || {};
  draft.value.entry.inspections ||= [];
  draft.value.entry.establishment_types ||= [];
  lastSnap = JSON.stringify(draft.value);
  save.rev = l.revision; save.state = 'saved'; save.conflict = null;
  setTimeout(() => { applying = false; }, 0);
}
watch(draft, () => {
  if (applying || !draft.value) return;
  save.state = 'unsaved';
  clearTimeout(snapTimer);
  snapTimer = setTimeout(snapshot, 500);
}, {deep: true});
function snapshot() {
  const now = JSON.stringify(draft.value);
  if (now === lastSnap) return;
  undo.value.push(lastSnap); if (undo.value.length > 100) undo.value.shift();
  redo.value = []; lastSnap = now;
  clearTimeout(saveTimer); saveTimer = setTimeout(autosave, 900);
}
function restoreSnap(s) { applying = true; draft.value = JSON.parse(s); lastSnap = s; setTimeout(() => { applying = false; }, 0); save.state = 'unsaved'; clearTimeout(saveTimer); saveTimer = setTimeout(autosave, 900); }
function doUndo() { snapshot(); if (!undo.value.length) return; redo.value.push(lastSnap); restoreSnap(undo.value.pop()); }
function doRedo() { if (!redo.value.length) return; undo.value.push(lastSnap); restoreSnap(redo.value.pop()); }
async function autosave(force) {
  if (!L.value || !write.value || save.conflict) return;
  snapshot();
  if (!force && save.state === 'saved') return;
  save.state = 'saving';
  try {
    const l = await g('/layouts/' + encodeURIComponent(L.value.id), {method: 'PUT', body: {expected_revision: save.rev, draft: draft.value, scope: scopeSel.scope, target_org_id: scopeSel.scope === 'org' ? scopeSel.org : ''}});
    L.value = l; save.rev = l.revision; save.at = new Date();
    save.state = JSON.stringify(draft.value) === lastSnap ? 'saved' : 'unsaved';
  } catch (e) {
    if (e.status === 409 && e.code === 'stale_revision') { save.state = 'conflict'; save.conflict = e.body; }
    else { save.state = 'error'; error.value = e; }
  }
}
async function keepMine() { save.conflict = null; save.rev = (await g('/layouts/' + encodeURIComponent(L.value.id))).revision; autosave(true); }
async function loadLatest() { await loadLayout(L.value.id); undo.value = []; redo.value = []; }
function onKeys(e) {
  if (!draft.value || !(e.ctrlKey || e.metaKey)) return;
  const tag = (e.target?.tagName || '').toLowerCase();
  if (e.key.toLowerCase() === 'z' && tag !== 'input' && tag !== 'textarea') { e.preventDefault(); e.shiftKey ? doRedo() : doUndo(); }
}
function beforeUnload(e) { if (save.state === 'unsaved' || save.state === 'saving') { e.preventDefault(); e.returnValue = ''; } }

const scopeSel = reactive({scope: 'global', org: ''});
watch(L, l => { if (l) { scopeSel.scope = l.scope; scopeSel.org = l.target_org_id || ''; } });
watch(() => [scopeSel.scope, scopeSel.org], () => { if (L.value && (scopeSel.scope !== L.value.scope || (scopeSel.org || '') !== (L.value.target_org_id || ''))) { save.state = 'unsaved'; clearTimeout(saveTimer); saveTimer = setTimeout(() => autosave(true), 600); } });

// ---------- steps ----------
const stepIdx = computed(() => STEPS.findIndex(s => s[0] === step.value));
function go(s) { step.value = s; setQuery({step: s}); }
function next(d = 1) { const i = Math.min(Math.max(stepIdx.value + d, 0), STEPS.length - 1); go(STEPS[i][0]); }

// ---------- columns ----------
const cols = computed(() => draft.value?.entry.columns || []);
function newKey() {
  const used = new Set(cols.value.map(c => c.key));
  for (let i = cols.value.length + 1; ; i++) { const k = 'c' + String(i).padStart(2, '0'); if (!used.has(k)) return k; }
}
function addColumn(c = {}) {
  draft.value.entry.columns.push({key: newKey(), label: c.label || '', group: c.group || '', number: String(draft.value.entry.columns.length + 1), binding: c.binding || '', confidence: c.binding ? 1 : 0, repeat: c.repeat || ''});
  if (!c.label) nextTick(() => { const ins = document.querySelectorAll('input[aria-label$=" heading"]'); ins[ins.length - 1]?.focus(); });
}
function addBlock(b) { for (const c of b.columns) addColumn(c); renumber(); notice.value = `Added ${b.columns.length} columns from “${b.label}”.`; }
function removeColumn(i) {
  const k = cols.value[i].key;
  draft.value.entry.columns.splice(i, 1);
  delete draft.value.local_labels[k];
}
function move(i, d) { const a = draft.value.entry.columns; const j = i + d; if (j < 0 || j >= a.length) return; [a[i], a[j]] = [a[j], a[i]]; }
function renumber() { draft.value.entry.columns.forEach((c, i) => { c.number = String(i + 1); }); }
const dragFrom = ref(-1);
function onDrop(i) { const a = draft.value.entry.columns; if (dragFrom.value < 0 || dragFrom.value === i) return; const [x] = a.splice(dragFrom.value, 1); a.splice(i, 0, x); dragFrom.value = -1; }
const groupsList = computed(() => [...new Set(cols.value.map(c => c.group).filter(Boolean))]);

// ---------- binding ----------
const picker = reactive({open: false, target: null, numeric: false, header: false, title: ''});
function pick(target, opts = {}) { Object.assign(picker, {open: true, target, numeric: !!opts.numeric, header: !!opts.header, title: opts.title || 'Choose a field'}); }
function onPick(b) {
  const t = picker.target;
  if (t.type === 'col') { const c = draft.value.entry.columns.find(x => x.key === t.key); if (c) { c.binding = b; c.confidence = 1; if (/^att\.day:/.test(b)) c.repeat = 'days'; } }
  else if (t.type === 'header') draft.value.entry.header_fields[t.i].binding = b;
  else if (t.type === 'calc') calc.args[t.i] = b;
  picker.open = false;
}
const unbound = computed(() => cols.value.filter(c => !c.binding));
const unconfirmed = computed(() => cols.value.filter(c => c.binding && c.confidence < 1));
function confirmAll() { for (const c of unconfirmed.value) c.confidence = 1; }

// header block
function addHeader(h) { draft.value.entry.header_fields = draft.value.entry.header_fields || []; draft.value.entry.header_fields.push({label: h?.label || 'New header field', binding: h?.binding || ''}); }
function lines(field) { return (draft.value.entry[field] || []).join('\n'); }
function setLines(field, v) { draft.value.entry[field] = v.split('\n').map(x => x.trimEnd()).filter((x, i, a) => x || i < a.length - 1).slice(0, 12); }

// ---------- calculations ----------
const calc = reactive({op: 'sum', args: ['', ''], code: 'P', label: '', group: '', editKey: ''});
const opDef = computed(() => ref_.ops.find(o => o.id === calc.op) || {min_operands: 2, max_operands: 2});
watch(() => calc.op, () => { if (!calc.editKey) calc.args = Array(opDef.value.min_operands).fill(''); });
const calcBinding = computed(() => calc.op === 'count' ? `op.count:att=${calc.code}` : (calc.args.every(Boolean) && calc.args.length >= opDef.value.min_operands ? `op.${calc.op}:${calc.args.join(',')}` : ''));
function addCalc() {
  if (!calcBinding.value) return;
  const label = calc.label.trim() || describeBinding(calcBinding.value, byBinding.value);
  const editing = calc.editKey && cols.value.find(c => c.key === calc.editKey);
  if (editing) {
    Object.assign(editing, {label, binding: calcBinding.value, group: calc.group, confidence: 1});
    notice.value = `“${label}” updated.`;
  } else {
    addColumn({label, binding: calcBinding.value, group: calc.group});
    notice.value = 'Calculated column added. It prints blank (and is reported) when any value it uses is missing; it is never treated as zero.';
  }
  cancelCalcEdit();
}
// editCalc loads a calculated column back into the form.
function editCalc(c) {
  const m = /^op\.(sum|diff|product|count):(.+)$/.exec(c.binding);
  if (!m) return;
  // editKey first, so the operation watcher keeps the loaded operands
  Object.assign(calc, {editKey: c.key, op: m[1], label: c.label, group: c.group || ''});
  if (m[1] === 'count') calc.code = m[2].replace('att=', ''); else calc.args = m[2].split(',');
}
function cancelCalcEdit() { Object.assign(calc, {label: '', editKey: ''}); calc.args = Array(opDef.value.min_operands).fill(''); }
const calcCols = computed(() => cols.value.filter(c => /^op\.|^calc\./.test(c.binding)));
const editableCalc = c => /^op\./.test(c.binding);
const expert = ref(false);
const histOpen = ref(false);

// ---------- copy to other states ----------
const cloneSel = reactive({states: [], busy: false, done: []});
async function cloneToStates() {
  cloneSel.busy = true; error.value = null;
  try {
    await autosave();
    const r = await g(`/layouts/${encodeURIComponent(L.value.id)}/clone`, {method: 'POST', body: {states: cloneSel.states}});
    cloneSel.done = r.items || []; cloneSel.states = [];
    notice.value = `${cloneSel.done.length} copy(ies) made, one per state. Each is a separate draft to edit and send for review; this layout is unchanged.`;
  } catch (e) { error.value = e; } finally { cloneSel.busy = false; }
}

// ---------- where it applies (organisation layouts) ----------
const orgLocs = reactive({org: '', items: [], contractors: []});
watch(() => [scopeSel.scope, scopeSel.org], async ([sc, org]) => {
  if (sc !== 'org' || !org || orgLocs.org === org) return;
  try { const r = await g(`/orgs/${encodeURIComponent(org)}/locations`); Object.assign(orgLocs, {org, items: r.items || [], contractors: r.contractors || []}); } catch (e) { error.value = e; }
}, {immediate: true});
function appliesList(k) { return draft.value?.applies?.[k] || []; }
function toggleApplies(k, v, on) {
  const a = (draft.value.applies ||= {location_ids: [], contractors: []});
  a[k] = (a[k] || []).filter(x => x !== v);
  if (on) a[k].push(v);
  if (!a.location_ids?.length && !a.contractors?.length) draft.value.applies = null;
}

// ---------- constant text columns ----------
function setConstant(c) {
  const cur = c.binding?.startsWith('const:') ? c.binding.slice(6) : '';
  const t = window.prompt(`Text printed in every row of “${c.label}” (up to 80 characters, plain text):`, cur);
  if (t === null) return;
  const v = t.trim();
  if (!v || v.length > 80 || /^[=+\-@]/.test(v)) { error.value = {message: 'A constant is 1 to 80 characters of plain text and cannot start with = + - or @.'}; return; }
  c.binding = 'const:' + v; c.confidence = 1;
}
const optOpen = ref('');

// ---------- preview ----------
const pv = reactive({test: '', dataset: 'demo', location: '', period: '', url: '', img: '', busy: false, pages: '', missing: '', sha: '', imgNote: ''});
function pvBody(format) { return {...(pv.test ? {test_id: pv.test} : {dataset: pv.dataset, location: pv.location, period: pv.period}), format}; }
async function preview() {
  pv.busy = true; error.value = null; pv.imgNote = '';
  try {
    await autosave();
    const res = await api('/gov/layouts/' + encodeURIComponent(L.value.id) + '/preview', {method: 'POST', body: pvBody('png'), raw: true, headers: {Accept: 'image/png'}});
    if (pv.img) URL.revokeObjectURL(pv.img);
    pv.img = URL.createObjectURL(await res.blob());
    pv.pages = res.headers.get('X-Preview-Pages'); pv.missing = res.headers.get('X-Missing-Count'); pv.sha = res.headers.get('X-Content-SHA256');
  } catch (e) {
    if (e.status === 501) { pv.imgNote = e.message; await openPdf(); } else error.value = e;
  } finally { pv.busy = false; }
}
async function openPdf() {
  error.value = null;
  try {
    const res = await api('/gov/layouts/' + encodeURIComponent(L.value.id) + '/preview', {method: 'POST', body: pvBody('pdf'), raw: true, headers: {Accept: 'application/pdf'}});
    if (pv.url) URL.revokeObjectURL(pv.url);
    pv.url = URL.createObjectURL(await res.blob());
    pv.pages = res.headers.get('X-Preview-Pages'); pv.missing = res.headers.get('X-Missing-Count'); pv.sha = res.headers.get('X-Content-SHA256');
  } catch (e) { error.value = e; }
}
const locPeriods = computed(() => testData.locations.find(l => l.name === pv.location)?.periods || []);

// ---------- tests and validation ----------
function addTest() {
  const t = draft.value.tests;
  const id = 't' + (Math.max(0, ...t.map(x => +String(x.id).replace(/\D/g, '') || 0)) + 1);
  t.push({id, name: 'New test', kind: 'positive', dataset: 'demo', location: testData.locations[0]?.name || '', period: testData.locations[0]?.periods?.at(-1) || '', expect: []});
}
function addExpect(t) { (t.expect ||= []).push({row: 1, column: cols.value[0]?.key || '', value: ''}); }
const val = ref(null);
const validating = ref(false);
async function validate() {
  validating.value = true; error.value = null;
  try { await autosave(); val.value = await g('/layouts/' + encodeURIComponent(L.value.id) + '/validate', {method: 'POST', body: {}}); }
  catch (e) { error.value = e; } finally { validating.value = false; }
}
const valStale = computed(() => val.value && L.value && val.value.hash !== L.value.hash);
// issueStep maps a validation issue to the builder step that fixes it, so
// each problem gets a "Fix" button instead of a bare message.
function issueStep(i) {
  const f = i.field || '';
  if (/\.binding$|^entry\.header_fields/.test(f)) return 'bind';
  if (/^entry\.columns/.test(f) || ['no_columns', 'legal_column_removed', 'orphan_label'].includes(i.code)) return 'columns';
  if (/^page/.test(f) || ['overflow', 'page_size_escalated', 'repeat_headers_required', 'invalid_page'].includes(i.code)) return 'page';
  if (/^tests/.test(f) || i.code === 'test_failed') return 'test';
  return 'scope';
}
const STEP_NAME = Object.fromEntries(STEPS.map(([id, label]) => [id, label]));
// fieldIssues are the current validation messages for one draft field, shown
// next to that field.
const fieldIssues = computed(() => {
  const m = {};
  for (const i of (valStale.value ? [] : val.value?.issues || [])) (m[i.field || ''] ||= []).push(i);
  return m;
});
function colIssues(i) { return Object.entries(fieldIssues.value).filter(([f]) => f.startsWith(`entry.columns[${i}]`)).flatMap(([, v]) => v); }
// shownIssues folds repeated messages into one line with a count, errors first.
const shownIssues = computed(() => {
  const m = new Map();
  for (const i of val.value?.issues || []) {
    const k = i.level + '|' + i.message;
    if (m.has(k)) m.get(k).n++; else m.set(k, {...i, n: 1});
  }
  const rank = {error: 0, warning: 1, info: 2};
  return [...m.values()].sort((x, y) => rank[x.level] - rank[y.level]);
});
const unconfirmedIssues = computed(() => (val.value?.issues || []).filter(i => i.code === 'unconfirmed_binding').length);
async function confirmAllAndRevalidate() { confirmAll(); await validate(); }
// expectFromSample records a printed cell as an expected value, so nobody has
// to type a value from memory.
function expectFromSample(tr, row, colIdx) {
  const t = draft.value.tests.find(x => x.id === tr.id);
  const key = tr.columns?.[colIdx];
  if (!t || !key) return;
  const value = tr.cells[row][colIdx] ?? '';
  (t.expect ||= []).push({row: row + 1, column: key, value});
  notice.value = `Test “${t.name}” now expects row ${row + 1}, “${colLabel(key)}” to print ${value === '' ? 'blank' : '“' + value + '”'}.`;
}
const emptyTests = computed(() => (valStale.value ? [] : val.value?.tests || []).filter(t => t.rows === 0 && t.kind !== 'boundary'));
function colLabel(k) { return cols.value.find(c => c.key === k)?.label || k; }

// ---------- history / compare ----------
const cmp = reactive({from: '', to: 'current', changes: null, label: ''});
async function compare(from, to = 'current') {
  cmp.from = String(from); cmp.to = to; error.value = null;
  try { const r = await g(`/layouts/${encodeURIComponent(L.value.id)}/diff?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`); cmp.changes = r.changes; cmp.label = `${r.from} → ${r.to}`; }
  catch (e) { error.value = e; }
}
async function restore(rev) {
  error.value = null;
  try { await autosave(); setLayout(await g(`/layouts/${encodeURIComponent(L.value.id)}/restore`, {method: 'POST', body: {revision: rev, expected_revision: save.rev}})); notice.value = `Revision ${rev} restored as a new revision. Nothing was deleted.`; }
  catch (e) { error.value = e; }
}

// ---------- submit ----------
const sub = reactive({title: '', busy: '', release: null, run: null});
// What changed: against the published version, else the original format,
// else the first revision.
const changed = reactive({label: '', items: null});
async function loadChanged() {
  if (!L.value) return;
  const refs = [];
  if (L.value.publications.some(p => p.status === 'active')) refs.push('published');
  if (L.value.base_format) refs.push('base');
  refs.push('1');
  for (const from of refs) {
    try {
      const r = await g(`/layouts/${encodeURIComponent(L.value.id)}/diff?from=${from}&to=current`);
      changed.items = r.changes; changed.label = r.from; return;
    } catch { /* try the next reference */ }
  }
  changed.items = []; changed.label = '';
}
watch(() => [step.value, L.value?.revision], ([st]) => { if (st === 'submit') loadChanged(); });
const CHANGE_TEXT = {scope: 'changed', column_added: 'column added', column_removed: 'column removed', label_changed: 'heading changed', binding_changed: 'field changed', group_changed: 'group changed', number_changed: 'number changed', local_label_changed: 'second-language heading changed', moved: 'moved', header_changed: 'header field changed', tests_changed: 'tests changed'};
const sandboxProblems = computed(() => (sub.run?.layouts || []).flatMap(l => [
  ...(l.issues || []).filter(i => i.level === 'error').map(i => ({text: i.message, step: issueStep(i)})),
  ...(l.tests || []).filter(t => !t.passed).flatMap(t => (t.failures || []).map(f => ({text: `Test “${t.name}”: ${f}`, step: 'test'}))),
  ...(l.render_error ? [{text: l.render_error, step: 'preview'}] : []),
]));
async function createRelease() {
  sub.busy = 'release'; error.value = null;
  try {
    await autosave();
    sub.release = await g('/releases', {method: 'POST', body: {title: sub.title || `${draft.value.entry.form_code} ${draft.value.entry.title}`.trim(), layout_ids: [L.value.id]}, headers: {'Idempotency-Key': newIdempotencyKey()}});
    L.value = await g('/layouts/' + encodeURIComponent(L.value.id));
  } catch (e) { error.value = e; } finally { sub.busy = ''; }
}
const openRelease = computed(() => L.value?.releases?.find(r => ['draft', 'changes_requested', 'in_review', 'approved'].includes(r.status)));
async function runSandbox() {
  sub.busy = 'sandbox'; error.value = null;
  try { await autosave(); sub.run = await g('/sandbox/runs', {method: 'POST', body: {release_id: openRelease.value.id}}); }
  catch (e) { error.value = e; } finally { sub.busy = ''; }
}
async function submitRelease() {
  sub.busy = 'submit'; error.value = null;
  try { await g(`/releases/${openRelease.value.id}/submit`, {method: 'POST', body: {note: 'Submitted from the register builder'}}); L.value = await g('/layouts/' + encodeURIComponent(L.value.id)); notice.value = 'Submitted. An independent checker reviews it with the sandbox evidence; a publisher then publishes it.'; }
  catch (e) { error.value = e; } finally { sub.busy = ''; }
}

// ---------- lifecycle ----------
async function sync() {
  const id = route.query.layout;
  step.value = route.query.step || 'scope';
  if (id && (!L.value || L.value.id !== id)) { await loadLayout(id); undo.value = []; redo.value = []; val.value = null; }
  if (!id) { L.value = null; draft.value = null; loading.value = true; try { await loadList(); } catch (e) { error.value = e; } finally { loading.value = false; } }
}
onMounted(async () => {
  window.addEventListener('keydown', onKeys); window.addEventListener('beforeunload', beforeUnload);
  try { await loadRefs(); } catch (e) { error.value = e; }
  await sync();
  if (route.query.format) { start.mode = 'copy'; start.picked = route.query.format; }
});
watch(() => route.full, () => { if (route.name === 'GOV01' || route.name === 'ADM-TPL-03') sync(); });
onBeforeUnmount(() => { window.removeEventListener('keydown', onKeys); window.removeEventListener('beforeunload', beforeUnload); clearTimeout(saveTimer); clearTimeout(snapTimer); clearTimeout(qTimer); if (pv.url) URL.revokeObjectURL(pv.url); if (pv.img) URL.revokeObjectURL(pv.img); if (save.state === 'unsaved') autosave(); });

const saveText = computed(() => ({saved: `Saved · revision ${save.rev}`, saving: 'Saving…', unsaved: 'Unsaved changes', error: 'Not saved', conflict: 'Someone saved a newer revision'}[save.state]));
const est = computed(() => ref_.scope.establishment_types || []);
const INSPECTION_TEXT = {labour: 'Labour department', pf: 'Provident fund (EPFO)', esi: 'ESI', pt: 'Professional tax', lwf: 'Labour welfare fund', factory: 'Factories', bocw: 'Building and construction'};
const EST_TEXT = {shop: 'Shop', commercial: 'Commercial establishment', factory: 'Factory', contractor_site: 'Contractor site', bocw_site: 'Building / construction site'};
const REGIME_TEXT = {pre_code: 'Old law (before 21 Nov 2025)', labour_code: 'Labour Codes (from 21 Nov 2025)', any: 'Either'};
</script>

<template>
  <div class="gb gv-page">
    <div class="r-page-head" data-tour="register-builder">
      <div>
        <p class="r-eyebrow">{{ studio ? 'Templates · ADM-TPL-03' : 'Compliance authoring · GOV01' }}</p>
        <h1>{{ studio ? 'Template mapping studio' : 'Register builder' }}</h1>
        <p>{{ studio ? 'Bind canonical fields to an owner template\'s columns, test it with synthetic data and send it for review.' : 'Build a register layout step by step from safe building blocks. Drafts save automatically; publishing needs a checker and a publisher.' }}</p>
      </div>
      <a v-if="L" class="r-btn" :href="BASE" @click.prevent="navigate(BASE)">All layouts</a>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }} <button type="button" class="r-link-btn r-xs" @click="notice = ''">Dismiss</button></p>

    <!-- ===== list and start ===== -->
    <template v-if="!route.query.layout">
      <section v-if="write" class="r-card gb-start" aria-labelledby="gb-start-h">
        <h2 id="gb-start-h">Start a new layout</h2>
        <div class="gb-start-grid">
          <button type="button" class="gb-choice" :class="{on: start.mode === 'copy'}" @click="start.mode = 'copy'"><strong>Start from an existing format</strong><span>Copy a format from the library. Its printed headings are legal text and stay flagged if you change them.</span></button>
          <button type="button" class="gb-choice" :class="{on: start.mode === 'import'}" @click="start.mode = 'import'"><strong>Import an owner XLSX sheet</strong><span>Read the column headings from the company's own register. Suggested fields must be confirmed.</span></button>
          <button type="button" class="gb-choice" :class="{on: start.mode === 'blank'}" @click="start.mode = 'blank'"><strong>Start blank</strong><span>Begin with an empty layout and add columns from ready-made blocks.</span></button>
        </div>
        <div v-if="start.mode" class="gb-start-form">
          <label class="r-field"><span>Name of the register (you can change it later)</span><input v-model="start.title" aria-label="Register name" placeholder="For example: Register of wages (client format)" /></label>
          <template v-if="start.mode === 'copy'">
            <form class="r-row" @submit.prevent="searchFormats"><label class="r-field gb-grow"><span>Find the format to copy</span><input v-model="start.q" type="search" aria-label="Search the format library" placeholder="Any words: state, Act, form number or title, e.g. Karnataka wages" /></label><button class="r-btn" type="submit">Search</button></form>
            <div class="r-form-grid gb-pickfilters">
              <label class="r-field"><span>State</span><select v-model="start.state" aria-label="Filter by state"><option value="">Any state</option><option v-for="x in pickStates" :key="x" :value="x">{{ x }}</option></select></label>
              <label class="r-field"><span>Act</span><select v-model="start.act" aria-label="Filter by Act"><option value="">Any Act</option><option v-for="x in pickActs" :key="x" :value="x">{{ x }}</option></select></label>
              <label class="r-field"><span>Form number</span><input v-model="start.form" aria-label="Filter by form number" placeholder="e.g. XIII" /></label>
              <label class="r-field"><span>Source</span><select v-model="start.source" aria-label="Filter by source"><option value="">Every source</option><option value="library">Records library</option><option v-for="(t, k) in SOURCE_TEXT" :key="k" :value="k">{{ t }}</option></select></label>
            </div>
            <p class="r-xs r-muted">Searches the whole library, the owner templates, researched official forms and the builder's own layouts. Every word you type must appear; the list updates as you type.</p>
            <p class="r-alert r-info gb-original" role="note"><strong>The original will not change.</strong> You get a new register with its own id and version history. Fixing a library format itself is a separate action ("Library formats needing bindings" below) and is reviewed before it replaces anything.</p>
            <ul class="gb-results">
              <li v-for="f in start.results" :key="f.id"><label class="r-check"><input v-model="start.picked" type="radio" name="gb-format" :value="f.id" /> <strong>{{ f.form_code }}</strong> {{ f.title }} <span class="r-muted r-small">· {{ f.state }} · {{ f.act_code }} · {{ f.column_count }} columns · {{ SOURCE_TEXT[sourceOf(f)] || 'Records library' }}</span></label></li>
              <li v-if="!start.results.length" class="r-muted r-small">{{ allFormats.length ? 'No format has all of these words. Try fewer words, or the form number alone.' : 'Loading the library…' }}</li>
            </ul>
            <button type="button" class="r-btn r-primary" :disabled="!start.picked || start.busy" @click="createFrom('copy')">Create a new register from this format</button>
          </template>
          <template v-else-if="start.mode === 'import'">
            <label class="r-field"><span>Owner workbook (.xlsx)</span><input type="file" accept=".xlsx" aria-label="Owner workbook" @change="start.file = $event.target.files[0]; start.sheets = null" /></label>
            <div v-if="start.sheets" class="gb-sheets">
              <label class="r-field"><span>Sheet</span><select v-model="start.sheet" aria-label="Sheet"><option v-for="s in start.sheets" :key="s.name" :value="s.name">{{ s.name }} ({{ s.rows }} rows)</option></select></label>
              <label class="r-field"><span>Row with the column headings</span><input v-model.number="start.heading" type="number" min="1" aria-label="Heading row" /></label>
              <label class="r-field"><span>Row with group headings (optional)</span><input v-model.number="start.group" type="number" min="0" aria-label="Group row" /></label>
              <div class="r-table-wrap" tabindex="0" role="region" aria-label="Sheet preview"><table class="r-table gb-sheet"><tbody>
                <tr v-for="(row, i) in start.sheets.find(s => s.name === start.sheet)?.preview || []" :key="i" :class="{hl: i + 1 === start.heading}"><th scope="row">{{ i + 1 }}</th><td v-for="(c, j) in row" :key="j">{{ c }}</td></tr>
              </tbody></table></div>
            </div>
            <button type="button" class="r-btn r-primary" :disabled="!start.file || start.busy" @click="importSheets">{{ start.sheets ? 'Create draft from this sheet' : 'Read the workbook' }}</button>
          </template>
          <button v-else type="button" class="r-btn r-primary" :disabled="start.busy" @click="createFrom('blank')">Create blank draft</button>
        </div>
      </section>
      <section class="r-card r-flush" aria-label="Layouts">
        <div class="r-panel-head gv-ph"><h2>Layouts</h2></div>
        <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Layouts table">
          <table class="r-table">
            <thead><tr><th scope="col">Layout</th><th scope="col">Scope</th><th scope="col">Columns</th><th scope="col">Revision</th><th scope="col">Published</th><th scope="col">Updated</th></tr></thead>
            <tbody>
              <tr v-for="l in layouts" :key="l.id">
                <td><a :href="`${BASE}?layout=${l.id}`" @click.prevent="open(l.id)"><strong>{{ l.form_code || 'No form number' }}</strong> · {{ l.title }}</a><br><span class="r-xs r-muted">{{ l.doc_type }} · started {{ l.origin }} · {{ l.created_by_name }}</span></td>
                <td class="r-small">{{ l.state || '—' }} · {{ l.act_code || '—' }}<br>{{ l.scope === 'org' ? 'Only ' + l.target_org_name : 'All organisations' }}</td>
                <td>{{ l.columns }}</td><td>{{ l.revision }}</td>
                <td><span v-if="l.published_version" class="r-badge r-ok">Version {{ l.published_version }}</span><span v-else class="r-badge r-outline">Not published</span>
                  <button v-if="l.published_version && write" type="button" class="r-btn r-sm gb-edit-pub" :aria-label="'Edit published version of ' + (l.form_code || l.title)" @click="editPublished(l)">Edit published version</button></td>
                <td class="r-small">{{ fmtDate(l.updated_at) }}</td>
              </tr>
              <tr v-if="!layouts.length"><td colspan="6" class="r-empty">No layouts yet. Start one above: copying a library format is the quickest way.</td></tr>
            </tbody>
          </table>
        </div>
      </section>
      <details class="r-card gb-needs" :open="needs.open" @toggle="needs.open = $event.target.open; if (needs.open && !needs.items.length) loadNeeds().catch(e => { error = e; })">
        <summary><strong>Library formats needing bindings</strong> <span class="r-small r-muted">{{ needs.total ? `(${needs.total})` : '' }} — bundles block these instead of printing empty registers</span></summary>
        <p class="r-small r-muted">These formats have no column linked to employee or wage data. “Fix in builder” opens a draft that keeps the same format id; once approved and published it replaces the empty one.</p>
        <form class="r-row" @submit.prevent="loadNeeds().catch(e => { error = e; })"><label class="r-field gb-grow"><span>Filter</span><input v-model="needs.q" type="search" aria-label="Filter formats needing bindings" placeholder="State, form number or title" /></label><button class="r-btn" type="submit">Filter</button></form>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Formats needing bindings"><table class="r-table r-small">
          <thead><tr><th scope="col">Format</th><th scope="col">State · Act</th><th scope="col">Columns</th><th scope="col"><span class="r-sr">Action</span></th></tr></thead>
          <tbody>
            <tr v-for="f in needs.items.slice(0, 50)" :key="f.id"><td><strong>{{ f.form_code || '—' }}</strong> · {{ f.title }}<br><span class="r-xs r-muted">{{ f.id }}</span></td><td>{{ f.state }} · {{ f.act_code }}</td><td>{{ f.columns }}</td>
              <td><button type="button" class="r-btn r-sm" :disabled="!write || needs.busy === f.id" :aria-label="(f.layout_id ? 'Continue fixing ' : 'Fix in builder ') + f.id" @click="fixFormat(f)">{{ f.layout_id ? 'Continue fixing' : 'Fix in builder' }}</button></td></tr>
            <tr v-if="!needs.items.length"><td colspan="4" class="r-empty">{{ needs.total ? 'None match the filter.' : 'Every library format has at least one data binding.' }}</td></tr>
          </tbody></table></div>
        <p v-if="needs.items.length > 50" class="r-xs r-muted">Showing 50 of {{ needs.items.length }}; filter to narrow.</p>
      </details>
    </template>

    <!-- ===== editor ===== -->
    <template v-else>
      <p v-if="loading && !draft" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading the layout…</p>
      <template v-if="draft">
        <div class="gb-title r-card">
          <div><p class="r-eyebrow r-m0">{{ draft.entry.form_code || 'Form number not set' }} · {{ draft.entry.state || 'state not set' }} · {{ L.format_id }}</p><h2 class="r-m0">{{ draft.entry.title }}</h2></div>
          <div class="gb-savebar" aria-live="polite">
            <span class="r-badge" :class="{saved: 'r-ok', saving: 'r-info', unsaved: 'r-warn', error: 'r-err', conflict: 'r-err'}[save.state]" data-test="save-state">{{ saveText }}</span>
            <button type="button" class="r-btn r-sm" :disabled="!undo.length && save.state !== 'unsaved'" aria-keyshortcuts="Control+Z" @click="doUndo">Undo</button>
            <button type="button" class="r-btn r-sm" :disabled="!redo.length" aria-keyshortcuts="Control+Shift+Z" @click="doRedo">Redo</button>
            <button v-if="write" type="button" class="r-btn r-sm" :disabled="save.state === 'saved'" @click="autosave(true)">Save now</button>
          </div>
        </div>
        <div v-if="save.conflict" class="r-alert r-err" role="alert"><div><strong>Someone saved revision {{ save.conflict.current_revision }} while you were editing.</strong> Your edits are kept on this screen. Load the latest revision (your unsaved edits are dropped) or save yours on top of it (theirs stay in the history and can be restored).</div>
          <div class="r-row"><button type="button" class="r-btn r-sm" @click="loadLatest">Load the latest revision</button><button type="button" class="r-btn r-sm r-primary" @click="keepMine">Save my edits on top</button></div></div>
        <p v-if="!write" class="r-alert r-info">You can read this layout. Only a compliance author can change it.</p>

        <nav class="gb-steps" aria-label="Builder steps">
          <ol>
            <li v-for="([id, label], i) in STEPS" :key="id"><button type="button" :aria-current="step === id ? 'step' : null" :class="{done: i < stepIdx}" @click="go(id)"><span class="n">{{ i + 1 }}</span>{{ label }}</button></li>
          </ol>
        </nav>

        <div class="gb-body">
          <main class="gb-main">
            <!-- 1 start -->
            <section v-if="step === 'start'" class="r-card" aria-labelledby="s-start">
              <h2 id="s-start">1. How this layout started</h2>
              <p v-if="L.origin.kind === 'copy'">Copied from the library format <strong>{{ L.origin.format_id }}</strong>. Its headings are the prescribed legal text: if you change one, validation flags it as a statutory modification for the checker.</p>
              <p v-else-if="L.origin.kind === 'import'">Imported from <strong>{{ L.origin.file_name }}</strong>, sheet <strong>{{ L.origin.sheet }}</strong> (sha256 {{ L.origin.file_sha256?.slice(0, 12) }}…). Suggested fields are marked until you confirm them.</p>
              <p v-else>Started blank. Add columns from the ready-made blocks in step 3.</p>
              <p class="r-small r-muted">Library id once published: <code>{{ L.format_id }}</code>. Created by {{ L.created_by_name }} on {{ fmtDate(L.created_at) }}.</p>
            </section>

            <!-- 2 scope -->
            <section v-if="step === 'scope'" class="r-card" aria-labelledby="s-scope">
              <h2 id="s-scope">2. What it is and where it applies</h2>
              <fieldset class="gb-doctype"><legend class="r-label">Document type</legend>
                <label v-for="[id, label, help] in DOC_TYPES" :key="id" class="gb-radio"><input v-model="draft.doc_type" type="radio" :value="id" :disabled="!write" /> <span><strong>{{ label }}</strong><br><span class="r-small r-muted">{{ help }}</span></span></label>
              </fieldset>
              <div class="r-form-grid">
                <label class="r-field"><span>Register title (as printed)</span><input v-model="draft.entry.title" :disabled="!write" aria-label="Register title" /></label>
                <label class="r-field"><span>Form number</span><input v-model="draft.entry.form_code" :disabled="!write" aria-label="Form number" placeholder="For example: Form XIII" /></label>
                <label class="r-field"><span>Act</span><select v-model="draft.entry.act_code" :disabled="!write" aria-label="Act"><option value="">Choose…</option><option v-for="(name, code) in ref_.scope.acts" :key="code" :value="code">{{ name || code }} ({{ code }})</option></select></label>
                <label class="r-field"><span>State (or Central)</span><select v-model="draft.entry.state" :disabled="!write" aria-label="State"><option value="">Choose…</option><option v-for="s in ref_.scope.states" :key="s" :value="s">{{ s }}</option></select></label>
                <label class="r-field"><span>Legal regime</span><select v-model="draft.entry.regime" :disabled="!write" aria-label="Regime"><option v-for="r in ref_.scope.regimes" :key="r" :value="r">{{ REGIME_TEXT[r] || r }}</option></select></label>
                <label class="r-field"><span>Kind</span><select v-model="draft.entry.kind" :disabled="!write" aria-label="Kind"><option v-for="k in ref_.scope.kinds" :key="k" :value="k">{{ k }}</option></select></label>
                <label class="r-field"><span>How often it is prepared</span><select v-model="draft.entry.frequency" :disabled="!write" aria-label="Frequency"><option v-for="k in ref_.scope.frequencies" :key="k" :value="k">{{ k }}</option></select></label>
                <label class="r-field"><span>Rule reference (optional)</span><input v-model="draft.entry.rule_ref" :disabled="!write" aria-label="Rule reference" placeholder="For example: Rule 78(1)(a)(i)" /></label>
                <label class="r-field"><span>Effective from</span><input v-model="draft.entry.valid_from" type="date" :disabled="!write" aria-label="Effective from" /></label>
                <label class="r-field"><span>Effective to (leave empty if open-ended)</span><input v-model="draft.entry.valid_to" type="date" :disabled="!write" aria-label="Effective to" /></label>
              </div>
              <fieldset class="r-section-sm"><legend class="r-label">Applies to these establishments</legend>
                <div class="r-checks"><label v-for="t in est" :key="t" class="r-check"><input v-model="draft.entry.establishment_types" type="checkbox" :value="t" :disabled="!write" /> {{ EST_TEXT[t] || t }}</label></div>
              </fieldset>
              <fieldset class="r-section-sm"><legend class="r-label">Inspections it is produced for</legend>
                <div class="r-checks"><label v-for="t in ref_.scope.inspections || []" :key="t" class="r-check"><input v-model="draft.entry.inspections" type="checkbox" :value="t" :disabled="!write" /> {{ INSPECTION_TEXT[t] || t }}</label></div>
              </fieldset>
              <fieldset class="r-section-sm"><legend class="r-label">Who can use it once published</legend>
                <label class="gb-radio"><input v-model="scopeSel.scope" type="radio" value="global" :disabled="!write" /> <span>Every organisation (global library)</span></label>
                <label class="gb-radio"><input v-model="scopeSel.scope" type="radio" value="org" :disabled="!write" /> <span>Only one organisation (a client format)</span></label>
                <label v-if="scopeSel.scope === 'org'" class="r-field"><span>Organisation</span><select v-model="scopeSel.org" aria-label="Organisation"><option value="">Choose…</option><option v-for="o in orgs" :key="o.id" :value="o.id">{{ o.name }}</option></select></label>
              </fieldset>
              <fieldset v-if="scopeSel.scope === 'org' && orgLocs.items.length" class="r-section-sm gb-applies"><legend class="r-label">Limit it to some locations or contractors (optional)</legend>
                <p class="r-xs r-muted">Leave everything unticked to use it wherever the rules apply it. Ticked: only there; elsewhere it shows as not applicable with the reason.</p>
                <div class="r-checks"><label v-for="x in orgLocs.items" :key="x.id" class="r-check"><input type="checkbox" :checked="appliesList('location_ids').includes(x.id)" :disabled="!write" :aria-label="'Only at ' + x.name" @change="toggleApplies('location_ids', x.id, $event.target.checked)" /> {{ x.name }} <span class="r-xs r-muted">{{ x.state }}</span></label></div>
                <div v-if="orgLocs.contractors.length" class="r-checks r-section-sm"><label v-for="c in orgLocs.contractors" :key="c" class="r-check"><input type="checkbox" :checked="appliesList('contractors').includes(c)" :disabled="!write" :aria-label="'Only for ' + c" @change="toggleApplies('contractors', c, $event.target.checked)" /> {{ c }}</label></div>
              </fieldset>
              <label class="r-field r-section-sm"><span>Notes for the checker (optional)</span><textarea v-model="draft.notes" rows="2" maxlength="2000" :disabled="!write" aria-label="Notes for the checker" placeholder="What you changed and why, the source you followed"></textarea></label>
              <details class="r-section-sm gb-clone"><summary><strong>Copy this layout to other states</strong></summary>
                <p class="r-xs r-muted">Makes one new draft per state, each with its own id, history and review. This layout does not change. Edit each copy for its state's rules before sending it for review.</p>
                <div class="r-checks gb-clone-states"><label v-for="x in ref_.scope.states.filter(x => x !== draft.entry.state && x !== 'Central')" :key="x" class="r-check"><input v-model="cloneSel.states" type="checkbox" :value="x" :disabled="!write" /> {{ x }}</label></div>
                <button type="button" class="r-btn r-sm" :disabled="!write || !cloneSel.states.length || cloneSel.busy" @click="cloneToStates">{{ cloneSel.busy ? 'Copying…' : `Make ${cloneSel.states.length || ''} copy(ies)` }}</button>
                <ul v-if="cloneSel.done.length" class="r-small"><li v-for="c in cloneSel.done" :key="c.id"><a :href="`${BASE}?layout=${c.id}`" @click.prevent="open(c.id)">{{ c.state }}: {{ c.title }}</a> <span class="r-xs r-muted">{{ c.format_id }}</span></li></ul>
              </details>
              <div class="r-form-grid r-section-sm">
                <label class="r-field"><span>Lines printed above the header (one per line)</span><textarea :value="lines('title_lines')" rows="3" :disabled="!write" aria-label="Title lines" @input="setLines('title_lines', $event.target.value)"></textarea></label>
                <label class="r-field"><span>Footer lines (for example signature captions)</span><textarea :value="lines('footer_lines')" rows="3" :disabled="!write" aria-label="Footer lines" @input="setLines('footer_lines', $event.target.value)"></textarea></label>
                <!-- workstream O1 (D-025): who signs; without a signature footer line the register prints this capacity's signature block -->
                <label class="r-field"><span>Signatory capacity</span><select v-model="draft.entry.signatory_capacity" :disabled="!write" aria-label="Signatory capacity" data-test="gb-signatory"><option value="">As the form's signature line (else employer)</option><option value="employer">Employer</option><option value="manager">Manager</option><option value="occupier">Occupier</option><option value="contractor">Contractor</option><option value="principal_employer">Principal employer's representative</option></select></label>
              </div>
              <h3>Header block</h3>
              <p class="r-small r-muted">Values printed once at the top, such as the establishment's name and the wage period.</p>
              <table class="r-table gb-headers"><tbody>
                <tr v-for="(h, i) in draft.entry.header_fields || []" :key="i">
                  <td><input v-model="h.label" :aria-label="'Header ' + (i + 1) + ' label'" :disabled="!write" /></td>
                  <td><button type="button" class="r-btn r-sm" :disabled="!write" @click="pick({type: 'header', i}, {header: true, title: 'Field for ' + h.label})">{{ describeBinding(h.binding, byBinding) }}</button></td>
                  <td><button type="button" class="r-btn r-sm r-ghost" :disabled="!write" :aria-label="'Remove header ' + (i + 1)" @click="draft.entry.header_fields.splice(i, 1)">Remove</button></td>
                </tr>
              </tbody></table>
              <div class="r-row"><button v-for="h in ref_.presets" :key="h.binding" type="button" class="r-btn r-sm r-soft" :disabled="!write" @click="addHeader(h)">+ {{ h.label }}</button><button type="button" class="r-btn r-sm" :disabled="!write" @click="addHeader()">+ Other header field</button></div>
            </section>

            <!-- 3 columns -->
            <section v-if="step === 'columns'" class="r-card" aria-labelledby="s-cols">
              <h2 id="s-cols">3. Sections and columns</h2>
              <p class="r-small r-muted">Add whole blocks of columns, then arrange them. Drag a row, or use the arrow buttons. Columns with the same group print under one shared heading.</p>
              <div class="gb-blocks">
                <div v-for="b in ref_.blocks" :key="b.id" class="gb-block">
                  <strong>{{ b.label }}</strong><span class="r-small r-muted">{{ b.description }}</span>
                  <button type="button" class="r-btn r-sm" :disabled="!write" :aria-label="'Add block ' + b.label" @click="addBlock(b)">Add {{ b.columns.length }} columns</button>
                </div>
              </div>
              <div class="r-row r-section-sm">
                <label class="r-field"><span>Second language for headings</span>
                  <select v-model="draft.local_language" :disabled="!write" aria-label="Second language"><option value="">None (English only)</option><option v-for="(name, code) in ref_.scope.languages" :key="code" :value="code">{{ name }}</option></select></label>
                <button type="button" class="r-btn r-sm" :disabled="!write" @click="addColumn()">+ Add one column</button>
                <button type="button" class="r-btn r-sm" :disabled="!write" @click="renumber">Number columns 1, 2, 3…</button>
              </div>
              <datalist id="gb-groups"><option v-for="gname in groupsList" :key="gname" :value="gname" /></datalist>
              <div class="r-table-wrap" tabindex="0" role="region" aria-label="Columns">
                <table class="r-table gb-cols">
                  <thead><tr><th scope="col" class="c-order"><span class="r-sr">Order</span></th><th scope="col" class="c-no">No.</th><th scope="col" class="c-head">Heading</th><th v-if="draft.local_language" scope="col" class="c-local">{{ ref_.scope.languages[draft.local_language] }}</th><th scope="col" class="c-group">Group</th><th scope="col" class="c-field">Field</th><th scope="col" class="c-act"><span class="r-sr">Actions</span></th></tr></thead>
                  <tbody>
                    <template v-for="(c, i) in cols" :key="c.key">
                    <tr :draggable="write" :class="{drag: dragFrom === i}" @dragstart="dragFrom = i" @dragover.prevent @drop="onDrop(i)">
                      <td class="r-nowrap"><span class="gb-handle" aria-hidden="true">⋮⋮</span><button type="button" class="r-btn r-sm r-ghost" :disabled="!write || i === 0" :aria-label="'Move column ' + (i + 1) + ' up'" @click="move(i, -1)">↑</button><button type="button" class="r-btn r-sm r-ghost" :disabled="!write || i === cols.length - 1" :aria-label="'Move column ' + (i + 1) + ' down'" @click="move(i, 1)">↓</button></td>
                      <td><input v-model="c.number" class="gb-num" :aria-label="'Column ' + (i + 1) + ' number'" :disabled="!write" /></td>
                      <td><input v-model="c.label" :aria-label="'Column ' + (i + 1) + ' heading'" :disabled="!write" placeholder="Heading as printed, e.g. Mobile number" :aria-invalid="colIssues(i).some(x => x.level === 'error') || null" />
                        <span v-for="(x, k) in colIssues(i)" :key="k" class="gb-inline-err r-xs" :class="x.level">{{ x.message }}</span></td>
                      <td v-if="draft.local_language"><input v-model="draft.local_labels[c.key]" :aria-label="'Column ' + (i + 1) + ' local heading'" :disabled="!write" /></td>
                      <td><input v-model="c.group" list="gb-groups" :aria-label="'Column ' + (i + 1) + ' group'" :disabled="!write" /></td>
                      <td class="r-small">{{ describeBinding(c.binding, byBinding) }} <button type="button" class="r-link-btn r-xs" :disabled="!write" :aria-label="'Choose field for column ' + (i + 1)" @click="pick({type: 'col', key: c.key}, {title: 'Field for “' + (c.label || 'column ' + (i + 1)) + '”'})">{{ c.binding ? 'Change' : 'Choose field' }}</button></td>
                      <td><button v-if="editableCalc(c)" type="button" class="r-btn r-sm r-ghost" :disabled="!write" :aria-label="'Edit calculation ' + c.label" @click="editCalc(c); go('calc')">Edit</button><button type="button" class="r-btn r-sm r-ghost" :aria-expanded="optOpen === c.key" :aria-label="'Print options of column ' + (i + 1)" @click="optOpen = optOpen === c.key ? '' : c.key">Options</button><button type="button" class="r-btn r-sm r-ghost" :disabled="!write" :aria-label="'Remove column ' + (i + 1)" @click="removeColumn(i)">Remove</button></td>
                    </tr>
                    <tr v-if="optOpen === c.key" class="gb-colopts"><td></td><td :colspan="draft.local_language ? 6 : 5">
                      <div class="r-row">
                        <label class="r-field"><span>Minimum width (mm, empty = automatic)</span><input :value="c.width_mm || ''" type="number" min="5" max="150" :disabled="!write" :aria-label="'Column ' + (i + 1) + ' width'" @input="c.width_mm = $event.target.value === '' ? undefined : +$event.target.value" /></label>
                        <label class="r-check"><input v-model="c.no_wrap" type="checkbox" :disabled="!write" :aria-label="'Column ' + (i + 1) + ' on one line'" /> Keep each value on one line</label>
                        <label class="r-field"><span>Total row</span><select :value="c.total || ''" :disabled="!write" :aria-label="'Column ' + (i + 1) + ' total'" @change="c.total = $event.target.value || undefined"><option value="">Automatic (money columns)</option><option value="sum">Add up this column</option><option value="none">No total</option></select></label>
                        <button type="button" class="r-btn r-sm" :disabled="!write" :aria-label="'Constant text for column ' + (i + 1)" @click="setConstant(c)">Print a constant text</button>
                      </div></td></tr>
                    </template>
                    <tr v-if="!cols.length"><td colspan="7" class="r-empty">No columns yet. Add a ready-made block above, or “+ Add one column”.</td></tr>
                  </tbody>
                </table>
              </div>
            </section>

            <!-- 4 bind -->
            <section v-if="step === 'bind'" class="r-card" aria-labelledby="s-bind">
              <h2 id="s-bind">4. Bind each column to a field</h2>
              <p class="r-small r-muted">Choose where each column's value comes from. Search by plain words; every option is described. A column the employer fills by hand can be marked so.</p>
              <p v-if="unbound.length" class="r-alert r-warn" role="status">{{ unbound.length }} column(s) still need a field: {{ unbound.map(c => c.label).join(', ') }}.</p>
              <p v-if="unconfirmed.length" class="r-alert r-info" role="status">{{ unconfirmed.length }} suggested field(s) need your confirmation (copied or imported columns arrive as suggestions). Check them below, or confirm all at once. <button v-if="write" type="button" class="r-btn r-sm" @click="confirmAll">Confirm all suggestions</button></p>
              <ul class="gb-bind">
                <li v-for="(c, i) in cols" :key="c.key" :class="{missing: !c.binding, suggest: c.binding && c.confidence < 1}">
                  <span class="gb-bind-n">{{ c.number || i + 1 }}</span>
                  <span class="gb-bind-label"><strong>{{ c.label }}</strong><span v-if="c.group" class="r-xs r-muted"> · {{ c.group }}</span></span>
                  <span class="gb-bind-field">{{ c.binding ? describeBinding(c.binding, byBinding) : 'No field yet' }}<span v-if="c.binding && c.confidence < 1" class="r-badge r-info">Suggested</span><br><span class="r-xs r-muted">{{ c.binding ? byBinding[c.binding]?.description : 'Choose where the value comes from, or mark it filled by hand.' }}</span></span>
                  <span class="r-row">
                    <button type="button" class="r-btn r-sm" :disabled="!write" :aria-label="'Choose field for ' + c.label" @click="pick({type: 'col', key: c.key}, {title: 'Field for “' + c.label + '”'})">{{ c.binding ? 'Change' : 'Choose field' }}</button>
                    <button v-if="c.binding && c.confidence < 1" type="button" class="r-btn r-sm r-primary" :disabled="!write" @click="c.confidence = 1">Confirm</button>
                    <button v-if="!c.binding" type="button" class="r-btn r-sm r-ghost" :disabled="!write" @click="c.binding = 'blank_by_design'; c.confidence = 1">Filled by hand</button>
                  </span>
                </li>
              </ul>
            </section>

            <!-- 5 calculations -->
            <section v-if="step === 'calc'" class="r-card" aria-labelledby="s-calc">
              <h2 id="s-calc">5. Safe calculations</h2>
              <p class="r-small r-muted">Only these approved operations are available. Records computes them exactly; a blank value makes the result blank and reported, never zero. Nothing typed here is run as code.</p>
              <div class="r-form-grid">
                <label class="r-field"><span>Operation</span><select v-model="calc.op" aria-label="Operation" :disabled="!write"><option v-for="o in ref_.ops" :key="o.id" :value="o.id">{{ o.label }}</option></select></label>
                <p class="r-small gb-opdesc">{{ opDef.description }}</p>
              </div>
              <div v-if="calc.op === 'count'" class="r-form-grid"><label class="r-field"><span>Attendance code to count</span><select v-model="calc.code" aria-label="Attendance code"><option v-for="c in ref_.codes" :key="c" :value="c">{{ c }}</option></select></label></div>
              <div v-else class="gb-operands">
                <div v-for="(a, i) in calc.args" :key="i" class="r-row">
                  <span class="r-small">{{ i === 0 ? 'Take' : calc.op === 'sum' ? 'plus' : calc.op === 'diff' ? 'minus' : 'times' }}</span>
                  <button type="button" class="r-btn r-sm" :disabled="!write" :aria-label="'Operand ' + (i + 1)" @click="pick({type: 'calc', i}, {numeric: true, title: 'Number field ' + (i + 1)})">{{ a ? describeBinding(a, byBinding) : 'Choose a number field' }}</button>
                  <button v-if="calc.args.length > opDef.min_operands" type="button" class="r-btn r-sm r-ghost" @click="calc.args.splice(i, 1)">Remove</button>
                </div>
                <button v-if="calc.args.length < opDef.max_operands" type="button" class="r-btn r-sm r-soft" @click="calc.args.push('')">+ Another field</button>
              </div>
              <div class="r-form-grid r-section-sm">
                <label class="r-field"><span>Column heading</span><input v-model="calc.label" aria-label="Calculated column heading" :placeholder="calcBinding ? describeBinding(calcBinding, byBinding) : 'For example: Basic + DA'" /></label>
                <label class="r-field"><span>Group (optional)</span><input v-model="calc.group" list="gb-groups" aria-label="Calculated column group" /></label>
              </div>
              <p class="r-small">Result: <strong>{{ calcBinding ? describeBinding(calcBinding, byBinding) : '—' }}</strong></p>
              <div class="r-row"><button type="button" class="r-btn r-primary" :disabled="!write || !calcBinding" @click="addCalc">{{ calc.editKey ? 'Update calculated column' : 'Add calculated column' }}</button>
                <button v-if="calc.editKey" type="button" class="r-btn" @click="cancelCalcEdit">Cancel</button>
                <span v-if="!calcBinding" class="r-xs r-muted">Choose {{ calc.op === 'count' ? 'an attendance code' : 'every number field' }} above first.</span></div>
              <h3 class="r-section-sm">Calculated columns in this layout</h3>
              <ul class="r-small gb-calcs"><li v-for="c in calcCols" :key="c.key" :class="{on: calc.editKey === c.key}"><strong>{{ c.label }}</strong> = {{ describeBinding(c.binding, byBinding) }} <button v-if="editableCalc(c)" type="button" class="r-btn r-sm" :disabled="!write" :aria-label="'Edit ' + c.label" @click="editCalc(c)">Edit</button></li><li v-if="!calcCols.length" class="r-muted">None yet. Build one above; it appears here and in step 3.</li></ul>
              <details class="r-section-sm" :open="expert" @toggle="expert = $event.target.open"><summary>Expert view: the typed definitions</summary>
                <p class="r-small r-muted">Read-only. Each definition is checked against a fixed grammar on the server.</p>
                <ul class="r-small"><li v-for="c in calcCols" :key="c.key"><code>{{ c.binding }}</code></li></ul>
              </details>
            </section>

            <!-- 6 page -->
            <section v-if="step === 'page'" class="r-card" aria-labelledby="s-page">
              <h2 id="s-page">6. Page setup</h2>
              <div class="r-form-grid">
                <label class="r-field"><span>Page size</span><select v-model="draft.page.size" :disabled="!write" aria-label="Page size"><option value="auto">Smallest that fits (A4, then A3)</option><option value="A4">A4 (warn if it needs A3)</option><option value="A3">A3</option></select></label>
                <label class="r-field"><span>Orientation</span><select v-model="draft.page.orientation" :disabled="!write" aria-label="Orientation"><option value="landscape">Landscape</option><option value="portrait">Portrait</option></select></label>
                <label class="r-field"><span>Print profile (an organisation's own choice wins)</span><select :value="draft.page.print_profile || ''" :disabled="!write" aria-label="Print profile" @change="draft.page.print_profile = $event.target.value || undefined"><option value="">Standard (loose sheets)</option><option v-for="p in (ref_.scope.print_profiles || []).filter(p => p.id !== 'standard')" :key="p.id" :value="p.id">{{ p.label }}</option></select></label>
                <label class="r-field"><span>Joining/leaving date printed (transferred workers)</span><select :value="draft.entry.joining_dates || ''" :disabled="!write" aria-label="Joining and leaving dates" data-test="gb-joining-dates" @change="draft.entry.joining_dates = $event.target.value || undefined"><option value="">Rule default: {{ ['clra', 'ismw', 'bocw'].includes(draft.entry.act_code) ? 'date of deployment at this site' : 'date of joining the establishment (company)' }}</option><option value="establishment">Date of joining the establishment (company)</option><option value="site">Date of deployment at this site</option></select></label>
                <label class="r-field"><span>Too wide for one A3 page</span><select :value="draft.page.split_wide || 'auto'" :disabled="!write" aria-label="Wide registers" @change="draft.page.split_wide = $event.target.value === 'auto' ? undefined : $event.target.value"><option value="auto">Print in parts that repeat the serial number and employee</option><option value="never">Keep in one part (validation reports it as too wide)</option></select></label>
              </div>
              <label class="r-check r-section-sm"><input v-model="draft.page.repeat_headers" type="checkbox" :disabled="!write || draft.entry.kind === 'register'" /> Repeat the column headings on every page <span v-if="draft.entry.kind === 'register'" class="r-small r-muted">(always on for registers)</span></label>
              <fieldset class="r-section-sm"><legend class="r-label">Margins in millimetres (empty = standard)</legend>
                <div class="gb-margins">
                  <label class="r-field"><span>Top</span><input v-model.number="draft.page.margin_top_mm" type="number" min="5" max="25" :placeholder="ref_.margins[0]?.toFixed(1)" :disabled="!write" aria-label="Top margin" /></label>
                  <label class="r-field"><span>Right</span><input v-model.number="draft.page.margin_right_mm" type="number" min="5" max="25" :placeholder="ref_.margins[1]?.toFixed(1)" :disabled="!write" aria-label="Right margin" /></label>
                  <label class="r-field"><span>Bottom</span><input v-model.number="draft.page.margin_bottom_mm" type="number" min="5" max="25" :placeholder="ref_.margins[2]?.toFixed(1)" :disabled="!write" aria-label="Bottom margin" /></label>
                  <label class="r-field"><span>Left</span><input v-model.number="draft.page.margin_left_mm" type="number" min="5" max="25" :placeholder="ref_.margins[3]?.toFixed(1)" :disabled="!write" aria-label="Left margin" /></label>
                </div>
              </fieldset>
              <fieldset class="r-section-sm"><legend class="r-label">Watermark safe zone</legend>
                <label class="gb-radio"><input v-model="draft.page.watermark_zone" type="radio" value="centre" :disabled="!write" /> <span>Centre, faint behind the table</span></label>
                <label class="gb-radio"><input v-model="draft.page.watermark_zone" type="radio" value="footer" :disabled="!write" /> <span>Small mark in the bottom margin, clear of every printed value</span></label>
              </fieldset>
            </section>

            <!-- 7 preview -->
            <section v-if="step === 'preview'" class="r-card" aria-labelledby="s-pv">
              <h2 id="s-pv">7. Preview with synthetic test data</h2>
              <p class="r-small r-muted">Rendered on the server by the same statutory renderer that prints real registers, from invented demo data. A good-looking preview does not publish anything.</p>
              <div class="r-form-grid">
                <label class="r-field"><span>Use a test case</span><select v-model="pv.test" aria-label="Preview test case"><option value="">Choose location and month instead</option><option v-for="t in draft.tests" :key="t.id" :value="t.id">{{ t.name }}</option></select></label>
                <template v-if="!pv.test">
                  <label class="r-field"><span>Synthetic dataset</span><select v-model="pv.dataset" aria-label="Preview dataset"><option v-for="d in testData.datasets" :key="d.ID || d.id" :value="d.ID || d.id">{{ d.Label || d.label }}</option></select></label>
                  <label class="r-field"><span>Location</span><select v-model="pv.location" aria-label="Preview location"><option value="">Choose…</option><option v-for="l in testData.locations" :key="l.name" :value="l.name">{{ l.name }} ({{ l.state }})</option></select></label>
                  <label class="r-field"><span>Wage month</span><select v-model="pv.period" aria-label="Preview month"><option value="">Choose…</option><option v-for="p in locPeriods" :key="p" :value="p">{{ p }}</option></select></label>
                </template>
              </div>
              <button type="button" class="r-btn r-primary" :disabled="pv.busy || (!pv.test && (!pv.location || !pv.period))" @click="preview">{{ pv.busy ? 'Rendering…' : 'Render preview' }}</button>
              <p v-if="pv.img || pv.url" class="r-small" role="status">{{ pv.pages }} page(s) · {{ pv.missing }} missing value(s) reported · PDF sha256 {{ pv.sha?.slice(0, 16) }}…</p>
              <p v-if="pv.imgNote" class="r-small r-muted">{{ pv.imgNote }}</p>
              <div v-if="pv.img" class="gb-pageimg"><img :src="pv.img" alt="Page 1 of the draft register, rendered from synthetic data" /></div>
              <div v-if="pv.img || pv.url" class="r-row r-section-sm">
                <button v-if="!pv.url" type="button" class="r-btn r-sm" @click="openPdf">Get the full PDF</button>
                <a v-if="pv.url" class="r-btn r-sm" :href="pv.url" target="_blank" rel="noopener" :download="L.format_id + '-draft-preview.pdf'">Download the full PDF ({{ pv.pages }} page(s))</a>
              </div>
            </section>

            <!-- 8 test -->
            <section v-if="step === 'test'" class="r-card" aria-labelledby="s-test">
              <h2 id="s-test">8. Test cases and validation</h2>
              <p class="r-small r-muted">A test case is a made-up month of demo data. Press “Validate” first: you will see what the register prints, and you can click any value to make the test expect it. Validation must pass before the layout can be sent for approval.</p>
              <div v-for="(t, ti) in draft.tests" :key="t.id" class="gb-test">
                <div class="r-form-grid">
                  <label class="r-field"><span>Test name</span><input v-model="t.name" :aria-label="'Test ' + (ti + 1) + ' name'" :disabled="!write" /></label>
                  <label class="r-field"><span>Kind</span><select v-model="t.kind" :aria-label="'Test ' + (ti + 1) + ' kind'" :disabled="!write"><option value="positive">Positive (normal month)</option><option value="negative">Negative (missing data stays blank)</option><option value="boundary">Boundary (one or no employees)</option></select></label>
                  <label class="r-field"><span>Synthetic dataset</span><select v-model="t.dataset" :aria-label="'Test ' + (ti + 1) + ' dataset'" :disabled="!write"><option v-for="d in testData.datasets" :key="d.ID || d.id" :value="d.ID || d.id">{{ d.Label || d.label }}</option></select></label>
                  <label class="r-field"><span>Location</span><select v-model="t.location" :aria-label="'Test ' + (ti + 1) + ' location'" :disabled="!write"><option v-for="l in testData.locations" :key="l.name" :value="l.name">{{ l.name }}</option></select></label>
                  <label class="r-field"><span>Wage month</span><select v-model="t.period" :aria-label="'Test ' + (ti + 1) + ' month'" :disabled="!write"><option v-for="p in testData.locations.find(l => l.name === t.location)?.periods || []" :key="p" :value="p">{{ p }}</option></select></label>
                  <label class="r-field"><span>Expected number of rows (optional)</span><input :value="t.expect_rows ?? ''" type="number" min="0" :aria-label="'Test ' + (ti + 1) + ' expected rows'" :disabled="!write" @input="t.expect_rows = $event.target.value === '' ? undefined : +$event.target.value" /></label>
                </div>
                <table class="r-table gb-expect"><thead><tr><th scope="col">Row</th><th scope="col">Column</th><th scope="col">Expected value (empty = blank)</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead><tbody>
                  <tr v-for="(x, xi) in t.expect || []" :key="xi">
                    <td><input v-model.number="x.row" type="number" min="1" class="gb-num" :aria-label="'Test ' + (ti + 1) + ' expectation ' + (xi + 1) + ' row'" :disabled="!write" /></td>
                    <td><select v-model="x.column" :aria-label="'Test ' + (ti + 1) + ' expectation ' + (xi + 1) + ' column'" :disabled="!write"><option v-for="c in cols" :key="c.key" :value="c.key">{{ c.number ? c.number + '. ' : '' }}{{ c.label }}</option></select></td>
                    <td><input v-model="x.value" :aria-label="'Test ' + (ti + 1) + ' expectation ' + (xi + 1) + ' value'" :disabled="!write" /></td>
                    <td><button type="button" class="r-btn r-sm r-ghost" :disabled="!write" @click="t.expect.splice(xi, 1)">Remove</button></td>
                  </tr>
                </tbody></table>
                <div class="r-row"><button type="button" class="r-btn r-sm" :disabled="!write" @click="addExpect(t)">+ Expected value</button><button type="button" class="r-btn r-sm r-ghost" :disabled="!write || draft.tests.length < 2" @click="draft.tests.splice(ti, 1)">Remove test</button></div>
              </div>
              <div class="r-row r-section-sm"><button type="button" class="r-btn" :disabled="!write" @click="addTest">+ Add a test case</button><button type="button" class="r-btn r-primary" :disabled="validating" @click="validate">{{ validating ? 'Validating…' : 'Validate layout and run tests' }}</button></div>

              <div v-if="val" class="gb-val r-section-sm" aria-live="polite">
                <p class="r-alert" :class="val.ok ? 'r-ok' : 'r-err'" role="status"><strong>{{ val.ok ? 'Ready for approval.' : `${val.counts.error || 0} problem(s) to fix before approval.` }}</strong>&nbsp;{{ val.counts.warning || 0 }} warning(s). Revision {{ val.revision }}<span v-if="valStale"> — the layout changed since; validate again.</span></p>
                <p class="r-small r-muted">{{ val.note }}</p>
                <p v-if="unconfirmedIssues" class="r-alert r-info">{{ unconfirmedIssues }} of these are suggested fields waiting for a yes. <button v-if="write" type="button" class="r-btn r-sm r-primary" @click="confirmAllAndRevalidate">Confirm all suggested fields and validate again</button></p>
                <ul class="gb-issues"><li v-for="(i, k) in shownIssues" :key="k"><span class="r-badge" :class="ISSUE_TONE[i.level]">{{ i.level }}</span> {{ i.message }}<strong v-if="i.n > 1"> (×{{ i.n }})</strong> <button v-if="i.code !== 'unconfirmed_binding' || !write" type="button" class="r-link-btn r-xs" @click="go(issueStep(i))">Fix in “{{ STEP_NAME[issueStep(i)] }}”</button></li></ul>
                <p v-for="t in emptyTests" :key="'e' + t.id" class="r-alert r-warn">Test “{{ t.name }}” printed no rows for {{ draft.tests.find(x => x.id === t.id)?.location }} in {{ draft.tests.find(x => x.id === t.id)?.period }}: nothing in that month fits this register. Pick another location or month above, or set the test kind to “Boundary”.</p>
                <h3>Test results</h3>
                <ul class="gb-issues"><li v-for="tr in val.tests" :key="tr.id"><span class="r-badge" :class="tr.passed ? 'r-ok' : 'r-err'">{{ tr.passed ? 'Passed' : 'Failed' }}</span> <strong>{{ tr.name }}</strong> · {{ tr.rows }} row(s), {{ tr.pages }} page(s) on {{ tr.page_size }}, {{ tr.missing }} missing value(s)<ul v-if="tr.failures.length" class="r-small"><li v-for="(f, k) in tr.failures" :key="k">{{ f }}</li></ul></li></ul>
                <template v-for="tr in val.tests" :key="'s' + tr.id"><div v-if="tr.cells?.length && tr.columns?.length" class="gb-sample">
                  <h3>What “{{ tr.name }}” prints (first rows)</h3>
                  <p class="r-xs r-muted">Click a value to make it an expected value of the test, then validate again.</p>
                  <div class="r-table-wrap" tabindex="0" role="region" :aria-label="'Printed sample of ' + tr.name"><table class="r-table r-small"><thead><tr><th scope="col">Row</th><th v-for="k in tr.columns" :key="k" scope="col">{{ colLabel(k) }}</th></tr></thead><tbody>
                    <tr v-for="(row, ri) in tr.cells" :key="ri"><th scope="row">{{ ri + 1 }}</th><td v-for="(v, ci) in row" :key="ci"><button type="button" class="gb-cell" :disabled="!write" :aria-label="`Expect row ${ri + 1} ${colLabel(tr.columns[ci])} to print ${v || 'blank'}`" @click="expectFromSample(tr, ri, ci)">{{ v || '—' }}</button></td></tr>
                  </tbody></table></div></div></template>
                <h3>Missing bindings and data</h3>
                <table v-if="val.missing_bindings.length" class="r-table r-small"><thead><tr><th scope="col">Column</th><th scope="col">Field</th><th scope="col">Why</th><th scope="col">Cells</th></tr></thead><tbody>
                  <tr v-for="(m, k) in val.missing_bindings" :key="k"><td>{{ m.column }}</td><td>{{ describeBinding(m.binding, byBinding) }}</td><td>{{ m.reason === 'unbound_column' ? 'No field chosen' : 'Not in the test data' }}</td><td>{{ m.count }}</td></tr>
                </tbody></table>
                <p v-else class="r-small r-muted">None in the test months.</p>
                <h3>Overflow</h3>
                <p v-if="!val.overflow.length" class="r-small">Fits on {{ val.page_size || '—' }} without cutting any text.</p>
                <ul v-else class="r-small"><li v-for="(o, k) in val.overflow" :key="k">{{ o.message }} ({{ o.code }})</li></ul>
              </div>
            </section>

            <!-- 9 submit -->
            <section v-if="step === 'submit'" class="r-card" aria-labelledby="s-sub">
              <h2 id="s-sub">9. Submit for approval</h2>
              <ol class="gb-flow">
                <li><strong>Validate</strong> (step 8). <span v-if="val" class="r-badge" :class="val.ok && !valStale ? 'r-ok' : 'r-warn'">{{ val.ok && !valStale ? 'Ready' : 'Not ready' }}</span></li>
                <li><strong>Put it in a release</strong> with a title the checker will see.</li>
                <li><strong>Run the sandbox</strong>: every test, a real page render and a comparison with what is published now. The evidence is stored with hashes.</li>
                <li><strong>Submit</strong>. A compliance checker (not you) approves, then a release publisher (neither of you) publishes it as a new library version from a date they choose (by default the start of the next month).</li>
              </ol>
              <div class="r-card r-soft-card gb-changed" aria-live="polite">
                <h3 class="r-m0">What changed{{ changed.label ? ' since ' + changed.label : '' }}</h3>
                <p v-if="changed.items === null" class="r-small r-muted">Working out the changes…</p>
                <ul v-else-if="changed.items.length" class="r-small"><li v-for="(c, k) in changed.items" :key="k"><strong>{{ c.label }}</strong>: {{ CHANGE_TEXT[c.kind] || c.kind.replace(/_/g, ' ') }}<span v-if="c.before || c.after"> ({{ c.before || '—' }} → {{ c.after || '—' }})</span></li></ul>
                <p v-else class="r-small">No differences yet.</p>
                <p class="r-xs r-muted">The checker sees the same list. Check it says what you meant to change.</p>
              </div>
              <div v-if="openRelease" class="r-card r-soft-card">
                <p>In release <strong>{{ openRelease.title }}</strong> · <span class="r-badge" :class="STATUS_TONE[openRelease.status]">{{ STATUS_TEXT[openRelease.status] }}</span> <span v-if="!openRelease.current && openRelease.status !== 'draft'" class="r-badge r-warn">The layout changed after submission</span></p>
                <div v-if="['draft', 'changes_requested'].includes(openRelease.status)" class="r-row">
                  <button type="button" class="r-btn" :disabled="!!sub.busy" @click="runSandbox">{{ sub.busy === 'sandbox' ? 'Running the sandbox…' : 'Run the sandbox' }}</button>
                  <button type="button" class="r-btn r-primary" :disabled="!!sub.busy || !write" @click="submitRelease">{{ sub.busy === 'submit' ? 'Submitting…' : 'Submit for approval' }}</button>
                </div>
                <p v-if="sub.run" class="r-small" role="status"><span class="r-badge" :class="STATUS_TONE[sub.run.status]">Sandbox {{ STATUS_TEXT[sub.run.status] }}</span> {{ sub.run.summary }} · result {{ sub.run.result_hash?.slice(0, 12) }}…</p>
                <div v-if="sandboxProblems.length" class="r-alert r-err" role="alert"><div><strong>Why the sandbox failed</strong>
                  <ul class="r-small"><li v-for="(x, k) in sandboxProblems" :key="k">{{ x.text }} <button type="button" class="r-link-btn r-xs" @click="go(x.step)">Fix in “{{ STEP_NAME[x.step] }}”</button></li></ul>
                  <p class="r-xs">Fix it, validate again in step 8, then run the sandbox again.</p></div></div>
                <a class="r-btn r-sm" :href="`/records/workspace/governance/releases?release=${openRelease.id}`" @click.prevent="navigate(`/records/workspace/governance/releases?release=${openRelease.id}`)">Open the release</a>
              </div>
              <div v-else-if="write" class="r-row">
                <label class="r-field gb-grow"><span>Release title</span><input v-model="sub.title" aria-label="Release title" :placeholder="`${draft.entry.form_code} ${draft.entry.title}`" /></label>
                <button type="button" class="r-btn r-primary" :disabled="!!sub.busy" @click="createRelease">{{ sub.busy === 'release' ? 'Creating…' : 'Create release' }}</button>
              </div>
              <h3 class="r-section-sm">Published versions</h3>
              <ul class="r-small"><li v-for="p in L.publications" :key="p.id">Version {{ p.version }} · <span class="r-badge" :class="STATUS_TONE[p.status]">{{ STATUS_TEXT[p.status] }}</span> · in force {{ p.effective_from || '—' }} to {{ p.effective_to || 'open' }} · published {{ fmtDate(p.published_at) }}</li><li v-if="!L.publications.length" class="r-muted">Not published yet.</li></ul>
            </section>

            <details class="gb-side r-card" aria-label="Draft history" :open="histOpen" @toggle="histOpen = $event.target.open">
            <summary class="gb-side-h">Draft history and compare <span class="r-small r-muted">({{ L.history.length }} revisions)</span></summary>
            <section>
              <p class="r-xs r-muted">Every save is kept. Compare any revision with now, or restore it as a new revision.</p>
              <ol class="gb-hist">
                <li v-for="h in L.history.slice(0, 15)" :key="h.revision">
                  <strong>Rev {{ h.revision }}</strong> <span class="r-xs r-muted">{{ fmtDate(h.saved_at) }} · {{ h.saved_by_name }}</span><br><span class="r-xs">{{ h.note || h.columns + ' columns' }}</span>
                  <span v-if="h.revision !== L.revision" class="r-row gb-hist-a"><button type="button" class="r-link-btn r-xs" @click="compare(h.revision)">Compare</button><button v-if="write" type="button" class="r-link-btn r-xs" @click="restore(h.revision)">Restore</button></span>
                </li>
              </ol>
              <button v-if="L.base_format" type="button" class="r-btn r-sm" @click="compare('base')">Compare with the original format</button>
              <button v-if="L.publications.some(p => p.status === 'active')" type="button" class="r-btn r-sm" @click="compare('published')">Compare with the published version</button>
              <div v-if="cmp.changes" class="gb-cmp" aria-live="polite">
                <p class="r-small"><strong>{{ cmp.label }}</strong></p>
                <ul class="r-xs"><li v-for="(c, k) in cmp.changes" :key="k">{{ c.label }}: {{ c.kind.replace(/_/g, ' ') }}<span v-if="c.before || c.after"> ({{ c.before || '—' }} → {{ c.after || '—' }})</span></li><li v-if="!cmp.changes.length">No differences.</li></ul>
              </div>
            </section>
          </details>
            <div class="gb-actionbar">
              <button type="button" class="r-btn" :disabled="stepIdx === 0" @click="next(-1)">Back</button>
              <span class="r-small r-muted">Step {{ stepIdx + 1 }} of {{ STEPS.length }}</span>
              <button v-if="stepIdx < STEPS.length - 1" type="button" class="r-btn r-primary" @click="next(1)">Next: {{ STEPS[stepIdx + 1][1] }}</button>
            </div>
          </main>

        </div>
      </template>
    </template>
    <FieldPicker v-if="picker.open" :fields="ref_.fields" :numeric-only="picker.numeric" :header-only="picker.header" :title="picker.title" @select="onPick" @close="picker.open = false" />
  </div>
</template>

<style>
.gb-start-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(220px,1fr));gap:12px;margin:10px 0}
.gb-choice{text-align:left;display:grid;gap:6px;padding:16px;border:1px solid var(--r-rule);border-radius:var(--r-radius);background:#fff;cursor:pointer;font:inherit;color:inherit}
.gb-choice span{font-size:var(--r-fs-sm);color:var(--r-text-2)}
.gb-choice.on,.gb-choice:hover{border-color:var(--r-orange-line);background:var(--r-orange-tint)}
.gb-start-form{display:grid;gap:12px;margin-top:8px}
.gb-inline-err{display:block;color:var(--r-red,#b42318);margin-top:2px}
.gb-inline-err.warning{color:var(--r-text-2)}
.gb-cell{font:inherit;background:none;border:1px dashed transparent;padding:0 2px;cursor:pointer;color:inherit;text-align:left}
.gb-cell:hover:not(:disabled),.gb-cell:focus-visible{border-color:var(--r-orange-line)}
.gb-calcs li{display:flex;gap:8px;align-items:center;flex-wrap:wrap;margin:4px 0}
.gb-calcs li.on{background:var(--r-orange-tint)}
.gb-edit-pub{margin-top:4px}
.gb-needs summary{cursor:pointer}
.gb-pickfilters{grid-template-columns:repeat(auto-fit,minmax(150px,1fr))}
.gb-colopts td{background:var(--r-surface-2)}
.gb-clone summary{cursor:pointer}
.gb-clone-states{max-height:180px;overflow:auto}
.gb-results{list-style:none;padding:0;margin:0;max-height:260px;overflow:auto;display:grid;gap:4px}
.gb-grow{flex:1;min-width:220px}
.gb-sheet td,.gb-sheet th{font-size:12px;padding:2px 6px;white-space:nowrap}
.gb-sheet tr.hl td{background:var(--r-orange-tint);font-weight:700}
.gb-sheets{display:grid;gap:10px}
.gb-title{display:flex;justify-content:space-between;gap:12px;flex-wrap:wrap;align-items:center;padding:14px 18px;margin-bottom:12px}
.gb-savebar{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
.gb-steps ol{list-style:none;display:flex;gap:6px;flex-wrap:wrap;padding:0;margin:0 0 14px}
.gb-steps button{display:inline-flex;gap:8px;align-items:center;min-height:40px;padding:0 12px;border-radius:999px;border:1px solid var(--r-rule);background:#fff;font:inherit;font-size:var(--r-fs-sm);font-weight:600;color:var(--r-text-2);cursor:pointer}
.gb-steps button .n{display:inline-grid;place-items:center;width:22px;height:22px;border-radius:50%;background:var(--r-surface-2);font-size:12px}
.gb-steps button.done .n{background:var(--r-ok-bg);color:var(--r-ok)}
.gb-steps button[aria-current=step]{border-color:var(--r-orange);color:var(--r-head);background:var(--r-orange-tint)}
.gb-steps button[aria-current=step] .n{background:var(--r-orange-btn);color:#fff}
.gb-body{display:block}
.gb-main{display:grid;gap:14px;min-width:0}
.gb-main input:not([type=checkbox]):not([type=radio]),.gb-main select,.gb-main textarea{width:100%}
.gb-doctype{display:grid;gap:8px;margin-bottom:12px}
.gb-radio{display:flex;gap:10px;align-items:flex-start;padding:6px 0}
.gb-blocks{display:grid;grid-template-columns:repeat(auto-fill,minmax(230px,1fr));gap:10px;margin:10px 0}
.gb-block{display:grid;gap:6px;padding:12px;border:1px solid var(--r-rule);border-radius:12px;background:var(--r-surface)}
.gb-cols td{vertical-align:middle}
.gb-cols tr.drag{opacity:.5}
.gb-handle{cursor:grab;color:var(--r-text-3);padding:0 4px}
.gb-num{max-width:70px}
.gb-bind{list-style:none;padding:0;margin:0;display:grid;gap:6px}
.gb-bind li{display:grid;grid-template-columns:36px minmax(140px,1fr) minmax(160px,1.4fr) auto;gap:10px;align-items:center;padding:10px;border:1px solid var(--r-rule);border-radius:10px}
.gb-bind li.missing{border-color:#F0CFC9;background:#FFF8F6}
.gb-bind li.suggest{border-color:var(--r-info);background:var(--r-info-bg)}
.gb-bind-n{font-weight:700;color:var(--r-text-3)}
.gb-operands{display:grid;gap:8px;margin:8px 0}
.gb-opdesc{align-self:end}
.gb-margins{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:10px}
.gb-pageimg{margin-top:10px;border:1px solid var(--r-rule);border-radius:10px;overflow:auto;max-height:720px;background:#f3f4f6;padding:8px}
.gb-pageimg img{display:block;max-width:100%;height:auto;margin:0 auto;box-shadow:var(--r-shadow-2)}
.gb-test{border:1px solid var(--r-rule);border-radius:12px;padding:12px;margin:10px 0;display:grid;gap:8px}
.gb-issues{list-style:none;padding:0;display:grid;gap:6px}
.gb-flow{display:grid;gap:6px}
.gb-actionbar{position:sticky;bottom:8px;z-index:5;display:flex;justify-content:space-between;align-items:center;gap:10px;padding:12px 16px;background:rgba(255,255,255,.96);border:1px solid var(--r-rule);border-radius:var(--r-radius);box-shadow:var(--r-shadow-2)}
.gb-side{padding:14px 18px}
.gb-side summary{cursor:pointer;font-weight:700}
.gb-side-h{font-size:var(--r-fs-h3)}
.gb-hist{list-style:none;padding:0;margin:8px 0;display:grid;grid-template-columns:repeat(auto-fill,minmax(220px,1fr));gap:8px;max-height:360px;overflow:auto}
.gb-hist-a{gap:8px}
.gb-cmp{margin-top:10px;border-top:1px solid var(--r-rule);padding-top:8px}
@media (max-width: 640px){.gb-bind li{grid-template-columns:28px 1fr}.gb-bind li>*:nth-child(n+3){grid-column:1/-1}.gb-margins{grid-template-columns:repeat(2,minmax(0,1fr))}.gb-steps ol{flex-wrap:nowrap;overflow-x:auto}}
</style>

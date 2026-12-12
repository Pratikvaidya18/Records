<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';

// This panel has no batch, import, cache-approval or output events/routes.
const props = defineProps({ clientId: { type: String, required: true }, period: { type: String, required: true }, busy: Boolean });
const expanded = ref(false), available = ref(false), working = ref(''), error = ref(''), notice = ref(''), stale = ref(false);
const references = ref([]), fields = ref([]), file = ref(null), synthetic = ref(false), manifest = ref(null), page = ref(null), receipts = ref([]), saved = ref(null);
const previewSheet = ref(''), previousOffsets = ref([]), domain = ref(''), grain = ref(''), purpose = ref(''), acknowledged = ref(false), mappings = ref({}), mappingOffset = ref(0);
const range = ref({ sheet_index: '', first_row: '', last_row: '', first_column: '', last_column: '' });
let epoch = 0;
const pageSize = 25, mappingPageSize = 20;
const locked = computed(() => props.busy || !!working.value);
const frozen = computed(() => locked.value || stale.value);
const sheets = computed(() => manifest.value?.coverage.sheets || []);
const chosenSheet = computed(() => sheets.value.find(sheet => sheet.sheet_index === Number(range.value.sheet_index)));
const columnName = n => { let value = ''; while (n > 0) { n--; value = String.fromCharCode(65 + n % 26) + value; n = Math.floor(n / 26); } return value; };
const format = value => value == null ? 'unknown' : Number(value).toLocaleString('en-US');
const words = value => String(value || 'unknown').replaceAll('_', ' ');
const details = value => JSON.stringify(value, null, 2);
const hash = value => /^[a-f0-9]{64}$/.test(value || '');
const evidenceId = value => /^[a-f0-9]{32}$/.test(value || '');
const quarantine = value => value?.accepted === false && ['forbidden', 'forbidden_in_this_adapter'].includes(value.canonical_admission);
const count = value => Number.isSafeInteger(value) && value >= 0;
const endpoint = (suffix = '', extra = '') => `/api/source-evidence${suffix}?client_id=${encodeURIComponent(props.clientId)}${extra}`;
const sameBindings = value => value.source_sha256 === manifest.value?.source_sha256 && value.manifest_sha256 === manifest.value?.manifest_sha256;
const validRange = computed(() => {
  const x = Object.fromEntries(Object.entries(range.value).map(([key, value]) => [key, Number(value)])), sheet = chosenSheet.value;
  return sheet && Object.values(x).every(value => Number.isInteger(value) && value > 0) && x.first_row <= x.last_row && x.last_row <= sheet.rows && x.first_column <= x.last_column && x.last_column <= sheet.columns;
});
const columns = computed(() => validRange.value ? Array.from({ length: Number(range.value.last_column) - Number(range.value.first_column) + 1 }, (_, i) => Number(range.value.first_column) + i) : []);
const visibleColumns = computed(() => columns.value.slice(mappingOffset.value, mappingOffset.value + mappingPageSize));
const undecided = computed(() => { const chosen = new Set(Object.keys(mappings.value)); return columns.value.filter(column => !chosen.has(String(column))); });
const rectangleSlots = computed(() => validRange.value ? (Number(range.value.last_row) - Number(range.value.first_row) + 1) * columns.value.length : null);
const mappingIssue = computed(() => {
  if (!validRange.value) return 'Choose an explicit sheet and a valid physical range within its bounds.';
  if (undecided.value.length) return `${undecided.value.length} selected columns need an explicit field or unmapped choice.`;
  const targets = Object.values(mappings.value).filter(Boolean);
  if (targets.some(target => !fields.value.some(field => field.key === target))) return 'An unsupported mapping target must be corrected.';
  if (new Set(targets).size !== targets.length) return 'Duplicate mapping targets must be corrected.';
  return '';
});
const canSave = computed(() => manifest.value && !frozen.value && !mappingIssue.value && !!domain.value && !!grain.value && purpose.value.trim().length >= 8 && purpose.value.length <= 256 && acknowledged.value);
const scopedReferences = computed(() => references.value.filter(reference => reference.period === props.period));
function clearDraft() { domain.value = ''; grain.value = ''; purpose.value = ''; acknowledged.value = false; range.value = { sheet_index: '', first_row: '', last_row: '', first_column: '', last_column: '' }; mappings.value = {}; mappingOffset.value = 0; saved.value = null; }
function clearSource() { manifest.value = null; page.value = null; receipts.value = []; previewSheet.value = ''; previousOffsets.value = []; stale.value = false; clearDraft(); }
function resetContext() { epoch++; working.value = ''; available.value = false; references.value = []; fields.value = []; file.value = null; synthetic.value = false; clearSource(); error.value = ''; notice.value = 'Context changed. Reopen the evidence service and review the source again.'; }
watch(() => [props.clientId, props.period], resetContext);
onBeforeUnmount(() => { epoch++; });
watch(range, () => { mappings.value = {}; mappingOffset.value = 0; acknowledged.value = false; if (saved.value) notice.value = ''; saved.value = null; }, { deep: true });
watch([domain, grain, purpose, mappings], () => { acknowledged.value = false; if (saved.value) notice.value = ''; saved.value = null; }, { deep: true });
async function readJSON(response) {
  let body;
  try { body = await response.json(); } catch { throw Error('The evidence service returned unreadable data. No fallback evidence is available.'); }
  if (!response.ok) { const failure = Error(body.code || body.error || 'EVIDENCE_REQUEST_FAILED'); failure.status = response.status; throw failure; }
  return body;
}
function fail(failure) {
  error.value = failure.message || 'The evidence service is unavailable.';
  if (failure.status === 503) { available.value = false; error.value = `Evidence review is disabled or unavailable: ${error.value}. Trusted operator configuration is required; there is no fallback parser.`; }
  if (failure.status === 409) { stale.value = true; page.value = null; acknowledged.value = false; }
}
function validateManifest(value) {
  if (!quarantine(value) || value.mode !== 'synthetic-development-review-only' || value.schema !== 'chunked-source-evidence-v1-review-only' || !evidenceId(value.evidence_id) || !hash(value.source_sha256) || !hash(value.manifest_sha256) || !Array.isArray(value.coverage?.sheets) || value.coverage.sheets.length < 1 || value.coverage.sheets.length > 24 || value.coverage.sheet_count !== value.coverage.sheets.length || !count(value.coverage.totals?.explicit_cells) || !Array.isArray(value.required_review_gates) || !value.required_review_gates.length) throw Error('Unsupported evidence receipt. Review remains blocked.');
  const indices = new Set(); let total = 0;
  for (const sheet of value.coverage.sheets) {
    if (!Number.isInteger(sheet.sheet_index) || sheet.sheet_index < 1 || indices.has(sheet.sheet_index) || !count(sheet.rows) || !count(sheet.columns) || sheet.columns > 512 || !count(sheet.counts?.explicit_cells)) throw Error('Unsupported source-sheet accounting. Review remains blocked.');
    indices.add(sheet.sheet_index); total += sheet.counts.explicit_cells;
  }
  if (total !== value.coverage.totals.explicit_cells) throw Error('Whole-source and sheet counts disagree. Review remains blocked.');
  return value;
}
async function connect() {
  if (locked.value) return;
  expanded.value = true; const token = ++epoch; working.value = 'Connecting to the evidence service'; error.value = ''; notice.value = ''; available.value = false; clearSource();
  try {
    const value = await readJSON(await fetch(endpoint()));
    if (token !== epoch) return;
    if (!quarantine(value) || value.mode !== 'synthetic-development-review-only' || !Array.isArray(value.references) || value.references.some(item => !evidenceId(item.evidence_id) || item.client_id !== props.clientId || !hash(item.source_sha256) || !hash(item.manifest_sha256))) throw Error('Unsupported evidence reference response. Review remains blocked.');
    const vocabulary = await readJSON(await fetch('/api/fields'));
    if (token !== epoch) return;
    if (!Array.isArray(vocabulary.fields) || !vocabulary.fields.length || vocabulary.fields.some(field => typeof field.key !== 'string' || !field.key)) throw Error('The server field vocabulary is unavailable. Mapping drafts remain blocked.');
    references.value = value.references; fields.value = vocabulary.fields; available.value = true;
  } catch (failure) { if (token === epoch) { references.value = []; fields.value = []; fail(failure); } }
  finally { if (token === epoch) working.value = ''; }
}
function chooseFile(event) {
  if (frozen.value) return;
  const incoming = Array.from(event.target.files || []); file.value = null; synthetic.value = false; clearSource(); error.value = ''; notice.value = '';
  if (incoming.length !== 1 || !/\.xls$/i.test(incoming[0].name)) error.value = 'Choose exactly one synthetic .xls file. Supported plain .xlsx files use ordinary source intake.';
  else if (!incoming[0].size || incoming[0].size > 8 * 1024 * 1024) error.value = 'The synthetic .xls file must be nonempty and no larger than 8 MiB.';
  else file.value = incoming[0];
  event.target.value = '';
}
function validSelection(value) {
  const receipt = value?.receipt, request = value?.request, x = request?.range;
  const current = value?.current_cumulative_source_selected_cells;
  const validCurrent = !Object.hasOwn(value || {}, 'current_cumulative_source_selected_cells') || (count(current) && current >= receipt?.cumulative_source_selected_cells && current >= receipt?.selected_explicit_cells && current <= Math.min(100000, manifest.value.coverage.totals.explicit_cells));
  const validReceiptHash = !Object.hasOwn(value || {}, 'receipt_sha256') || hash(value.receipt_sha256);
  return validCurrent && validReceiptHash && quarantine(value) && quarantine(receipt) && value.status === 'quarantined_mapping_draft' && typeof value.selection_id === 'string' && value.selection_id.length > 0 && value.evidence_id === manifest.value?.evidence_id && value.client_id === props.clientId && value.period === props.period && value.source_sha256 === manifest.value.source_sha256 && hash(value.selection_fingerprint) && sameBindings(receipt) && hash(receipt.selection_content_sha256) && count(receipt.selected_explicit_cells) && receipt.selected_explicit_cells > 0 && count(receipt.selected_formula_cells) && receipt.selected_formula_cells <= receipt.selected_explicit_cells && count(receipt.cumulative_source_selected_cells) && receipt.cumulative_source_selected_cells >= receipt.selected_explicit_cells && receipt.cumulative_source_selected_cells <= Math.min(100000, manifest.value.coverage.totals.explicit_cells) && receipt.source_total_explicit_cells === manifest.value.coverage.totals.explicit_cells && Array.isArray(receipt.required_review_gates) && stable(receipt.required_review_gates) === stable(manifest.value.required_review_gates) && request.expected_manifest_sha256 === manifest.value.manifest_sha256 && request.expected_source_sha256 === manifest.value.source_sha256 && request.acknowledge_review_only === true && ['employees', 'earnings', 'attendance_leave', 'accidents'].includes(request.domain) && ['employee', 'monthly', 'daily', 'event'].includes(request.record_grain) && x && ['sheet_index', 'first_row', 'last_row', 'first_column', 'last_column'].every(key => Number.isInteger(x[key]) && x[key] > 0);
}
function validateSelections(value) {
  if (!quarantine(value) || !Array.isArray(value.selections) || value.selections.length > 64 || value.selections.some(selection => !validSelection(selection))) throw Error('Saved quarantine selections could not be verified. Refresh the source to review again.');
  return value.selections;
}
async function readSource(id, token) {
  const source = validateManifest(await readJSON(await fetch(endpoint(`/${id}`))));
  if (token !== epoch) return;
  if (source.evidence_id !== id || source.period !== props.period) throw Error('Evidence source context does not match this review.');
  manifest.value = source;
  const selections = await readJSON(await fetch(endpoint(`/${id}/selections`)));
  if (token !== epoch) return;
  receipts.value = validateSelections(selections);
}
async function openSource(id = manifest.value?.evidence_id) {
  if (locked.value || !id) return;
  const token = ++epoch; working.value = 'Reading immutable source evidence'; error.value = ''; notice.value = ''; clearSource();
  try { await readSource(id, token); }
  catch (failure) { if (token === epoch) { clearSource(); fail(failure); } }
  finally { if (token === epoch) working.value = ''; }
}
async function upload() {
  if (!available.value || frozen.value || !file.value || !synthetic.value || !props.period) return;
  const body = new FormData(); body.append('file', file.value); const token = ++epoch; working.value = 'Retaining synthetic evidence in quarantine'; error.value = ''; notice.value = ''; clearSource();
  try {
    const source = validateManifest(await readJSON(await fetch(endpoint('', `&period=${encodeURIComponent(props.period)}`), { method: 'POST', body })));
    if (token !== epoch) return;
    if (source.period !== props.period) throw Error('Evidence period does not match this review.');
    manifest.value = source;
    if (!references.value.some(item => item.evidence_id === source.evidence_id)) references.value.push({ evidence_id: source.evidence_id, period: props.period });
    const selections = await readJSON(await fetch(endpoint(`/${source.evidence_id}/selections`)));
    if (token !== epoch) return;
    receipts.value = validateSelections(selections);
    notice.value = 'Source retained in quarantine. Select a sheet to inspect cells, then explicitly choose the review scope.';
  } catch (failure) { if (token === epoch) { clearSource(); fail(failure); } }
  finally { if (token === epoch) working.value = ''; }
}
async function loadPage(offset = 0, history = []) {
  if (frozen.value || !manifest.value || !previewSheet.value) return;
  const token = ++epoch, id = manifest.value.evidence_id, sheetIndex = Number(previewSheet.value); working.value = 'Reading a bounded source-cell page'; error.value = ''; page.value = null;
  try {
    const value = await readJSON(await fetch(endpoint(`/${id}/cells`, `&sheet_index=${sheetIndex}&offset=${offset}&limit=${pageSize}`)));
    if (token !== epoch) return;
    const total = sheets.value.find(sheet => sheet.sheet_index === sheetIndex)?.counts.explicit_cells;
    if (!quarantine(value) || !sameBindings(value) || value.evidence_id !== id || value.sheet_index !== sheetIndex || value.offset !== offset || value.total !== total || !Array.isArray(value.cells) || value.returned !== value.cells.length || value.returned > pageSize || offset + value.returned > total || (value.next_offset === null ? offset + value.returned !== total : value.returned < 1 || value.next_offset !== offset + value.returned || value.next_offset >= total)) throw Error('The source-cell page could not be verified. No replacement cells are shown.');
    page.value = value; previousOffsets.value = history;
  } catch (failure) { if (token === epoch) fail(failure); }
  finally { if (token === epoch) working.value = ''; }
}
function retainUnmapped() { if (frozen.value) return; for (const column of undecided.value) mappings.value[column] = ''; }
function selectionBody() { return { expected_manifest_sha256: manifest.value.manifest_sha256, expected_source_sha256: manifest.value.source_sha256, domain: domain.value, record_grain: grain.value, range: Object.fromEntries(Object.entries(range.value).map(([key, value]) => [key, Number(value)])), mapping_draft: { ...mappings.value }, selection_purpose: purpose.value, acknowledge_review_only: true }; }
const stable = value => JSON.stringify(value && typeof value === 'object' && !Array.isArray(value) ? Object.fromEntries(Object.keys(value).sort().map(key => [key, JSON.parse(stable(value[key]))])) : value);
async function save() {
  if (!canSave.value) return;
  const request = selectionBody();
  if (new TextEncoder().encode(JSON.stringify(request)).length > 16384) { error.value = 'The mapping draft exceeds the 16 KiB request limit. Review a smaller legitimate scope.'; return; }
  const token = ++epoch; working.value = 'Saving a quarantined mapping draft'; error.value = ''; notice.value = ''; saved.value = null; let successfulStatus = false;
  try {
    const response = await fetch(endpoint(`/${manifest.value.evidence_id}/selections`), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(request) }); successfulStatus = response.ok;
    const value = await readJSON(response);
    if (token !== epoch) return;
    if (!validSelection(value) || stable(value.request) !== stable(request)) throw Error('The draft may have been saved, but its receipt could not be verified. Refresh the source before any further review.');
    saved.value = value; receipts.value = [...receipts.value.filter(item => item.selection_id !== value.selection_id), value];
    notice.value = 'Mapping draft saved in quarantine. No data was admitted and no formula cache was approved.';
  } catch (failure) { if (token === epoch) { fail(failure); if (successfulStatus || (!failure.status && failure.message !== 'EVIDENCE_REQUEST_FAILED')) { stale.value = true; acknowledged.value = false; notice.value = 'Save outcome is unconfirmed. Refresh the source and inspect saved receipts before deciding whether to submit again.'; } } }
  finally { if (token === epoch) working.value = ''; }
}
</script>

<template>
<section class="evidence-review" aria-label="Quarantined evidence review" :aria-busy="!!working">
  <span class="evidence-badge">OPTIONAL · SYNTHETIC · REVIEW ONLY</span>
  <h2>Quarantined evidence review</h2>
  <p>Inspect retained legacy .xls source evidence separately from ordinary source intake. Supported plain .xlsx and CSV files continue through the existing workflow.</p>
  <p class="evidence-boundary">This development service is disabled by default and accepts synthetic files only. Saving a mapping draft never creates a run, admits canonical data, approves formula caches or produces an output. Client processing and legal readiness remain unverified.</p>
  <button v-if="!expanded" type="button" :disabled="locked" @click="connect">Open quarantined evidence review</button>
  <template v-else>
    <p v-if="working" role="status">{{working}}…</p>
    <p v-if="error" role="alert" class="evidence-error">{{error}}</p>
    <p v-if="notice" role="status">{{notice}}</p>
    <p v-if="stale" class="evidence-boundary">This evidence review is locked. Refresh the source and review the range and mappings again. No write is retried automatically.</p>
    <button v-if="!available" type="button" :disabled="locked" @click="connect">Retry evidence service</button>
    <template v-if="available">
      <p>Development namespace: {{clientId}} · Reporting period: {{period}}. This is not authenticated tenant access.</p>
      <fieldset :disabled="frozen" class="evidence-upload"><legend>One synthetic legacy workbook</legend>
        <label>Synthetic .xls evidence file<input type="file" accept=".xls" aria-label="Synthetic .xls evidence file" @change="chooseFile" /></label>
        <p v-if="file">Selected file: {{file.name}} · {{format(file.size)}} bytes</p>
        <label class="evidence-check"><input v-model="synthetic" type="checkbox" aria-label="Synthetic evidence only" />This file contains synthetic test data only.</label>
        <button type="button" :disabled="!file || !synthetic || !period" @click="upload">Upload synthetic evidence</button>
      </fieldset>
      <details v-if="scopedReferences.length" class="evidence-references"><summary>Retained evidence references for this period ({{scopedReferences.length}})</summary><button v-for="reference in scopedReferences" :key="reference.evidence_id" type="button" :disabled="locked" @click="openSource(reference.evidence_id)">Review evidence {{reference.evidence_id}}</button></details>
      <template v-if="manifest">
        <div class="evidence-source" aria-label="Whole-source accounting">
          <h3>Entire retained source</h3>
          <p><strong>{{format(manifest.coverage.totals.explicit_cells)}} explicit cells · {{manifest.coverage.sheet_count}} sheets</strong>. These totals cover the whole file, including cells outside any selection.</p>
          <p>{{format(manifest.coverage.totals.formula_cells)}} formula cells · {{format(manifest.coverage.totals.literal_cells)}} literal cells. Formula caches are untrusted; freshness is unknown. Formulas have not been evaluated.</p>
          <p class="evidence-hash">Evidence ID: {{manifest.evidence_id}}<br />Source SHA-256: {{manifest.source_sha256}}<br />Manifest SHA-256: {{manifest.manifest_sha256}}</p>
          <button type="button" :disabled="locked" @click="openSource()">Refresh source and reset draft</button>
          <ul class="evidence-sheets"><li v-for="sheet in sheets" :key="sheet.sheet_index">Sheet {{sheet.sheet_index}} · {{format(sheet.counts.explicit_cells)}} explicit cells · {{format(sheet.rows)}} physical rows × {{format(sheet.columns)}} columns · {{format(sheet.counts.formula_cells)}} formula cells<details><summary>Complete sheet counts</summary><dl><template v-for="(value, key) in sheet.counts" :key="key"><dt>{{words(key)}}</dt><dd>{{format(value)}}</dd></template></dl><p class="evidence-hash">Sheet-name hash: {{sheet.sheet_name_sha256}}</p></details></li></ul>
          <details><summary>Complete whole-file counts and limits</summary><pre>{{details({ counts: manifest.coverage.totals, limits: manifest.limits, source_gates: manifest.source_gates })}}</pre></details>
          <h3>Unresolved review gates</h3><p>All gates below remain open, including after saving. This panel cannot clear them.</p><ul aria-label="Unresolved evidence gates"><li v-for="gate in manifest.required_review_gates" :key="gate">{{words(gate)}}</li></ul>
        </div>
        <div class="evidence-cells" aria-label="Retained source cells">
          <h3>Page retained source cells</h3>
          <label>Preview sheet<select v-model="previewSheet" aria-label="Evidence preview sheet" :disabled="frozen" @change="loadPage(0, [])"><option value="">Choose a sheet</option><option v-for="sheet in sheets" :key="sheet.sheet_index" :value="sheet.sheet_index">Sheet {{sheet.sheet_index}}</option></select></label>
          <p>Pages contain at most {{pageSize}} retained explicit cells, using cell ordinals rather than row offsets. Paging does not change your selected scope.</p>
          <button v-if="previewSheet && !page" type="button" :disabled="frozen" @click="loadPage(0, [])">Load source-cell page</button>
          <template v-if="page">
            <p>Cell ordinals {{page.returned ? page.offset + 1 : 0}}–{{page.offset + page.returned}} of {{format(page.total)}} on sheet {{page.sheet_index}}.</p>
            <div class="evidence-actions"><button type="button" :disabled="frozen || !previousOffsets.length" @click="loadPage(previousOffsets.at(-1), previousOffsets.slice(0, -1))">Previous cells</button><button type="button" :disabled="frozen || page.next_offset === null" @click="loadPage(page.next_offset, [...previousOffsets, page.offset])">Next cells</button></div>
            <ol class="evidence-cell-list"><li v-for="cell in page.cells" :key="`${cell.row}:${cell.column}`" class="evidence-cell"><strong>{{cell.coordinate}} · row {{cell.row}}, column {{cell.column}}</strong><p>{{cell.formula ? 'Formula cache evidence (untrusted)' : 'Literal source evidence'}} · {{cell.value?.kind || 'unknown type'}}: <span class="evidence-value">{{cell.value?.raw_value ?? 'No raw value'}}</span></p><p v-if="cell.formula">Cache trust: {{cell.formula.cache_trusted === false ? 'untrusted' : 'not authorized'}} · Freshness: {{cell.formula.cache_freshness || 'unknown'}} · Formula semantics not evaluated.</p><details><summary>Typed value, style, formula and source provenance</summary><pre>{{details({ value: cell.value, style: cell.style, formula: cell.formula, biff_source: cell.biff_source, presence: cell.presence, origin: cell.origin })}}</pre></details></li></ol>
          </template>
        </div>
        <fieldset :disabled="frozen" class="evidence-selection"><legend>Explicit mapping draft for review</legend>
          <div class="evidence-grid"><label>Domain<select v-model="domain" aria-label="Evidence domain"><option value="">Choose domain</option><option value="employees">Employees</option><option value="earnings">Earnings</option><option value="attendance_leave">Attendance / leave</option><option value="accidents">Accidents</option></select></label><label>Record grain<select v-model="grain" aria-label="Evidence record grain"><option value="">Choose grain</option><option value="employee">Employee</option><option value="monthly">Monthly</option><option value="daily">Daily</option><option value="event">Event</option></select></label><label>Selected sheet<select v-model="range.sheet_index" aria-label="Evidence selected sheet"><option value="">Choose sheet</option><option v-for="sheet in sheets" :key="sheet.sheet_index" :value="sheet.sheet_index">Sheet {{sheet.sheet_index}}</option></select></label></div>
          <div class="evidence-grid"><label v-for="(label, key) in {first_row:'First row',last_row:'Last row',first_column:'First column',last_column:'Last column'}" :key="key">{{label}}<input v-model="range[key]" type="number" min="1" :max="key.includes('column') ? chosenSheet?.columns : chosenSheet?.rows" :aria-label="`Evidence ${label.toLowerCase()}`" /></label></div>
          <p v-if="chosenSheet">Sheet bounds: rows 1–{{chosenSheet.rows}}, columns 1–{{chosenSheet.columns}}. Physical positions are one-based.</p>
          <p>Selected-scope explicit-cell count: {{saved ? format(saved.receipt.selected_explicit_cells) : 'not yet counted by the server'}}.<span v-if="validRange"> The rectangle contains {{format(rectangleSlots)}} possible positions; blank positions are not explicit source cells.</span></p>
          <label>Purpose of this domain/table selection<textarea v-model="purpose" aria-label="Evidence selection purpose" minlength="8" maxlength="256" rows="2"></textarea></label>
          <template v-if="validRange">
            <h4>Physical-column mapping draft</h4><p>{{columns.length}} selected columns. Every column needs a field choice or an explicit unmapped decision. These choices remain quarantined and do not approve a mapping for processing.</p>
            <details v-if="undecided.length"><summary>{{undecided.length}} undecided columns, including off-page columns</summary><p>{{undecided.map(column => `${columnName(column)} (${column})`).join(', ')}}</p><button type="button" @click="retainUnmapped">Retain all undecided selected columns unmapped</button></details>
            <div class="evidence-grid"><label v-for="column in visibleColumns" :key="column">Column {{columnName(column)}} ({{column}})<select :value="Object.hasOwn(mappings, column) ? mappings[column] : '__undecided__'" :aria-label="`Evidence map column ${column}`" @change="mappings[column] = $event.target.value"><option value="__undecided__" disabled>Choose a field</option><option value="">Retain unmapped</option><option v-for="field in fields" :key="field.key" :value="field.key">{{field.label || field.key}} ({{field.key}})</option></select></label></div>
            <div class="evidence-actions"><button type="button" :disabled="mappingOffset === 0" @click="mappingOffset -= mappingPageSize">Previous mapping columns</button><span>Columns {{mappingOffset + 1}}–{{Math.min(mappingOffset + mappingPageSize, columns.length)}} of {{columns.length}}</span><button type="button" :disabled="mappingOffset + mappingPageSize >= columns.length" @click="mappingOffset += mappingPageSize">Next mapping columns</button></div>
          </template>
          <p v-if="mappingIssue">{{mappingIssue}}</p>
          <label class="evidence-check"><input v-model="acknowledged" type="checkbox" aria-label="Acknowledge quarantined mapping draft" />I reviewed this draft as quarantined evidence only. Formula caches remain untrusted, and all admission and legal gates remain unresolved.</label>
          <button type="button" :disabled="!canSave" @click="save">Save mapping draft for review</button>
        </fieldset>
        <section v-if="saved" class="evidence-receipt" aria-label="Saved quarantine selection receipt"><h3>Quarantined draft receipt</h3><p>Selected explicit cells: {{format(saved.receipt.selected_explicit_cells)}} · selected formula cells: {{format(saved.receipt.selected_formula_cells)}}.</p><p>Cumulative selected cells at save: {{format(saved.receipt.cumulative_source_selected_cells)}}. This immutable receipt count remains unchanged on replay.</p><p v-if="Object.hasOwn(saved, 'current_cumulative_source_selected_cells')" aria-label="Current source selection union">Current union across all review selections: {{format(saved.current_cumulative_source_selected_cells)}} explicit cells for this client and source, checked for this response. This count is not continuously refreshed.</p><p v-else aria-label="Current source selection union">Current union across all review selections: unavailable in this response. Only the {{format(saved.receipt.cumulative_source_selected_cells)}}-cell count at save is known.</p><p>Entire source: {{format(saved.receipt.source_total_explicit_cells)}} explicit cells. The cumulative source-selection cap is 100,000; a smaller selection does not erase the rest of the file.</p><p>Status: quarantined_mapping_draft · accepted: false · canonical admission: forbidden.</p><p class="evidence-hash">Selection ID: {{saved.selection_id}}<br />Selection fingerprint: {{saved.selection_fingerprint}}<br />Selection content SHA-256: {{saved.receipt.selection_content_sha256}}<template v-if="saved.receipt_sha256"><br />Receipt SHA-256: {{saved.receipt_sha256}}</template></p></section>
        <details v-if="receipts.length" class="evidence-saved"><summary>Saved review-only selections ({{receipts.length}})</summary><ul><li v-for="receipt in receipts" :key="receipt.selection_id">{{receipt.selection_id}} · {{words(receipt.request.domain)}} / {{words(receipt.request.record_grain)}} · sheet {{receipt.request.range.sheet_index}}, rows {{receipt.request.range.first_row}}–{{receipt.request.range.last_row}}, columns {{receipt.request.range.first_column}}–{{receipt.request.range.last_column}} · {{format(receipt.receipt.selected_explicit_cells)}} selected cells, {{format(receipt.receipt.cumulative_source_selected_cells)}} cumulative at save · quarantined, not admitted</li></ul></details>
      </template>
    </template>
  </template>
</section>
</template>

<style scoped>
.evidence-review{padding:22px;border:1px solid #c8d6e1;border-radius:14px;margin-bottom:28px;background:#f6f8fb;color:#243747}.evidence-review h2{font-size:21px;margin:12px 0}.evidence-review h3{font-size:18px}.evidence-review p,.evidence-review li{line-height:1.55}.evidence-review button{cursor:pointer;min-height:36px;padding:7px 12px;border:1px solid #92a8bb;border-radius:6px;background:white;font:inherit}.evidence-review button:disabled{opacity:.5;cursor:not-allowed}.evidence-review :is(button,input,select,textarea,summary):focus-visible{outline:3px solid #3379d3;outline-offset:3px}.evidence-badge{font-size:12px;font-weight:700;color:#754a10}.evidence-boundary{background:#fff1d6;border-radius:8px;padding:12px}.evidence-error{color:#8c2727;background:#ffeded;padding:12px;border-radius:8px}.evidence-review fieldset{min-width:0;padding:16px;border:1px solid #bdcddd;border-radius:8px;margin:20px 0}.evidence-review legend{font-weight:700;padding:0 6px}.evidence-review label{display:block;font-size:14px}.evidence-review :is(select,input[type=number],textarea){display:block;width:100%;min-width:0;margin:6px 0 12px;padding:8px;border:1px solid #90a4b5;border-radius:5px;background:white;color:inherit;font:inherit}.evidence-check{display:flex!important;gap:10px;margin:16px 0;align-items:flex-start}.evidence-check input{flex:none;margin-top:5px}.evidence-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px}.evidence-actions{display:flex;flex-wrap:wrap;gap:12px;align-items:center;margin:14px 0}.evidence-review details{margin:12px 0}.evidence-review summary{cursor:pointer;font-weight:600}.evidence-review pre{max-height:320px;overflow:auto;white-space:pre-wrap;overflow-wrap:anywhere;padding:12px;background:#eef2f6;font-size:12px}.evidence-hash{font-size:12px;overflow-wrap:anywhere}.evidence-source,.evidence-cells,.evidence-receipt{margin-top:24px;padding-top:10px;border-top:1px solid #c8d6e1}.evidence-sheets>li{margin-bottom:14px}.evidence-review dl{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:5px 16px}.evidence-review dd{margin:0}.evidence-cell-list{list-style:none;padding:0}.evidence-cell{background:white;border:1px solid #d1dde7;border-radius:8px;padding:12px;margin:10px 0;overflow-wrap:anywhere}.evidence-value{white-space:pre-wrap}.evidence-references button{display:block;margin-top:8px;overflow-wrap:anywhere}.evidence-saved li{overflow-wrap:anywhere;margin:10px 0}@media(max-width:700px){.evidence-review{padding:16px}.evidence-grid{grid-template-columns:1fr}}
</style>

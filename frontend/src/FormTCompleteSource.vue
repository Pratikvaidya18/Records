<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import GuidedIntake from './GuidedIntake.vue';

const props = defineProps({ clientId: { type: String, required: true } });
const BASE = '/api/form-t-complete-source';
// Public finite September contract. No employee facts or fixture values live here.
const BODY_IDS = new Set([
  "pilot.serial", "pilot.employee_id", "pilot.employee_name", "pilot.attendance_code",
  "pilot.suspension_dates", "pilot.employee_signature", "pilot.basic_plus_da", "pilot.parent_spouse_name",
  "pilot.sex_as_recorded", "pilot.designation_department", "pilot.date_of_joining", "pilot.esic_number",
  "pilot.pf_number", "pilot.uan_number", "pilot.fixed_wages_including_vda", "pilot.payable_days",
  "pilot.overtime_hours", "pilot.vda", "pilot.hra", "pilot.conveyance",
  "pilot.medical_allowance", "pilot.bonus", "pilot.special_allowance", "pilot.overtime_wages",
  "pilot.national_festival_allowance", "pilot.maternity_benefit", "pilot.service_weightage", "pilot.other_earnings",
  "pilot.subsistence_allowance", "pilot.arrears", "pilot.gross", "pilot.esi",
  "pilot.pf", "pilot.professional_tax", "pilot.income_tax", "pilot.society_deduction",
  "pilot.insurance_deduction", "pilot.salary_advance_deduction", "pilot.fines", "pilot.damage_loss_deduction",
  "pilot.other_deductions", "pilot.total_deductions", "pilot.net_payable", "pilot.payment_mode_cheque"
]);
const SCOPE_IDS = new Set(['scope.period', 'scope.establishment_name_address', 'scope.employer_name_address', 'scope.location']);
const REQUIREMENT_STATES = new Set(['PRESENT', 'MISSING', 'GENERATED', 'NONE_CONFIRMED', 'CAPTURE_REQUIRED', 'BLOCKED']);
const SPECIAL_COUNTS = { generated: 'pilot.serial', none_confirmed: 'pilot.suspension_dates', capture_required: 'pilot.employee_signature' };
const outcomeKeys = ['present', 'missing', 'unsupported', 'generated', 'none_confirmed', 'capture_required'];
const sum = (rows, key) => rows.reduce((total, row) => total + row[key], 0);
const period = ref('2026-09'), files = ref([]), fileInput = ref(null);
const capabilities = ref(null), capabilityBusy = ref(false), capabilityError = ref('');
const intakeSession = ref(null), batch = ref(null), proposal = ref(null), declaration = ref(false);
const review = ref(null), readiness = ref(null), witness = ref(null), witnessReason = ref('');
const busy = ref(''), error = ref(''), stale = ref(false);
let epoch = 0, capabilityEpoch = 0, disposed = false, capabilityController = null;
const controllers = new Set();
const text = value => typeof value === 'string' && value.trim().length > 0;
const count = value => Number.isSafeInteger(value) && value >= 0;
const object = value => value !== null && typeof value === 'object' && !Array.isArray(value);
const revision = value => count(value);
const endpoint = (path, client = props.clientId) => `${BASE}${path}?client_id=${encodeURIComponent(client)}`;
const context = () => ({ epoch, client: props.clientId, period: period.value });
const current = ctx => !disposed && ctx.epoch === epoch && ctx.client === props.clientId && ctx.period === period.value;
const enabled = computed(() => capabilities.value?.enabled === true && !!props.clientId.trim());
const validPeriod = computed(() => period.value === '2026-09');
const canUpload = computed(() => enabled.value && !busy.value && files.value.length === 2 && validPeriod.value);
const canReview = computed(() => !busy.value && !stale.value && !!proposal.value && declaration.value && !review.value);
const outputReady = computed(() => !busy.value && !error.value && !stale.value && !!review.value && readiness.value?.complete_for_synthetic_preview === true);
const selectorGroups = computed(() => ['payroll', 'attendance'].map(role => ({ role, selectors: (proposal.value?.selectors || []).filter(item => item.table_role === role) })));
const requirementGroups = computed(() => readiness.value ? [{ id: 'body', label: '44 body requirements · 77 body slots', rows: readiness.value.requirements }, { id: 'scope', label: '4 scope requirements · 8 header writes', rows: readiness.value.scope_requirements }] : []);
const display = value => value === undefined || value === null ? 'Unknown' : value === '' ? 'Empty' : String(value);
const reviewBody = receipt => ({ review_id: receipt.review_id, expected_review_digest: receipt.review_digest });

function safeSampleUrl(value, client) {
  if (typeof value !== 'string' || !value.startsWith(`${BASE}/`) || /[\\\s#]/.test(value) || /\/\.{1,2}(?:\/|\?|$)/.test(value)) return false;
  try {
    const url = new URL(value, 'https://local.invalid');
    // Keep the exact server URL, but never expose an external or normalized out-of-root path.
    if (url.origin !== 'https://local.invalid' || !url.pathname.startsWith(`${BASE}/`) || /%|\/\.{1,2}(?:\/|$)/.test(url.pathname)) return false;
    const clients = url.searchParams.getAll('client_id');
    return clients.length === 1 && clients[0] === client && [...url.searchParams.keys()].every(key => key === 'client_id');
  } catch { return false; }
}
const samples = computed(() => (capabilities.value?.samples || []).filter(sample => object(sample) && text(sample.id) && text(sample.label)
  && Array.isArray(sample.files) && sample.files.length === 2
  && new Set(sample.files.map(file => file?.role)).size === 2
  && sample.files.every(file => object(file) && ['payroll', 'attendance'].includes(file.role) && text(file.label) && safeSampleUrl(file.url, props.clientId))));
const omittedSamples = computed(() => (capabilities.value?.samples?.length || 0) - samples.value.length);

function clearResults() { review.value = null; readiness.value = null; witness.value = null; witnessReason.value = ''; }
function clearSource() {
  epoch++;
  for (const controller of controllers) controller.abort();
  controllers.clear(); busy.value = ''; intakeSession.value = null; batch.value = null;
  proposal.value = null; declaration.value = false; stale.value = false; error.value = ''; clearResults();
}
function restart() {
  clearSource(); files.value = [];
  if (fileInput.value) fileInput.value.value = '';
}
function selectFiles(event) {
  clearSource(); files.value = Array.from(event.target.files || []);
  if (files.value.some(file => !/\.csv$/i.test(file.name))) {
    files.value = []; event.target.value = ''; error.value = 'Choose the two synthetic CSV source files for this optional test profile.';
  }
}
async function request(url, options = {}, controller = null) {
  const own = !controller;
  controller ||= new AbortController();
  if (own) controllers.add(controller);
  try {
    const response = await fetch(url, { ...options, signal: controller.signal });
    let result;
    try { result = await response.json(); } catch { result = null; }
    if (!response.ok) {
      const failure = Error(text(result?.error) ? result.error : 'The service could not complete this check.');
      failure.status = response.status; failure.code = result?.code; throw failure;
    }
    if (!object(result)) throw Error('The service returned an unreadable response. Inspect the current source again.');
    return result;
  } finally { if (own) controllers.delete(controller); }
}
const post = (path, ctx, body) => request(endpoint(path, ctx.client), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
function fail(failure, ctx) {
  if (!current(ctx)) return;
  clearResults(); error.value = failure.message || 'The check failed. Inspect the current source again.';
  if (failure.status === 409) {
    proposal.value = null; declaration.value = false; stale.value = true;
    error.value += ' This review is stale. Re-inspect the current source, then explicitly review its meanings and scope again.';
  }
}
async function loadCapabilities() {
  if (disposed || capabilityBusy.value || !props.clientId.trim()) return;
  const client = props.clientId, token = ++capabilityEpoch;
  capabilityController = new AbortController(); const controller = capabilityController;
  capabilityBusy.value = true; capabilityError.value = ''; capabilities.value = null;
  try {
    const result = await request(endpoint('/capabilities', client), {}, controller);
    if (disposed || token !== capabilityEpoch || client !== props.clientId) return;
    if (result.enabled === false) { capabilities.value = { enabled: false }; return; }
    if (result.enabled !== true || result.synthetic_only !== true || result.identity_qualified !== false || !text(result.schema)
      || !text(result.profile_id) || !text(result.profile_label) || result.period !== '2026-09'
      || result.body_requirement_count !== 44 || result.scope_requirement_count !== 4 || result.body_slots !== 77 || result.planned_cells !== 85
      || !Array.isArray(result.samples)) {
      throw Error('The complete-source service does not advertise the supported optional synthetic-only contract.');
    }
    capabilities.value = result;
  } catch (failure) {
    if (!disposed && token === capabilityEpoch && client === props.clientId) capabilityError.value = failure.message;
  } finally {
    if (!disposed && token === capabilityEpoch && client === props.clientId) capabilityBusy.value = false;
  }
}
function validIntake(result, ctx) {
  const cells = rows => Array.isArray(rows) && rows.every(row => Array.isArray(row) && row.every(cell => cell === null || ['string', 'number', 'boolean'].includes(typeof cell)));
  return text(result.id) && result.client_id === ctx.client && result.period === ctx.period && revision(result.version)
    && Array.isArray(result.sources) && result.sources.length === 2
    && new Set(result.sources.map(source => source?.id)).size === 2
    && result.sources.every(source => object(source) && text(source.id) && text(source.file_name) && object(source.discovery)
      && text(source.discovery.file_hash) && text(source.discovery.grid_hash) && Array.isArray(source.discovery.sheets) && source.discovery.sheets.length > 0
      && new Set(source.discovery.sheets.map(sheet => sheet?.id)).size === source.discovery.sheets.length
      && source.discovery.sheets.every(sheet => object(sheet) && text(sheet.id) && text(sheet.name) && text(sheet.grid_hash)
        && count(sheet.row_count) && count(sheet.column_count) && cells(sheet.rows) && sheet.rows.length <= sheet.row_count
        && Array.isArray(sheet.candidates) && sheet.candidates.every(candidate => object(candidate) && count(candidate.header_row) && candidate.header_row > 0
          && Array.isArray(candidate.labels) && candidate.labels.every(label => typeof label === 'string'))));
}
async function upload() {
  if (!canUpload.value) return;
  clearSource(); const ctx = context(); busy.value = 'upload';
  const form = new FormData(); form.append('client_id', ctx.client); form.append('period', ctx.period);
  files.value.forEach(file => form.append('files[]', file));
  try {
    const result = await request('/api/intakes/discover', { method: 'POST', body: form });
    if (!current(ctx)) return;
    if (!validIntake(result, ctx)) {
      throw Error('The discovered upload does not match this client and source. Choose the file and inspect it again.');
    }
    const key = `${ctx.epoch}:${result.id}`;
    intakeSession.value = {
      key, intake: result,
      confirm: value => { if (current(ctx) && intakeSession.value?.key === key) confirmBatch(value, ctx); },
      restart: () => { if (current(ctx) && intakeSession.value?.key === key) restart(); },
    };
  } catch (failure) { fail(failure, ctx); }
  finally { if (current(ctx)) busy.value = ''; }
}
async function confirmBatch(value, ctx) {
  if (!current(ctx) || busy.value) return;
  if (!object(value) || !text(value.id) || value.client_id !== ctx.client || value.period !== ctx.period) {
    clearResults(); error.value = 'The confirmed source does not match this client and reporting month. Restart source inspection.'; return;
  }
  intakeSession.value = null; batch.value = value;
  await inspectProposal();
}
function validateProposal(result, id) {
  if (result.synthetic_only !== true || result.identity_qualified !== false || !text(result.schema) || result.batch_id !== id
    || result.profile_id !== capabilities.value.profile_id || !text(result.profile_label)
    || !revision(result.expected_batch_revision) || !revision(result.expected_validation_revision) || !text(result.proposal_token)
    || !count(result.selected_rows) || !text(result.scope_label) || !Array.isArray(result.selectors) || result.selectors.length !== 93
    || !result.selectors.every(selector => object(selector) && ['payroll', 'attendance'].includes(selector.table_role)
      && text(selector.source_column_id) && text(selector.source_label)
      && (text(selector.physical_column) || (count(selector.physical_column) && selector.physical_column > 0))
      && text(selector.semantic_id) && text(selector.grain) && text(selector.unit))
    || result.selectors.filter(selector => selector.table_role === 'payroll').length !== 79
    || result.selectors.filter(selector => selector.table_role === 'attendance').length !== 14
    || new Set(result.selectors.map(selector => `${selector.table_role}:${selector.source_column_id}`)).size !== 93) {
    throw Error('The source mapping proposal is incomplete or does not match the confirmed source.');
  }
}
async function inspectProposal() {
  if (busy.value || !enabled.value || !batch.value) return;
  const ctx = context(), id = batch.value.id;
  busy.value = 'proposal'; error.value = ''; stale.value = false; proposal.value = null; declaration.value = false; clearResults();
  try {
    const result = await request(endpoint(`/batches/${encodeURIComponent(id)}/proposal`, ctx.client));
    if (!current(ctx) || batch.value?.id !== id) return;
    validateProposal(result, id); proposal.value = result;
  } catch (failure) { fail(failure, ctx); }
  finally { if (current(ctx)) busy.value = ''; }
}
function validateReceipt(result, source) {
  if (result.synthetic_only !== true || result.identity_qualified !== false || result.batch_id !== source.batch_id
    || result.profile_id !== source.profile_id || !text(result.review_id) || !text(result.review_digest)) {
    throw Error('The review receipt does not match these source mappings. Re-inspect the current source.');
  }
}
function validateRequirements(rows, ids, scope = false) {
  if (!Array.isArray(rows) || rows.length !== ids.size || new Set(rows.map(item => item?.semantic_id)).size !== ids.size) return false;
  return rows.every(item => {
    if (!object(item) || !ids.has(item.semantic_id) || !text(item.grain) || !REQUIREMENT_STATES.has(item.status) || typeof item.reason !== 'string'
      || !['output_slots', 'required_instances', 'present', 'missing', 'invalid_issue_count', 'unsupported', 'not_in_month', 'generated', 'none_confirmed', 'capture_required'].every(key => count(item[key]))
      || typeof item.unsupported_definition !== 'boolean') return false;
    const daily = item.semantic_id === 'pilot.attendance_code';
    const slots = scope ? 2 : daily ? 31 : ['pilot.serial', 'pilot.employee_id', 'pilot.employee_name'].includes(item.semantic_id) ? 2 : 1;
    if (item.output_slots !== slots || item.required_instances !== (daily ? 30 : 1) || item.not_in_month !== (daily ? 1 : 0)
      || outcomeKeys.reduce((total, key) => total + item[key], 0) !== item.required_instances
      || Object.entries(SPECIAL_COUNTS).some(([key, id]) => item[key] > 0 && item.semantic_id !== id)) return false;
    if (item.status === 'BLOCKED') return item.invalid_issue_count > 0 || item.missing > 0 || item.unsupported > 0 || item.unsupported_definition;
    if (item.invalid_issue_count > 0 || item.unsupported > 0 || item.unsupported_definition) return false;
    if (item.status === 'MISSING') return item.missing > 0;
    const expectedOutcome = { PRESENT: 'present', GENERATED: 'generated', NONE_CONFIRMED: 'none_confirmed', CAPTURE_REQUIRED: 'capture_required' }[item.status];
    return !!expectedOutcome && item[expectedOutcome] === item.required_instances;
  });
}
function validateReadiness(result, receipt) {
  const value = result.readiness;
  if (result.review_id !== receipt.review_id || result.review_digest !== receipt.review_digest || !object(value)
    || value.profile_id !== receipt.profile_id || value.period !== period.value || !text(value.definition_pin)
    || !['COMPLETE_SYNTHETIC', 'BLOCKED'].includes(value.data_state) || value.population_state !== 'RESOLVED_SYNTHETIC'
    || value.resolved_population_count !== 1 || value.selected_rows !== 31 || value.selected_rows !== proposal.value?.selected_rows
    || value.body_requirement_count !== 44 || value.scope_requirement_count !== 4 || value.body_instances !== 73
    || value.body_slots !== 77 || value.header_writes !== 8 || value.planned_cells !== 85
    || !['present_values', 'generated', 'none_confirmed', 'capture_required', 'issue_count'].every(key => count(value[key]))
    || typeof value.complete_for_synthetic_preview !== 'boolean' || value.legal_qualified !== false || value.statutory_release_allowed !== false
    || !Array.isArray(value.blocking_reasons) || value.blocking_reasons.length > 256
    || !value.blocking_reasons.every(reason => text(reason) && reason.length <= 512)
    || new Set(value.blocking_reasons).size !== value.blocking_reasons.length
    || !validateRequirements(value.requirements, BODY_IDS) || !validateRequirements(value.scope_requirements, SCOPE_IDS, true)) {
    throw Error('The completeness response is incomplete or does not match this review. No previous counts are shown.');
  }
  const body = value.requirements, scope = value.scope_requirements, rows = [...body, ...scope];
  if (sum(body, 'required_instances') !== value.body_instances || sum(body, 'output_slots') !== value.body_slots
    || sum(scope, 'required_instances') !== 4 || sum(scope, 'output_slots') !== value.header_writes
    || value.body_slots + value.header_writes !== value.planned_cells
    || value.present_values !== sum(body, 'present') || value.generated !== sum(body, 'generated')
    || value.none_confirmed !== sum(body, 'none_confirmed') || value.capture_required !== sum(body, 'capture_required')
    || sum(rows, 'invalid_issue_count') > value.issue_count || (value.issue_count > 0 && value.blocking_reasons.length === 0)) {
    throw Error('The completeness counts do not reconcile with the reviewed requirements. No previous counts are shown.');
  }
  const rowBlocked = item => item.missing > 0 || item.invalid_issue_count > 0 || item.unsupported > 0 || item.unsupported_definition || ['MISSING', 'BLOCKED'].includes(item.status);
  if (value.complete_for_synthetic_preview && (rows.some(rowBlocked) || value.blocking_reasons.length > 0 || value.issue_count !== 0
    || value.data_state !== 'COMPLETE_SYNTHETIC' || value.present_values !== 70 || value.generated !== 1 || value.none_confirmed !== 1 || value.capture_required !== 1
    || !scope.every(item => item.status === 'PRESENT' && item.present === 1))) {
    throw Error('The completeness response contains unresolved blockers or unaccounted outcomes. Recheck this reviewed source before previewing.');
  }
  return value;
}
async function fetchReadiness(ctx, receipt) {
  // Readiness failure keeps only the verified receipt so Retry cannot append another review.
  busy.value = 'readiness'; readiness.value = null; witness.value = null; witnessReason.value = '';
  try {
    const result = await post('/readiness', ctx, reviewBody(receipt));
    if (!current(ctx) || review.value?.review_id !== receipt.review_id || review.value?.review_digest !== receipt.review_digest) return;
    readiness.value = validateReadiness(result, receipt);
  } catch (failure) {
    if (!current(ctx)) return;
    if (failure.status === 409) fail(failure, ctx);
    else { readiness.value = null; witness.value = null; error.value = `${failure.message} Recheck readiness to check this same reviewed source without reviewing it again.`; }
  }
}
async function saveReview() {
  if (!canReview.value) return;
  const ctx = context(), source = proposal.value;
  busy.value = 'review'; error.value = ''; clearResults();
  try {
    const result = await post('/reviews', ctx, {
      batch_id: source.batch_id, expected_batch_revision: source.expected_batch_revision,
      expected_validation_revision: source.expected_validation_revision, profile_id: source.profile_id, proposal_token: source.proposal_token,
    });
    if (!current(ctx)) return;
    validateReceipt(result, source); review.value = result;
    await fetchReadiness(ctx, result);
  } catch (failure) { fail(failure, ctx); }
  finally { if (current(ctx)) busy.value = ''; }
}
async function recheckReadiness() {
  if (busy.value || stale.value || !review.value) return;
  const ctx = context(), receipt = review.value; error.value = '';
  try { await fetchReadiness(ctx, receipt); }
  finally { if (current(ctx)) busy.value = ''; }
}
async function inspectWitness() {
  if (busy.value || stale.value || !review.value || !readiness.value) return;
  const ctx = context(), receipt = review.value;
  busy.value = 'witness'; error.value = ''; witness.value = null; witnessReason.value = '';
  try {
    const result = await post('/witness', ctx, reviewBody(receipt));
    if (!current(ctx) || review.value?.review_id !== receipt.review_id || review.value?.review_digest !== receipt.review_digest) return;
    if (result.review_id !== receipt.review_id || result.review_digest !== receipt.review_digest || typeof result.reason !== 'string') {
      throw Error('The witness response does not match this reviewed source.');
    }
    const sample = result.witness_sample;
    if (sample !== null && (!object(sample) || sample.semantic_id !== 'pilot.basic_wages' || typeof sample.exact_value !== 'string'
      || !count(sample.source_row) || sample.source_row < 1 || !(text(sample.physical_column) || (count(sample.physical_column) && sample.physical_column > 0))
      || !['source_label', 'raw_kind', 'formula_status', 'mapping_receipt_id'].every(key => text(sample[key]))
      || typeof sample.raw_value !== 'string' || typeof sample.unit !== 'string' || typeof sample.currency !== 'string')) {
      throw Error('The source witness is incomplete. No previous witness is shown.');
    }
    witness.value = sample; witnessReason.value = result.reason;
  } catch (failure) {
    if (failure.status === 409) fail(failure, ctx);
    else if (current(ctx)) { readiness.value = null; witness.value = null; witnessReason.value = ''; error.value = `${failure.message} Recheck readiness before continuing.`; }
  } finally { if (current(ctx)) busy.value = ''; }
}
watch(period, () => clearSource(), { flush: 'sync' });
watch(() => props.clientId, () => {
  capabilityEpoch++; capabilityController?.abort(); capabilityBusy.value = false; capabilityError.value = ''; capabilities.value = null;
  restart(); loadCapabilities();
}, { immediate: true, flush: 'sync' });
onBeforeUnmount(() => { disposed = true; capabilityEpoch++; capabilityController?.abort(); clearSource(); });
</script>

<template>
<section class="form-t-complete-source" aria-label="Optional complete synthetic Form T source">
  <header class="section-head">
    <div><h2>Form T · optional complete synthetic example</h2><p>Inspect two uploaded sources and review their meanings before checking completeness.</p></div>
    <span class="pill amber">Synthetic only · September 2026</span>
  </header>
  <div class="source-warning">
    <strong>Development client partition only. Identity is not qualified.</strong>
    <p>This is an optional finite test contract, not a required format for actual clients. A complete result only allows an unsigned synthetic preview. Legal qualification, signatures and statutory release remain unavailable.</p>
  </div>
  <p v-if="!clientId.trim()" class="source-note">Choose a development client before inspecting a source.</p>
  <p v-else-if="capabilityBusy" class="source-note" role="status">Checking complete-source availability…</p>
  <div v-if="capabilityError" role="alert" class="error">{{ capabilityError }}</div>
  <p v-if="capabilities?.enabled === false" class="source-note">The optional complete synthetic source is disabled in this environment.</p>
  <button v-if="clientId.trim() && !enabled && !capabilityBusy" class="text-button source-retry" @click="loadCapabilities">Check availability again</button>
  <template v-if="enabled">
    <div class="source-examples">
      <strong>Choose one synthetic bundle and download both files</strong>
      <p>Choose the actual downloaded payroll and attendance files below. Nothing is uploaded automatically. Bundle B reorders columns and includes title rows that need explicit exclusion during layout review.</p>
      <div v-for="sample in samples" :key="sample.id" class="sample-bundle" :data-bundle="sample.id"><h3>{{ sample.label }}</h3><div class="sample-links"><a v-for="file in sample.files" :key="file.role" :href="file.url" download :data-role="file.role">{{ file.label }} · {{ file.role }}</a></div></div>
      <p v-if="omittedSamples">Some sample bundles were rejected because their two files did not match this local client-scoped service.</p>
      <p>{{ capabilities.profile_label }} · {{ capabilities.profile_id }}</p>
    </div>
    <div class="source-inputs">
      <label>Reporting month<input v-model="period" type="month" aria-label="Complete source reporting month"></label>
      <label>Two synthetic source files<input ref="fileInput" type="file" accept=".csv" multiple aria-label="Complete synthetic source files" @change="selectFiles"></label>
      <p v-if="files.length">Selected: {{ files.map(file => file.name).join(', ') }}</p>
      <p v-if="files.length !== 2">Select both payroll and attendance files from one bundle.</p>
      <p v-if="!validPeriod">This optional finite example supports September 2026 only. Choose 2026-09.</p>
      <div class="source-actions"><button class="primary-button" :disabled="!canUpload" @click="upload">{{ busy === 'upload' ? 'Inspecting upload…' : 'Upload and inspect both files' }}</button><button class="text-button" @click="restart">Restart source inspection</button><button v-if="busy" class="text-button" @click="clearSource">Cancel current check</button></div>
    </div>
  </template>
  <div v-if="error" role="alert" class="error">{{ error }}</div>
  <GuidedIntake v-if="intakeSession" :key="intakeSession.key" :intake="intakeSession.intake" @confirmed="intakeSession.confirm" @restart="intakeSession.restart" />
  <p v-if="busy === 'proposal'" role="status" class="source-note">Inspecting the confirmed sources' semantic proposal…</p>
  <div v-if="batch && !intakeSession" class="source-actions source-reinspect"><button class="text-button" :disabled="!!busy" @click="inspectProposal">Re-inspect current source</button><span>Confirmed run: {{ batch.id }}</span></div>
  <section v-if="proposal" class="semantic-review" aria-label="Complete synthetic semantic mapping review">
    <h3>Review all 93 source selectors and the selected scope</h3>
    <p>{{ proposal.profile_label }} · {{ proposal.profile_id }}</p>
    <p>{{ proposal.scope_label }}</p>
    <p>{{ proposal.selected_rows }} selected source rows · batch revision {{ proposal.expected_batch_revision }} · validation revision {{ proposal.expected_validation_revision }}</p>
    <p>Boundary confirmation alone does not approve these semantic meanings. Review every source column, grain, unit and selected scope below.</p>
    <div v-for="group in selectorGroups" :key="group.role" class="selector-group" :data-source-role="group.role"><h4>{{ group.role }} · {{ group.selectors.length }} selectors</h4><div class="table-scroll"><table><caption>Server-derived {{ group.role }} selectors for this confirmed upload</caption><thead><tr><th>Source role</th><th>Source label</th><th>Physical column</th><th>Source column ID</th><th>Semantic meaning</th><th>Grain</th><th>Unit</th></tr></thead><tbody><tr v-for="selector in group.selectors" :key="selector.source_column_id" class="semantic-selector"><td>{{ selector.table_role }}</td><td>{{ selector.source_label }}</td><td>{{ selector.physical_column }}</td><td>{{ selector.source_column_id }}</td><td>{{ selector.semantic_id }}</td><td>{{ selector.grain }}</td><td>{{ selector.unit }}</td></tr></tbody></table></div></div>
    <label class="review-declaration"><input v-model="declaration" type="checkbox" aria-label="I reviewed the complete synthetic meanings and scope" :disabled="!!busy || !!review"><span>I reviewed all payroll and attendance meanings, grains, units and selected scope. This optional synthetic contract does not establish production identity, legal qualification, signatures or statutory release.</span></label>
    <div class="source-actions"><button class="primary-button" :disabled="!canReview" @click="saveReview">{{ busy === 'review' ? 'Saving reviewed meanings…' : 'Confirm semantic review and check completeness' }}</button></div>
  </section>
  <div v-if="review" class="review-receipt"><p>Reviewed source receipt: {{ review.review_id }}</p><button class="text-button" :disabled="!!busy || stale" @click="recheckReadiness">{{ busy === 'readiness' ? 'Checking readiness…' : 'Recheck readiness' }}</button></div>
  <section v-if="readiness && !busy" class="source-readiness-results" aria-label="All complete source requirements">
    <h3>44 body requirements + 4 scope requirements · 85 planned cells</h3>
    <p>Counts describe only this reviewed explicit synthetic selection. 77 body slots and 8 header writes do not establish legal or complete-workforce readiness.</p>
    <dl class="readiness-dimensions"><div><dt>Data</dt><dd>{{ readiness.data_state }}</dd></div><div><dt>Population</dt><dd>{{ readiness.population_state }}</dd></div><div><dt>Resolved selected members</dt><dd>{{ readiness.resolved_population_count }}</dd></div><div><dt>Selected source rows</dt><dd>{{ readiness.selected_rows }}</dd></div><div><dt>Body instances</dt><dd>{{ readiness.body_instances }}</dd></div><div><dt>Present body values</dt><dd>{{ readiness.present_values }}</dd></div><div><dt>Generated / none confirmed / capture required</dt><dd>{{ readiness.generated }} / {{ readiness.none_confirmed }} / {{ readiness.capture_required }}</dd></div><div><dt>Source issues</dt><dd>{{ readiness.issue_count }}</dd></div><div><dt>Definition pin</dt><dd>{{ readiness.definition_pin }}</dd></div><div><dt>Unsigned synthetic preview</dt><dd>{{ readiness.complete_for_synthetic_preview ? 'Eligible for separate review' : 'Blocked: review missing, unknown or invalid requirements below' }}</dd></div></dl>
    <p class="source-warning">Legal qualification: unavailable · Signatures: uncaptured · Statutory release: unavailable</p>
    <p>Generated, none-confirmed and capture-required outcomes are shown separately from present source values. Invalid issue counts can overlap missing instances. Calendar positions outside September are not missing values.</p>
    <div v-if="readiness.blocking_reasons.length" class="source-blockers" role="status"><h4>Blocking source requirements</h4><p>Resolve these source reasons before checking completeness again. Shared currency, units and controls may block the preview even when individual output rows appear present.</p><ul><li v-for="reason in readiness.blocking_reasons" :key="reason" class="source-blocker">{{ reason }}</li></ul></div>
    <section v-for="group in requirementGroups" :key="group.id" :aria-label="group.label"><h4>{{ group.label }}</h4><div class="table-scroll requirements-scroll"><table><caption>All server-reported {{ group.id }} statuses, including unknown and invalid blockers</caption><thead><tr><th>Semantic requirement / grain</th><th>Status / reason</th><th>Output slots</th><th>Required instances</th><th>Present</th><th>Missing</th><th>Invalid issues</th><th>Unsupported</th><th>Not in month</th><th>Generated</th><th>None confirmed</th><th>Capture required</th><th>Definition unsupported</th></tr></thead><tbody><tr v-for="requirement in group.rows" :key="requirement.semantic_id" class="readiness-requirement" :class="`${group.id}-requirement`" :data-semantic-id="requirement.semantic_id"><td>{{ requirement.semantic_id }}<small>{{ requirement.grain }}</small></td><td><strong>{{ requirement.status }}</strong><small>{{ requirement.reason }}</small></td><td>{{ requirement.output_slots }}</td><td>{{ requirement.required_instances }}</td><td>{{ requirement.present }}</td><td>{{ requirement.missing }}</td><td>{{ requirement.invalid_issue_count }}</td><td>{{ requirement.unsupported }}</td><td>{{ requirement.not_in_month }}</td><td>{{ requirement.generated }}</td><td>{{ requirement.none_confirmed }}</td><td>{{ requirement.capture_required }}</td><td>{{ requirement.unsupported_definition ? 'Yes' : 'No' }}</td></tr></tbody></table></div></section>
  </section>
  <section v-if="review && readiness" class="source-witness" aria-label="Separate complete source witness inspection">
    <h3>Inspect one basic-wages witness separately</h3><p>This is one source-backed example, not evidence that every requirement is satisfied.</p>
    <button class="text-button" :disabled="!!busy || stale" @click="inspectWitness">{{ busy === 'witness' ? 'Inspecting source witness…' : 'Inspect source witness' }}</button>
    <p v-if="witnessReason && !busy" class="witness-reason">{{ witnessReason }}</p>
    <dl v-if="witness && !busy" class="witness-values"><div v-for="(label, key) in { semantic_id: 'Semantic meaning', exact_value: 'Exact value', unit: 'Unit', currency: 'Currency', source_row: 'Physical source row', physical_column: 'Physical column', source_label: 'Source label', raw_value: 'Raw source value', raw_kind: 'Raw kind', formula_status: 'Formula status', mapping_receipt_id: 'Mapping receipt' }" :key="key"><dt>{{ label }}</dt><dd :data-witness-field="key">{{ display(witness[key]) }}</dd></div></dl>
  </section>
  <slot v-if="outputReady" name="output" :review="review" :complete="true" :readiness="readiness" />
</section>
</template>

<style scoped>
.form-t-complete-source{margin:24px 26px;border:1px solid #c8d9ec;border-radius:8px;background:#fff;overflow:hidden}.section-head{background:#f6f9fc}.source-warning{margin:18px 22px;padding:14px;background:#fff7ec;border:1px solid #ecdfc7;border-radius:6px;font-size:11px;line-height:1.8}.source-warning strong{font-size:12px}.source-note,.source-retry{margin:16px 22px}.source-examples,.source-inputs,.semantic-review,.source-readiness-results,.source-witness,.review-receipt{margin:20px 22px;font-size:11px}.source-examples{padding:16px;background:#f7faff;border:1px solid #dce5ee;border-radius:6px}.source-examples p,.semantic-review p,.source-readiness-results p,.source-witness p{font-size:11px;margin:8px 0}.sample-links,.source-actions{display:flex;gap:12px;align-items:center;flex-wrap:wrap}.sample-links a{display:inline-flex;min-height:40px;align-items:center;color:#315f9f}.source-inputs{display:grid;grid-template-columns:minmax(150px,1fr) minmax(0,2fr);gap:16px}.source-inputs label{display:flex;flex-direction:column;gap:8px;min-width:0}.source-inputs input{max-width:100%;min-width:0}.source-inputs>p,.source-inputs>.source-actions{grid-column:1/-1}.primary-button{background:#275dbe;color:white;border:0;border-radius:5px;padding:12px 16px;min-height:42px;font-size:11px;font-weight:600}.error{margin:18px 22px;overflow-wrap:anywhere}.source-reinspect{margin:18px 22px;color:#6f8194;font-size:11px}.semantic-review,.source-readiness-results,.source-witness{border-top:1px solid #dce5ee;padding-top:20px}.table-scroll{margin:16px 0;border:1px solid #e2e8ef;border-radius:5px;max-height:520px;overflow:auto}table{font-size:11px}caption{text-align:left;padding:14px;font-size:11px;color:#647286}th,td{padding:12px;vertical-align:top}td{overflow-wrap:anywhere;max-width:300px}th{font-size:10px}td small{display:block;line-height:1.7;font-size:10px;margin-top:6px}.review-declaration{display:flex;align-items:flex-start;gap:10px;font-size:11px;line-height:1.8;margin:20px 0}.review-declaration input{min-height:0;width:16px;height:16px;margin:2px 0;flex-shrink:0;accent-color:#285eb9}.readiness-dimensions,.witness-values{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px;margin:16px 0}.readiness-dimensions>div,.witness-values>div{padding:12px;background:#f6f9fc;border-radius:5px;overflow-wrap:anywhere}dt{color:#748397;font-size:10px}dd{margin:7px 0 0;font-size:11px;line-height:1.7}.source-readiness-results .source-warning{margin:16px 0}summary{cursor:pointer;color:#315f9f;padding:10px 0;font-size:11px}li{line-height:1.8}.requirements-scroll{max-height:620px}.witness-values dd{white-space:pre-wrap}.witness-reason{background:#f7faff;padding:12px;border-radius:5px}@media(max-width:760px){.form-t-complete-source{margin:16px}.source-inputs,.readiness-dimensions,.witness-values{grid-template-columns:1fr}.source-examples,.source-inputs,.semantic-review,.source-readiness-results,.source-witness,.review-receipt,.source-warning,.source-reinspect{margin-left:16px;margin-right:16px}.primary-button{width:100%}}
</style>

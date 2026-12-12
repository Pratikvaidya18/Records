<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import GuidedIntake from './GuidedIntake.vue';

const props = defineProps({ clientId: { type: String, required: true } });
const BASE = '/api/form-t-source-readiness';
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
const validPeriod = computed(() => /^\d{4}-(0[1-9]|1[0-2])$/.test(period.value));
const canUpload = computed(() => enabled.value && !busy.value && files.value.length > 0 && validPeriod.value);
const canReview = computed(() => !busy.value && !stale.value && !!proposal.value && declaration.value && !review.value);
const display = value => value === undefined || value === null ? 'Unknown' : value === '' ? 'Empty' : String(value);
const reviewBody = receipt => ({ review_id: receipt.review_id, expected_review_digest: receipt.review_digest });

function safeSampleUrl(value, client) {
  if (typeof value !== 'string' || !value.startsWith(`${BASE}/`) || /[\\\s#]/.test(value)) return false;
  try {
    const url = new URL(value, 'https://local.invalid');
    // Keep the exact server URL, but never expose an external or normalized out-of-root path.
    if (url.origin !== 'https://local.invalid' || !url.pathname.startsWith(`${BASE}/`) || /%|\/\.{1,2}(?:\/|$)/.test(url.pathname)) return false;
    const clients = url.searchParams.getAll('client_id');
    return clients.length === 1 && clients[0] === client;
  } catch { return false; }
}
const samples = computed(() => (capabilities.value?.samples || []).filter(sample => object(sample) && text(sample.id) && text(sample.label) && safeSampleUrl(sample.url, props.clientId)));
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
  if (files.value.some(file => !/\.(csv|xlsx)$/i.test(file.name))) {
    files.value = []; event.target.value = ''; error.value = 'Choose only synthetic CSV or XLSX files.';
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
      || result.semantic_requirements !== 44 || result.output_slots !== 77 || !Array.isArray(result.profiles)
      || !result.profiles.length || !result.profiles.every(profile => object(profile) && text(profile.id) && text(profile.label)) || !Array.isArray(result.samples)) {
      throw Error('The source-readiness service does not advertise the supported synthetic-only contract.');
    }
    capabilities.value = result;
  } catch (failure) {
    if (!disposed && token === capabilityEpoch && client === props.clientId) capabilityError.value = failure.message;
  } finally {
    if (!disposed && token === capabilityEpoch && client === props.clientId) capabilityBusy.value = false;
  }
}
async function upload() {
  if (!canUpload.value) return;
  clearSource(); const ctx = context(); busy.value = 'upload';
  const form = new FormData(); form.append('client_id', ctx.client); form.append('period', ctx.period);
  files.value.forEach(file => form.append('files[]', file));
  try {
    const result = await request('/api/intakes/discover', { method: 'POST', body: form });
    if (!current(ctx)) return;
    if (!text(result.id) || result.client_id !== ctx.client || (result.period !== undefined && result.period !== ctx.period) || !Array.isArray(result.sources) || !result.sources.length) {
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
  if (!text(value?.id) || value.client_id !== ctx.client || value.period !== ctx.period) {
    error.value = 'The confirmed source does not match this client and reporting month. Restart source inspection.'; return;
  }
  intakeSession.value = null; batch.value = value;
  await inspectProposal();
}
function validateProposal(result, id) {
  if (result.synthetic_only !== true || result.identity_qualified !== false || !text(result.schema) || result.batch_id !== id
    || !capabilities.value.profiles.some(profile => profile.id === result.profile_id) || !text(result.profile_label)
    || !revision(result.expected_batch_revision) || !revision(result.expected_validation_revision) || !text(result.proposal_token)
    || !count(result.selected_rows) || !text(result.scope_label) || !Array.isArray(result.selectors) || !result.selectors.length
    || !result.selectors.every(selector => object(selector) && text(selector.source_column_id) && text(selector.source_label)
      && (text(selector.physical_column) || (count(selector.physical_column) && selector.physical_column > 0))
      && text(selector.semantic_id) && text(selector.grain) && text(selector.unit))) {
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
function validateReadiness(result, receipt) {
  const value = result.readiness;
  if (result.review_id !== receipt.review_id || result.review_digest !== receipt.review_digest || !object(value)
    || !text(value.schema) || !text(value.selected_definition_pin) || !text(value.opaque_readiness_token)
    || !['data_state', 'population_state', 'admission_state', 'compiler_state', 'count_basis'].every(key => text(value[key]))
    || value.legal_qualified !== false || value.statutory_release_allowed !== false || value.preparation_allowed !== false
    || typeof value.population_denominator_known !== 'boolean' || !count(value.resolved_population_count)
    || !Array.isArray(value.requirements) || value.requirements.length !== 44
    || new Set(value.requirements.map(item => item?.semantic_id)).size !== 44
    || !value.requirements.every(item => object(item) && ['semantic_id', 'grain', 'status', 'reason'].every(key => text(item[key]))
      && ['output_slots', 'required_instances', 'present', 'missing', 'invalid_issue_count', 'unsupported', 'not_in_month'].every(key => count(item[key]))
      && typeof item.unsupported_definition === 'boolean')
    || value.requirements.reduce((sum, item) => sum + item.output_slots, 0) !== 77
    || !object(value.reason_counts) || !Object.values(value.reason_counts).every(count)) {
    throw Error('The readiness response is incomplete or does not match this review. No previous counts are shown.');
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
    if (sample !== null && (!object(sample) || !text(sample.semantic_id) || typeof sample.exact_value !== 'string'
      || !count(sample.source_row) || sample.source_row < 1 || !(text(sample.physical_column) || (count(sample.physical_column) && sample.physical_column > 0))
      || !['source_label', 'raw_kind', 'formula_status', 'mapping_receipt_id'].every(key => text(sample[key]))
      || typeof sample.raw_value !== 'string' || typeof sample.unit !== 'string' || typeof sample.currency !== 'string')) {
      throw Error('The source witness is incomplete. No previous witness is shown.');
    }
    witness.value = sample; witnessReason.value = result.reason;
  } catch (failure) {
    if (failure.status === 409) fail(failure, ctx);
    else if (current(ctx)) { witness.value = null; error.value = failure.message; }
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
<section class="form-t-source-readiness" aria-label="Form T source-backed readiness">
  <header class="section-head">
    <div><h2>Form T · inspect your synthetic source</h2><p>Upload a source, confirm its layout, then explicitly review its meanings and scope.</p></div>
    <span class="pill amber">Synthetic only</span>
  </header>
  <div class="source-warning">
    <strong>Development client partition only. Identity is not qualified.</strong>
    <p>This source-backed check does not prepare a form. Legal qualification and statutory release remain unavailable. The template/synthetic compiler cannot compile these uploaded sources.</p>
  </div>
  <p v-if="!clientId.trim()" class="source-note">Choose a development client before inspecting a source.</p>
  <p v-else-if="capabilityBusy" class="source-note" role="status">Checking source-readiness availability…</p>
  <div v-if="capabilityError" role="alert" class="error">{{ capabilityError }}</div>
  <p v-if="capabilities?.enabled === false" class="source-note">Source-backed readiness is disabled in this environment.</p>
  <button v-if="clientId.trim() && !enabled && !capabilityBusy" class="text-button source-retry" @click="loadCapabilities">Check availability again</button>
  <template v-if="enabled">
    <div class="source-examples">
      <strong>Try two different synthetic uploads</strong>
      <p>Download an example, choose the downloaded file below, and inspect it. To compare another source, choose its file and repeat the review. No example is uploaded automatically.</p>
      <div class="sample-links"><a v-for="sample in samples" :key="sample.id" :href="sample.url" download>{{ sample.label }}</a></div>
      <p v-if="omittedSamples">Some sample links were rejected because they did not match this local client-scoped service.</p>
      <details><summary>Supported synthetic profiles</summary><ul><li v-for="profile in capabilities.profiles" :key="profile.id">{{ profile.label }} · {{ profile.id }}</li></ul></details>
    </div>
    <div class="source-inputs">
      <label>Reporting month<input v-model="period" type="month" aria-label="Source reporting month"></label>
      <label>Synthetic source files<input ref="fileInput" type="file" accept=".csv,.xlsx" multiple aria-label="Synthetic source files" @change="selectFiles"></label>
      <p v-if="files.length">Selected: {{ files.map(file => file.name).join(', ') }}</p>
      <p v-if="!validPeriod">Pick the wage month. The file is not read until that month is chosen.</p>
      <div class="source-actions"><button class="primary-button" :disabled="!canUpload" @click="upload">{{ busy === 'upload' ? 'Inspecting upload…' : 'Upload and inspect' }}</button><button class="text-button" @click="restart">Restart source inspection</button></div>
    </div>
  </template>
  <div v-if="error" role="alert" class="error">{{ error }}</div>
  <GuidedIntake v-if="intakeSession" :key="intakeSession.key" :intake="intakeSession.intake" @confirmed="intakeSession.confirm" @restart="intakeSession.restart" />
  <p v-if="busy === 'proposal'" role="status" class="source-note">Inspecting the confirmed source's semantic proposal…</p>
  <div v-if="batch && !intakeSession" class="source-actions source-reinspect"><button class="text-button" :disabled="!!busy" @click="inspectProposal">Re-inspect current source</button><span>Confirmed run: {{ batch.id }}</span></div>
  <section v-if="proposal" class="semantic-review" aria-label="Synthetic semantic mapping review">
    <h3>Review the synthetic meanings and scope</h3>
    <p>{{ proposal.profile_label }} · {{ proposal.profile_id }}</p>
    <p>{{ proposal.scope_label }}</p>
    <p>{{ proposal.selected_rows }} selected source rows · batch revision {{ proposal.expected_batch_revision }} · validation revision {{ proposal.expected_validation_revision }}</p>
    <p>Boundary confirmation alone does not approve these semantic meanings. Review every source column, grain, unit and the selected scope below.</p>
    <div class="table-scroll"><table><caption>Server-derived selectors for this confirmed upload</caption><thead><tr><th>Source label</th><th>Physical column</th><th>Source column ID</th><th>Semantic meaning</th><th>Grain</th><th>Unit</th></tr></thead><tbody><tr v-for="(selector, index) in proposal.selectors" :key="`${selector.source_column_id}:${selector.semantic_id}:${index}`" class="semantic-selector"><td>{{ selector.source_label }}</td><td>{{ selector.physical_column }}</td><td>{{ selector.source_column_id }}</td><td>{{ selector.semantic_id }}</td><td>{{ selector.grain }}</td><td>{{ selector.unit }}</td></tr></tbody></table></div>
    <label class="review-declaration"><input v-model="declaration" type="checkbox" aria-label="I reviewed the synthetic meanings and scope" :disabled="!!busy || !!review"><span>I reviewed these synthetic meanings, grains, units and selected scope. This does not establish production identity, legal qualification or permission to prepare a form.</span></label>
    <div class="source-actions"><button class="primary-button" :disabled="!canReview" @click="saveReview">{{ busy === 'review' ? 'Saving reviewed meanings…' : 'Confirm semantic review and check readiness' }}</button></div>
  </section>
  <div v-if="review" class="review-receipt"><p>Reviewed source receipt: {{ review.review_id }}</p><button class="text-button" :disabled="!!busy || stale" @click="recheckReadiness">{{ busy === 'readiness' ? 'Checking readiness…' : 'Recheck readiness' }}</button></div>
  <section v-if="readiness && !busy" class="source-readiness-results" aria-label="All source readiness requirements">
    <h3>44 semantic requirements · 77 output slots</h3>
    <p>Counts describe the reviewed explicit selection. They are not complete-workforce or statutory readiness.</p>
    <dl class="readiness-dimensions"><div><dt>Data</dt><dd>{{ readiness.data_state }}</dd></div><div><dt>Population</dt><dd>{{ readiness.population_state }}</dd></div><div><dt>Admission</dt><dd>{{ readiness.admission_state }}</dd></div><div><dt>Compiler</dt><dd>{{ readiness.compiler_state }}</dd></div><div><dt>Population denominator</dt><dd>{{ readiness.population_denominator_known ? 'Known for explicit selection only' : 'Unknown' }}</dd></div><div><dt>Resolved selected members</dt><dd>{{ readiness.resolved_population_count }}</dd></div><div><dt>Count basis</dt><dd>{{ readiness.count_basis }}</dd></div><div><dt>Definition pin</dt><dd>{{ readiness.selected_definition_pin }}</dd></div></dl>
    <p class="source-warning">Preparation: unavailable · Legal qualification: unavailable · Statutory release: unavailable</p>
    <p>Invalid issue counts are diagnostics and may overlap missing instances. Unsupported definitions remain separate from missing supported evidence. Calendar positions outside the month are not missing source values.</p>
    <div class="table-scroll requirements-scroll"><table><caption>All 44 server-reported statuses, including unknown and unsupported requirements</caption><thead><tr><th>Semantic requirement / grain</th><th>Status / reason</th><th>Output slots</th><th>Required instances</th><th>Present</th><th>Missing</th><th>Invalid issues</th><th>Unsupported</th><th>Not in month</th><th>Definition unsupported</th></tr></thead><tbody><tr v-for="requirement in readiness.requirements" :key="requirement.semantic_id" class="readiness-requirement" :data-semantic-id="requirement.semantic_id"><td>{{ requirement.semantic_id }}<small>{{ requirement.grain }}</small></td><td><strong>{{ requirement.status }}</strong><small>{{ requirement.reason }}</small></td><td>{{ requirement.output_slots }}</td><td>{{ requirement.required_instances }}</td><td>{{ requirement.present }}</td><td>{{ requirement.missing }}</td><td>{{ requirement.invalid_issue_count }}</td><td>{{ requirement.unsupported }}</td><td>{{ requirement.not_in_month }}</td><td>{{ requirement.unsupported_definition ? 'Yes' : 'No' }}</td></tr></tbody></table></div>
    <details class="reason-counts"><summary>All reason counts</summary><ul><li v-for="(amount, reason) in readiness.reason_counts" :key="reason">{{ reason }}: {{ amount }}</li></ul></details>
  </section>
  <section v-if="review && readiness" class="source-witness" aria-label="Separate source witness inspection">
    <h3>Inspect one source witness separately</h3><p>This is one source-backed example, not evidence that every requirement is satisfied.</p>
    <button class="text-button" :disabled="!!busy || stale" @click="inspectWitness">{{ busy === 'witness' ? 'Inspecting source witness…' : 'Inspect source witness' }}</button>
    <p v-if="witnessReason && !busy" class="witness-reason">{{ witnessReason }}</p>
    <dl v-if="witness && !busy" class="witness-values"><div v-for="(label, key) in { semantic_id: 'Semantic meaning', exact_value: 'Exact value', unit: 'Unit', currency: 'Currency', source_row: 'Physical source row', physical_column: 'Physical column', source_label: 'Source label', raw_value: 'Raw source value', raw_kind: 'Raw kind', formula_status: 'Formula status', mapping_receipt_id: 'Mapping receipt' }" :key="key"><dt>{{ label }}</dt><dd :data-witness-field="key">{{ display(witness[key]) }}</dd></div></dl>
  </section>
</section>
</template>

<style scoped>
.form-t-source-readiness{margin:24px 26px;border:1px solid #c8d9ec;border-radius:8px;background:#fff;overflow:hidden}.section-head{background:#f6f9fc}.source-warning{margin:18px 22px;padding:14px;background:#fff7ec;border:1px solid #ecdfc7;border-radius:6px;font-size:11px;line-height:1.8}.source-warning strong{font-size:12px}.source-note,.source-retry{margin:16px 22px}.source-examples,.source-inputs,.semantic-review,.source-readiness-results,.source-witness,.review-receipt{margin:20px 22px;font-size:11px}.source-examples{padding:16px;background:#f7faff;border:1px solid #dce5ee;border-radius:6px}.source-examples p,.semantic-review p,.source-readiness-results p,.source-witness p{font-size:11px;margin:8px 0}.sample-links,.source-actions{display:flex;gap:12px;align-items:center;flex-wrap:wrap}.sample-links a{display:inline-flex;min-height:40px;align-items:center;color:#315f9f}.source-inputs{display:grid;grid-template-columns:minmax(150px,1fr) minmax(0,2fr);gap:16px}.source-inputs label{display:flex;flex-direction:column;gap:8px;min-width:0}.source-inputs input{max-width:100%;min-width:0}.source-inputs>p,.source-inputs>.source-actions{grid-column:1/-1}.primary-button{background:#275dbe;color:white;border:0;border-radius:5px;padding:12px 16px;min-height:42px;font-size:11px;font-weight:600}.error{margin:18px 22px;overflow-wrap:anywhere}.source-reinspect{margin:18px 22px;color:#6f8194;font-size:11px}.semantic-review,.source-readiness-results,.source-witness{border-top:1px solid #dce5ee;padding-top:20px}.table-scroll{margin:16px 0;border:1px solid #e2e8ef;border-radius:5px;max-height:520px;overflow:auto}table{font-size:11px}caption{text-align:left;padding:14px;font-size:11px;color:#647286}th,td{padding:12px;vertical-align:top}td{overflow-wrap:anywhere;max-width:300px}th{font-size:10px}td small{display:block;line-height:1.7;font-size:10px;margin-top:6px}.review-declaration{display:flex;align-items:flex-start;gap:10px;font-size:11px;line-height:1.8;margin:20px 0}.review-declaration input{min-height:0;width:16px;height:16px;margin:2px 0;flex-shrink:0;accent-color:#285eb9}.readiness-dimensions,.witness-values{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px;margin:16px 0}.readiness-dimensions>div,.witness-values>div{padding:12px;background:#f6f9fc;border-radius:5px;overflow-wrap:anywhere}dt{color:#748397;font-size:10px}dd{margin:7px 0 0;font-size:11px;line-height:1.7}.source-readiness-results .source-warning{margin:16px 0}summary{cursor:pointer;color:#315f9f;padding:10px 0;font-size:11px}li{line-height:1.8}.requirements-scroll{max-height:620px}.witness-values dd{white-space:pre-wrap}.witness-reason{background:#f7faff;padding:12px;border-radius:5px}@media(max-width:760px){.form-t-source-readiness{margin:16px}.source-inputs,.readiness-dimensions,.witness-values{grid-template-columns:1fr}.source-examples,.source-inputs,.semantic-review,.source-readiness-results,.source-witness,.review-receipt,.source-warning,.source-reinspect{margin-left:16px;margin-right:16px}.primary-button{width:100%}}
</style>

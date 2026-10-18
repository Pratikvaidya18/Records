<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';

const props = defineProps({ clientId: { type: String, required: true }, disabled: Boolean });
const FIXTURE_ID = 'form-t-known-synthetic-v1';
const PERIOD = '2024-02';
const BASE = '/api/form-t-synthetic';
const ACKNOWLEDGMENT_VERSION = 'form-t-synthetic-four-file-review-v1';
const PARTS = [
  { id: 'part-i', label: 'Part I', scale: '26%' },
  { id: 'part-ii', label: 'Part II', scale: '34%' },
];
const MIME = { xlsx: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', pdf: 'application/pdf' };
const uuid = value => typeof value === 'string' && /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(value);
const digest = value => typeof value === 'string' && /^[a-fA-F0-9]{64}$/.test(value);
const plainObject = value => value !== null && typeof value === 'object' && !Array.isArray(value);
const safeName = (value, extension) => typeof value === 'string' && value.length > extension.length + 1 && value.length <= 200 && !/[\x00-\x1f\x7f/\\]/.test(value) && value.toLowerCase().endsWith(`.${extension}`);
const capability = ref('loading'), capabilityError = ref(''), capabilityBusy = ref(false);
const stage = ref('idle'), error = ref(''), jobId = ref(''), artifacts = ref([]), statusBusy = ref(false);
const previews = ref([]), setPins = ref({}), artifactSetSha256 = ref(''), previewSetSha256 = ref(''), review = ref(null);
const reviewedIds = ref([]), declaration = ref(false), acceptanceBusy = ref(false), acceptanceError = ref(''), acceptanceRetry = ref(false), reviewNotice = ref('');
let epoch = 0, disposed = false, pollTimer = null, requestId = '', acceptanceAttempt = null;
const controllers = new Set();
const pending = computed(() => ['submitting', 'running'].includes(stage.value));
const canGenerate = computed(() => capability.value === 'enabled' && !props.disabled && !pending.value && !statusBusy.value && !acceptanceBusy.value && !['status-error', 'submit-error'].includes(stage.value));
const canRefresh = computed(() => !props.disabled && !capabilityBusy.value && !pending.value && !statusBusy.value && !acceptanceBusy.value);
const reviewLocked = computed(() => props.disabled || statusBusy.value || acceptanceBusy.value || acceptanceRetry.value || review.value?.state !== 'pending');
const canAccept = computed(() => stage.value === 'ready' && !reviewLocked.value && declaration.value && artifacts.value.length === 4 && reviewedIds.value.length === 4 && artifacts.value.every(file => reviewedIds.value.includes(file.artifact_id)));
const accepted = computed(() => !statusBusy.value && !acceptanceBusy.value && stage.value === 'ready' && review.value?.state === 'accepted' && receiptMatches(review.value.receipt, artifactSetSha256.value, review.value.snapshot_sha256));
const context = () => ({ epoch, client: props.clientId });
const current = ctx => !disposed && ctx.epoch === epoch && ctx.client === props.clientId;
const endpoint = (path, client) => `${BASE}${path}?client_id=${encodeURIComponent(client)}`;
const artifactLabel = file => `${PARTS.find(part => part.id === file.part_id).label} ${file.format.toUpperCase()}`;
const downloadLink = artifact => endpoint(`/jobs/${encodeURIComponent(jobId.value)}/files/${encodeURIComponent(artifact.artifact_id)}`, props.clientId);
const previewLink = artifact => endpoint(`/jobs/${encodeURIComponent(jobId.value)}/previews/${encodeURIComponent(artifact.artifact_id)}`, props.clientId);
const previewFor = artifact => previews.value.find(preview => preview.artifact_id === artifact.artifact_id);

function clearPoll() { if (pollTimer !== null) clearTimeout(pollTimer); pollTimer = null; }
function cancelRequests() { clearPoll(); for (const controller of controllers) controller.abort(); controllers.clear(); }
function clearLocalReview() { reviewedIds.value = []; declaration.value = false; acceptanceAttempt = null; acceptanceRetry.value = false; acceptanceError.value = ''; }
function clearReady() { artifacts.value = []; previews.value = []; setPins.value = {}; artifactSetSha256.value = ''; previewSetSha256.value = ''; review.value = null; reviewNotice.value = ''; clearLocalReview(); }
function invalidateReview() {
  clearReady(); clearPoll(); stage.value = 'review-invalidated';
  error.value = 'This reviewed set is no longer current. Review marks and exports have been cleared. Generate a new synthetic example and review all four files again.';
}
function failureText(failure, action) {
  if (failure.code === 'REVIEW_NO_LONGER_CURRENT') return 'This reviewed set is no longer current. Generate a new synthetic example and review all four files again.';
  if (failure.code === 'PIPELINE_NO_LONGER_CURRENT') return 'The synthetic pipeline has changed. This job no longer matches the current pipeline, so its downloads are blocked.';
  const statuses = {
    409: 'The synthetic renderer is busy. Try again after the current job finishes.',
    429: 'The synthetic preview limit for this local service session was reached.',
    503: 'The synthetic Form T service is disabled or unavailable in this environment.',
    404: 'This synthetic preview is no longer available. Generate a new example when the service is available.',
  };
  return statuses[failure.status] || `${action} ${failure.message || 'The service could not be reached.'}`;
}
async function request(path, ctx, options = {}, expectedStatus = null) {
  const controller = new AbortController(); controllers.add(controller);
  try {
    const response = await fetch(endpoint(path, ctx.client), { ...options, signal: controller.signal });
    let body;
    try { body = await response.json(); } catch { body = null; }
    if (!response.ok) {
      const failure = Error(typeof body?.error === 'string' ? body.error.slice(0, 500) : 'The service rejected the request.');
      failure.status = response.status;
      failure.code = typeof body?.error_code === 'string' ? body.error_code : '';
      throw failure;
    }
    if (expectedStatus !== null && response.status !== expectedStatus) throw Error('The service did not confirm the acceptance result.');
    if (!body || typeof body !== 'object') throw Error('The service returned an unreadable response.');
    return body;
  } finally { controllers.delete(controller); }
}
async function loadCapabilities() {
  if (capabilityBusy.value || pending.value || statusBusy.value || acceptanceBusy.value || !props.clientId.trim()) return;
  const ctx = context(); capabilityBusy.value = true; capabilityError.value = ''; capability.value = 'loading';
  try {
    const result = await request('/capabilities', ctx);
    if (!current(ctx)) return;
    if (result.enabled === false) { capability.value = 'disabled'; return; }
    const parts = result.parts;
    if (result.enabled !== true || result.mode !== 'synthetic-development' || result.fixture_id !== FIXTURE_ID || result.period !== PERIOD
      || !Array.isArray(parts) || parts.length !== 2 || !PARTS.every(part => parts.some(item => item.part_id === part.id && Array.isArray(item.formats) && item.formats.length === 2 && ['xlsx', 'pdf'].every(format => item.formats.includes(format))))) {
      throw Error('The service does not advertise the supported fixed synthetic example.');
    }
    capability.value = 'enabled';
  } catch (failure) {
    if (!current(ctx)) return;
    capability.value = 'error'; capabilityError.value = failureText(failure, 'Could not check synthetic preview availability.');
  } finally { if (current(ctx)) capabilityBusy.value = false; }
}
function newRequestId() {
  if (globalThis.crypto?.randomUUID) return globalThis.crypto.randomUUID();
  if (!globalThis.crypto?.getRandomValues) throw Error('Secure request IDs are unavailable in this browser.');
  const bytes = globalThis.crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6] & 15) | 64; bytes[8] = (bytes[8] & 63) | 128;
  const hex = [...bytes].map(byte => byte.toString(16).padStart(2, '0')).join('');
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}
function validatedArtifacts(manifest) {
  const files = manifest?.artifacts;
  if (manifest?.synthetic !== true || manifest?.period !== PERIOD || !Array.isArray(files) || files.length !== 4) throw Error('The ready result did not contain all four validated synthetic files for February 2024. Downloads remain blocked.');
  const combinations = new Set(), ids = new Set();
  for (const file of files) {
    if (!file || !PARTS.some(part => part.id === file.part_id) || !Object.hasOwn(MIME, file.format)
      || file.artifact_id !== `${file.part_id}-${file.format}` || ids.has(file.artifact_id) || file.mime_type !== MIME[file.format]
      || !Number.isSafeInteger(file.byte_length) || file.byte_length <= 0 || !digest(file.sha256) || !safeName(file.file_name, file.format)) {
      throw Error('The ready result contained invalid file metadata. Downloads remain blocked.');
    }
    const pair = `${file.part_id}:${file.format}`;
    if (combinations.has(pair)) throw Error('The ready result repeated a part or format. Downloads remain blocked.');
    combinations.add(pair); ids.add(file.artifact_id);
  }
  // Copy only the required fields. Never use server-supplied file paths or URLs.
  return files.map(({ artifact_id, part_id, format, file_name, mime_type, byte_length, sha256 }) => ({ artifact_id, part_id, format, file_name, mime_type, byte_length, sha256 }));
}
function validatedReady(result) {
  const manifest = result.manifest, files = validatedArtifacts(manifest), nextReview = result.review;
  if (!digest(manifest.artifact_set_sha256) || !digest(manifest.preview_set_sha256) || !plainObject(manifest.set_pins)
    || Object.keys(manifest.set_pins).length === 0 || !Object.entries(manifest.set_pins).every(([key, value]) => key.length > 0 && key.length <= 200 && typeof value === 'string' && value.length > 0 && value.length <= 2000)
    || !Array.isArray(manifest.previews) || manifest.previews.length !== 4) throw Error('The ready result contained invalid set provenance or previews. Downloads remain blocked.');
  const ids = new Set();
  for (const preview of manifest.previews) {
    const source = files.find(file => file.artifact_id === preview?.artifact_id);
    if (!source || ids.has(preview.artifact_id) || preview.mime_type !== 'image/png' || !safeName(preview.file_name, 'png')
      || !Number.isSafeInteger(preview.byte_length) || preview.byte_length <= 0 || !digest(preview.sha256) || preview.source_artifact_sha256 !== source.sha256) throw Error('The ready result contained an invalid image preview binding. Downloads remain blocked.');
    ids.add(preview.artifact_id);
  }
  if (!plainObject(nextReview) || !['pending', 'accepted', 'invalidated'].includes(nextReview.state)
    || !Number.isSafeInteger(nextReview.revision) || nextReview.revision < 1 || !digest(nextReview.snapshot_sha256)
    || nextReview.acknowledgment_version !== ACKNOWLEDGMENT_VERSION || typeof nextReview.acknowledgment_text !== 'string' || !nextReview.acknowledgment_text.trim() || nextReview.acknowledgment_text.length > 4000) throw Error('The ready result contained invalid review metadata. Downloads remain blocked.');
  if (nextReview.state === 'accepted' && !receiptMatches(nextReview.receipt, manifest.artifact_set_sha256, nextReview.snapshot_sha256)) throw Error('The acceptance receipt does not match this reviewed set. Downloads remain blocked.');
  return {
    files, previews: manifest.previews.map(({ artifact_id, file_name, mime_type, byte_length, sha256, source_artifact_sha256 }) => ({ artifact_id, file_name, mime_type, byte_length, sha256, source_artifact_sha256 })),
    pins: Object.fromEntries(Object.entries(manifest.set_pins).sort(([a], [b]) => a.localeCompare(b))),
    artifactDigest: manifest.artifact_set_sha256, previewDigest: manifest.preview_set_sha256,
    review: { state: nextReview.state, revision: nextReview.revision, snapshot_sha256: nextReview.snapshot_sha256, acknowledgment_version: nextReview.acknowledgment_version, acknowledgment_text: nextReview.acknowledgment_text, receipt: nextReview.receipt ? { ...nextReview.receipt } : undefined },
  };
}
function receiptMatches(receipt, artifactDigest, snapshotDigest) {
  return plainObject(receipt) && typeof receipt.receipt_id === 'string' && /^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/i.test(receipt.receipt_id)
    && digest(receipt.receipt_sha256) && typeof receipt.accepted_at === 'string' && receipt.accepted_at.length <= 100 && Number.isFinite(Date.parse(receipt.accepted_at))
    && receipt.artifact_set_sha256 === artifactDigest && receipt.review_snapshot_sha256 === snapshotDigest
    && digest(receipt.client_partition_sha256) && receipt.identity_qualified === false && receipt.legal_qualified === false;
}
function readyBinding(value, revision = value.review.revision) {
  // Bind local marks to the complete displayed review, including metadata that should be covered by the server digests.
  return JSON.stringify([value.artifactDigest, value.previewDigest, revision, value.review.snapshot_sha256, value.review.acknowledgment_version, value.review.acknowledgment_text,
    [...value.files].sort((a, b) => a.artifact_id.localeCompare(b.artifact_id)), [...value.previews].sort((a, b) => a.artifact_id.localeCompare(b.artifact_id)), value.pins]);
}
function currentBinding() {
  return review.value ? readyBinding({ files: artifacts.value, previews: previews.value, pins: setPins.value, artifactDigest: artifactSetSha256.value, previewDigest: previewSetSha256.value, review: review.value }) : '';
}
function validateJob(result, ctx, expectedJobId = '') {
  if (!uuid(result.job_id) || (expectedJobId && result.job_id !== expectedJobId)
    || result.synthetic !== true || result.period !== PERIOD
    || (result.client_id !== undefined && result.client_id !== ctx.client)
    || (result.fixture_id !== undefined && result.fixture_id !== FIXTURE_ID)
    || !['running', 'ready', 'failed'].includes(result.status)) {
    throw Error('The job response did not match this synthetic preview. Downloads remain blocked.');
  }
}
function acceptJob(result, ctx, expectedJobId = '') {
  validateJob(result, ctx, expectedJobId);
  jobId.value = result.job_id;
  if (result.status === 'ready') {
    if (result.review?.state === 'invalidated') { invalidateReview(); return; }
    const ready = validatedReady(result), previousBinding = currentBinding();
    const confirmedAttempt = acceptanceAttempt && ready.review.state === 'accepted'
      && ready.review.revision === acceptanceAttempt.revision + 1 && readyBinding(ready, acceptanceAttempt.revision) === acceptanceAttempt.binding;
    if (previousBinding && previousBinding !== readyBinding(ready) && !confirmedAttempt) {
      clearLocalReview(); reviewNotice.value = 'The review revision or displayed set changed. Review all four files and the declaration again.';
      if (ready.review.state === 'accepted') { invalidateReview(); return; }
    }
    if (confirmedAttempt) clearLocalReview();
    artifacts.value = ready.files; previews.value = ready.previews; setPins.value = ready.pins; artifactSetSha256.value = ready.artifactDigest; previewSetSha256.value = ready.previewDigest; review.value = ready.review;
    if (accepted.value || ready.review.state === 'accepted') { acceptanceAttempt = null; acceptanceRetry.value = false; acceptanceError.value = ''; }
    stage.value = 'ready'; clearPoll();
  } else if (result.status === 'failed') {
    clearReady(); stage.value = 'failed'; clearPoll();
    const code = typeof result.error_code === 'string' && /^[a-zA-Z0-9_-]{1,100}$/.test(result.error_code) ? ` (${result.error_code})` : '';
    error.value = `Synthetic generation failed${code}. No downloads are available. You can deliberately generate a new example.`;
  } else { clearReady(); stage.value = 'running'; schedulePoll(ctx, result.job_id); }
}
function schedulePoll(ctx, id) {
  clearPoll();
  if (!current(ctx) || id !== jobId.value || stage.value !== 'running') return;
  pollTimer = setTimeout(() => { pollTimer = null; checkStatus(ctx, id); }, 1000);
}
async function checkStatus(ctx = context(), id = jobId.value) {
  if (!current(ctx) || !id || id !== jobId.value || statusBusy.value || acceptanceBusy.value || stage.value === 'review-invalidated') return;
  clearPoll(); statusBusy.value = true; error.value = '';
  try {
    const result = await request(`/jobs/${encodeURIComponent(id)}`, ctx);
    if (!current(ctx) || id !== jobId.value) return;
    acceptJob(result, ctx, id);
  } catch (failure) {
    if (!current(ctx) || id !== jobId.value) return;
    if (failure.code === 'REVIEW_NO_LONGER_CURRENT') { invalidateReview(); return; }
    stage.value = failure.status === 404 ? 'failed' : 'status-error';
    if (failure.status === 404) clearReady();
    // Hide review and exports while status is unknown, retaining an interrupted acceptance's exact identity.
    clearPoll();
    error.value = failureText(failure, 'Could not verify this job.');
    if (stage.value === 'status-error') error.value += ' Retry status checks this same job; it does not start another render.';
  } finally { if (current(ctx)) statusBusy.value = false; }
}
async function generate(retry = false) {
  if (retry ? (props.disabled || stage.value !== 'submit-error' || !requestId) : !canGenerate.value) return;
  const ctx = context(); clearPoll(); stage.value = 'submitting'; error.value = ''; clearReady(); jobId.value = '';
  try {
    if (!retry) { requestId = ''; requestId = newRequestId(); }
    const result = await request('/jobs', ctx, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ fixture_id: FIXTURE_ID, period: PERIOD, request_id: requestId }) });
    if (!current(ctx)) return;
    acceptJob(result, ctx);
  } catch (failure) {
    if (!current(ctx)) return;
    // An unreadable or lost response can still mean the server accepted the POST.
    // An explicit retry reuses its identity; no automatic POST is ever made.
    stage.value = !requestId || (failure.status && failure.status < 500) ? 'failed' : 'submit-error';
    if (failure.status === 503) stage.value = 'failed';
    if (jobId.value) stage.value = 'status-error';
    error.value = failureText(failure, 'Could not confirm synthetic generation.');
  }
}
async function acceptReviewedSet(retry = false) {
  if (retry ? (props.disabled || acceptanceBusy.value || statusBusy.value || !acceptanceRetry.value || !acceptanceAttempt || stage.value !== 'ready') : !canAccept.value) return;
  const ctx = context(), id = jobId.value;
  if (retry && (acceptanceAttempt.jobId !== id || acceptanceAttempt.binding !== currentBinding())) { invalidateReview(); return; }
  acceptanceBusy.value = true; acceptanceError.value = '';
  try {
    if (!retry) {
      const payload = { request_id: newRequestId(), artifact_set_sha256: artifactSetSha256.value, review_snapshot_sha256: review.value.snapshot_sha256, acknowledgment_version: ACKNOWLEDGMENT_VERSION, reviewed_artifact_ids: artifacts.value.map(file => file.artifact_id), declaration: true };
      acceptanceAttempt = { jobId: id, revision: review.value.revision, binding: currentBinding(), body: JSON.stringify(payload) };
    }
    const attempt = acceptanceAttempt;
    const result = await request(`/jobs/${encodeURIComponent(id)}/review-acceptance`, ctx, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: attempt.body }, 200);
    if (!current(ctx) || id !== jobId.value || acceptanceAttempt !== attempt) return;
    validateJob(result, ctx, id);
    if (result.review?.state === 'invalidated') { invalidateReview(); return; }
    const ready = result.status === 'ready' ? validatedReady(result) : null;
    if (!ready || ready.review.state !== 'accepted' || ready.review.revision !== attempt.revision + 1 || readyBinding(ready, attempt.revision) !== attempt.binding) { invalidateReview(); return; }
    acceptJob(result, ctx, id);
  } catch (failure) {
    if (!current(ctx) || id !== jobId.value) return;
    if (failure.code === 'REVIEW_NO_LONGER_CURRENT' || failure.code === 'PIPELINE_NO_LONGER_CURRENT') { invalidateReview(); return; }
    if (failure.status === 404) { invalidateReview(); return; }
    // A lost response may have committed acceptance. Keep its exact request and snapshot for a deliberate retry.
    acceptanceRetry.value = !!acceptanceAttempt;
    acceptanceError.value = failureText(failure, 'Could not confirm acceptance.');
    if (acceptanceRetry.value) acceptanceError.value += ' Acceptance is unconfirmed. Retry acceptance checks the same request and reviewed snapshot; no export is available yet.';
  } finally { if (current(ctx) && id === jobId.value) acceptanceBusy.value = false; }
}
watch(() => props.clientId, () => {
  epoch++; cancelRequests(); requestId = ''; stage.value = 'idle'; error.value = ''; jobId.value = ''; clearReady(); acceptanceBusy.value = false;
  statusBusy.value = false; capabilityBusy.value = false; capabilityError.value = ''; capability.value = props.clientId.trim() ? 'loading' : 'no-client';
  if (props.clientId.trim()) loadCapabilities();
}, { immediate: true, flush: 'sync' });
onBeforeUnmount(() => { disposed = true; epoch++; cancelRequests(); });
</script>

<template>
  <section class="form-t-synthetic" aria-label="Karnataka Form T synthetic preview" :aria-busy="pending || statusBusy || acceptanceBusy">
    <div class="form-t-heading">
      <div><p class="form-t-eyebrow">Fixed synthetic development example</p><h2>Karnataka Form T preview</h2></div>
      <span class="form-t-badge">SYNTHETIC ONLY</span>
    </div>
    <p class="form-t-scope">Known synthetic example, one employee, February 2024; not your uploaded batch.</p>
    <p>Not legally qualified or signed. The fixed example is generated on the server and does not use uploaded files, mappings or entered employee data.</p>
    <p class="form-t-print-warning">Source print scales: Part I 26%; Part II 34%. These preserve the supplied layout and produce small text; zoom in to inspect it.</p>
    <p v-if="capability === 'loading'" role="status">Checking synthetic preview availability…</p>
    <p v-if="capability === 'disabled'" role="status">Synthetic Form T generation is disabled in this environment.</p>
    <p v-if="capability === 'no-client'" role="status">Choose a development client before generating the synthetic example. Client IDs are not production authentication.</p>
    <p v-if="capabilityError" class="form-t-error" role="alert">{{ capabilityError }}</p>
    <div class="form-t-actions">
      <button type="button" class="form-t-primary" :disabled="!canGenerate" @click="generate()">{{ stage === 'submitting' ? 'Starting synthetic generation…' : stage === 'running' ? 'Generating four synthetic files…' : ['ready', 'review-invalidated'].includes(stage) ? 'Generate a new synthetic example' : 'Generate synthetic Form T example' }}</button>
      <button v-if="['error', 'disabled'].includes(capability) || (stage === 'failed' && !jobId)" type="button" class="form-t-secondary" :disabled="!canRefresh" @click="loadCapabilities">Check availability again</button>
      <button v-if="stage === 'submit-error'" type="button" class="form-t-secondary" :disabled="disabled" @click="generate(true)">Retry submission</button>
      <button v-if="stage === 'status-error'" type="button" class="form-t-secondary" :disabled="disabled || statusBusy" @click="checkStatus()">{{ statusBusy ? 'Checking this job…' : 'Retry status' }}</button>
      <button v-if="stage === 'ready'" type="button" class="form-t-secondary" :disabled="disabled || statusBusy || acceptanceBusy" @click="checkStatus()">{{ statusBusy ? 'Checking this job…' : 'Recheck reviewed set' }}</button>
    </div>
    <p v-if="stage === 'submit-error'">The submission outcome is unknown. Retry submission reuses the same request identity so the server can return the original job without duplicating it.</p>
    <p v-if="stage === 'running'" role="status">The server is generating and validating both parts. All four files must be ready and explicitly accepted before exports appear.</p>
    <p v-if="error" class="form-t-error" role="alert">{{ error }}</p>
    <template v-if="stage === 'ready' && artifacts.length === 4 && review">
      <p role="status">Four synthetic files are ready for review: Part I and Part II, each as XLSX and PDF. February 2024 · one example employee · not legally qualified or signed.</p>
      <p>Review the exact four-file set below. Image previews are for inspection; accepting this development-only set does not establish qualified identity, statutory approval or a signature.</p>
      <p v-if="reviewNotice" role="status" class="form-t-print-warning">{{ reviewNotice }}</p>
      <div class="form-t-provenance">
        <h3>Period and set provenance</h3>
        <p>February 2024 ({{ PERIOD }}) · fixed fixture {{ FIXTURE_ID }} · job {{ jobId }} · review revision {{ review.revision }}</p>
        <dl><template v-for="(value, key) in setPins" :key="key"><dt>{{ key }}</dt><dd>{{ value }}</dd></template></dl>
        <p>Entire four-file set SHA-256: {{ artifactSetSha256 }}</p>
        <p>Preview set SHA-256: {{ previewSetSha256 }}</p>
        <p>Review snapshot SHA-256: {{ review.snapshot_sha256 }}</p>
      </div>
      <div class="form-t-parts">
        <article v-for="file in artifacts" :key="file.artifact_id" class="form-t-part" :aria-label="`Review ${artifactLabel(file)}`">
          <h3>Form T {{ artifactLabel(file) }}</h3>
          <p>Synthetic example · source print scale {{ PARTS.find(part => part.id === file.part_id).scale }}</p>
          <p class="form-t-file-name"><strong>{{ file.file_name }}</strong></p>
          <p>{{ file.format.toUpperCase() }} · {{ file.byte_length }} bytes</p>
          <p class="form-t-hash">File SHA-256: {{ file.sha256 }}</p>
          <a class="form-t-preview" :href="previewLink(file)" target="_blank" rel="noopener noreferrer" :aria-label="`Zoom ${artifactLabel(file)} image preview (opens in a new tab)`">
            <img :src="previewLink(file)" :alt="`Synthetic Form T ${artifactLabel(file)} image preview`"><span>Zoom image preview (new tab)</span>
          </a>
          <p class="form-t-hash">PNG preview · {{ previewFor(file).byte_length }} bytes · SHA-256 {{ previewFor(file).sha256 }}</p>
          <label class="form-t-check"><input v-model="reviewedIds" type="checkbox" :value="file.artifact_id" :disabled="reviewLocked" :data-review-artifact="file.artifact_id"> I reviewed {{ artifactLabel(file) }} and its file details.</label>
        </article>
      </div>
      <div v-if="!accepted" class="form-t-acceptance">
        <p>{{ reviewedIds.length }} of 4 files marked reviewed. All four and the declaration are required.</p>
        <label class="form-t-check"><input v-model="declaration" type="checkbox" :disabled="reviewLocked" data-review-declaration> {{ review.acknowledgment_text }}</label>
        <p>Development-only acceptance. No qualified identity, statutory approval or signature is claimed.</p>
        <div class="form-t-actions">
          <button type="button" class="form-t-primary" :disabled="!canAccept" @click="acceptReviewedSet()">{{ acceptanceBusy ? 'Recording acceptance…' : 'Accept reviewed set' }}</button>
          <button v-if="acceptanceRetry" type="button" class="form-t-secondary" :disabled="disabled || acceptanceBusy || statusBusy" @click="acceptReviewedSet(true)">Retry acceptance</button>
        </div>
        <p v-if="acceptanceError" class="form-t-error" role="alert">{{ acceptanceError }}</p>
      </div>
      <div v-if="accepted" class="form-t-accepted">
        <p role="status">This exact four-file set has been accepted for development-only export. Not qualified identity, statutory approval or a signature.</p>
        <p>Receipt {{ review.receipt.receipt_id }} · accepted {{ review.receipt.accepted_at }}</p>
        <p class="form-t-hash">Receipt SHA-256: {{ review.receipt.receipt_sha256 }}</p>
        <div class="form-t-downloads"><a v-for="file in artifacts" :key="file.artifact_id" :href="downloadLink(file)" :download="file.file_name">Download {{ artifactLabel(file) }}</a></div>
      </div>
    </template>
  </section>
</template>

<style scoped>
.form-t-synthetic{margin:24px 0;padding:24px;border:1px solid #ccd9e4;border-radius:14px;background:#f8fbff;color:#253348;line-height:1.5}
.form-t-heading{display:flex;align-items:flex-start;justify-content:space-between;gap:16px}.form-t-heading h2{margin:0;font-size:22px;line-height:1.3}.form-t-eyebrow{margin:0 0 4px;color:#50647c;font-size:11px;font-weight:700;letter-spacing:.08em;text-transform:uppercase}
.form-t-badge{flex-shrink:0;border-radius:5px;padding:5px 8px;background:#e7edf5;color:#344962;font-size:10px;font-weight:800}.form-t-scope{font-weight:700}.form-t-print-warning{border-left:3px solid #ba8528;padding:8px 12px;background:#fff5df;font-size:13px}
.form-t-actions,.form-t-downloads{display:flex;flex-wrap:wrap;gap:10px}.form-t-actions button,.form-t-downloads a{padding:10px 14px;border:1px solid #bac9d9;border-radius:7px;font:inherit;font-size:13px;font-weight:600;cursor:pointer}.form-t-primary{background:#243e5d;color:white}.form-t-secondary,.form-t-downloads a{background:white;color:#243e5d}.form-t-actions button:disabled{opacity:.55;cursor:default}.form-t-actions button:focus-visible,a:focus-visible,input:focus-visible{outline:3px solid #2367b7;outline-offset:3px}
.form-t-error{padding:10px 12px;background:#fff0ee;border:1px solid #e6bbb6;border-radius:6px;color:#922c21}.form-t-parts{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px;margin:16px 0}.form-t-part{min-width:0;padding:16px;background:white;border:1px solid #d3deea;border-radius:9px}.form-t-part h3{font-size:17px;margin:0}.form-t-part p{font-size:12px;color:#50647c}.form-t-downloads a{text-decoration:underline}.form-t-hash,.form-t-file-name,.form-t-provenance,.form-t-accepted{overflow-wrap:anywhere}.form-t-hash{font-size:12px}.form-t-provenance{font-size:12px;padding:12px 16px;background:#edf3fa;border-radius:7px}.form-t-provenance h3{font-size:16px;margin:0}.form-t-provenance dt{font-weight:700}.form-t-provenance dd{margin:0 0 8px}.form-t-preview{display:block;color:#243e5d;font-size:13px}.form-t-preview img{display:block;width:100%;height:240px;object-fit:contain;background:#f4f6f8;border:1px solid #d3deea;border-radius:4px}.form-t-preview span{display:block;margin:6px 0 12px}.form-t-check{display:flex;align-items:flex-start;gap:8px;font-size:13px;cursor:pointer}.form-t-check input{flex-shrink:0;margin:4px 0 0;width:16px;height:16px}.form-t-acceptance,.form-t-accepted{padding:16px;background:white;border:1px solid #d3deea;border-radius:9px}.form-t-acceptance>p{font-size:13px}
@media(max-width:640px){.form-t-synthetic{padding:16px}.form-t-heading{flex-direction:column;gap:10px}.form-t-parts{grid-template-columns:1fr}.form-t-actions button{width:100%}.form-t-preview img{height:200px}}
</style>

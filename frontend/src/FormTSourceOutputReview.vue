<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';

const props = defineProps({ clientId: { type: String, required: true }, sourceReview: { type: Object, required: true } });
const BASE = '/api/form-t-source-output', PROFILE = 'synthetic-september-complete-source-v1', PERIOD = '2026-09';
const MODE = 'reviewed_synthetic_uploads_only', SCHEMA = 'form-t-source-synthetic-artifacts-v1';
const ACK_VERSION = 'form-t-source-synthetic-four-file-review-v1';
const PARTS = [{ id: 'part-i', label: 'Part I', scale: '26%' }, { id: 'part-ii', label: 'Part II', scale: '34%' }];
const MIME = { pdf: 'application/pdf', xlsx: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' };
const IDS = ['part-i-pdf', 'part-i-xlsx', 'part-ii-pdf', 'part-ii-xlsx'];
const PIN_HASHES = ['compiler_contract_digest', 'template_part_i_sha256', 'template_part_ii_sha256', 'typed_fact_envelope_digest', 'source_review_digest', 'renderer_version_manifest_digest', 'adapter_manifest_sha256', 'source_currentness_reference_sha256', 'source_snapshot_sha256', 'source_selection_sha256', 'parser_admission_sha256', 'mapping_review_sha256', 'crosswalk_sha256', 'catalog_sha256', 'transform_policy_sha256', 'status_policy_sha256', 'profile_sha256', 'population_sha256', 'review_digest', 'compiler_cell_plan_digest', 'compiler_request_digest'];
const object = value => value !== null && typeof value === 'object' && !Array.isArray(value);
const text = (value, limit = 512) => typeof value === 'string' && value.trim().length > 0 && value.length <= limit;
const digest = value => typeof value === 'string' && /^[a-f0-9]{64}$/.test(value);
const uuid = value => typeof value === 'string' && /^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/.test(value);
const reference = value => typeof value === 'string' && /^[A-Za-z0-9_-]{1,128}$/.test(value);
const count = value => Number.isSafeInteger(value) && value >= 0;
const bytes = value => count(value) && value > 0 && value <= 16 * 1024 * 1024;
const strings = value => Array.isArray(value) && value.length <= 100 && value.every(item => text(item, 2000));
const safeName = (value, extension) => text(value, 200) && !/[\x00-\x1f\x7f/\\]/.test(value) && value.toLowerCase().endsWith(`.${extension}`);
const sorted = rows => [...rows].sort((a, b) => a.artifact_id.localeCompare(b.artifact_id));
const canonical = value => JSON.stringify(value);
const capability = ref('loading'), capabilityError = ref(''), capabilityBusy = ref(false);
const stage = ref('idle'), busy = ref(''), error = ref(''), notice = ref(''), jobId = ref(''), envelope = ref(''), ready = ref(null);
const marked = ref([]), declaration = ref(false), previewStates = ref({}), acceptanceRetry = ref(false), sourceStale = ref(false);
let epoch = 0, disposed = false, timer = null, submission = '', acceptanceAttempt = null, previewSequence = 0;
const controllers = new Set();
const sourceKey = computed(() => canonical([props.sourceReview?.review_id, props.sourceReview?.review_digest, props.sourceReview?.batch_id, props.sourceReview?.profile_id]));
const validSource = computed(() => object(props.sourceReview) && reference(props.sourceReview.review_id) && digest(props.sourceReview.review_digest) && reference(props.sourceReview.batch_id) && props.sourceReview.profile_id === PROFILE);
const validClient = computed(() => typeof props.clientId === 'string' && /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/.test(props.clientId));
const pending = computed(() => ['submitting', 'running'].includes(stage.value));
const visible = computed(() => stage.value === 'ready' && !busy.value && !!ready.value && !sourceStale.value);
const previewPending = computed(() => Object.values(previewStates.value).some(state => ['fetching', 'decoding'].includes(state.status)));
const accepted = computed(() => visible.value && ready.value.review.state === 'accepted');
const canGenerate = computed(() => capability.value === 'enabled' && validClient.value && validSource.value && !sourceStale.value && !busy.value && !pending.value && !['submit-error', 'status-error'].includes(stage.value));
const allViewed = computed(() => IDS.every(id => previewStates.value[id]?.status === 'viewed'));
const canAccept = computed(() => visible.value && ready.value.review.state === 'pending' && !acceptanceRetry.value && allViewed.value && declaration.value && marked.value.length === 4 && IDS.every(id => marked.value.includes(id)));
const ctx = () => ({ epoch, client: props.clientId, source: sourceKey.value, reviewId: props.sourceReview?.review_id, reviewDigest: props.sourceReview?.review_digest });
const current = context => !disposed && context.epoch === epoch && context.client === props.clientId && context.source === sourceKey.value;
const endpoint = (path, client = props.clientId) => `${BASE}${path}?client_id=${encodeURIComponent(client)}`;
const previewLink = file => endpoint(`/jobs/${encodeURIComponent(jobId.value)}/previews/${file.artifact_id}`);
const downloadLink = file => endpoint(`/jobs/${encodeURIComponent(jobId.value)}/files/${file.artifact_id}`);
const label = file => `${PARTS.find(part => part.id === file.part_id).label} ${file.format.toUpperCase()}`;

function clearTimer() { if (timer !== null) clearTimeout(timer); timer = null; }
function cancelRequests() { clearTimer(); for (const controller of controllers) controller.abort(); controllers.clear(); }
function clearPreviews() { for (const state of Object.values(previewStates.value)) if (state.url) URL.revokeObjectURL(state.url); previewStates.value = {}; marked.value = []; declaration.value = false; }
function clearReady() { clearPreviews(); ready.value = null; notice.value = ''; }
function reset() {
  epoch++; cancelRequests(); clearReady(); submission = ''; acceptanceAttempt = null; acceptanceRetry.value = false;
  stage.value = 'idle'; busy.value = ''; error.value = ''; jobId.value = ''; envelope.value = ''; sourceStale.value = false;
  capability.value = 'loading'; capabilityError.value = ''; capabilityBusy.value = false;
}
function invalidate(message = 'This source or reviewed file set is no longer current. Re-inspect the uploaded source and explicitly review its meanings again.') {
  clearTimer(); clearReady(); acceptanceAttempt = null; acceptanceRetry.value = false; stage.value = 'invalidated'; sourceStale.value = true; error.value = message;
}
const staleCodes = new Set(['SOURCE_REVIEW_NO_LONGER_CURRENT', 'SOURCE_NO_LONGER_COMPLETE', 'SOURCE_PROFILE_UNSUPPORTED', 'REVIEW_NO_LONGER_CURRENT']);
function failureText(failure) {
  const messages = { RENDERER_BUSY: 'The source renderer is busy. You can try again when it is available.', REQUEST_ID_SOURCE_CONFLICT: 'This request identity no longer matches the current source capture. Re-inspect the source before trying again.', SESSION_JOB_LIMIT: 'The source-output job limit for this local service session was reached.', SOURCE_OUTPUT_DISABLED: 'Source-bound output is disabled in this environment.', SYNTHETIC_PREVIEW_DISABLED: 'Source-bound output is disabled in this environment.', SOURCE_CURRENTNESS_UNAVAILABLE: 'Current source evidence could not be checked. Nothing is authorized until it can be checked again.', CURRENTNESS_CHECK_INTERRUPTED: 'The currentness check was interrupted. Retry checks the same source and job.', PIPELINE_PINS_UNAVAILABLE: 'The pinned source-output pipeline is unavailable. No fallback output is used.' };
  return messages[failure.code] || failure.message || 'The source-output check failed.';
}
async function fetchResponse(path, context, options = {}, read = response => response) {
  const controller = new AbortController(); controllers.add(controller);
  try {
    const response = await fetch(endpoint(path, context.client), { ...options, signal: controller.signal });
    if (!response.ok) {
      let body; try { body = await response.json(); } catch { body = null; }
      const failure = Error(text(body?.error) ? body.error : `The source-output service rejected this check (HTTP ${response.status}).`);
      failure.status = response.status; failure.code = typeof body?.error_code === 'string' ? body.error_code : ''; throw failure;
    }
    return await read(response);
  } finally { controllers.delete(controller); }
}
async function request(path, context, options = {}, status) {
  return fetchResponse(path, context, options, async response => {
    if (status !== undefined && response.status !== status) throw Error('The service did not confirm the expected result. Exports remain blocked.');
    let result; try { result = await response.json(); } catch { result = null; }
    if (!object(result)) throw Error('The service returned an unreadable result. Exports remain blocked.');
    return result;
  });
}
const post = (path, context, body, status) => request(path, context, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body }, status);
function freshId() { if (!globalThis.crypto?.randomUUID) throw Error('Secure request IDs are unavailable in this browser.'); const value = crypto.randomUUID(); if (!uuid(value)) throw Error('Secure request IDs are unavailable in this browser.'); return value; }
async function sha256(value) {
  if (!globalThis.crypto?.subtle) throw Error('Cryptographic preview verification is unavailable in this browser.');
  return [...new Uint8Array(await crypto.subtle.digest('SHA-256', value))].map(byte => byte.toString(16).padStart(2, '0')).join('');
}
async function loadCapabilities() {
  if (capabilityBusy.value || busy.value || pending.value || !validClient.value || !validSource.value) return;
  const context = ctx(); capabilityBusy.value = true; capability.value = 'loading'; capabilityError.value = '';
  try {
    const result = await request('/capabilities', context, {}, 200); if (!current(context)) return;
    if (result.enabled === false) { capability.value = 'disabled'; return; }
    if (result.enabled !== true || result.mode !== MODE || result.profile_id !== PROFILE || result.period !== PERIOD || result.synthetic !== true || result.employee_count !== 1
      || !strings(result.limitations) || !Array.isArray(result.parts) || result.parts.length !== 2
      || !PARTS.every(part => result.parts.some(item => object(item) && item.part_id === part.id && Array.isArray(item.formats) && item.formats.length === 2 && ['xlsx', 'pdf'].every(format => item.formats.includes(format))))) throw Error('The service does not advertise the supported reviewed-source synthetic output contract.');
    capability.value = 'enabled';
  } catch (failure) { if (current(context)) { capability.value = 'error'; capabilityError.value = failureText(failure); } }
  finally { if (current(context)) capabilityBusy.value = false; }
}
function artifacts(value) {
  if (!Array.isArray(value) || value.length !== 4 || new Set(value.map(file => file?.artifact_id)).size !== 4) throw Error('The file set is incomplete. Exports remain blocked.');
  return sorted(value.map(file => {
    if (!object(file) || !IDS.includes(file.artifact_id) || file.artifact_id !== `${file.part_id}-${file.format}` || !PARTS.some(part => part.id === file.part_id)
      || !Object.hasOwn(MIME, file.format) || file.mime_type !== MIME[file.format] || !bytes(file.byte_length) || !digest(file.sha256) || !safeName(file.file_name, file.format)) throw Error('The file metadata is invalid. Exports remain blocked.');
    const { artifact_id, part_id, format, file_name, mime_type, byte_length, sha256 } = file; return { artifact_id, part_id, format, file_name, mime_type, byte_length, sha256 };
  }));
}
function previews(value, files) {
  if (!Array.isArray(value) || value.length !== 4 || new Set(value.map(item => item?.artifact_id)).size !== 4) throw Error('The preview set is incomplete. Exports remain blocked.');
  return sorted(value.map(item => {
    const file = files.find(file => file.artifact_id === item?.artifact_id);
    if (!object(item) || !file || item.mime_type !== 'image/png' || item.file_name !== `${item.artifact_id}.png` || !bytes(item.byte_length) || !digest(item.sha256) || item.source_artifact_sha256 !== file.sha256) throw Error('A preview does not match its source file. Exports remain blocked.');
    const { artifact_id, file_name, mime_type, byte_length, sha256, source_artifact_sha256 } = item; return { artifact_id, file_name, mime_type, byte_length, sha256, source_artifact_sha256 };
  }));
}
function setPins(pins, value, context) {
  if (!object(pins) || Object.keys(pins).length !== PIN_HASHES.length + 5 || !PIN_HASHES.every(key => digest(pins[key]))
    || pins.selection_id !== 'supplied-ka-form-t-pilot' || pins.selection_version !== '1.0.0' || pins.compiler_version !== 'form-t-reviewed-source-compiler-1.0.0'
    || pins.source_review_id !== context.reviewId || pins.source_review_digest !== context.reviewDigest || pins.review_digest !== context.reviewDigest
    || pins.explicit_period !== PERIOD || pins.typed_fact_envelope_digest !== envelope.value
    || pins.adapter_manifest_sha256 !== value.adapter_manifest_sha256 || pins.renderer_version_manifest_digest !== value.worker_pins_sha256) throw Error('Source, envelope or pipeline pins do not match this review. Exports remain blocked.');
  return Object.fromEntries(Object.entries(pins).sort(([a], [b]) => a.localeCompare(b)));
}
function validatedReady(result, context) {
  const value = result.manifest, review = result.review;
  if (!object(value) || value.schema_version !== SCHEMA || value.synthetic !== true || value.profile_id !== PROFILE || value.period !== PERIOD || value.employee_count !== 1
    || value.legal_qualified !== false || value.production_qualified !== false || value.signature_generated !== false || !strings(value.limitations)
    || !['compiler_manifest_sha256', 'adapter_manifest_sha256', 'native_baseline_manifest_sha256', 'worker_pins_sha256', 'artifact_set_sha256', 'preview_set_sha256'].every(key => digest(value[key]))) throw Error('The source output manifest is incomplete or unsupported. Exports remain blocked.');
  const files = artifacts(value.artifacts), images = previews(value.previews, files), pins = setPins(value.set_pins, value, context);
  if (!object(review) || !['pending', 'accepted', 'invalidated'].includes(review.state) || !count(review.revision) || review.revision < 1
    || !digest(review.snapshot_sha256) || review.acknowledgment_version !== ACK_VERSION || !text(review.acknowledgment_text, 4000)
    || !Array.isArray(review.ledger) || review.ledger.length < 1 || review.ledger.length > 100 || !review.ledger.every(object)) throw Error('The source-bound review metadata is incomplete. Exports remain blocked.');
  const manifest = { schema_version: value.schema_version, profile_id: value.profile_id, period: value.period, employee_count: value.employee_count,
    compiler_manifest_sha256: value.compiler_manifest_sha256, adapter_manifest_sha256: value.adapter_manifest_sha256, native_baseline_manifest_sha256: value.native_baseline_manifest_sha256, worker_pins_sha256: value.worker_pins_sha256,
    artifact_set_sha256: value.artifact_set_sha256, preview_set_sha256: value.preview_set_sha256, set_pins: pins, artifacts: files, previews: images, limitations: [...value.limitations] };
  return { manifest, review: { state: review.state, revision: review.revision, snapshot_sha256: review.snapshot_sha256, acknowledgment_version: review.acknowledgment_version, acknowledgment_text: review.acknowledgment_text, receipt: review.receipt } };
}
function binding(value = ready.value, revision = value?.review.revision) {
  return value ? canonical([sourceKey.value, jobId.value, envelope.value, value.manifest, revision, value.review.snapshot_sha256, value.review.acknowledgment_version, value.review.acknowledgment_text]) : '';
}
async function validateReceipt(value, context) {
  const receipt = value.review.receipt, attempt = acceptanceAttempt, manifest = value.manifest;
  if (!attempt || !object(receipt) || !uuid(receipt.receipt_id) || !digest(receipt.receipt_sha256) || !text(receipt.accepted_at, 100) || !Number.isFinite(Date.parse(receipt.accepted_at))
    || receipt.period !== PERIOD || receipt.job_id !== jobId.value || receipt.artifact_set_sha256 !== manifest.artifact_set_sha256 || receipt.preview_set_sha256 !== manifest.preview_set_sha256
    || receipt.review_snapshot_sha256 !== value.review.snapshot_sha256 || receipt.acknowledgment_version !== value.review.acknowledgment_version
    || receipt.request_id !== attempt.requestId || receipt.reviewed_revision !== attempt.revision || value.review.revision !== attempt.revision + 1
    || receipt.identity_qualified !== false || receipt.legal_qualified !== false || !digest(receipt.client_partition_sha256)
    || !Array.isArray(receipt.reviewed_artifact_ids) || canonical([...receipt.reviewed_artifact_ids].sort()) !== canonical(IDS)
    || canonical(artifacts(receipt.artifacts)) !== canonical(manifest.artifacts) || canonical(previews(receipt.previews, manifest.artifacts)) !== canonical(manifest.previews)
    || canonical(setPins(receipt.set_pins, manifest, context)) !== canonical(manifest.set_pins)
    || binding(value, attempt.revision) !== attempt.binding) throw Error('The acceptance receipt does not match the explicitly reviewed source set. Exports remain blocked.');
  if (receipt.client_partition_sha256 !== await sha256(new TextEncoder().encode(context.client))) throw Error('The receipt does not match this development client. Exports remain blocked.');
}
async function applyJob(result, context, expectedId = '') {
  if (!uuid(result.job_id) || (expectedId && result.job_id !== expectedId) || result.synthetic !== true || result.period !== PERIOD || !text(result.label, 1000)
    || result.source_review_id !== context.reviewId || result.source_review_digest !== context.reviewDigest || !digest(result.source_envelope_sha256)
    || (envelope.value && result.source_envelope_sha256 !== envelope.value) || !['running', 'ready', 'failed'].includes(result.status)) throw Error('The job does not match this reviewed source and envelope. Exports remain blocked.');
  jobId.value = result.job_id; envelope.value = result.source_envelope_sha256;
  if (result.status === 'failed') { clearReady(); clearTimer(); stage.value = 'failed'; error.value = 'Source-bound generation failed. No output is available. You can deliberately try a new job.'; return; }
  if (result.status === 'running') { clearReady(); stage.value = 'running'; schedule(context, result.job_id); return; }
  if (result.review?.state === 'invalidated') { invalidate(); return; }
  const next = validatedReady(result, context), previous = binding();
  if (next.review.state === 'accepted') await validateReceipt(next, context);
  if (!current(context)) return;
  if (previous && previous !== binding(next) && next.review.state !== 'accepted') {
    clearPreviews(); acceptanceAttempt = null; acceptanceRetry.value = false; notice.value = 'The review snapshot changed. View and review all four files and the declaration again.';
  }
  ready.value = next; stage.value = 'ready'; clearTimer(); if (next.review.state === 'accepted') acceptanceRetry.value = false;
}
function schedule(context, id) { clearTimer(); if (!current(context)) return; timer = setTimeout(() => { timer = null; checkStatus(context, id); }, 1000); }
async function generate(retry = false) {
  if (retry ? stage.value !== 'submit-error' || !submission || busy.value || sourceStale.value : !canGenerate.value) return;
  const context = ctx(); cancelRequests(); clearReady(); acceptanceAttempt = null; acceptanceRetry.value = false; jobId.value = ''; envelope.value = ''; stage.value = 'submitting'; busy.value = 'submit'; error.value = '';
  try {
    if (!retry) submission = canonical({ source_review_id: context.reviewId, expected_review_digest: context.reviewDigest, request_id: freshId() });
    const result = await post('/jobs', context, submission, 202); if (!current(context)) return; await applyJob(result, context);
  } catch (failure) {
    if (!current(context)) return;
    if (staleCodes.has(failure.code) || failure.code === 'REQUEST_ID_SOURCE_CONFLICT') invalidate(failureText(failure));
    else { stage.value = jobId.value ? 'status-error' : submission && (!failure.status || failure.status >= 500) ? 'submit-error' : 'failed'; error.value = failureText(failure); }
  } finally { if (current(context)) busy.value = ''; }
}
async function checkStatus(context = ctx(), id = jobId.value) {
  if (!current(context) || !id || busy.value || sourceStale.value) return;
  clearTimer(); busy.value = 'status'; error.value = ''; clearPreviews();
  try { const result = await request(`/jobs/${encodeURIComponent(id)}`, context, {}, 200); if (!current(context) || id !== jobId.value) return; await applyJob(result, context, id); }
  catch (failure) { if (current(context)) { if (staleCodes.has(failure.code)) invalidate(); else { stage.value = failure.status === 404 ? 'failed' : 'status-error'; error.value = failureText(failure); } } }
  finally { if (current(context)) busy.value = ''; }
}
function stopChecking() {
  epoch++; cancelRequests(); clearPreviews(); busy.value = ''; capabilityBusy.value = false;
  stage.value = jobId.value ? 'status-error' : submission ? 'submit-error' : 'idle';
  error.value = 'Checks stopped locally. A server operation may still finish. Resume or retry verifies the same request; it does not silently start another job.';
}
async function viewPreview(file) {
  if (!visible.value || busy.value || acceptanceRetry.value || ['fetching', 'decoding'].includes(previewStates.value[file.artifact_id]?.status)) return;
  const context = ctx(), id = jobId.value, bound = binding(), expected = ready.value.manifest.previews.find(item => item.artifact_id === file.artifact_id);
  const prior = previewStates.value[file.artifact_id]; if (prior?.url) URL.revokeObjectURL(prior.url);
  marked.value = marked.value.filter(item => item !== file.artifact_id); declaration.value = false;
  const state = { id: file.artifact_id, key: ++previewSequence, status: 'fetching', url: '' };
  const stillCurrent = () => current(context) && jobId.value === id && binding() === bound && previewStates.value[file.artifact_id]?.key === state.key && stage.value === 'ready';
  state.onLoad = () => { if (stillCurrent()) previewStates.value[file.artifact_id].status = 'viewed'; };
  state.onError = () => { if (stillCurrent()) previewFailure(Error('The image could not be displayed. Recheck the current set, then view all four previews again.'), context); };
  previewStates.value[file.artifact_id] = state;
  try {
    const buffer = await fetchResponse(`/jobs/${encodeURIComponent(id)}/previews/${file.artifact_id}`, context, {}, async response => {
      if (response.headers.get('content-type')?.split(';')[0] !== 'image/png') throw Error('The preview did not return a PNG image.');
      return response.arrayBuffer();
    });
    if (!stillCurrent()) return;
    const prefix = [...new Uint8Array(buffer).slice(0, 8)].join(',');
    if (buffer.byteLength !== expected.byte_length || prefix !== '137,80,78,71,13,10,26,10' || await sha256(buffer) !== expected.sha256) throw Error('The preview bytes do not match the reviewed artifact pin.');
    if (!stillCurrent()) return;
    previewStates.value[file.artifact_id].url = URL.createObjectURL(new Blob([buffer], { type: 'image/png' }));
    previewStates.value[file.artifact_id].status = 'decoding';
  } catch (failure) { if (stillCurrent()) previewFailure(failure, context); }
}
function previewFailure(failure, context) {
  if (!current(context)) return;
  clearPreviews(); if (staleCodes.has(failure.code)) invalidate(); else { stage.value = 'status-error'; error.value = `${failureText(failure)} Review marks and exports are cleared. Recheck this job before reviewing its previews again.`; }
}
function mark(file, event) {
  if (!visible.value || ready.value.review.state !== 'pending' || acceptanceRetry.value || previewStates.value[file.artifact_id]?.status !== 'viewed') { event.target.checked = false; return; }
  marked.value = event.target.checked ? [...new Set([...marked.value, file.artifact_id])] : marked.value.filter(id => id !== file.artifact_id);
}
async function accept(retry = false) {
  if (retry ? !visible.value || !acceptanceRetry.value || !acceptanceAttempt || busy.value : !canAccept.value) return;
  const context = ctx(), id = jobId.value; busy.value = 'accept'; error.value = '';
  try {
    if (!retry) {
      const requestId = freshId(); const body = { request_id: requestId, artifact_set_sha256: ready.value.manifest.artifact_set_sha256, review_snapshot_sha256: ready.value.review.snapshot_sha256, acknowledgment_version: ready.value.review.acknowledgment_version, reviewed_artifact_ids: [...IDS], declaration: true };
      acceptanceAttempt = { requestId, revision: ready.value.review.revision, binding: binding(), body: canonical(body), jobId: id };
    }
    const attempt = acceptanceAttempt;
    if (attempt.jobId !== id || attempt.binding !== binding()) { invalidate(); return; }
    const result = await post(`/jobs/${encodeURIComponent(id)}/review-acceptance`, context, attempt.body, 200);
    if (!current(context) || acceptanceAttempt !== attempt) return;
    if (result.status !== 'ready' || result.review?.state !== 'accepted') { invalidate(); return; }
    await applyJob(result, context, id);
  } catch (failure) { if (current(context)) { if (staleCodes.has(failure.code)) invalidate(); else { acceptanceRetry.value = !!acceptanceAttempt; error.value = `${failureText(failure)} Acceptance is unconfirmed. Retry uses the identical request and reviewed snapshot; exports remain blocked.`; } } }
  finally { if (current(context)) busy.value = ''; }
}
watch(() => [props.clientId, sourceKey.value], () => { reset(); if (validClient.value && validSource.value) loadCapabilities(); else capability.value = 'invalid-source'; }, { immediate: true, flush: 'sync' });
onBeforeUnmount(() => { disposed = true; epoch++; cancelRequests(); clearPreviews(); });
</script>

<template>
<section class="form-t-source-output" aria-label="Source-bound synthetic Form T output review" :aria-busy="!!busy || pending">
  <div class="form-t-heading"><div><p class="form-t-eyebrow">Reviewed uploaded synthetic sources</p><h2>Form T · September 2026 output review</h2></div><span class="form-t-badge">UNSIGNED SYNTHETIC ONLY</span></div>
  <p>One synthetic employee · September 2026. This uses the current explicitly reviewed payroll and attendance sources. No production identity, legal qualification, statutory release or signature is established.</p>
  <p class="form-t-print-warning">Original print scales: Part I 26%; Part II 34%. The supplied layout has small text. Use each full-size image to inspect it.</p>
  <p v-if="capability === 'loading'" role="status">Checking source-output availability…</p>
  <p v-if="capability === 'disabled'" role="status">Source-bound output is disabled in this environment.</p>
  <p v-if="capability === 'invalid-source'" role="status">A current complete synthetic review and valid development client are required.</p>
  <p v-if="capabilityError" role="alert" class="form-t-error">{{ capabilityError }}</p>
  <div class="form-t-actions">
    <button class="form-t-primary" :disabled="!canGenerate" @click="generate()">{{ pending ? 'Generating source-bound files…' : 'Generate source-bound synthetic preview' }}</button>
    <button v-if="['error', 'disabled'].includes(capability)" :disabled="capabilityBusy || !!busy" @click="loadCapabilities">Check availability again</button>
    <button v-if="stage === 'submit-error'" :disabled="!!busy" @click="generate(true)">Retry same submission</button>
    <button v-if="stage === 'status-error' || stage === 'ready'" :disabled="!!busy" @click="checkStatus()">{{ busy === 'status' ? 'Checking this job…' : 'Recheck this job' }}</button>
    <button v-if="pending || busy || previewPending" @click="stopChecking">Stop checking</button>
  </div>
  <p v-if="stage === 'submit-error'">The submission outcome is unknown. Retry reuses the exact request identity and source review.</p>
  <p v-if="busy === 'accept'" role="status">Recording your explicit acceptance of this exact four-file source set…</p>
  <p v-if="stage === 'running'" role="status">Generating and validating four source-bound files. Readiness does not mean acceptance.</p>
  <p v-if="error" role="alert" class="form-t-error">{{ error }}</p>
  <template v-if="visible">
    <p role="status">Four unsigned synthetic files are ready: Parts I and II, each as XLSX and PDF. View each artifact's own image preview before marking it reviewed.</p>
    <p v-if="notice" role="status">{{ notice }}</p>
    <div class="form-t-provenance"><h3>Current source and file-set provenance</h3><p>Source review {{ sourceReview.review_id }} · batch {{ sourceReview.batch_id }} · profile {{ sourceReview.profile_id }}</p><p>Source review SHA-256: {{ sourceReview.review_digest }}</p><p>Source envelope SHA-256: {{ envelope }}</p><p>Job {{ jobId }} · review revision {{ ready.review.revision }}</p><dl><template v-for="(value, key) in ready.manifest.set_pins" :key="key"><dt>{{ key }}</dt><dd>{{ value }}</dd></template></dl><p>File-set SHA-256: {{ ready.manifest.artifact_set_sha256 }}</p><p>Preview-set SHA-256: {{ ready.manifest.preview_set_sha256 }}</p><p>Review snapshot: {{ ready.review.snapshot_sha256 }}</p></div>
    <div class="form-t-parts"><article v-for="file in ready.manifest.artifacts" :key="file.artifact_id" class="form-t-part" :data-artifact="file.artifact_id"><h3>{{ label(file) }}</h3><p>{{ file.file_name }} · {{ file.byte_length }} bytes</p><p class="form-t-hash">File SHA-256: {{ file.sha256 }}</p><button :disabled="!!busy || acceptanceRetry || ['fetching', 'decoding'].includes(previewStates[file.artifact_id]?.status)" @click="viewPreview(file)">View {{ label(file) }} preview</button><p v-if="['fetching', 'decoding'].includes(previewStates[file.artifact_id]?.status)" role="status">Loading and verifying this preview…</p><img v-if="previewStates[file.artifact_id]?.url" :key="previewStates[file.artifact_id].key" :src="previewStates[file.artifact_id].url" :alt="`Unsigned synthetic ${label(file)} preview`" @load="previewStates[file.artifact_id].onLoad" @error="previewStates[file.artifact_id].onError"><a v-if="previewStates[file.artifact_id]?.status === 'viewed'" :href="previewLink(file)" target="_blank" rel="noopener noreferrer">Open {{ label(file) }} full-size preview</a><p class="form-t-hash">Preview SHA-256: {{ ready.manifest.previews.find(item => item.artifact_id === file.artifact_id).sha256 }}</p><label v-if="!accepted" class="form-t-check"><input type="checkbox" :data-review-artifact="file.artifact_id" :checked="marked.includes(file.artifact_id)" :disabled="!!busy || acceptanceRetry || ready.review.state !== 'pending' || previewStates[file.artifact_id]?.status !== 'viewed'" @change="mark(file, $event)">I reviewed {{ label(file) }} and its preview.</label></article></div>
    <div v-if="!accepted" class="form-t-acceptance"><p>{{ marked.length }} of 4 files marked reviewed.</p><p>Acknowledgment version: {{ ready.review.acknowledgment_version }}</p><label class="form-t-check"><input v-model="declaration" data-review-declaration type="checkbox" :disabled="!!busy || acceptanceRetry || !allViewed">{{ ready.review.acknowledgment_text }}</label><div class="form-t-actions"><button class="form-t-primary" :disabled="!canAccept" @click="accept()">Accept reviewed source set</button><button v-if="acceptanceRetry" :disabled="!!busy" @click="accept(true)">Retry same acceptance</button></div></div>
    <div v-if="accepted" class="form-t-accepted"><p role="status">This exact source-bound set is accepted for development-only export. It remains unsigned and unqualified for legal or statutory use.</p><p>Receipt {{ ready.review.receipt.receipt_id }} · {{ ready.review.receipt.accepted_at }}</p><p class="form-t-hash">Receipt SHA-256: {{ ready.review.receipt.receipt_sha256 }}</p><div class="form-t-downloads"><a v-for="file in ready.manifest.artifacts" :key="file.artifact_id" :href="downloadLink(file)" :download="file.file_name">Download {{ label(file) }}</a></div></div>
  </template>
</section>
</template>

<style scoped>

.form-t-source-output{margin:24px 0;padding:24px;border:1px solid #ccd9e4;border-radius:14px;background:#f8fbff;color:#253348;line-height:1.5}
.form-t-heading{display:flex;align-items:flex-start;justify-content:space-between;gap:16px}.form-t-heading h2{margin:0;font-size:22px;line-height:1.3}.form-t-eyebrow{margin:0 0 4px;color:#50647c;font-size:11px;font-weight:700;letter-spacing:.08em;text-transform:uppercase}
.form-t-badge{flex-shrink:0;border-radius:5px;padding:5px 8px;background:#e7edf5;color:#344962;font-size:10px;font-weight:800}.form-t-scope{font-weight:700}.form-t-print-warning{border-left:3px solid #ba8528;padding:8px 12px;background:#fff5df;font-size:13px}
.form-t-actions,.form-t-downloads{display:flex;flex-wrap:wrap;gap:10px}.form-t-actions button,.form-t-downloads a{padding:10px 14px;border:1px solid #bac9d9;border-radius:7px;font:inherit;font-size:13px;font-weight:600;cursor:pointer}.form-t-primary{background:#243e5d;color:white}.form-t-secondary,.form-t-downloads a{background:white;color:#243e5d}.form-t-actions button:disabled{opacity:.55;cursor:default}.form-t-actions button:focus-visible,a:focus-visible,input:focus-visible{outline:3px solid #2367b7;outline-offset:3px}
.form-t-error{padding:10px 12px;background:#fff0ee;border:1px solid #e6bbb6;border-radius:6px;color:#922c21}.form-t-parts{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px;margin:16px 0}.form-t-part{min-width:0;padding:16px;background:white;border:1px solid #d3deea;border-radius:9px}.form-t-part h3{font-size:17px;margin:0}.form-t-part p{font-size:12px;color:#50647c}.form-t-downloads a{text-decoration:underline}.form-t-hash,.form-t-file-name,.form-t-provenance,.form-t-accepted{overflow-wrap:anywhere}.form-t-hash{font-size:12px}.form-t-provenance{font-size:12px;padding:12px 16px;background:#edf3fa;border-radius:7px}.form-t-provenance h3{font-size:16px;margin:0}.form-t-provenance dt{font-weight:700}.form-t-provenance dd{margin:0 0 8px}.form-t-preview{display:block;color:#243e5d;font-size:13px}.form-t-part img{display:block;width:100%;height:240px;object-fit:contain;background:#f4f6f8;border:1px solid #d3deea;border-radius:4px}.form-t-preview span{display:block;margin:6px 0 12px}.form-t-check{display:flex;align-items:flex-start;gap:8px;font-size:13px;cursor:pointer}.form-t-check input{flex-shrink:0;margin:4px 0 0;width:16px;height:16px}.form-t-acceptance,.form-t-accepted{padding:16px;background:white;border:1px solid #d3deea;border-radius:9px}.form-t-acceptance>p{font-size:13px}
@media(max-width:640px){.form-t-source-output{padding:16px}.form-t-heading{flex-direction:column;gap:10px}.form-t-parts{grid-template-columns:1fr}.form-t-actions button{width:100%}.form-t-part img{height:200px}}
</style>

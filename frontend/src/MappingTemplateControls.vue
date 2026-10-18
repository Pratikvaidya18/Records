<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';

const props = defineProps({
  batch: { type: Object, required: true }, table: { type: Object, required: true },
  busy: Boolean, blocked: Boolean, schemaEditing: Boolean, draftIssue: { type: String, default: '' },
});
const emit = defineEmits(['apply', 'plan', 'clear', 'schema-edit', 'schema-saved', 'source-conflict', 'busy', 'issue']);
const clone = value => JSON.parse(JSON.stringify(value));
const templates = ref([]), loaded = ref(false), working = ref(false), error = ref(''), notice = ref('');
const selectedId = ref(props.table.template_reference?.id || props.table.template_action?.template_id || '');
const comparison = ref(null), versions = ref([]), restoreVersion = ref(''), stale = ref(false);
const mode = ref(props.table.template_action?.mode || 'none');
const displayName = ref(props.table.template_action?.display_name || '');
const changedFormatReviewed = ref(false);
let disposed = false;
onBeforeUnmount(() => { disposed = true; emit('busy', false); });
const disabled = computed(() => props.busy || props.blocked || working.value);
const fingerprint = computed(() => props.table.source_selection_fingerprint || props.table.fingerprint || '');
const query = () => `client_id=${encodeURIComponent(props.batch.client_id)}`;
const root = () => `/api/mapping-templates${selectedId.value ? '/' + encodeURIComponent(selectedId.value) : ''}`;
const validComparison = computed(() => comparison.value && comparison.value.id === selectedId.value && comparison.value.source_selection_fingerprint === fingerprint.value && comparison.value.review_required === true);
const actionIssue = computed(() => {
  if (stale.value) return 'This template changed or its save was rejected. Your draft is kept. Refresh and compare before choosing another save action.';
  if (mode.value === 'none') return '';
  if (!displayName.value.trim()) return 'Enter a template display name.';
  if (mode.value === 'update_existing') {
    if (!validComparison.value) return 'Choose a named template and compare it with this source before updating.';
    if (!comparison.value.compatible && !changedFormatReviewed.value) return 'Review the changed format and explicitly confirm a new format version.';
  }
  return '';
});
watch(actionIssue, value => emit('issue', value), { immediate: true });
const selectedHead = computed(() => templates.value.find(item => item.id === selectedId.value));
const schemaCanSave = computed(() => props.table.template_only && props.schemaEditing && ['save_as_new', 'update_existing'].includes(mode.value) && !props.draftIssue && !actionIssue.value && fingerprint.value);
function action() {
  if (mode.value === 'none') return { mode: 'none' };
  if (mode.value === 'save_as_new') return { mode: 'save_as_new', display_name: displayName.value.trim() };
  return { mode: 'update_existing', display_name: displayName.value.trim(), template_id: selectedId.value, ...(validComparison.value ? { expected_template_version: comparison.value.version } : {}), ...(changedFormatReviewed.value ? { review_changed_format: true } : {}) };
}
function plan() { if (!disabled.value) emit('plan', action()); }
async function request(url, options) {
  const result = await fetch(url, options); const body = await result.json();
  if (!result.ok) { const failure = Error(body.error || 'The named template could not be loaded.'); failure.status = result.status; failure.code = body.code; throw failure; }
  return body;
}
async function perform(fn) {
  if (disabled.value) return;
  working.value = true; error.value = ''; notice.value = ''; emit('busy', true);
  try { await fn(); } catch (failure) { if (!disposed) { error.value = failure.message; if (failure.status === 409) stale.value = true; } }
  finally { working.value = false; if (!disposed) emit('busy', false); }
}
async function browse() {
  await perform(async () => {
    const result = await request(`/api/mapping-templates?${query()}`);
    if (disposed) return;
    templates.value = Array.isArray(result.templates) ? result.templates : []; loaded.value = true;
  });
}
function choose() {
  comparison.value = null; versions.value = []; restoreVersion.value = ''; changedFormatReviewed.value = false;
  error.value = ''; notice.value = ''; stale.value = false;
  if (mode.value === 'update_existing') displayName.value = selectedHead.value?.display_name || '';
  plan();
}
async function compare() {
  if (!selectedId.value) return;
  await perform(async () => {
    const result = await request(`${root()}/review?${query()}&batch_id=${encodeURIComponent(props.batch.id)}&table_id=${encodeURIComponent(props.table.id)}`);
    if (disposed) return;
    if (result.id !== selectedId.value || result.source_selection_fingerprint !== fingerprint.value || (result.batch_id && result.batch_id !== props.batch.id) || (result.table_id && result.table_id !== props.table.id) || (result.batch_revision != null && result.batch_revision !== props.batch.revision)) throw Error('This comparison does not match the current template and source. Refresh the source before proceeding.');
    comparison.value = result; changedFormatReviewed.value = false; stale.value = false;
    if (mode.value === 'update_existing' && !displayName.value) displayName.value = result.display_name;
    emit('plan', action());
  });
}
function apply() {
  if (disabled.value || stale.value || !validComparison.value || !comparison.value.compatible) return;
  const mappings = comparison.value.mappings || {}, keys = Object.keys(mappings);
  if (keys.length !== props.table.headers.length || keys.some(key => !props.table.headers.includes(key))) { error.value = 'The template does not cover exactly this source schema. Review it manually.'; return; }
  mode.value = 'none';
  emit('apply', { mappings: clone(mappings), grain: comparison.value.grain || '', collapse_repeated_payroll: !!comparison.value.collapse_repeated_payroll, reference: { id: comparison.value.id, version: comparison.value.version } });
  emit('plan', { mode: 'none' });
  notice.value = 'Template copied into this run’s draft. Review the fields below; the template and run are not saved by this action.';
}
function changeMode() {
  if (mode.value === 'update_existing' && !displayName.value) displayName.value = comparison.value?.display_name || selectedHead.value?.display_name || '';
  if (mode.value !== 'update_existing') changedFormatReviewed.value = false;
  plan();
}
function reviewChangedFormat() {
  if (changedFormatReviewed.value) emit('clear');
  plan();
}
async function history() {
  if (!selectedId.value) return;
  await perform(async () => {
    const result = await request(`${root()}?${query()}`);
    if (disposed) return;
    if (result.template_id !== selectedId.value || !Array.isArray(result.versions)) throw Error('Template history did not match the selected identity.');
    versions.value = result.versions; stale.value = false;
    // Refreshing history never accepts a newer mapping or version for a run update.
    comparison.value = null; changedFormatReviewed.value = false; emit('plan', action());
  });
}
async function restore() {
  if (!selectedId.value || !restoreVersion.value || !versions.value.length || stale.value) return;
  await perform(async () => {
    const result = await request(`${root()}/restore?${query()}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ expected_template_version: versions.value.at(-1).version, source_version: Number(restoreVersion.value) }) });
    if (disposed) return;
    const restored = result.template || result;
    if (restored.id !== selectedId.value || !Number.isInteger(restored.version)) throw Error('The restore result could not be verified. Refresh history before another action.');
    versions.value = [...versions.value, restored]; templates.value = [...templates.value.filter(item => item.id !== restored.id), restored]; restoreVersion.value = ''; comparison.value = null;
    stale.value = !!props.table.template_reference || mode.value === 'update_existing';
    notice.value = `Restored as version ${restored.version}. Earlier versions and your current run draft are unchanged. Compare again before using this version.`;
  });
}
async function saveSchema() {
  if (!schemaCanSave.value) return;
  await perform(async () => {
    const result = await request(`/api/mapping-templates/from-source?${query()}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ batch_id: props.batch.id, table_id: props.table.id, expected_revision: props.batch.revision, source_selection_fingerprint: fingerprint.value, mappings: clone(props.table.mappings), grain: props.table.grain || '', collapse_repeated_payroll: !!props.table.collapse_repeated_payroll, review_confirmed: true, template_action: action() }) }).catch(failure => { if (!disposed && failure.status === 409) emit('source-conflict', { error: failure.message, code: failure.code }); throw failure; });
    if (disposed) return;
    if (!result.template?.id || result.processing_approved !== false || result.batch_revision !== props.batch.revision) throw Error('The schema-save result could not be verified. Refresh before another action.');
    const saved = result.template; templates.value = [...templates.value.filter(item => item.id !== saved.id), saved]; loaded.value = true; selectedId.value = saved.id; comparison.value = null; versions.value = []; mode.value = 'none'; stale.value = false;
    emit('plan', { mode: 'none' }); emit('schema-saved', { id: saved.id, version: saved.version }); emit('schema-edit', false);
    notice.value = `Saved ${saved.display_name} as version ${saved.version} (${saved.id}). This is a schema template only; no processing mapping or data run was approved.`;
  });
}
</script>

<template>
<section class="named-template-controls" aria-label="Named mapping templates">
  <h3>Named mapping templates</h3>
  <p>Optional, reviewed rules for this development client. Names are labels; template IDs distinguish identical names. Client IDs here are not production authentication.</p>
  <p v-if="table.template_origin">This run started from named template {{table.template_origin.id}} · v{{table.template_origin.version}}.</p>
  <p v-if="table.saved_template">Named template saved: {{table.saved_template.id}} · v{{table.saved_template.version}}.</p>
  <div v-if="error" class="template-error" role="alert">{{error}} Your current draft choices are preserved.</div>
  <p v-if="notice" class="template-notice" role="status">{{notice}}</p>
  <button class="text-button" :disabled="disabled" @click="browse">{{loaded?'Refresh named templates':'Browse named templates'}}</button>
  <p v-if="loaded&&!templates.length">No named templates are available for this client. You can save your reviewed mapping as a new template.</p>
  <label v-if="templates.length">Choose a named template
    <select v-model="selectedId" :disabled="disabled" aria-label="Choose a named template" @change="choose">
      <option value="">Choose explicitly</option>
      <option v-for="item in templates" :key="item.id" :value="item.id">{{item.display_name}} · v{{item.version}} · {{item.id}}</option>
    </select>
  </label>
  <div v-if="selectedId" class="template-actions">
    <button class="text-button" :disabled="disabled" @click="compare">Compare template with this source</button>
    <button class="text-button" :disabled="disabled" @click="history">{{versions.length?'Refresh template history':'View template history'}}</button>
  </div>
  <div v-if="comparison" class="template-comparison" aria-label="Template format comparison">
    <strong>{{comparison.display_name}} · {{comparison.id}} · v{{comparison.version}}</strong>
    <p>{{comparison.compatible?'Compatible source structure; review is still required.':'Changed or ambiguous source format. Reuse is blocked; review fresh mappings.'}}</p>
    <ul><li v-for="reason in comparison.reasons" :key="reason">{{reason}}</li></ul>
    <p v-if="comparison.added_headers?.length">New source headers: {{comparison.added_headers.join(' · ')}}</p>
    <p v-if="comparison.missing_headers?.length">Missing source headers: {{comparison.missing_headers.join(' · ')}}</p>
    <p>Numeric policy: {{comparison.numeric_policy}} · {{comparison.grain||'Row frequency not declared'}}</p>
    <p v-if="comparison.compatible">Applying replaces the current draft choices with this version. It does not save or approve a run.</p>
    <button class="text-button" :disabled="disabled||stale||!validComparison||!comparison.compatible||(table.template_only&&!schemaEditing)" @click="apply">Use without changing template</button>
  </div>
  <p v-if="table.template_reference">Draft started from {{table.template_reference.id}} · v{{table.template_reference.version}}. Local edits do not change the saved template.<button class="text-button" :disabled="disabled" @click="emit('clear')">Clear named template reference</button></p>
  <button v-if="table.template_only&&!schemaEditing" class="text-button" :disabled="disabled" @click="emit('schema-edit',true)">Prepare a reusable schema template</button>
  <p v-if="table.template_only&&schemaEditing">Schema-template review is optional. Review only the mappings you want to reuse and explicitly retain other columns unmapped. No row frequency is inferred. This does not turn the reference library into a required client form.</p>
  <label>When saving this reviewed mapping
    <select v-model="mode" :disabled="disabled" aria-label="Named template save choice" @change="changeMode">
      <option value="none">Do not change named templates</option>
      <option value="save_as_new">Save as a new named template</option>
      <option value="update_existing">Update the selected named template</option>
    </select>
  </label>
  <label v-if="mode!=='none'">Template display name<input v-model="displayName" :disabled="disabled" maxlength="120" aria-label="Template display name" @input="plan"></label>
  <label v-if="mode==='update_existing'&&comparison&&!comparison.compatible" class="check template-format-check"><input v-model="changedFormatReviewed" type="checkbox" :disabled="disabled" aria-label="Confirm changed template format" @change="reviewChangedFormat"><span>I reviewed the format differences and want to save these manually reviewed mappings as a new version of {{selectedId}}.</span></label>
  <p v-if="mode==='update_existing'&&validComparison">The update expects v{{comparison.version}} and appends v{{comparison.version+1}}. A concurrent update blocks this save.</p>
  <p v-if="actionIssue" class="template-error" role="status">{{actionIssue}}</p>
  <p v-if="!table.template_only&&mode!=='none'">This choice is committed only with “Save mapping and run checks” below. Legacy automatic-profile saving is disabled for a named-template action.</p>
  <template v-if="table.template_only&&schemaEditing">
    <p v-if="draftIssue" class="template-error">{{draftIssue}}</p>
    <button class="text-button" :disabled="disabled||!schemaCanSave" @click="saveSchema">Save reviewed schema template only</button>
  </template>
  <details v-if="versions.length" class="template-history" open>
    <summary>History · {{selectedId}} · {{versions.length}} immutable versions</summary>
    <ol><li v-for="version in versions" :key="version.version"><strong>v{{version.version}} · {{version.display_name}}</strong><span> · {{version.created_at}}</span><span v-if="version.restored_from_version"> · restored from v{{version.restored_from_version}}</span><details><summary>Reviewed rules</summary><p>{{version.grain||'Row frequency not declared'}} · {{version.numeric_policy}} · {{version.schema_only?'Schema only':'Populated source'}}</p><ul><li v-for="binding in version.bindings" :key="binding.label">{{binding.label}} → {{binding.target||'Unmapped; source retained'}}</li></ul></details></li></ol>
    <label>Earlier version to restore<select v-model="restoreVersion" :disabled="disabled" aria-label="Earlier template version"><option value="">Choose a version</option><option v-for="version in versions.slice(0,-1)" :key="version.version" :value="version.version">Version {{version.version}} · {{version.display_name}}</option></select></label>
    <p>Restore creates a new current version. Historical versions and this run’s draft stay unchanged.</p>
    <button class="text-button" :disabled="disabled||stale||!restoreVersion" @click="restore">Restore version {{restoreVersion||'…'}} as a new version</button>
  </details>
</section>
</template>

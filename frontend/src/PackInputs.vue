<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';

const props = defineProps({ clientId: { type: String, required: true }, period: { type: String, required: true }, batch: { type: Object, default: null }, busy: Boolean });
const emit = defineEmits(['updated']);
const expanded = ref(false), catalog = ref(null), selected = ref([]), result = ref(null), working = ref(''), error = ref(''), stale = ref(false), notice = ref('');
const drafts = ref({}), acceptedBatch = ref(null), gapPage = ref(0);
const gapPageSize = 50;
const visibleGaps = computed(() => (plan.value?.gaps || []).slice(gapPage.value * gapPageSize, (gapPage.value + 1) * gapPageSize));
const recordsByKey = computed(() => { const map = new Map(); for (const record of result.value?.records || []) { const records = map.get(record.record_key) || []; records.push(record); map.set(record.record_key, records); } return map; });
let acceptedContext = '';
let epoch = 0;
const pinsEqual = (left, right) => left?.id === right?.id && left?.version === right?.version;
const selectedPacks = computed(() => (catalog.value?.packs || []).filter(pack => selected.value.includes(pack.pin.id)).map(pack => ({ ...pack.pin })));
const plan = computed(() => result.value?.plan);
// A successful response is authoritative while its parent prop update is queued.
// The matching echo must not invalidate the fresh plan just returned by the API.
const savedBatch = computed(() => acceptedBatch.value || props.batch);
const locked = computed(() => props.busy || !!working.value);
const canBuild = computed(() => !!catalog.value && !!selectedPacks.value.length && !!props.clientId && !!props.period && !locked.value && !stale.value);
const registerLabel = pin => catalog.value?.registers.find(register => pinsEqual(register.pin, pin))?.label || pin?.id || 'Unknown register';
const words = value => String(value || 'unknown').replaceAll('_', ' ');
const targetLabel = target => `${target?.scope?.establishment_id || 'Unresolved establishment'} · ${target?.period?.start || ''} to ${target?.period?.end || ''} (end exclusive)`;
const refsLabel = refs => (refs || []).map(ref => registerLabel(ref.register)).filter((label, index, labels) => labels.indexOf(label) === index).join(', ');
const sourceReferences = key => (recordsByKey.value.get(key)?.[0]?.sources || []).map(source => `${source.file_name} · ${source.sheet_name || 'CSV'} · row ${source.row} · ${source.table_id}`).join('; ');
const batchContext = batch => JSON.stringify([props.clientId, props.period, batch?.id, batch?.revision, batch?.validation_version]);
const contextKey = computed(() => batchContext(props.batch));
function invalidate(message = '') { epoch++; result.value = null; drafts.value = {}; gapPage.value = 0; acceptedBatch.value = null; acceptedContext = ''; working.value = ''; error.value = ''; stale.value = false; notice.value = message; }
watch(contextKey, (next, previous) => {
  if (next === previous) return;
  if (acceptedBatch.value && next === acceptedContext) { acceptedBatch.value = null; acceptedContext = ''; return; }
  invalidate('Run context changed. Build a fresh input list before downloading or entering a response.');
});
watch(() => props.clientId, () => { catalog.value = null; selected.value = []; });
function selectionChanged() { invalidate('Pack selection changed. Build a fresh input list before downloading.'); }
onBeforeUnmount(() => { epoch++; });
const path = suffix => `/api/collection/${suffix}?client_id=${encodeURIComponent(props.clientId)}`;
function requestBody() {
  const body = { catalog: { ...catalog.value.catalog }, selected_packs: selectedPacks.value.map(pin => ({ ...pin })), period: props.period };
  if (savedBatch.value) Object.assign(body, { batch_id: savedBatch.value.id, expected_revision: savedBatch.value.revision, expected_validation_version: savedBatch.value.validation_version ?? 0 });
  return body;
}
const draftKey = gap => JSON.stringify([gap.key.record_key, gap.key.field_id]);
const draft = gap => drafts.value[draftKey(gap)] || { value: '', reviewed: false };
function responseBlocker(gap) {
  const joins = gap.join_context || [];
  if (['employee_id', 'establishment', 'period', 'date'].includes(gap.key.field_id) || joins.some(join => join.field_id === gap.key.field_id) || (plan.value?.template_columns || []).some(column => column.field_id === gap.key.field_id && column.grain_id === gap.key.grain_id && column.roles?.includes('join'))) return 'Join identities cannot be changed here. Correct and review the source instead.';
  if (!['missing', 'unmapped'].includes(gap.state)) return 'This value is invalid, unverified or conflicting. Correct and review the source instead.';
  if (joins.length !== 3 || ['employee_id', 'establishment', 'period'].some(field => !joins.some(join => join.field_id === field)) || joins.some(join => join.state !== 'confirmed' || join.reuse_confirmed !== true)) return 'Joining context is not fully confirmed. Correct and review the source first.';
  const records = recordsByKey.value.get(gap.key.record_key) || [];
  if (records.length !== 1 || records[0].sources?.length !== 1 || !records[0].sources[0].table_id || !Number.isInteger(records[0].sources[0].row) || records[0].sources[0].row < 1) return 'A manual response requires exactly one source row. Resolve source authority first.';
  return '';
}
const eligibleGaps = computed(() => (plan.value?.gaps || []).filter(gap => !responseBlocker(gap)));
const enteredGaps = computed(() => eligibleGaps.value.filter(gap => draft(gap).value.trim() !== ''));
const canApply = computed(() => !!savedBatch.value && !!result.value && !locked.value && !stale.value && enteredGaps.value.length > 0 && enteredGaps.value.length <= 500 && enteredGaps.value.every(gap => draft(gap).reviewed));
function editResponse(gap, value) {
  if (locked.value || stale.value || responseBlocker(gap)) return;
  drafts.value[draftKey(gap)] = { value, reviewed: false };
}
function reviewResponse(gap, reviewed) {
  if (locked.value || stale.value || responseBlocker(gap) || !draft(gap).value.trim()) return;
  drafts.value[draftKey(gap)] = { ...draft(gap), reviewed };
}
const validPlan = (response, body) => response.plan?.test_only === true && !!response.plan.snapshot_id && pinsEqual(response.plan.catalog, body.catalog) && !!response.plan.summary && Array.isArray(response.plan.registers) && Array.isArray(response.plan.template_columns);
async function readError(response) {
  let message = 'The input-planning request failed. Please try again.';
  try { message = (await response.json()).error || message; } catch { /* A non-JSON failure is still an explicit failure. */ }
  const failure = new Error(message); failure.status = response.status; throw failure;
}
async function readJSON(response) { if (!response.ok) return readError(response); try { return await response.json(); } catch { throw new Error('The server response could not be read. No input list is available.'); } }
function fail(failure, keepPlan = false) {
  error.value = failure.message || 'The input-planning service is unavailable.';
  if (failure.status === 409) { stale.value = true; if (!keepPlan) result.value = null; notice.value = ''; }
}
async function loadCatalog() {
  if (locked.value) return;
  expanded.value = true; const token = ++epoch; working.value = 'catalog'; error.value = ''; result.value = null; drafts.value = {}; gapPage.value = 0; notice.value = '';
  try {
    const response = await readJSON(await fetch(path('catalog')));
    if (token !== epoch) return;
    if (response.test_only !== true || !response.catalog?.id || !response.catalog?.version || !Array.isArray(response.packs) || !response.packs.length || !Array.isArray(response.registers) || response.packs.some(pack => !pack.pin?.id || !pack.pin?.version)) throw new Error('The synthetic pack catalog is unavailable or unsupported. No replacement pack was invented.');
    catalog.value = response; selected.value = []; stale.value = false;
    notice.value = 'Choose the current pack versions and build the input list. No plan has been retried.';
  } catch (failure) { if (token === epoch) { catalog.value = null; selected.value = []; fail(failure); } }
  finally { if (token === epoch) working.value = ''; }
}
async function build() {
  if (!canBuild.value) return;
  const body = requestBody(), token = ++epoch; working.value = 'plan'; error.value = ''; notice.value = ''; result.value = null; drafts.value = {}; gapPage.value = 0;
  try {
    const response = await readJSON(await fetch(path('plan'), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }));
    if (token !== epoch) return;
    if (!validPlan(response, body)) throw new Error('The server returned an unsupported input plan. Downloads remain unavailable.');
    result.value = { ...response, request: body };
  } catch (failure) { if (token === epoch) fail(failure); }
  finally { if (token === epoch) working.value = ''; }
}
async function applyResponse() {
  if (!canApply.value) return;
  const request = { ...result.value.request };
  const updates = enteredGaps.value.map(gap => ({ record_key: gap.key.record_key, field_id: gap.key.field_id, value: draft(gap).value }));
  const body = { ...request, expected_snapshot_id: plan.value.snapshot_id, updates }, token = ++epoch;
  working.value = 'response'; error.value = ''; notice.value = '';
  let successStatus = false;
  try {
    const response = await fetch(path('responses'), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
    successStatus = response.ok;
    const updated = await readJSON(response);
    if (token !== epoch) return;
    const next = updated.batch, context = updated.collection?.context;
    if (!next || next.id !== request.batch_id || next.client_id !== props.clientId || next.period !== props.period || !Number.isInteger(next.revision) || next.revision <= request.expected_revision || !Number.isInteger(next.validation_version) || next.validation_version <= request.expected_validation_version || !validPlan(updated.collection || {}, request) || context?.batch_id !== next.id || context?.revision !== next.revision || context?.validation_version !== next.validation_version || !updated.receipt?.id) throw new Error('The response may have been saved, but its refreshed state could not be verified. Reopen the run and rebuild the plan before continuing.');
    acceptedBatch.value = next;
    acceptedContext = batchContext(next);
    result.value = { ...updated.collection, request: { ...request, expected_revision: next.revision, expected_validation_version: next.validation_version } };
    drafts.value = {}; gapPage.value = 0;
    notice.value = `${updated.duplicate ? 'These reviewed values were already applied' : `Applied ${updates.length} reviewed missing ${updates.length === 1 ? 'value' : 'values'}`}. Source revision ${next.revision} · validation ${next.validation_version}. Receipt ${updated.receipt.id}. Review the refreshed checks; no output was generated.`;
    emit('updated', next);
  } catch (failure) {
    if (token === epoch) {
      fail(failure, true);
      if (successStatus) { stale.value = true; error.value = 'The response may have been saved, but its refreshed state could not be verified. Reopen the run and rebuild the plan before continuing.'; }
      else if ([400, 422].includes(failure.status)) notice.value = 'No values were applied. Your entries and review choices are retained so you can correct the response.';
      else if (failure.status !== 409) notice.value = 'The response could not be confirmed. Your entries are retained; review the error before choosing whether to submit again.';
    }
  } finally { if (token === epoch) working.value = ''; }
}
async function download(kind) {
  if (!result.value || locked.value || stale.value || (kind === 'missing' && !props.batch)) return;
  const body = { ...result.value.request, expected_snapshot_id: plan.value.snapshot_id }, token = ++epoch;
  working.value = kind; error.value = ''; notice.value = '';
  try {
    const response = await fetch(path(`${kind}.csv`), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
    if (!response.ok) await readError(response);
    const blob = await response.blob();
    if (token !== epoch) return;
    const url = URL.createObjectURL(blob), anchor = document.createElement('a');
    anchor.href = url; anchor.download = kind === 'template' ? 'synthetic-pack-input-template.csv' : 'synthetic-missing-input-requests.csv';
    anchor.click(); URL.revokeObjectURL(url);
    notice.value = kind === 'template' ? 'Blank input CSV prepared from the current server snapshot. It contains headers only.' : 'Missing-only request CSV prepared. Confirmed values are not editable requests; this build cannot merge a returned request file.';
  } catch (failure) { if (token === epoch) fail(failure); }
  finally { if (token === epoch) working.value = ''; }
}
</script>

<template>
<section class="pack-inputs" aria-label="Synthetic pack inputs" :aria-busy="!!working">
  <div class="pack-heading"><div><span class="pill amber">SYNTHETIC · LOCAL DEVELOPMENT</span><h2>Choose the inputs for your packs</h2><p>Choose one or more test packs to collect their shared inputs once. Your existing file layout, the 331-source-column reference library and named mapping templates remain available.</p></div><button v-if="!expanded" type="button" class="text-button" :disabled="locked" @click="loadCatalog">Choose pack inputs</button></div>
  <template v-if="expanded">
    <p class="pack-boundary">This server-owned versioned catalog is a synthetic demonstration. It does not determine legal applicability, production entitlements or statutory readiness.</p>
    <p v-if="working" role="status">{{working === 'catalog' ? 'Loading the server catalog…' : working === 'plan' ? 'Building the server input plan…' : working === 'response' ? 'Revalidating and applying the reviewed response…' : 'Checking the snapshot and preparing the download…'}}</p>
    <p v-if="error" class="pack-error" role="alert">{{error}}</p>
    <div v-if="stale" class="pack-stale" role="status"><strong>The plan is stale. Downloads are blocked.</strong><p>Manual responses are blocked too. Refresh the catalog and, for an existing run, reopen the run from the work queue to load current saved revisions. Review the pack choices and build again. No automatic retry was sent.</p></div>
    <button v-if="!catalog || stale" type="button" class="text-button" :disabled="locked" @click="loadCatalog">Refresh pack catalog</button>
    <template v-if="catalog">
      <p class="pack-version">{{catalog.label || 'Synthetic input catalog'}} · {{catalog.catalog.id}} · v{{catalog.catalog.version}}</p>
      <fieldset class="pack-choices" :disabled="locked || stale"><legend>1. Select test packs</legend><label v-for="pack in catalog.packs" :key="pack.pin.id" class="pack-choice"><input v-model="selected" @change="selectionChanged" type="checkbox" :value="pack.pin.id" :aria-label="'Select '+pack.label"><span><strong>{{pack.label}}</strong><small>{{pack.pin.id}} · v{{pack.pin.version}}</small><small>{{(pack.registers || []).map(registerLabel).join(', ')}}</small></span></label></fieldset>
      <p v-if="savedBatch">Uses this run’s saved API state: revision {{savedBatch.revision}} · validation {{savedBatch.validation_version || 'not available'}}. Unsaved mappings, suggestions, source headers and named templates are not validated values.</p>
      <p v-else>The blank template has no employee data. Downloading it does not establish a population or data readiness.</p>
      <div class="pack-actions"><button type="button" class="download-button" :disabled="!canBuild" @click="build">{{batch ? 'Review missing inputs for saved run' : 'Build blank input list'}}</button><button v-if="!stale" type="button" class="text-button" :disabled="locked" @click="loadCatalog">Refresh pack catalog</button></div>
      <p v-if="notice" role="status">{{notice}}</p>
      <template v-if="plan">
        <section class="pack-result" aria-label="Pack input plan">
          <h3>2. Collect the selected inputs</h3>
          <p>{{plan.template_columns.length}} distinct field-and-row-family columns across the selected packs. Conditional and alternative candidates retain their roles; they are not mandatory for every row.</p>
          <div class="pack-actions"><button type="button" class="download-button" :disabled="locked || stale" @click="download('template')">Download blank input CSV</button><button v-if="batch" type="button" class="text-button" :disabled="locked || stale" @click="download('missing')">Download missing-only requests CSV</button></div>
          <details class="pack-detail"><summary>Review the {{plan.template_columns.length}} template columns</summary><ul><li v-for="column in plan.template_columns" :key="column.grain_id+':'+column.field_id"><strong>{{words(column.field_id)}}</strong> · {{column.field_id}} · {{words(column.grain_id)}} · {{column.roles.map(words).join(', ')}}<small>Required by: {{refsLabel(column.required_by)}} · semantic version {{column.semantic_version}}</small></li></ul></details>
          <section v-if="batch" aria-label="Missing input requests"><h4>Missing-only requests</h4><p>Manually enter only missing or unmapped values with confirmed joining context and exactly one source row. Review each entered value, then apply the batch explicitly. Blank entries are skipped; a missing value never becomes zero. The server revalidates the whole response before saving any value.</p><p>Join identities cannot be changed here. Invalid, unverified, conflicting and multi-source values require source review. CSV remains review-only; this build cannot merge a returned request file.</p><p>{{(plan.gaps || []).length}} unresolved field requests · {{(plan.alternatives || []).length}} choice groups · {{(plan.decisions || []).length}} unresolved decisions. A missing value never becomes zero or a confirmed fact.</p><p>{{(plan.preserve_confirmed || []).length}} confirmed field identities are preserved in the snapshot. Their values are not shown or requested for editing.</p>
            <p v-if="!(plan.gaps || []).length && !(plan.alternatives || []).length">No field requests are listed for the known selected records. Check unresolved decisions and population limits below; this does not establish completeness.</p>
            <div v-if="(plan.gaps || []).length > gapPageSize" class="pack-actions" aria-label="Missing request pages"><button type="button" class="text-button" :disabled="locked || gapPage === 0" @click="gapPage--">Previous missing requests</button><span>Requests {{gapPage * gapPageSize + 1}}–{{Math.min((gapPage + 1) * gapPageSize, plan.gaps.length)}} of {{plan.gaps.length}}. Entries and reviews on other pages are retained.</span><button type="button" class="text-button" :disabled="locked || (gapPage + 1) * gapPageSize >= plan.gaps.length" @click="gapPage++">Next missing requests</button></div>
            <ul class="pack-gaps"><li v-for="(gap,index) in visibleGaps" :key="draftKey(gap)"><strong>{{words(gap.key.field_id)}}</strong> · {{gap.key.field_id}} · {{words(gap.state)}}<small>{{gap.reason}} · Record {{gap.key.record_key}} · {{words(gap.key.grain_id)}}<br>{{targetLabel(gap.key.target)}}<br>Needed by: {{refsLabel(gap.required_by)}}<template v-if="sourceReferences(gap.key.record_key)"><br>Read-only source references: {{sourceReferences(gap.key.record_key)}}</template></small><ul v-if="gap.join_context?.length"><li v-for="join in gap.join_context" :key="join.field_id">{{words(join.field_id)}}: {{join.reuse_confirmed ? 'Reuse confirmed context; do not overwrite' : 'Unresolved joining context: '+words(join.state)}}</li></ul>
              <p v-if="responseBlocker(gap)" class="pack-response-blocker">{{responseBlocker(gap)}}</p>
              <div v-else class="pack-response-entry" :data-response-record="gap.key.record_key" :data-response-field="gap.key.field_id">
                <label :for="'pack-response-'+index">New {{words(gap.key.field_id)}} value for this source row</label>
                <input :id="'pack-response-'+index" type="text" :value="draft(gap).value" :disabled="locked || stale" autocomplete="off" @input="editResponse(gap,$event.target.value)">
                <small>Enter the exact value to save. No numeric rounding, currency inference or unit conversion is performed here.</small>
                <label class="pack-response-review"><input type="checkbox" :checked="draft(gap).reviewed" :disabled="locked || stale || !draft(gap).value.trim()" @change="reviewResponse(gap,$event.target.checked)"><span>I reviewed {{words(gap.key.field_id)}}<template v-if="draft(gap).value.trim()"> = <strong class="pack-response-value">{{draft(gap).value}}</strong></template> for this source row.</span></label>
              </div>
            </li></ul>
            <p>{{eligibleGaps.length}} requests can accept manual values. {{enteredGaps.length}} entered values will be submitted together; each needs its own review.</p>
            <p v-if="enteredGaps.length > 500" role="status">This development build accepts at most 500 values per response. Remove some entries before applying; none will be silently omitted.</p>
            <div class="pack-actions"><button type="button" class="download-button" :disabled="!canApply" @click="applyResponse">Apply missing-data response<template v-if="enteredGaps.length"> ({{enteredGaps.length}} {{enteredGaps.length === 1 ? 'value' : 'values'}})</template></button></div>
            <article v-for="(alternative,index) in plan.alternatives || []" :key="index" class="pack-alternative"><strong>Choose {{alternative.choose}} from these alternatives</strong><p>Record {{alternative.record_key}} · {{words(alternative.grain_id)}} · {{refsLabel(alternative.required_by)}}</p><ul><li v-for="option in alternative.options" :key="option.key.field_id">{{words(option.key.field_id)}} · {{words(option.state)}} · {{option.reason}}</li></ul></article>
          </section>
          <section v-if="plan.decisions?.length" aria-label="Unresolved planning decisions"><h4>Decisions still needed</h4><ul><li v-for="(decision,index) in plan.decisions" :key="index">{{words(decision.code)}} · {{registerLabel(decision.requirement.register)}}<small>{{targetLabel(decision.requirement.target)}}<template v-if="decision.record_key"> · Record {{decision.record_key}}</template><template v-if="decision.condition_id"> · Condition {{decision.condition_id}}</template></small></li></ul></section>
          <section class="pack-coverage" aria-label="Synthetic obligation coverage"><h3>3. Review the entire synthetic catalog</h3><p><strong>{{plan.summary.data_ready_applicable}} data-ready known-applicable instances. Total legally applicable denominator: {{plan.summary.applicable_total == null ? 'unknown' : plan.summary.applicable_total+' (synthetic universe only)'}}.</strong></p><p>{{plan.summary.known_applicable}} known-applicable synthetic instances · {{plan.summary.unknown_applicability}} unknown or unsupported catalog instances · {{plan.summary.applicable_outside_selection}} applicable outside your selection · {{plan.summary.applicable_not_purchased}} applicable but not purchased.</p><p v-if="plan.summary.unenumerated_applicability_unknown">Additional requirements may exist outside this catalog. Their number is unknown. Catalog size is not the legal denominator.</p>
            <article v-for="(register,index) in plan.registers" :key="index" class="pack-obligation" :data-register-id="register.register.id"><h4>{{registerLabel(register.register)}} · v{{register.register.version}}</h4><p>{{targetLabel(register.target)}}</p><dl><div><dt>Applicability</dt><dd>{{words(register.applicability)}}</dd></div><div><dt>Data status</dt><dd>{{words(register.data_ready)}}</dd></div><div><dt>Selection</dt><dd>{{register.selected ? 'Selected' : 'Not selected'}}</dd></div><div><dt>Purchase</dt><dd>{{register.purchased ? 'Purchased in synthetic fixture' : 'Not purchased'}}</dd></div><div><dt>Legal qualification</dt><dd>{{words(register.legally_qualified)}}</dd></div><div><dt>Generator support</dt><dd>{{words(register.generator)}}</dd></div></dl><p>Law reference: {{register.law_id}} · jurisdiction: {{register.jurisdiction}}</p></article>
          </section>
          <details class="pack-detail"><summary>Snapshot and limitations</summary><p>Snapshot: {{plan.snapshot_id}}</p><p>Validation: {{plan.validation_version}} · {{result.context?.population_scope || 'Population scope not established'}}</p><p>{{words(plan.update_policy)}}. Explicit reviewed manual responses fill eligible gaps only. Returned CSV files cannot be imported here; collection does not authorize or generate output.</p><ul><li v-for="(limitation,index) in [...(catalog.limitations || []), ...(result.limitations || [])]" :key="index">{{limitation}}</li></ul></details>
        </section>
      </template>
    </template>
  </template>
</section>
</template>

<style scoped>
.pack-inputs{border:1px solid #d5dfe8;border-radius:14px;background:#f8fafc;padding:22px;margin-bottom:28px}.pack-heading{display:flex;align-items:flex-start;justify-content:space-between;gap:20px}.pack-heading h2{font-size:21px;margin:12px 0 8px}.pack-inputs p{line-height:1.55}.pack-boundary,.pack-stale{padding:12px 16px;background:#fff4dc;border-radius:8px}.pack-error{color:#922a2a;background:#fff0ef;padding:12px 16px;border-radius:8px}.pack-choices{border:0;padding:0;margin:20px 0;display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}.pack-choices legend{font-weight:700;margin-bottom:12px}.pack-choice{border:1px solid #d5dfe8;background:white;border-radius:10px;padding:14px;display:flex;align-items:flex-start;gap:10px;cursor:pointer}.pack-choice input{margin-top:4px;width:18px;height:18px;flex-shrink:0}.pack-choice small,.pack-detail small,.pack-gaps small,.pack-result li>small{display:block;margin-top:5px;font-size:12px;overflow-wrap:anywhere}.pack-version{font-size:12px;overflow-wrap:anywhere;color:#536477}.pack-actions{display:flex;flex-wrap:wrap;gap:16px;align-items:center;margin:18px 0}.pack-inputs button{cursor:pointer}.pack-inputs button:disabled{opacity:.5;cursor:not-allowed}.pack-inputs button:focus-visible,.pack-inputs summary:focus-visible,.pack-inputs input:focus-visible{outline:3px solid #3b82f6;outline-offset:3px}.pack-result{border-top:1px solid #d5dfe8;margin-top:22px;padding-top:12px}.pack-result h3{font-size:18px}.pack-result h4{font-size:15px}.pack-result li{line-height:1.5;margin-bottom:10px;overflow-wrap:anywhere}.pack-detail{margin:16px 0}.pack-detail summary{cursor:pointer;font-weight:600}.pack-coverage{margin-top:28px}.pack-obligation,.pack-alternative{padding:16px;background:white;border:1px solid #d5dfe8;border-radius:10px;margin-top:12px}.pack-obligation h4{margin:0}.pack-obligation dl{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:12px}.pack-obligation dt{font-size:12px;color:#637185}.pack-obligation dd{margin:4px 0 0;font-weight:600}.pack-obligation p{font-size:12px;overflow-wrap:anywhere}.pack-gaps{padding-left:20px}.pack-response-entry{max-width:660px;padding:14px;border:1px solid #cbd8e5;border-radius:8px;background:white;margin-top:12px}.pack-response-entry>label:first-child{display:block;font-weight:600;margin-bottom:8px}.pack-response-entry>input{width:100%;min-height:40px;border:1px solid #899bad;border-radius:6px;padding:8px 10px;font:inherit}.pack-response-review{display:flex;align-items:flex-start;gap:10px;margin-top:12px}.pack-response-review input{margin-top:4px;flex-shrink:0}.pack-response-value{white-space:pre-wrap;overflow-wrap:anywhere}.pack-response-blocker{font-size:13px;color:#58687a} @media(max-width:700px){.pack-inputs{padding:16px}.pack-heading{display:block}.pack-choices{grid-template-columns:1fr}.pack-obligation dl{grid-template-columns:repeat(2,minmax(0,1fr))}.pack-actions{align-items:stretch;flex-direction:column}}
</style>

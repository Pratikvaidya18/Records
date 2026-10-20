<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-LIB-02 Obligation editor (with ADM-VAR-01 variants for this
// obligation). Every edit, template assignment, retirement and variant is a
// draft change; it reaches the library only through a release.
import {computed, onMounted, reactive, ref, watch} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {route, navigate} from '../../router.js';
import {can} from '../../nav.js';
import {api} from '../../api.js';
import {g, STATUS_TEXT, STATUS_TONE, TEMPLATE_TEXT, fmtDate} from '../../gov.js';

const d = ref(null);
const sum = ref(null);
const error = ref(null);
const notice = ref('');
const busy = ref(false);
const form = reactive({fields: {}, retire_from: '', template_format_id: '', rule_pack: '', note: ''});
const v = reactive({state: '', city: '', appropriate_government: '', scenario: '', effective_from: '', effective_to: '', overrides: {frequency: '', form_id: '', remarks: '', template_format_id: ''}});
const lib = reactive({q: '', results: []});
// Unlink a template, or mark the obligation not applicable with a reason;
// each is a draft change published through a reviewed release.
const na = reactive({reason: ''});
async function unlinkTemplate() { await saveDraft({unlink_template: true}); }
async function markNotApplicable() { await saveDraft({not_applicable: true, not_applicable_reason: na.reason.trim()}); na.reason = ''; }
async function markApplicable() { await saveDraft({applicable_again: true}); }
const write = computed(() => can('layout.write'));

async function load() {
  error.value = null;
  try {
    const [x, s] = await Promise.all([g('/rr/obligation?key=' + encodeURIComponent(route.query.key || '')), sum.value ? sum.value : g('/rr/summary')]);
    d.value = x; sum.value = s;
    form.fields = {}; for (const k of s.editable_fields) if (x.fields[k] !== undefined) form.fields[k] = x.fields[k];
    form.retire_from = ''; form.template_format_id = ''; form.rule_pack = x.obligation.rule_pack || '';
    v.state = x.obligation.state;
  } catch (e) { error.value = e; }
}
onMounted(load);
watch(() => route.query.key, k => { if (k) load(); });
const changedFields = computed(() => Object.fromEntries(Object.entries(form.fields).filter(([k, val]) => val !== (d.value?.fields[k] ?? ''))));
async function saveDraft(payloadExtra = {}) {
  busy.value = true; error.value = null;
  try {
    const payload = {register_key: d.value.obligation.key, fields: changedFields.value, ...payloadExtra};
    if (form.retire_from) payload.retire_from = form.retire_from;
    if (form.template_format_id) payload.template_format_id = form.template_format_id;
    if (form.rule_pack && form.rule_pack !== (d.value.obligation.rule_pack || '')) payload.rule_pack = form.rule_pack;
    if (!Object.keys(payload.fields).length) delete payload.fields;
    await g('/rr/changes', {method: 'POST', body: {kind: 'obligation_edit', payload, note: form.note}});
    notice.value = 'Draft change saved. Add it to a release in the Release manager to publish it.'; await load();
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
async function saveVariant() {
  busy.value = true; error.value = null;
  try {
    const overrides = Object.fromEntries(Object.entries(v.overrides).filter(([, x]) => x));
    await g('/rr/changes', {method: 'POST', body: {kind: 'variant', payload: {register_key: d.value.obligation.key, state: v.state, city: v.city, appropriate_government: v.appropriate_government, scenario: v.scenario, effective_from: v.effective_from, effective_to: v.effective_to, overrides}}});
    notice.value = 'Draft variant saved.'; await load();
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
async function discard(c) { try { await g('/rr/changes/' + c.id, {method: 'DELETE'}); await load(); } catch (e) { error.value = e; } }
async function searchLib() { const r = await api('/library?q=' + encodeURIComponent(lib.q)); lib.results = (r.formats || []).slice(0, 20); }
const LABEL = k => k.replace(/_/g, ' ').replace(/^./, c => c.toUpperCase());
</script>

<template>
  <div class="gv-page">
    <div class="r-page-head"><div><p class="r-eyebrow">Library · ADM-LIB-02</p><h1>Obligation editor</h1><p>Change one obligation as a draft: its tracker columns, its template, its rule pack, its retirement date, or a state/city variant.</p></div>
      <button type="button" class="r-btn" @click="navigate('/records/workspace/governance/library')">Back to the library</button></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="!route.query.key" class="r-card r-empty">Choose an obligation in the master obligation library.</p>
    <template v-if="d">
      <section class="r-card">
        <p class="r-eyebrow r-m0">{{ d.obligation.kind }} · {{ d.obligation.state }} · {{ d.obligation.source_sheet }} row {{ d.obligation.source_row }}</p>
        <h2 class="r-m0">{{ d.obligation.name }} <span class="r-muted">({{ d.obligation.form_id }})</span></h2>
        <p class="r-small"><code>{{ d.obligation.key }}</code> · provenance {{ d.obligation.provenance }}</p>
        <p><span class="r-badge" :class="STATUS_TONE[d.obligation.template_status]">{{ TEMPLATE_TEXT[d.obligation.template_status] }}</span> <span v-if="d.obligation.linked_format_id">linked to <strong>{{ d.obligation.linked_format_id }}</strong></span></p>
      </section>

      <div class="oe-grid">
        <section class="r-card" aria-labelledby="oe-f">
          <h2 id="oe-f">Tracker columns</h2>
          <div class="r-form-grid">
            <label v-for="(val, k) in form.fields" :key="k" class="r-field"><span>{{ LABEL(k) }}</span><input v-model="form.fields[k]" :disabled="!write" :aria-label="LABEL(k)" /></label>
          </div>
          <div class="r-form-grid r-section-sm">
            <label class="r-field"><span>Rule pack</span><input v-model="form.rule_pack" :disabled="!write" aria-label="Rule pack" placeholder="For example: CLRA wage checks" /></label>
            <label class="r-field"><span>Retire from (effective date)</span><input v-model="form.retire_from" type="date" :disabled="!write" aria-label="Retire from" /></label>
            <label class="r-field"><span>Note for the checker</span><input v-model="form.note" :disabled="!write" aria-label="Change note" /></label>
          </div>
          <p class="r-small">{{ Object.keys(changedFields).length }} column(s) changed{{ form.template_format_id ? ', template ' + form.template_format_id : '' }}{{ form.retire_from ? ', retires from ' + form.retire_from : '' }}.</p>
          <button v-if="write" type="button" class="r-btn r-primary" :disabled="busy" @click="saveDraft()">Save as draft change</button>
        </section>

        <section class="r-card" aria-labelledby="oe-t">
          <h2 id="oe-t">Template</h2>
          <p class="r-small r-muted">Top matches from the Records library (form number, state, Act and name similarity).</p>
          <ul class="oe-cands"><li v-for="c in d.candidates" :key="c.format_id"><label class="r-check"><input v-model="form.template_format_id" type="radio" name="oe-tpl" :value="c.format_id" :disabled="!write" /> <span><strong>{{ c.form_code }}</strong> {{ c.title }} <span class="r-xs r-muted">· {{ c.state }} · score {{ c.score }}{{ c.form_match ? ' · form matches' : '' }}{{ c.state_match ? ' · state matches' : '' }}</span></span></label></li>
            <li v-if="!d.candidates.length" class="r-muted r-small">No library format matches.</li></ul>
          <form class="r-row" @submit.prevent="searchLib"><label class="r-field gb-grow"><span>Browse the library</span><input v-model="lib.q" type="search" aria-label="Browse the library" /></label><button class="r-btn r-sm" type="submit">Search</button></form>
          <ul class="oe-cands"><li v-for="f in lib.results" :key="f.id"><label class="r-check"><input v-model="form.template_format_id" type="radio" name="oe-tpl" :value="f.id" :disabled="!write" /> {{ f.form_code }} {{ f.title }} <span class="r-xs r-muted">· {{ f.state }}</span></label></li></ul>
          <div v-if="write" class="oe-link r-section-sm">
            <button v-if="d.obligation.linked_format_id && !form.template_format_id" type="button" class="r-btn r-sm" :disabled="busy" @click="unlinkTemplate">Unlink {{ d.obligation.linked_format_id }}</button>
            <p class="r-xs r-muted">Unlinking leaves the obligation without a template until a new one is chosen; generation is blocked for it meanwhile. Saved as a draft change for review.</p>
          </div>
          <h3>Does it apply?</h3>
          <p v-if="d.obligation.template_status === 'NOT_APPLICABLE'" class="r-small">Marked not applicable after review: {{ d.obligation.not_applicable_reason }} <button v-if="write" type="button" class="r-btn r-sm" :disabled="busy" @click="markApplicable">Make it applicable again</button></p>
          <div v-else-if="write" class="r-row">
            <label class="r-field gb-grow"><span>Not applicable because… (at least 10 characters; the checker sees it)</span><input v-model="na.reason" maxlength="500" aria-label="Reason it does not apply" placeholder="For example: the Act does not extend to this state" /></label>
            <button type="button" class="r-btn r-sm" :disabled="busy || na.reason.trim().length < 10" @click="markNotApplicable">Mark not applicable</button>
          </div>
          <h3>Owner template files</h3>
          <ul class="r-small"><li v-for="a in d.assets" :key="a.asset_id">{{ a.zip_path }} <span class="r-badge r-outline">{{ a.origin === 'zip' ? 'ingested' : 'listed in inventory' }}</span></li><li v-if="!d.assets.length" class="r-muted">None in the owner's inventory for this form and state.</li></ul>
        </section>
      </div>

      <section class="r-card r-section-sm" aria-labelledby="oe-v">
        <h2 id="oe-v">Variants (ADM-VAR-01)</h2>
        <ul class="r-small"><li v-for="(x, k) in d.variants" :key="k">{{ x.state }} {{ x.city }} {{ x.appropriate_government }} {{ x.scenario }} · {{ x.effective_from }} → {{ x.effective_to || 'until further notice' }} · {{ Object.entries(x.overrides).map(([a, b]) => a + ' = ' + b).join(', ') }}</li><li v-if="!d.variants.length" class="r-muted">No published variants.</li></ul>
        <div v-if="write" class="r-form-grid">
          <label class="r-field"><span>State</span><select v-model="v.state" aria-label="Variant state"><option v-for="s in sum.states" :key="s" :value="s">{{ s }}</option></select></label>
          <label class="r-field"><span>City (optional)</span><input v-model="v.city" aria-label="Variant city" /></label>
          <label class="r-field"><span>Appropriate government</span><select v-model="v.appropriate_government" aria-label="Variant AG"><option value="">Any</option><option>Central</option><option>State</option></select></label>
          <label class="r-field"><span>Scenario (optional)</span><input v-model="v.scenario" aria-label="Variant scenario" placeholder="Contract Labour, Construction…" /></label>
          <label class="r-field"><span>Effective from</span><input v-model="v.effective_from" type="date" aria-label="Variant effective from" /></label>
          <label class="r-field"><span>Effective to</span><input v-model="v.effective_to" type="date" aria-label="Variant effective to" /></label>
          <label class="r-field"><span>Different form ID</span><input v-model="v.overrides.form_id" aria-label="Variant form ID" /></label>
          <label class="r-field"><span>Different frequency</span><input v-model="v.overrides.frequency" aria-label="Variant frequency" /></label>
          <label class="r-field"><span>Remarks</span><input v-model="v.overrides.remarks" aria-label="Variant remarks" /></label>
        </div>
        <button v-if="write" type="button" class="r-btn" :disabled="busy" @click="saveVariant">Save variant as draft</button>
      </section>

      <section class="r-card r-flush r-section-sm" aria-label="Changes to this obligation">
        <div class="r-panel-head gv-ph"><h2>Changes to this obligation</h2></div>
        <table class="r-table"><tbody>
          <tr v-for="c in d.changes" :key="c.id"><td>{{ c.kind.replace('_', ' ') }}<br><span class="r-xs r-muted">{{ c.created_by_name }} · {{ fmtDate(c.updated_at) }}</span></td><td class="r-small r-mono">{{ JSON.stringify(c.payload) }}</td><td><span class="r-badge" :class="STATUS_TONE[c.status]">{{ STATUS_TEXT[c.status] }}</span></td><td><button v-if="write && c.status === 'draft'" type="button" class="r-btn r-sm r-ghost" @click="discard(c)">Discard</button></td></tr>
          <tr v-if="!d.changes.length"><td class="r-empty">No changes yet.</td></tr>
        </tbody></table>
      </section>
      <section class="r-card r-section-sm"><h2>Owner's original row</h2><dl class="oe-dl"><template v-for="(val, k) in d.owner_fields" :key="k"><dt>{{ LABEL(k) }}</dt><dd>{{ val }}</dd></template></dl></section>
    </template>
  </div>
</template>

<style>
.oe-grid{display:grid;grid-template-columns:minmax(0,1.3fr) minmax(0,1fr);gap:14px;margin-top:14px;align-items:start}
.oe-cands{list-style:none;padding:0;display:grid;gap:6px;max-height:280px;overflow:auto}
.oe-dl{display:grid;grid-template-columns:max-content 1fr;gap:4px 14px;font-size:var(--r-fs-sm)}
.oe-dl dd{margin:0}
@media (max-width: 900px){.oe-grid{grid-template-columns:1fr}}
</style>

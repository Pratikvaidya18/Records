<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-RUN-04 Template resolver (tenant): registers for this organisation's
// states whose template is NOT_FOUND, LOW or REVIEW. Pick a suggested match
// or browse the library, then confirm it for this register. Unresolved
// registers block preview and generation for that register.
import {computed, onMounted, reactive, ref} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {STATUS_TONE, TEMPLATE_TEXT} from '../../gov.js';

const data = ref(null);
const error = ref(null);
const notice = ref('');
const loading = ref(true);
const status = ref('NOT_FOUND');
const sel = ref(null);
const tab = ref('suggested');
const lib = reactive({q: '', results: []});
const choice = reactive({format_id: '', approved: true, note: ''});
async function load() {
  loading.value = true; error.value = null;
  try { data.value = await api('/rr/template-resolver' + (status.value ? '?status=' + status.value : '')); } catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(load);
function select(row) { sel.value = row; tab.value = 'suggested'; choice.format_id = row.choice?.format_id || row.suggestions[0]?.format_id || ''; choice.approved = true; lib.q = row.form_id; lib.results = []; }
async function search() { lib.results = ((await api('/library?q=' + encodeURIComponent(lib.q))).formats || []).slice(0, 25); }
async function confirm() {
  error.value = null;
  try { await api('/rr/template-resolver', {method: 'POST', body: {register_key: sel.value.register_key, format_id: choice.format_id, approved: choice.approved, note: choice.note}}); notice.value = `Saved the template for ${sel.value.register_name}.`; sel.value = null; await load(); }
  catch (e) { error.value = e; }
}
const counts = computed(() => data.value?.counts || {});
</script>
<template>
  <div class="gv-page">
    <div class="r-page-head"><div><p class="r-eyebrow">Prepare · CL-RUN-04</p><h1>Template resolver</h1><p>Some registers for your locations have no confident template. Choose one so they can be previewed and generated.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="data" class="r-alert r-warn">{{ data.rule }}</p>
    <div class="r-row" role="group" aria-label="Status filter"><button v-for="s in ['NOT_FOUND', 'LOW', 'REVIEW', 'RESOLVED']" :key="s" type="button" class="r-chip" :aria-pressed="status === s ? 'true' : 'false'" @click="status = s; load()">{{ TEMPLATE_TEXT[s] }} ({{ counts[s] || 0 }})</button></div>
    <div class="tr-grid r-section-sm">
      <section class="r-card r-flush" aria-label="Registers">
        <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Registers needing a template"><table class="r-table"><thead><tr><th scope="col">Register name</th><th scope="col">Form ID</th><th scope="col">State</th><th scope="col">Act</th><th scope="col">Match</th></tr></thead><tbody>
          <tr v-for="row in data?.items || []" :key="row.register_key" :class="{sel: sel?.register_key === row.register_key}"><td><button type="button" class="r-link-btn" @click="select(row)">{{ row.register_name }}</button></td><td>{{ row.form_id }}</td><td>{{ row.state_scope }}</td><td class="r-small">{{ row.act }}</td><td><span class="r-badge" :class="STATUS_TONE[row.choice?.approved ? 'RESOLVED' : row.template_status]">{{ row.choice?.approved ? 'Resolved' : row.match_score }}</span></td></tr>
          <tr v-if="data && !data.items.length"><td colspan="5" class="r-empty">Nothing here. Registers for your locations' states either have a template or are resolved.</td></tr>
        </tbody></table></div>
      </section>
      <section v-if="sel" class="r-card" aria-labelledby="tr-h">
        <h2 id="tr-h">{{ sel.register_name }}</h2>
        <p class="r-small r-muted">{{ sel.form_id }} · {{ sel.state_scope }} · {{ sel.act }}</p>
        <div class="r-row" role="tablist"><button v-for="[k, l] in [['suggested', 'Suggested matches'], ['browse', 'Browse library'], ['confirm', 'Confirm mapping']]" :key="k" type="button" role="tab" class="r-chip" :aria-selected="tab === k ? 'true' : 'false'" :aria-pressed="tab === k ? 'true' : 'false'" @click="tab = k">{{ l }}</button></div>
        <ul v-if="tab === 'suggested'" class="oe-cands r-section-sm"><li v-for="c in sel.suggestions" :key="c.format_id"><label class="r-check"><input v-model="choice.format_id" type="radio" :value="c.format_id" name="tr" /> <span><strong>{{ c.form_code }}</strong> {{ c.title }} <span class="r-xs r-muted">· {{ c.state }} · score {{ c.score }}</span></span></label></li><li v-if="!sel.suggestions.length" class="r-muted r-small">No suggestion. Browse the library.</li></ul>
        <div v-if="tab === 'browse'" class="r-section-sm"><form class="r-row" @submit.prevent="search"><label class="r-field gb-grow"><span>Search by form ID or register name</span><input v-model="lib.q" type="search" aria-label="Search by form ID or register name" /></label><button class="r-btn" type="submit">Search</button></form>
          <ul class="oe-cands"><li v-for="f in lib.results" :key="f.id"><label class="r-check"><input v-model="choice.format_id" type="radio" :value="f.id" name="tr" /> {{ f.form_code }} {{ f.title }} · {{ f.state }}</label></li></ul></div>
        <div v-if="tab === 'confirm'" class="r-section-sm">
          <dl class="oe-dl"><dt>Register key</dt><dd class="r-mono">{{ sel.register_key }}</dd><dt>Chosen template</dt><dd>{{ choice.format_id || 'None chosen yet' }}</dd></dl>
          <label class="r-check"><input v-model="choice.approved" type="checkbox" /> Mark as approved for this register</label>
          <label class="r-field"><span>Note (optional)</span><input v-model="choice.note" aria-label="Resolver note" /></label>
          <button type="button" class="r-btn r-primary" :disabled="!choice.format_id || !can('output.create')" @click="confirm">Save</button>
          <p v-if="!can('output.create')" class="r-small r-muted">Your role can see this list but not choose templates.</p>
        </div>
      </section>
      <section v-else class="r-card r-empty">Choose a register to resolve its template.</section>
    </div>
  </div>
</template>
<style>
.tr-grid{display:grid;grid-template-columns:minmax(0,1.2fr) minmax(0,1fr);gap:14px;align-items:start}
.tr-grid tr.sel td{background:var(--r-orange-tint)}
@media (max-width: 900px){.tr-grid{grid-template-columns:1fr}}
</style>

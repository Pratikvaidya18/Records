<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-SCOPE-01 Scope rule configuration: what triggers inclusion (the
// owner's APPLICABILITY_MATRIX plus published changes). Edits are drafts;
// the test panel shows what a sample establishment would bring in.
import {computed, onMounted, reactive, ref} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {can} from '../../nav.js';
import {g, STATUS_TEXT, STATUS_TONE} from '../../gov.js';

const rules = ref([]);
const criteria = ref([]);
const drafts = ref([]);
const states = ref([]);
const error = ref(null);
const notice = ref('');
const ed = ref(null);
const t = reactive({state: 'Karnataka', establishment_types: ['shop'], headcount: 25, scenarios: [], result: null});
async function load() {
  try {
    const [r, d, s] = await Promise.all([g('/rr/scope-rules'), g('/rr/changes?kind=scope_rule'), g('/rr/summary')]);
    rules.value = r.items; criteria.value = r.criteria; drafts.value = d.items || []; states.value = s.states.filter(x => x !== 'Common' && x !== 'Central');
  } catch (e) { error.value = e; }
}
onMounted(load);
function edit(r) { ed.value = r ? {...r} : {id: 'new-' + Date.now().toString(36), criterion_type: 'establishment_type', criterion_key: '', criterion_value: '', item_type: '', applicable_act: '', is_applicable: 'Y', conditions: '', notes: '', effective_from: ''}; }
async function save() {
  try { await g('/rr/changes', {method: 'POST', body: {kind: 'scope_rule', payload: ed.value}}); ed.value = null; notice.value = 'Draft scope rule saved. Publish it through a release.'; await load(); }
  catch (e) { error.value = e; }
}
async function test() { try { t.result = await g('/rr/scope-test', {method: 'POST', body: {state: t.state, establishment_types: t.establishment_types, headcount: +t.headcount, scenarios: t.scenarios}}); } catch (e) { error.value = e; } }
const write = computed(() => can('rule.write'));
</script>
<template>
  <div class="gv-page">
    <div class="r-page-head"><div><p class="r-eyebrow">Library · ADM-SCOPE-01</p><h1>Scope rule configuration</h1><p>The criteria that bring registers and returns into scope. Changing one is a draft that needs a checker; test its effect on a sample establishment first.</p></div>
      <button v-if="write" type="button" class="r-btn r-primary" @click="edit(null)">New scope rule</button></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <form v-if="ed" class="r-card" aria-label="Scope rule" @submit.prevent="save">
      <h2>Scope rule {{ ed.id }}</h2>
      <div class="r-form-grid">
        <label class="r-field"><span>What triggers it</span><select v-model="ed.criterion_type" aria-label="Criterion"><option v-for="c in criteria" :key="c" :value="c">{{ c.replace('_', ' ') }}</option></select></label>
        <label class="r-field"><span>Value</span><input v-model="ed.criterion_key" aria-label="Criterion value" placeholder="factory, 20, Karnataka…" /></label>
        <label class="r-field"><span>Meaning</span><input v-model="ed.criterion_value" aria-label="Criterion meaning" /></label>
        <label class="r-field"><span>Brings in</span><input v-model="ed.item_type" aria-label="Brings in" placeholder="Factories Act - All Registers" /></label>
        <label class="r-field"><span>Act</span><input v-model="ed.applicable_act" aria-label="Act" /></label>
        <label class="r-field"><span>Include or exclude</span><select v-model="ed.is_applicable" aria-label="Include or exclude"><option value="Y">Include</option><option value="N">Exclude</option></select></label>
        <label class="r-field"><span>Conditions</span><input v-model="ed.conditions" aria-label="Conditions" /></label>
        <label class="r-field"><span>Effective from</span><input v-model="ed.effective_from" type="date" aria-label="Scope effective from" /></label>
      </div>
      <div class="r-form-actions"><button class="r-btn r-primary" type="submit">Save as draft</button><button type="button" class="r-btn r-ghost" @click="ed = null">Cancel</button></div>
    </form>
    <section class="r-card" aria-labelledby="gs-test">
      <h2 id="gs-test">Test a sample establishment</h2>
      <div class="r-form-grid">
        <label class="r-field"><span>State</span><select v-model="t.state" aria-label="Test state"><option v-for="s in states" :key="s">{{ s }}</option></select></label>
        <label class="r-field"><span>Headcount</span><input v-model="t.headcount" type="number" min="0" aria-label="Test headcount" /></label>
      </div>
      <div class="r-checks"><label v-for="e in ['shop', 'commercial', 'factory', 'contractor_site', 'bocw_site']" :key="e" class="r-check"><input v-model="t.establishment_types" type="checkbox" :value="e" /> {{ e.replace('_', ' ') }}</label>
        <label v-for="s in ['Contract Labour', 'Construction', 'Interstate Migrants']" :key="s" class="r-check"><input v-model="t.scenarios" type="checkbox" :value="s" /> {{ s }}</label></div>
      <button type="button" class="r-btn" @click="test">Show what is in scope</button>
      <div v-if="t.result" aria-live="polite"><p><strong>{{ t.result.total }}</strong> obligation(s) in scope.</p>
        <ul class="r-small"><li v-for="(n, a) in t.result.by_act" :key="a">{{ a }}: {{ n }}</li></ul>
        <details><summary>Examples with the reason</summary><ul class="r-small"><li v-for="x in t.result.sample" :key="x.key">{{ x.name }} ({{ x.form_id }}) — {{ x.why }}</li></ul></details>
        <p class="r-xs r-muted">{{ t.result.note }}</p></div>
    </section>
    <section class="r-card r-flush r-section-sm" aria-label="Scope rules">
      <div class="r-panel-head gv-ph"><h2>Rules in force</h2></div>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Scope rules table"><table class="r-table"><thead><tr><th scope="col">Criterion</th><th scope="col">Brings in</th><th scope="col">Include</th><th scope="col">Conditions</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead><tbody>
        <tr v-for="r in rules" :key="r.id"><td><strong>{{ r.criterion_type }}</strong> = {{ r.criterion_key }}<br><span class="r-xs r-muted">{{ r.criterion_value }}</span></td><td>{{ r.item_type }}<br><span class="r-xs r-muted">{{ r.applicable_act }}</span></td><td>{{ r.is_applicable === 'Y' ? 'Yes' : 'No' }}</td><td class="r-small">{{ r.conditions }}</td><td><button v-if="write" type="button" class="r-btn r-sm" @click="edit(r)">Change</button></td></tr>
      </tbody></table></div>
    </section>
    <section v-if="drafts.length" class="r-card r-section-sm"><h2>Draft and published changes</h2><ul class="r-small"><li v-for="c in drafts" :key="c.id">{{ c.label }} <span class="r-badge" :class="STATUS_TONE[c.status]">{{ STATUS_TEXT[c.status] }}</span></li></ul></section>
  </div>
</template>

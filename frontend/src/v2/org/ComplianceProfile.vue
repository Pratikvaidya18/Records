<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-PROF-01 Compliance profile and CL-PROF-02 Thresholds and applicability
// inputs: one versioned profile per company. The thresholds screen shows
// what the latest data says beside what the company declares; the user
// chooses, nothing is copied silently.
import {onMounted, computed, reactive} from 'vue';
import RLink from '../components/RLink.vue';
import {can} from '../nav.js';
import {route, matchPath} from '../router.js';
import {useDoc} from './useDoc.js';
import {companyPath, label} from './ui.js';
import {num, periodLabel} from '../constants.js';
import DocPage from './DocPage.vue';

const thresholds = computed(() => route.name === 'CL-PROF-02');
const empty = () => ({industry_tags: [], ag_default: '', scenario_flags: [], headcount_current: null, headcount_peak: null, women_present: '', women_count: null,
  contract_labour_count: null, contractors_count: null, migrant_workers_count: null, apprentices_count: null, wage_bands: [], notes: ''});
const {st, form, load, save} = useDoc('profile', {empty, label: 'Compliance profile'});
onMounted(load);
const manage = computed(() => can('organization.manage'));
const fe = reactive({});
const TAG = {it_ites: 'IT & ITES', warehousing_logistics: 'Warehousing and logistics', financial_services: 'Financial services', facility_services: 'Facility services'};
const tagLabel = t => TAG[t] || label(t);
const FLAG = {principal_employer: 'Principal employer', contractor: 'Contractor', bocw: 'Building and construction (BOCW)', multi_state: 'Multi-state'};
const AG = {state: 'State', central: 'Central', derived: 'Derived'};
const toggle = (list, v, on) => { const s = new Set(form.value[list]); on ? s.add(v) : s.delete(v); form.value[list] = [...s]; };
const derived = computed(() => st.meta?.derived || {});
const scopeRoute = computed(() => ['/records/workspace/scope', '/records/workspace/scope/builder'].find(p => !matchPath(p).unknown) || '');

function intOrNull(v) { return v === '' || v === null || v === undefined ? null : Number(v); }
function submit() {
  for (const k of Object.keys(fe)) delete fe[k];
  const body = {...form.value};
  for (const k of ['headcount_current', 'headcount_peak', 'women_count', 'contract_labour_count', 'contractors_count', 'migrant_workers_count', 'apprentices_count']) {
    const v = intOrNull(body[k]);
    if (v !== null && (!Number.isInteger(v) || v < 0)) fe[k] = 'Headcount must be a number.';
    body[k] = v;
  }
  if (!thresholds.value) {
    if (!body.industry_tags.length) fe.industry_tags = 'Choose at least one industry tag.';
    if (!body.ag_default) fe.ag_default = 'Choose the appropriate government default.';
  }
  body.wage_bands = body.wage_bands.map(b => ({label: b.label, min: intOrNull(b.min), max: intOrNull(b.max), count: intOrNull(b.count)}));
  if (Object.keys(fe).length) return;
  save(body);
}
function useDerived() {
  const d = derived.value;
  if (d.headcount != null) { form.value.headcount_current = d.headcount; }
  if (d.women_count != null) { form.value.women_count = d.women_count; form.value.women_present = d.women_count > 0 ? 'Y' : 'N'; }
  if (d.contract_labour_count != null) form.value.contract_labour_count = d.contract_labour_count;
  if (d.apprentices_count != null) form.value.apprentices_count = d.apprentices_count;
  if (d.wage_bands) form.value.wage_bands = d.wage_bands.map(b => ({...b}));
  if (d.multi_state && !form.value.scenario_flags.includes('multi_state')) form.value.scenario_flags = [...form.value.scenario_flags, 'multi_state'];
}
</script>

<template>
  <DocPage :st="st" :title="thresholds ? 'Thresholds and applicability inputs' : 'Compliance profile'"
    :intro="thresholds ? 'Counts that decide which Acts apply: women employed, contract labour, migrant workers, apprentices and wage bands.' : 'Industry, appropriate government and scenarios. They drive which registers and rules apply when the scope is built.'" @retry="load">
    <div v-if="st.meta?.gaps?.length" class="o-banner" role="note" data-test="profile-gaps"><span><strong>Incomplete profile.</strong> Missing: {{ st.meta.gaps.join(', ') }}. A scope can still be built but will carry this warning.</span></div>
    <form novalidate :aria-label="thresholds ? 'Thresholds' : 'Compliance profile'" @submit.prevent="submit">
      <div v-if="!thresholds" class="r-stack">
        <section class="r-card" aria-labelledby="pf-ind">
          <h2 id="pf-ind">Industry tags *</h2><p class="r-small r-muted">Drives industry-specific registers and rules.</p>
          <div class="o-chips" role="group" aria-labelledby="pf-ind"><label v-for="t in st.meta.industry_tags" :key="t" class="o-chip" :class="{on: form.industry_tags.includes(t)}"><input type="checkbox" :checked="form.industry_tags.includes(t)" :disabled="!manage" @change="toggle('industry_tags', t, $event.target.checked)" /> {{ tagLabel(t) }}</label></div>
          <p v-if="fe.industry_tags" class="r-field-error">{{ fe.industry_tags }}</p>
        </section>
        <section class="r-card" aria-labelledby="pf-ag">
          <h2 id="pf-ag">Appropriate Government default *</h2><p class="r-small r-muted">Derived means Records decides from company and location attributes. Overrides per Act are in <RLink :to="companyPath(st.entity.id, '/settings')">Settings</RLink>.</p>
          <div class="o-chips" role="radiogroup" aria-labelledby="pf-ag"><label v-for="(t, k) in AG" :key="k" class="o-chip" :class="{on: form.ag_default === k}"><input type="radio" name="pf-ag" :value="k" v-model="form.ag_default" :disabled="!manage" /> {{ t }}</label></div>
          <p v-if="fe.ag_default" class="r-field-error">{{ fe.ag_default }}</p>
        </section>
        <section class="r-card" aria-labelledby="pf-sc">
          <h2 id="pf-sc">Scenario flags</h2>
          <div class="o-chips"><label v-for="(t, k) in FLAG" :key="k" class="o-chip" :class="{on: form.scenario_flags.includes(k)}"><input type="checkbox" :checked="form.scenario_flags.includes(k)" :disabled="!manage" @change="toggle('scenario_flags', k, $event.target.checked)" /> {{ t }}</label></div>
          <p v-if="derived.multi_state && !form.scenario_flags.includes('multi_state')" class="r-small r-warn-text">Your locations span {{ derived.states.length }} states ({{ derived.states.join(', ') }}). Consider the multi-state flag.</p>
        </section>
        <section class="r-card" aria-labelledby="pf-hc">
          <h2 id="pf-hc">Headcount</h2>
          <div class="r-form-grid">
            <label class="r-field"><span>Headcount current</span><input id="pf-hc-cur" v-model="form.headcount_current" inputmode="numeric" :disabled="!manage" :aria-invalid="fe.headcount_current ? 'true' : null" /><span v-if="fe.headcount_current" class="r-field-error">{{ fe.headcount_current }}</span></label>
            <label class="r-field"><span>Headcount peak</span><span class="r-small r-muted">Highest headcount in the year, for thresholds that use the peak.</span><input id="pf-hc-peak" v-model="form.headcount_peak" inputmode="numeric" :disabled="!manage" :aria-invalid="fe.headcount_peak ? 'true' : null" /><span v-if="fe.headcount_peak" class="r-field-error">{{ fe.headcount_peak }}</span></label>
            <fieldset class="r-field" :disabled="!manage"><legend class="r-label">Women employees present</legend><div class="r-row"><label class="r-check"><input type="radio" value="Y" v-model="form.women_present" name="pf-w" /> Yes</label><label class="r-check"><input type="radio" value="N" v-model="form.women_present" name="pf-w" /> No</label></div></fieldset>
          </div>
          <p v-if="derived.headcount != null" class="r-xs r-muted r-section-sm">Latest data ({{ derived.dataset_name }}, {{ periodLabel(derived.period) }}): {{ num(derived.headcount) }} employees, {{ num(derived.women_count) }} women.</p>
        </section>
      </div>
      <div v-else class="o-two">
        <section class="r-card" aria-labelledby="th-in">
          <h2 id="th-in">Declared counts</h2>
          <div class="r-form-grid">
            <label v-for="[k, t] in [['women_count', 'Women employed'], ['contract_labour_count', 'Contract labour'], ['contractors_count', 'Contractors engaged'], ['migrant_workers_count', 'Inter-state migrant workers'], ['apprentices_count', 'Apprentices']]" :key="k" class="r-field">
              <span>{{ t }}</span><input :id="'th-' + k" v-model="form[k]" inputmode="numeric" :disabled="!manage" :aria-invalid="fe[k] ? 'true' : null" /><span v-if="fe[k]" class="r-field-error">{{ fe[k] }}</span></label>
          </div>
          <h3 class="r-section-sm">Wage bands</h3>
          <div class="r-table-wrap" tabindex="0" role="region" aria-label="Wage bands"><table class="r-table o-grid-input">
            <thead><tr><th scope="col">Band</th><th scope="col">From ₹</th><th scope="col">To ₹</th><th scope="col">Employees</th><th scope="col"><span class="r-sr">Remove</span></th></tr></thead>
            <tbody><tr v-for="(b, i) in form.wage_bands" :key="i"><td><input v-model="b.label" :aria-label="'Band ' + (i + 1)" :disabled="!manage" /></td><td><input v-model="b.min" inputmode="numeric" :aria-label="'From ' + (i + 1)" :disabled="!manage" /></td><td><input v-model="b.max" inputmode="numeric" :aria-label="'To ' + (i + 1)" :disabled="!manage" /></td><td><input v-model="b.count" inputmode="numeric" :aria-label="'Employees ' + (i + 1)" :disabled="!manage" /></td><td><button v-if="manage" type="button" class="r-btn r-sm r-ghost" @click="form.wage_bands.splice(i, 1)">Remove</button></td></tr>
              <tr v-if="!form.wage_bands.length"><td colspan="5" class="r-empty">No wage bands declared.</td></tr></tbody>
          </table></div>
          <button v-if="manage" type="button" class="r-btn r-sm r-section-sm" @click="form.wage_bands.push({label: '', min: null, max: null, count: null})">Add band</button>
        </section>
        <section class="r-card" aria-labelledby="th-dv">
          <h2 id="th-dv">From your latest data</h2>
          <p v-if="derived.headcount == null" class="r-small r-muted">No payroll data for this company yet. Counts appear here after an upload.</p>
          <template v-else>
            <p class="r-xs r-muted">{{ derived.dataset_name }} · {{ periodLabel(derived.period) }} · {{ derived.locations }} location{{ derived.locations === 1 ? '' : 's' }}</p>
            <dl class="o-kv" data-test="derived">
              <div><dt>Employees</dt><dd>{{ num(derived.headcount) }}</dd></div><div><dt>Women</dt><dd>{{ num(derived.women_count) }}</dd></div>
              <div><dt>Contract labour</dt><dd>{{ num(derived.contract_labour_count) }}</dd></div><div><dt>Apprentices</dt><dd>{{ num(derived.apprentices_count) }}</dd></div>
              <div v-for="b in derived.wage_bands" :key="b.label"><dt>{{ b.label }}</dt><dd>{{ num(b.count) }}</dd></div>
            </dl>
            <button v-if="manage" type="button" class="r-btn r-sm r-section-sm" data-test="use-derived" @click="useDerived">Use these counts</button>
            <p class="r-xs r-muted r-section-sm">Counted from the data; declared counts are what you save. Migrant workers and contractors are not in payroll data.</p>
          </template>
        </section>
      </div>
      <label class="r-field r-section-sm"><span>Notes</span><textarea v-model="form.notes" rows="2" :disabled="!manage" maxlength="600"></textarea></label>
      <div v-if="manage" class="o-sticky">
        <RLink v-if="scopeRoute" :to="scopeRoute" class="r-btn">Generate scope</RLink>
        <button v-else type="button" class="r-btn" disabled title="Scope generation opens from the scope builder, which is not available in this build yet">Generate scope</button>
        <button type="submit" class="r-btn r-primary" :disabled="st.saving" data-test="save-profile">{{ st.saving ? 'Saving…' : thresholds ? 'Save thresholds' : 'Save profile' }}</button>
      </div>
    </form>
  </DocPage>
</template>

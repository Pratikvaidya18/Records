<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-INT-02 Wage restructuring (workstream I): the wages.complymgmt.ai
// proposal flow on the wagebridge contract. Propose (a preparer sends one
// dataset period: opaque row tokens and wage values only) → review the
// changes against the Code on Wages s.2(y) 50% test and the PF / ESI effect →
// approve (a different person: maker ≠ checker, enforced by the server) →
// apply as a new dataset version. Without the wages API, F's three-step
// workbook hand-off is shown instead.
import {computed, onMounted, reactive, ref} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import ModulePrompt from '../../components/integrations/ModulePrompt.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';

const B = '/modules/wages_restructuring';
const st = ref(null), err = ref(null), datasets = ref([]), sel = ref(null), an = ref(null), busy = ref(''), notice = ref('');
const form = reactive({dataset_id: '', period: ''});
const STATUS = {proposed: 'Waiting for review', approved: 'Approved — ready to apply', applied: 'Applied'};
const STATUS_CLASS = {proposed: 'r-warn', approved: 'r-ok', applied: 'r-ok'};
const periods = computed(() => datasets.value.find(d => d.id === form.dataset_id)?.periods || []);
const FIELD = {basic_pay: 'Basic pay', gross_pay: 'Gross pay', deduction: 'Total deductions', paid_days: 'Paid days'};

async function load() {
  err.value = null;
  try {
    st.value = await api(B + '/restructure');
    if (can('source.read')) datasets.value = (await api('/datasets')).datasets || [];
    if (!form.dataset_id && datasets.value.length) { form.dataset_id = datasets.value[0].id; form.period = (datasets.value[0].periods || []).at(-1) || ''; }
  } catch (e) { err.value = e; }
}
onMounted(load);

async function choose(run) {
  sel.value = run; an.value = null; notice.value = '';
  try { an.value = await api(`${B}/proposals/${encodeURIComponent(run.id)}/analysis`); } catch (e) { err.value = e; }
}
async function propose() {
  busy.value = 'propose'; notice.value = ''; err.value = null;
  try {
    const r = await api(B + '/proposals', {method: 'POST', body: {dataset_id: form.dataset_id, period: form.period, mode: 'restructure'}});
    notice.value = `Proposal received: ${r.proposal.changes?.length || 0} change(s). ${r.sent.note}`;
    await load(); await choose(r.proposal);
  } catch (e) { err.value = e; } finally { busy.value = ''; }
}
async function step(kind) {
  busy.value = kind; notice.value = ''; err.value = null;
  try {
    const r = await api(`${B}/proposals/${encodeURIComponent(sel.value.id)}/${kind}`, {method: 'POST', body: {proposal_hash: sel.value.proposal_hash}});
    notice.value = kind === 'review' ? 'Approved. The same reviewer can now apply it.' : 'Applied as a new dataset version.';
    await load(); await choose(r.proposal);
  } catch (e) { err.value = e; } finally { busy.value = ''; }
}
const money = v => v === undefined || v === null || v === '' ? '—' : Number(v).toLocaleString('en-IN', {minimumFractionDigits: 2, maximumFractionDigits: 2});
const byEmp = rep => Object.fromEntries((rep?.employees || []).map(l => [l.employee, l]));
const rows = computed(() => {
  if (!an.value) return [];
  const b = byEmp(an.value.before), a = byEmp(an.value.after);
  return [...new Set([...Object.keys(b), ...Object.keys(a)])].sort().map(e => ({e, b: b[e] || {}, a: a[e] || {}}));
});
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Integrations</p><h1>Wage restructuring</h1>
      <p>Restructure pay components on wages.complymgmt.ai so that wages meet the Code on Wages 50% rule. A second person approves the proposal before it becomes a new dataset version; your original data never changes.</p></div></div>
    <ApiAlert :error="err" @dismiss="err = null" />
    <p v-if="!st && !err" class="r-empty" role="status">Loading…</p>
    <template v-if="st">
      <ModulePrompt v-if="st.module.state !== 'subscribed'" need="restructuring" />
      <div v-else-if="st.mode === 'manual'" class="r-card r-section" data-test="wr-manual">
        <h2>Three steps (the wages API is not connected)</h2>
        <p class="r-small">{{ st.manual.note }}</p>
        <ol class="r-small"><li>Download the restructuring workbook for a dataset and period (Validation → Restructure).</li><li>Open wages.complymgmt.ai and restructure there.</li><li>Bring the structure back (Restructure → Bring the structure back) and re-validate.</li></ol>
        <RLink to="/records/workspace/runs/new/validation" class="r-btn">Open validation</RLink>
      </div>
      <form v-else-if="can('source.write')" class="r-card r-section wr-form" data-test="wr-propose" @submit.prevent="propose">
        <h2>Send a period for restructuring</h2>
        <label class="r-field"><span>Dataset</span><select v-model="form.dataset_id" data-test="wr-dataset"><option v-for="d in datasets" :key="d.id" :value="d.id">{{ d.name }}</option></select></label>
        <label class="r-field"><span>Wage period</span><select v-model="form.period" data-test="wr-period"><option v-for="p in periods" :key="p" :value="p">{{ p }}</option></select></label>
        <p class="r-xs r-muted">Sent: an opaque token per employee-month, the location id and the wage values the service asks for. No names, employee codes, PAN, bank, UAN or Aadhaar.</p>
        <button type="submit" class="r-btn r-primary" :disabled="!form.dataset_id || !form.period || busy !== ''" data-test="wr-send">Get a proposal</button>
      </form>
      <p v-if="notice" class="r-alert r-ok r-small" role="status" data-test="wr-notice">{{ notice }}</p>

      <section v-if="st.runs?.length" class="r-card r-flush r-section" aria-labelledby="wr-p-h">
        <div class="r-card-head"><h2 id="wr-p-h">Proposals</h2></div>
        <table class="r-table r-small" data-test="wr-runs"><thead><tr><th>Period</th><th>Status</th><th>Changes</th><th>Engine</th><th></th></tr></thead>
          <tbody><tr v-for="r in st.runs" :key="r.id"><td>{{ r.period }}</td><td><span class="r-badge" :class="STATUS_CLASS[r.status]">{{ STATUS[r.status] }}</span></td>
            <td>{{ r.changes?.length || 0 }}</td><td>{{ r.provider }} {{ r.engine_version }} · rules {{ r.rule_version }}</td>
            <td><button type="button" class="r-btn r-sm" :data-test="'wr-open-' + r.id" @click="choose(r)">Review</button></td></tr></tbody></table>
      </section>

      <section v-if="sel" class="r-card r-section" aria-labelledby="wr-d-h" data-test="wr-detail">
        <h2 id="wr-d-h">Proposal for {{ sel.period }} <span class="r-badge" :class="STATUS_CLASS[sel.status]">{{ STATUS[sel.status] }}</span></h2>
        <h3>Proposed changes</h3>
        <table class="r-table r-small" data-test="wr-changes"><thead><tr><th>Employee</th><th>Field</th><th>Now</th><th>Proposed</th><th>Evidence</th></tr></thead>
          <tbody><tr v-for="(c, i) in sel.changes || []" :key="i"><td>{{ c.employee_code }}</td><td>{{ FIELD[c.field] || c.field }}</td><td>{{ money(c.old) }}</td><td><strong>{{ money(c.new) }}</strong></td><td class="r-xs">{{ c.evidence }}</td></tr></tbody></table>
        <p v-if="sel.warnings?.length" class="r-xs r-muted">{{ sel.warnings.join(' ') }}</p>

        <template v-if="an">
          <h3>Code on Wages s.2(y): the 50% test</h3>
          <p class="r-xs r-muted">Employees without a computed test (for example a component with no s.2(y) classification) are listed in the notes below and show “Not computed” for ESI.</p>
          <div class="wr-sum" data-test="wr-summary">
            <div class="r-stat"><strong>{{ an.before.summary?.employees_with_excess ?? '—' }} → {{ an.after.summary?.employees_with_excess ?? '—' }}</strong><span>employees whose exclusions exceed 50% of remuneration</span></div>
            <div class="r-stat"><strong>{{ money(an.before.summary?.total_excess_over_50pct) }} → {{ money(an.after.summary?.total_excess_over_50pct) }}</strong><span>excess added back to wages (₹ per month)</span></div>
            <div class="r-stat"><strong>{{ money(an.before.summary?.total_employer_pf_delta_per_month) }} → {{ money(an.after.summary?.total_employer_pf_delta_per_month) }}</strong><span>employer PF change from the Code wage base (₹ per month)</span></div>
          </div>
          <table class="r-table r-small" data-test="wr-test"><thead><tr><th>Employee</th><th>Remuneration</th><th>Wages as paid</th><th>Exclusions</th><th>Excess over 50%</th><th>PF base now</th><th>PF base (Code)</th><th>Employer PF Δ</th></tr></thead>
            <tbody><tr v-for="r in rows" :key="r.e"><td>{{ r.e }}</td><td>{{ money(r.a.total_remuneration) }}</td>
              <td>{{ money(r.b.wages_as_paid) }} → {{ money(r.a.wages_as_paid) }}</td><td>{{ money(r.b.exclusions) }} → {{ money(r.a.exclusions) }}</td>
              <td :class="{'wr-bad': Number(r.a.excess_over_50pct) > 0}">{{ money(r.b.excess_over_50pct) }} → {{ money(r.a.excess_over_50pct) }}</td>
              <td>{{ money(r.a.pf_base_now) }}</td><td>{{ money(r.b.pf_base_per_code) }} → {{ money(r.a.pf_base_per_code) }}</td><td>{{ money(r.b.employer_pf_delta) }} → {{ money(r.a.employer_pf_delta) }}</td></tr></tbody></table>
          <h3>ESI</h3>
          <p class="r-xs r-muted">{{ an.esi.basis }} Wage ceiling: {{ an.esi.wage_ceiling ? '₹' + money(an.esi.wage_ceiling) : 'not available' }}.</p>
          <table class="r-table r-small" data-test="wr-esi"><thead><tr><th>Employee</th><th>ESI base today</th><th>Covered</th><th>ESI base (Code)</th><th>Covered</th><th>Employer ESI</th></tr></thead>
            <tbody><tr v-for="r in an.esi.rows" :key="r.employee"><td>{{ r.employee }}</td><td>{{ money(r.esi_base_now) }}</td><td>{{ r.covered_now ? 'Yes' : 'No' }}</td>
              <td>{{ money(r.esi_base_per_code_before) }} → {{ money(r.esi_base_per_code_after) }}</td><td :class="{'wr-bad': r.covered_after !== null && r.covered_now !== r.covered_after}">{{ r.covered_after === null ? 'Not computed' : r.covered_after ? 'Yes' : 'No' }}</td>
              <td>{{ money(r.employer_esi_now) }} → {{ money(r.employer_esi_after) }}</td></tr></tbody></table>
          <ul v-if="an.after.caveats?.length" class="r-xs r-muted" data-test="wr-caveats"><li v-for="c in an.after.caveats" :key="c">{{ c }}</li></ul>
          <p class="r-xs r-muted">{{ an.note }} After: {{ an.after_source }}.</p>
        </template>

        <div class="r-row">
          <button v-if="sel.status === 'proposed' && can('approval.decide')" type="button" class="r-btn r-primary" :disabled="busy !== ''" data-test="wr-approve" @click="step('review')">Approve this proposal</button>
          <button v-if="sel.status === 'approved' && can('approval.decide')" type="button" class="r-btn r-primary" :disabled="busy !== ''" data-test="wr-apply" @click="step('apply')">Apply as a new dataset version</button>
          <RLink v-if="sel.result_dataset_id" to="/records/workspace/data" class="r-btn" data-test="wr-dataset-link">Open the new dataset version</RLink>
        </div>
        <p v-if="sel.status === 'proposed'" class="r-xs r-muted">The person who requested the proposal cannot approve it. The approver then applies it; it becomes a restructuring scenario dataset, not actual payroll.</p>
      </section>
    </template>
  </div>
</template>

<style scoped>
.wr-form { display: grid; gap: 10px; max-width: 560px; }
.wr-sum { display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 12px; margin-bottom: 12px; }
.wr-bad { color: var(--r-err, #b42318); font-weight: 600; }
table { display: block; overflow-x: auto; }
</style>

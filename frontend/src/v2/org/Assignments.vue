<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CTR02 Worker assignments and audience views: assign workers of the latest
// dataset to one contract per month range (no worker on two contracts in
// the same month; the headcount cap is enforced by the server), and preview
// what each audience may see. The principal-employer view lists only the
// workers assigned to that principal employer's site, with identifiers
// masked, and is labelled as a convenience preview, not the register.
import {ref, reactive, computed, onMounted, watch} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api, asList} from '../api.js';
import {route, navigate} from '../router.js';
import {can} from '../nav.js';
import {wctx, loadContext, useUnsaved} from '../workContext.js';
import {periodLabel, dateLabel, sortPeriods} from '../constants.js';
import {errorList} from './ui.js';

const choosing = computed(() => !route.params.contractId || route.params.contractId === 'select');
const contracts = ref([]);
const d = ref(null), aud = ref(null), loading = ref(true), error = ref(null), errs = ref([]), notice = ref(''), busy = ref('');
const period = ref(''), audience = ref('principal_employer'), q = ref('');
const f = reactive({codes: [], from: '', to: ''});
useUnsaved('assignments', 'Worker selection', () => f.codes.length > 0, () => { f.codes = []; });

async function load() {
  loading.value = !d.value; error.value = null;
  try {
    await loadContext();
    if (choosing.value) { contracts.value = asList(await api('/contracts'), 'items'); return; }
    const id = encodeURIComponent(route.params.contractId);
    if (!period.value) period.value = wctx.context.period || '';
    d.value = await api(`/contracts/${id}/assignments`);
    const ps = periods.value;
    if (!period.value || !ps.includes(period.value)) period.value = ps.at(-1) || '';
    if (!f.from) { f.from = period.value; f.to = period.value; }
    await loadAudience();
  } catch (e) { error.value = e; } finally { loading.value = false; }
}
async function loadAudience() {
  if (!period.value) { aud.value = null; return; }
  try { aud.value = await api(`/contracts/${encodeURIComponent(route.params.contractId)}/audience?view=${audience.value}&period=${period.value}`); }
  catch (e) { aud.value = null; error.value = e; }
}
onMounted(load);
watch([period, audience], () => { if (d.value) loadAudience(); });
const c = computed(() => d.value?.contract || {});
const uploadTo = computed(() => {
  const loc = c.value.location_id;
  return '/records/workspace/runs/new/sources' + (loc ? '?location=' + encodeURIComponent(loc) : '');
});
const periods = computed(() => {
  const [a, b] = d.value?.contract_months || [];
  return sortPeriods((d.value?.periods || []).filter(p => (!a || p >= a) && (!b || p <= b)));
});
const needsGuide = computed(() => Boolean(d.value) && (!periods.value.length || !(d.value.candidates || []).length));
const inPeriod = computed(() => (d.value?.items || []).filter(x => x.period_from <= period.value && period.value <= x.period_to));
// "2026-08..2026-09 WO/…" → busy if it overlaps the chosen range
const busyIn = cd => cd.assigned_periods.some(s => { const [r, wo] = [s.split(' ')[0], s.split(' ').slice(1).join(' ')]; const [a, b] = r.split('..'); return a <= (f.to || f.from) && (f.from || f.to) <= b && wo !== undefined; });
const cands = computed(() => (d.value?.candidates || []).filter(x => !q.value || (x.name + ' ' + x.code).toLowerCase().includes(q.value.toLowerCase())));
const free = computed(() => cands.value.filter(x => !busyIn(x)));

async function assign() {
  errs.value = []; notice.value = '';
  if (!f.codes.length) { errs.value = ['Choose at least one worker.']; return; }
  if (!f.from || !f.to || f.to < f.from) { errs.value = ['Choose the months (from ≤ to).']; return; }
  busy.value = 'assign';
  try {
    const r = await api(`/contracts/${encodeURIComponent(route.params.contractId)}/assignments`, {method: 'POST', body: {employee_codes: f.codes, period_from: f.from, period_to: f.to}});
    notice.value = `Assigned ${r.items.length} worker${r.items.length === 1 ? '' : 's'} for ${periodLabel(f.from)}${f.to !== f.from ? ' – ' + periodLabel(f.to) : ''}.`;
    f.codes = []; await load();
  } catch (e) { errs.value = errorList(e); } finally { busy.value = ''; }
}
async function unassign(x) {
  busy.value = x.id; errs.value = [];
  try { await api(`/contracts/${encodeURIComponent(route.params.contractId)}/assignments/${encodeURIComponent(x.id)}`, {method: 'DELETE'}); notice.value = `Removed ${x.employee_name} from this contract.`; await load(); }
  catch (e) { errs.value = errorList(e); } finally { busy.value = ''; }
}
</script>

<template>
  <div>
    <template v-if="choosing">
      <div class="r-page-head"><div><p class="r-eyebrow">Contractor sites</p><h1>Worker assignments and audience views</h1><p>Choose a contract to review its workers.</p></div></div>
      <ApiAlert :error="error" @dismiss="error = null" />
      <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <div v-else-if="!contracts.length" class="r-card r-empty"><strong>No contracts yet.</strong><RLink to="/records/workspace/contracts" class="r-btn r-primary">Add a contract</RLink></div>
      <div v-else class="o-card-grid"><section v-for="x in contracts" :key="x.id" class="r-card o-card"><h2>{{ x.principal_employer_name }}</h2><p class="r-small r-m0">{{ x.location_name }} · <span class="r-mono">{{ x.work_order }}</span></p>
        <div class="o-row"><span>Assigned</span><span>{{ x.assigned }} / {{ x.headcount_cap }}</span></div>
        <div class="o-foot"><RLink :to="'/records/workspace/contracts/' + encodeURIComponent(x.id) + '/assignments'" class="r-btn r-primary r-sm">Open assignments</RLink></div></section></div>
    </template>
    <template v-else>
      <ApiAlert :error="error" @dismiss="error = null" />
      <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading assignments…</p>
      <template v-else-if="d">
        <div class="r-page-head">
          <div><p class="r-eyebrow">Contractor sites · <RLink to="/records/workspace/contracts">Contracts</RLink></p><h1>{{ c.principal_employer_name }} · {{ c.location_name }}</h1>
            <div class="o-meta"><span class="r-mono">{{ c.work_order }}</span><span>{{ dateLabel(c.start_date) }} – {{ dateLabel(c.end_date) }}</span><span>Cap {{ c.headcount_cap }}</span><span>Workers from {{ d.dataset_name || 'no dataset yet' }}</span></div></div>
          <label v-if="periods.length" class="r-field" style="min-width:200px"><span>Month</span><select id="as-period" v-model="period" data-test="as-period"><option v-for="p in periods" :key="p" :value="p">{{ periodLabel(p) }}</option></select></label>
        </div>
        <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
        <div v-if="errs.length" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div><strong>Not assigned.</strong><ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div></div>
        <div class="o-two">
          <section class="r-card r-flush" aria-labelledby="as-cur">
            <div class="r-card-head"><h2 id="as-cur">Assigned in {{ periodLabel(period) }} ({{ inPeriod.length }} of {{ c.headcount_cap }})</h2></div>
            <div v-if="!inPeriod.length" class="r-empty">Nobody is assigned to this contract for {{ periodLabel(period) }}.</div>
            <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Assigned workers"><table class="r-table" data-test="assigned">
              <thead><tr><th scope="col">Worker</th><th scope="col">Months</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
              <tbody><tr v-for="x in inPeriod" :key="x.id"><td><strong>{{ x.employee_name }}</strong><span class="o-sub r-mono">{{ x.employee_code }}</span><span v-if="x.concurrent" class="r-badge r-err">Concurrent assignment</span></td>
                <td class="r-small">{{ periodLabel(x.period_from) }}<template v-if="x.period_to !== x.period_from"> – {{ periodLabel(x.period_to) }}</template></td>
                <td><button v-if="can('assignment.write')" type="button" class="r-btn r-sm r-danger" :disabled="busy === x.id" @click="unassign(x)">Remove</button></td></tr></tbody>
            </table></div>
          </section>
          <section v-if="needsGuide" class="r-card" data-test="assign-guide" aria-labelledby="as-guide">
            <h2 id="as-guide">Nothing to assign yet</h2>
            <p>Do these in order. The Month, From and To lists stay empty until a payroll file covers this contract.</p>
            <ol class="r-small">
              <li><strong>Site.</strong> <RLink to="/records/workspace/locations">Add {{ c.location_name || 'the site' }}</RLink> if it is not already under Establishments and locations.</li>
              <li><strong>Contract.</strong> This contract ({{ c.work_order || 'the work order' }}) is the link between that site and your workers. <RLink :to="'/records/workspace/contracts/' + encodeURIComponent(c.id || '')">Open the contract</RLink>.</li>
              <li><strong>Payroll upload.</strong> <RLink :to="uploadTo" data-test="assign-upload">Upload payroll for {{ c.location_name || 'this site' }}</RLink>. Workers come from that file, not from the contract alone.</li>
              <li><strong>Assign.</strong> Come back here and put those workers on this contract for the months they work the site.</li>
            </ol>
          </section>
          <form v-else-if="can('assignment.write')" class="r-card" novalidate aria-label="Assign workers" @submit.prevent="assign">
            <h2>Assign workers</h2>
            <div class="r-form-grid">
              <label class="r-field"><span>From</span><select id="as-from" v-model="f.from"><option v-for="p in periods" :key="p" :value="p">{{ periodLabel(p) }}</option></select></label>
              <label class="r-field"><span>To</span><select id="as-to" v-model="f.to"><option v-for="p in periods" :key="p" :value="p">{{ periodLabel(p) }}</option></select></label>
            </div>
            <label class="r-field r-section-sm"><span class="r-sr">Search workers</span><input v-model="q" type="search" placeholder="Search workers" /></label>
            <div class="r-section-sm" style="max-height:320px;overflow:auto" role="group" aria-label="Workers">
              <label v-for="x in cands" :key="x.code" class="r-check" style="display:flex;padding:6px 0;border-bottom:1px solid var(--r-rule)" :title="busyIn(x) ? 'Already on a contract in these months: ' + x.assigned_periods.join('; ') : ''">
                <input type="checkbox" :value="x.code" v-model="f.codes" :disabled="busyIn(x)" :data-test="'cand-' + x.code" />
                <span>{{ x.name }} <span class="r-xs r-muted r-mono">{{ x.code }}</span><span class="o-sub">{{ x.designation }}<template v-if="x.at_site"> · works at this site</template><template v-if="busyIn(x)"> · already assigned in these months</template></span></span>
              </label>
            </div>
            <p class="r-xs r-muted">{{ free.length }} free of {{ cands.length }} shown. A worker on another contract in the same month cannot be added.</p>
            <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="busy === 'assign' || !f.codes.length" :title="f.codes.length ? '' : 'Choose workers first'" data-test="assign">{{ busy === 'assign' ? 'Assigning…' : 'Assign ' + (f.codes.length || '') + ' worker' + (f.codes.length === 1 ? '' : 's') }}</button></div>
          </form>
        </div>
        <section class="r-card r-flush r-section" aria-labelledby="as-aud">
          <div class="r-card-head"><h2 id="as-aud">Audience view · {{ periodLabel(period) }}</h2>
            <div class="o-chips" role="radiogroup" aria-label="Audience"><label class="o-chip" :class="{on: audience === 'principal_employer'}"><input type="radio" value="principal_employer" v-model="audience" name="aud" data-test="aud-pe" /> Principal employer</label><label class="o-chip" :class="{on: audience === 'contractor'}"><input type="radio" value="contractor" v-model="audience" name="aud" /> Contractor (full)</label></div></div>
          <div v-if="aud" class="r-card-body">
            <p class="o-label-strip" :class="aud.view === 'principal_employer' ? 'redacted' : 'full'" data-test="aud-label">{{ aud.label }}</p>
            <p v-if="aud.redacted_fields.length" class="r-xs r-muted">Redacted: {{ aud.redacted_fields.join(', ') }}.</p>
            <div class="r-table-wrap" tabindex="0" role="region" aria-label="Audience view"><table class="r-table" data-test="aud-table">
              <thead><tr><th scope="col">Worker</th><th scope="col">Designation</th><th scope="col">UAN</th><th scope="col">ESI no.</th><th v-if="aud.view === 'contractor'" scope="col">Date of birth</th><th scope="col" class="o-num">Days worked</th><th v-if="aud.view === 'contractor'" scope="col" class="o-num">Gross</th><th scope="col" class="o-num">Net paid</th><th scope="col">Paid on</th></tr></thead>
              <tbody><tr v-for="r in aud.items" :key="r.code"><td><strong>{{ r.name }}</strong><span class="o-sub r-mono">{{ r.code }}</span></td><td class="r-small">{{ r.designation || '—' }}</td><td class="r-mono r-small">{{ r.uan || '—' }}</td><td class="r-mono r-small">{{ r.esi_no || '—' }}</td>
                <td v-if="aud.view === 'contractor'" class="r-small">{{ r.dob || '—' }}</td><td class="o-num">{{ r.days_worked || '—' }}</td><td v-if="aud.view === 'contractor'" class="o-num">{{ r.gross || '—' }}</td><td class="o-num">{{ r.net_paid || '—' }}</td><td class="r-small">{{ r.payment_date || '—' }}</td></tr>
                <tr v-if="!aud.items.length"><td :colspan="aud.view === 'contractor' ? 9 : 7" class="r-empty">No workers assigned to this site for {{ periodLabel(period) }}.</td></tr></tbody>
            </table></div>
          </div>
        </section>
      </template>
    </template>
  </div>
</template>

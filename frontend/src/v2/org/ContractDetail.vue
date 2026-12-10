<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Contract detail: /records/workspace/contracts/:contractId. The list route is
// /contracts and assignments are /contracts/:id/assignments; this path used
// to miss the router and fall through to the Records home page.
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {route} from '../router.js';
import {can} from '../nav.js';
import {dateLabel, periodLabel, num} from '../constants.js';
import {errorList} from './ui.js';

const LIC = {clra_licence: 'CLRA contractor licence', pe_registration: 'Principal employer CLRA registration', bocw_registration: 'BOCW registration', ismw_licence: 'Inter-State Migrant Workmen licence'};
const STATUS = {active: ['Active', 'r-ok'], upcoming: ['Upcoming', 'r-info'], expired: ['Expired', 'r-err']};

const c = ref(null);
const assignments = ref([]);
const loading = ref(true);
const error = ref(null);
const notice = ref('');
const errs = ref([]);
const busy = ref(false);
const licence = ref('');
const showLicence = ref(false);

const id = computed(() => route.params.contractId || '');
const clra = computed(() => String(c.value?.licences?.clra_licence || '').trim());
const clraMissing = computed(() => !clra.value);
const uploadTo = computed(() => {
  const loc = c.value?.location_id;
  return '/records/workspace/runs/new/sources' + (loc ? '?location=' + encodeURIComponent(loc) : '');
});
const next = computed(() => {
  if (!c.value) return null;
  if (clraMissing.value) return {title: 'Add the CLRA licence', detail: 'The contract has no CLRA licence number. Add it before registers for this site print a licence.', action: 'licence'};
  if (!assignments.value.length) return {title: 'Upload payroll, then assign workers', detail: 'Order of work: the site, then this contract, then a payroll upload for the site, then assign workers here.', action: 'upload'};
  if ((c.value.assigned || 0) < (c.value.headcount_cap || 0)) return {title: 'Assign the remaining workers', detail: `${num(c.value.assigned)} of ${num(c.value.headcount_cap)} workers are on this contract for the current month.`, action: 'assign'};
  return {title: 'Review the assignments', detail: 'The headcount cap is filled for the current month. Open assignments to check the audience view.', action: 'assign'};
});

async function load() {
  loading.value = !c.value;
  error.value = null;
  try {
    const key = encodeURIComponent(id.value);
    const [contract, asg] = await Promise.all([
      api(`/contracts/${key}`),
      api(`/contracts/${key}/assignments`).catch(() => null),
    ]);
    c.value = contract;
    assignments.value = asg?.items || [];
    licence.value = contract?.licences?.clra_licence || '';
    if (!String(contract?.licences?.clra_licence || '').trim()) showLicence.value = true;
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
onMounted(load);

async function saveLicence() {
  errs.value = [];
  notice.value = '';
  const number = licence.value.trim();
  if (!number) { errs.value = ['Enter the CLRA licence number.']; return; }
  busy.value = true;
  const cur = c.value;
  const licences = {...(cur.licences || {}), clra_licence: number};
  const body = {
    principal_employer_name: cur.principal_employer_name,
    principal_employer_address: cur.principal_employer_address,
    location_id: cur.location_id,
    work_order: cur.work_order,
    nature_of_work: cur.nature_of_work || '',
    start_date: cur.start_date,
    end_date: cur.end_date,
    headcount_cap: Number(cur.headcount_cap),
    licences,
    version: cur.version,
  };
  try {
    c.value = await api(`/contracts/${encodeURIComponent(id.value)}`, {method: 'PUT', body});
    licence.value = c.value?.licences?.clra_licence || number;
    notice.value = `CLRA licence ${licence.value} saved on this contract.`;
    showLicence.value = false;
  } catch (e) { errs.value = errorList(e); }
  finally { busy.value = false; }
}
</script>

<template>
  <div>
    <div class="r-page-head">
      <div>
        <p class="r-eyebrow">Contractor sites · <RLink to="/records/workspace/contracts">Contracts</RLink></p>
        <h1>{{ c?.principal_employer_name || 'Contract' }}</h1>
        <p v-if="c">{{ c.location_name || 'Site' }}<template v-if="c.location_city"> · {{ c.location_city }}</template></p>
      </div>
      <RLink v-if="c" :to="'/records/workspace/contracts/' + encodeURIComponent(c.id) + '/assignments'" class="r-btn r-primary">Assignments</RLink>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading contract…</p>
    <section v-else-if="error && !c" class="r-card r-empty" data-test="contract-error">
      <strong>This contract could not be loaded.</strong>
      <button type="button" class="r-btn" @click="load">Retry</button>
    </section>
    <template v-else-if="c">
      <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
      <section class="r-card r-section-b" aria-labelledby="cd-facts" data-test="contract-detail">
        <div class="r-spread"><h2 id="cd-facts" class="r-m0">Contract</h2><span class="r-badge" :class="STATUS[c.status]?.[1]">{{ STATUS[c.status]?.[0] || c.status }}</span></div>
        <dl class="o-kv r-section-sm">
          <div><dt>Principal employer</dt><dd>{{ c.principal_employer_name }}</dd></div>
          <div><dt>Address</dt><dd>{{ c.principal_employer_address || '—' }}</dd></div>
          <div><dt>Site</dt><dd>{{ c.location_name || '—' }}<template v-if="c.location_city"> · {{ c.location_city }}</template></dd></div>
          <div><dt>Work order</dt><dd class="r-mono">{{ c.work_order }}</dd></div>
          <div><dt>Nature of work</dt><dd>{{ c.nature_of_work || '—' }}</dd></div>
          <div><dt>Dates</dt><dd>{{ dateLabel(c.start_date) }} – {{ dateLabel(c.end_date) }}</dd></div>
          <div><dt>Headcount</dt><dd>{{ num(c.assigned) }} used of {{ num(c.headcount_cap) }} cap</dd></div>
          <div><dt>CLRA licence</dt><dd data-test="clra-status">{{ clra || 'Not recorded' }} <span class="r-badge" :class="clraMissing ? 'r-warn' : 'r-ok'">{{ clraMissing ? 'Missing' : 'Recorded' }}</span></dd></div>
        </dl>
        <p v-if="Object.keys(c.licences || {}).filter(k => k !== 'clra_licence' && c.licences[k]).length" class="r-small r-muted">Other licences: {{ Object.entries(c.licences).filter(([k, v]) => k !== 'clra_licence' && v).map(([k, v]) => (LIC[k] || k) + ' ' + v).join(' · ') }}</p>
        <p v-for="i in (c.issues || []).filter(x => !String(x).includes('CLRA'))" :key="i" class="r-small">⚠ {{ i }}</p>
      </section>

      <section v-if="clraMissing || showLicence" class="r-card r-section-b" aria-labelledby="cd-lic" data-test="clra-add">
        <h2 id="cd-lic">{{ clraMissing ? 'No CLRA licence number recorded' : 'CLRA licence' }}</h2>
        <p class="r-small">A contractor site prints this number on the CLRA registers. Add it here.</p>
        <form v-if="can('contract.write')" class="r-form-grid" @submit.prevent="saveLicence">
          <label class="r-field"><span>CLRA licence number</span><input id="cd-clra" v-model="licence" data-test="clra-input" autocomplete="off" /></label>
          <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="busy" data-test="clra-save">{{ busy ? 'Saving…' : 'Save licence' }}</button></div>
        </form>
        <p v-else class="r-small r-muted">Your role can see this contract but not change the licence. Ask an administrator to add it.</p>
        <div v-if="errs.length" class="r-alert r-err" role="alert"><ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div>
      </section>

      <section class="r-card r-flush r-section-b" aria-labelledby="cd-asg">
        <div class="r-card-head"><h2 id="cd-asg">Assignments</h2><span class="r-badge">{{ assignments.length }}</span></div>
        <p v-if="!assignments.length" class="r-empty">No workers are assigned to this contract yet.</p>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Assignments on this contract"><table class="r-table" data-test="contract-assignments">
          <thead><tr><th scope="col">Worker</th><th scope="col">Months</th></tr></thead>
          <tbody><tr v-for="x in assignments" :key="x.id"><td><strong>{{ x.employee_name }}</strong><span class="o-sub r-mono">{{ x.employee_code }}</span></td>
            <td class="r-small">{{ periodLabel(x.period_from) }}<template v-if="x.period_to && x.period_to !== x.period_from"> – {{ periodLabel(x.period_to) }}</template></td></tr></tbody>
        </table></div>
      </section>

      <section v-if="next" class="r-card" aria-labelledby="cd-next" data-test="contract-next">
        <h2 id="cd-next">Next</h2>
        <p><strong>{{ next.title }}</strong></p>
        <p class="r-small">{{ next.detail }}</p>
        <div class="r-row">
          <button v-if="next.action === 'licence' && can('contract.write')" type="button" class="r-btn r-primary" @click="showLicence = true">Add the licence</button>
          <RLink v-if="next.action === 'upload'" :to="uploadTo" class="r-btn r-primary">Upload payroll for this site</RLink>
          <RLink v-if="next.action === 'assign' || next.action === 'upload'" :to="'/records/workspace/contracts/' + encodeURIComponent(c.id) + '/assignments'" class="r-btn">Open assignments</RLink>
        </div>
      </section>
    </template>
  </div>
</template>

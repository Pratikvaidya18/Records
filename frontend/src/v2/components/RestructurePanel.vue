<script setup>
// Platinum: Code on Wages s.2(y) 50% analysis (POST /restructure). Proposals only.
import {ref, watch, computed} from 'vue';
import RLink from './RLink.vue';
import ApiAlert from './ApiAlert.vue';
import ProvBadge from './ProvBadge.vue';
import WagesRestructure from './WagesRestructure.vue';
import {api} from '../api.js';
import {hasTier} from '../store.js';
import {periodLabel} from '../constants.js';

const props = defineProps({datasetId: {type: String, default: ''}, periods: {type: Array, default: () => []}});
const period = ref('');
const report = ref(null);
const error = ref(null);
const busy = ref(false);
watch(() => props.periods, ps => { if (!ps.includes(period.value)) period.value = ps.at(-1) || ''; }, {immediate: true});
watch(() => props.datasetId, () => { report.value = null; });
const allowed = computed(() => hasTier('platinum'));
const reason = computed(() => !allowed.value ? 'Restructuring analysis is part of the Platinum plan.' : !props.datasetId ? 'Choose a dataset above.' : !period.value ? 'Choose a period.' : '');

async function run() {
  if (reason.value) return;
  busy.value = true; error.value = null; report.value = null;
  try { report.value = await api('/restructure', {method: 'POST', body: {dataset_id: props.datasetId, period: period.value}}); }
  catch (e) { error.value = e; }
  finally { busy.value = false; }
}
const SUMMARY_LABEL = {employees: 'Employees analysed', affected: 'Employees affected', employer_pf_delta: 'Employer PF change / month', total_excess: 'Total excess over 50%'};
</script>

<template>
  <section class="r-card r-restr" aria-labelledby="r-restr-h">
    <div class="r-spread">
      <div>
        <h2 id="r-restr-h">Wage restructuring <span class="r-badge r-accent">Platinum</span></h2>
        <p class="r-small r-muted r-m0">Code on Wages s.2(y): when excluded allowances exceed 50% of total remuneration, the excess is added back to “wages”. See the PF, ESI and gratuity base impact per employee, with a proposed restructure.</p>
      </div>
    </div>
    <div class="r-row r-restr-form">
      <label class="r-field"><span>Period</span>
        <select v-model="period" :disabled="!periods.length"><option v-for="p in periods" :key="p" :value="p">{{ periodLabel(p) }}</option></select></label>
      <button type="button" class="r-btn r-primary" :disabled="!!reason || busy" @click="run">{{ busy ? 'Analysing…' : 'Run restructure analysis' }}</button>
      <span v-if="reason" class="r-small r-muted">{{ reason }} <RLink v-if="!allowed" to="/records/workspace/billing">Upgrade</RLink></span>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <WagesRestructure :dataset-id="datasetId" :period="period" :affected="report ? Number(report.summary?.employees_with_excess || 0) : null" @imported="run" />
    <template v-if="report">
      <div class="r-alert r-warn r-restr-caveat" role="note">
        <span class="r-alert-icon" aria-hidden="true">!</span>
        <div><strong>Proposals only.</strong> Review with your compliance and payroll advisers before changing any salary structure.
          <ul v-if="report.caveats?.length"><li v-for="c in report.caveats" :key="c">{{ c }}</li></ul></div>
      </div>
      <p class="r-small">Rule: <ProvBadge :rule="report.rule" /> {{ report.rule?.source }} · Period {{ periodLabel(report.period) }}</p>
      <dl v-if="report.summary && Object.keys(report.summary).length" class="r-dl">
        <div v-for="(v, k) in report.summary" :key="k"><dt>{{ SUMMARY_LABEL[k] || k.replace(/_/g, ' ') }}</dt><dd>{{ v }}</dd></div>
      </dl>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Restructure per employee">
        <table class="r-table">
          <thead><tr><th scope="col">Employee</th><th scope="col" class="r-num">Total remuneration</th><th scope="col" class="r-num">Wages as paid</th><th scope="col" class="r-num">Exclusions</th><th scope="col" class="r-num">Excess over 50%</th><th scope="col" class="r-num">Wages per Code</th><th scope="col" class="r-num">PF base now</th><th scope="col" class="r-num">PF base per Code</th><th scope="col" class="r-num">Employer PF Δ</th><th scope="col">Proposal</th></tr></thead>
          <tbody>
            <tr v-for="l in report.employees || []" :key="l.employee" :class="{'r-unbound': Number(l.excess_over_50pct) > 0}">
              <td class="r-mono">{{ l.employee }}</td><td class="r-num">{{ l.total_remuneration }}</td><td class="r-num">{{ l.wages_as_paid }}</td><td class="r-num">{{ l.exclusions }}</td>
              <td class="r-num"><strong>{{ l.excess_over_50pct }}</strong></td><td class="r-num">{{ l.wages_per_code }}</td><td class="r-num">{{ l.pf_base_now }}</td><td class="r-num">{{ l.pf_base_per_code }}</td><td class="r-num">{{ l.employer_pf_delta }}</td>
              <td class="r-small">{{ l.proposal || '—' }}</td>
            </tr>
            <tr v-if="!report.employees?.length"><td colspan="10" class="r-empty">No employees in this period.</td></tr>
          </tbody>
        </table>
      </div>
    </template>
  </section>
</template>

<style>
.r-restr-form{margin:14px 0;align-items:flex-end}
.r-restr-form .r-field{min-width:180px}
.r-restr-caveat{margin:12px 0}
.r-restr-caveat ul{margin:6px 0 0}
</style>

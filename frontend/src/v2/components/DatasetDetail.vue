<script setup>
import {ref, computed, onMounted, watch} from 'vue';
import RLink from './RLink.vue';
import ApiAlert from './ApiAlert.vue';
import {api} from '../api.js';
import {locationName} from '../store.js';
import {num, dec, periodLabel, sortPeriods, dateLabel} from '../constants.js';
import {datasetCoverage} from '../review.js';
const cov = ref(null); // month coverage per site (no-upload months flagged)

const props = defineProps({id: {type: String, required: true}, embedded: {type: Boolean, default: false}});
const ds = ref(null);
const error = ref(null);
const tab = ref('employees');
const q = ref('');
const loc = ref('');
const period = ref('');
const page = ref(0);
const PAGE = 50;

onMounted(async () => {
  try {
    ds.value = await api(`/datasets/${encodeURIComponent(props.id)}`);
    period.value = sortPeriods(ds.value?.periods).at(-1) || '';
  } catch (e) { error.value = e; }
  try { cov.value = await datasetCoverage(props.id); } catch { cov.value = null; }
});
watch([q, loc, period, tab], () => { page.value = 0; });

const locIds = computed(() => [...new Set((ds.value?.employees || []).map(e => e.location_id))]);
const empByCode = computed(() => Object.fromEntries((ds.value?.employees || []).map(e => [e.code, e])));
const match = (text) => !q.value || text.toLowerCase().includes(q.value.toLowerCase());
const employees = computed(() => (ds.value?.employees || []).filter(e => (!loc.value || e.location_id === loc.value) && match([e.code, e.name, e.designation, e.uan, e.department].join(' '))));
const months = computed(() => (ds.value?.months || []).filter(m => m.period === period.value && (!loc.value || m.location_id === loc.value) && match([m.employee_code, empByCode.value[m.employee_code]?.name].join(' '))));
const rows = computed(() => tab.value === 'employees' ? employees.value : months.value);
const pageRows = computed(() => rows.value.slice(page.value * PAGE, (page.value + 1) * PAGE));
const pages = computed(() => Math.max(1, Math.ceil(rows.value.length / PAGE)));
const periodCounts = computed(() => (ds.value?.months || []).reduce((m, r) => (m[r.period] = (m[r.period] || 0) + 1, m), {}));
const sumMap = m => Object.values(m || {}).filter(v => v !== '').length;
</script>

<template>
  <div>
    <p v-if="!embedded" class="r-small"><RLink to="/records/workspace/data">← All datasets</RLink></p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="!ds && !error" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading dataset…</p>
    <template v-if="ds">
      <div class="r-page-head">
        <div>
          <h1>{{ ds.name }} <span v-if="ds.origin === 'sample'" class="r-demo-chip">Synthetic demo data</span></h1>
          <p>{{ num(ds.employees?.length) }} employees · {{ num(ds.months?.length) }} month records · created {{ dateLabel(ds.created_at) }}<template v-if="ds.source_hash"> · source <span class="r-mono" :title="ds.source_hash">{{ ds.source_hash.slice(0, 12) }}…</span></template></p>
        </div>
        <div v-if="!embedded" class="r-row">
          <RLink :to="'/records/workspace/runs/new/validation?dataset=' + encodeURIComponent(ds.id)" class="r-btn">Validate</RLink>
          <RLink :to="'/records/workspace/runs/new/documents?dataset=' + encodeURIComponent(ds.id)" class="r-btn r-primary">Generate registers</RLink>
        </div>
      </div>
      <div class="r-period-strip" role="list" aria-label="Periods in this dataset">
        <span v-for="p in sortPeriods(ds.periods)" :key="p" role="listitem" class="r-badge r-outline">{{ periodLabel(p) }} · {{ periodCounts[p] || 0 }} records</span>
      </div>

      <details v-if="cov?.sites?.length" class="r-section-b" data-test="ds-coverage" :open="cov.no_upload_count > 0">
        <summary class="r-small">Month coverage<span v-if="cov.no_upload_count" class="r-badge r-err r-xs" data-test="ds-no-upload"> {{ cov.no_upload_count }} site-month(s) with no upload</span><span v-else class="r-badge r-ok r-xs"> every month has data</span></summary>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Month coverage"><table class="r-table r-small">
          <thead><tr><th scope="col">Site</th><th v-for="p in cov.periods" :key="p" scope="col">{{ periodLabel(p) }}</th></tr></thead>
          <tbody><tr v-for="st in cov.sites" :key="st.location_id"><td>{{ st.location_name }}</td>
            <td v-for="m in st.months" :key="m.period" :data-cov="st.location_id + '|' + m.period"><span v-if="m.status === 'uploaded'" class="r-badge r-ok r-xs" :title="m.employees + ' employee(s)'">{{ m.rows }} rows</span><span v-else class="r-badge r-err r-xs">No upload</span></td></tr></tbody>
        </table></div>
        <p class="r-xs r-muted">{{ cov.note }}</p>
      </details>

      <div class="r-card r-flush">
        <div class="r-card-head r-ds-tools">
          <div class="r-tabs" role="tablist" aria-label="Dataset view">
            <button type="button" role="tab" :aria-selected="tab === 'employees'" :class="{on: tab === 'employees'}" @click="tab = 'employees'">Employees</button>
            <button type="button" role="tab" :aria-selected="tab === 'months'" :class="{on: tab === 'months'}" @click="tab = 'months'">Months by period</button>
          </div>
          <div class="r-row r-ds-filters">
            <label class="r-field"><span class="r-sr">Search</span><input v-model="q" type="search" placeholder="Search code, name, UAN…" aria-label="Search employees" /></label>
            <label class="r-field"><span class="r-sr">Location</span>
              <select v-model="loc" aria-label="Filter by location"><option value="">All locations</option><option v-for="l in locIds" :key="l" :value="l">{{ locationName(l) }}</option></select></label>
            <label v-if="tab === 'months'" class="r-field"><span class="r-sr">Period</span>
              <select v-model="period" aria-label="Wage period"><option v-for="p in sortPeriods(ds.periods)" :key="p" :value="p">{{ periodLabel(p) }}</option></select></label>
          </div>
        </div>
        <p class="r-xs r-muted r-card-body r-count" role="status" aria-live="polite">{{ num(rows.length) }} {{ tab === 'employees' ? 'employees' : 'month records' }} match<template v-if="pages > 1"> · page {{ page + 1 }} of {{ pages }}</template></p>
        <div class="r-table-wrap" tabindex="0" role="region" :aria-label="tab === 'employees' ? 'Employees table' : 'Month records table'">
          <table v-if="tab === 'employees'" class="r-table">
            <thead><tr><th scope="col">Code</th><th scope="col">Name</th><th scope="col">Location</th><th scope="col">Designation</th><th scope="col">Gender</th><th scope="col">DOJ</th><th scope="col">DOL</th><th scope="col">Category</th><th scope="col">Engaged via</th><th scope="col">UAN</th><th scope="col">ESI No.</th></tr></thead>
            <tbody>
              <tr v-for="e in pageRows" :key="e.code + e.location_id">
                <td class="r-mono">{{ e.code }}</td><td><strong>{{ e.name }}</strong><br><span v-if="e.father_or_spouse" class="r-xs r-muted">{{ e.father_or_spouse }}</span></td>
                <td>{{ locationName(e.location_id) }}</td><td>{{ e.designation || '—' }}</td><td>{{ e.gender || '—' }}</td><td class="r-nowrap">{{ e.doj || '—' }}</td><td class="r-nowrap">{{ e.dol || '—' }}</td>
                <td>{{ e.skill_category?.replace('_', ' ') || '—' }}</td><td>{{ e.engaged_via || '—' }}</td>
                <td><span v-if="e.uan" class="r-mono">{{ e.uan }}</span><span v-else class="r-badge r-warn">not supplied</span></td>
                <td><span v-if="e.esi_no" class="r-mono">{{ e.esi_no }}</span><span v-else class="r-muted">—</span></td>
              </tr>
              <tr v-if="!pageRows.length"><td colspan="11" class="r-empty">No employees match.</td></tr>
            </tbody>
          </table>
          <table v-else class="r-table">
            <thead><tr><th scope="col">Employee</th><th scope="col">Location</th><th scope="col" class="r-num">Rate</th><th scope="col" class="r-num">Days payable</th><th scope="col" class="r-num">Days worked</th><th scope="col" class="r-num">OT hrs</th><th scope="col" class="r-num">Gross</th><th scope="col" class="r-num">Deductions</th><th scope="col" class="r-num">Net paid</th><th scope="col">Components</th><th scope="col">Paid on</th></tr></thead>
            <tbody>
              <tr v-for="m in pageRows" :key="m.employee_code + m.location_id + m.period">
                <td><span class="r-mono">{{ m.employee_code }}</span> {{ empByCode[m.employee_code]?.name }}</td>
                <td>{{ locationName(m.location_id) }}</td>
                <td class="r-num">{{ dec(m.rate_of_wages) }}<span v-if="m.rate_basis" class="r-xs r-muted"> /{{ m.rate_basis }}</span></td>
                <td class="r-num">{{ dec(m.days_payable) }}</td><td class="r-num">{{ dec(m.days_worked) }}</td><td class="r-num">{{ dec(m.ot_hours) }}</td>
                <td class="r-num"><strong>{{ dec(m.gross) }}</strong></td><td class="r-num">{{ dec(m.total_deductions) }}</td><td class="r-num"><strong>{{ dec(m.net_paid) }}</strong></td>
                <td class="r-xs r-muted">{{ sumMap(m.earnings) }} earnings · {{ sumMap(m.deductions) }} deductions<template v-if="m.fines?.length || m.advances?.length || m.damages?.length"> · events</template></td>
                <td class="r-nowrap">{{ m.payment_date || '—' }}</td>
              </tr>
              <tr v-if="!pageRows.length"><td colspan="11" class="r-empty">No month records match.</td></tr>
            </tbody>
          </table>
        </div>
        <div v-if="pages > 1" class="r-pager">
          <button type="button" class="r-btn r-sm" :disabled="page === 0" @click="page--">Previous</button>
          <span class="r-small">Page {{ page + 1 }} of {{ pages }}</span>
          <button type="button" class="r-btn r-sm" :disabled="page >= pages - 1" @click="page++">Next</button>
        </div>
      </div>
    </template>
  </div>
</template>

<style>
.r-period-strip{display:flex;gap:6px;flex-wrap:wrap;margin-bottom:14px}
.r-tabs{display:flex;gap:4px;background:var(--r-surface);padding:4px;border-radius:var(--r-radius);border:1px solid var(--r-rule)}
.r-tabs button{border:0;background:none;padding:0 14px;min-height:36px;border-radius:var(--r-radius-sm);font-weight:600;font-size:var(--r-fs-sm);color:var(--r-text-2)}
.r-tabs button.on{background:#fff;color:var(--r-text);box-shadow:var(--r-shadow-1)}
.r-ds-filters .r-field input,.r-ds-filters .r-field select{min-height:38px;font-size:var(--r-fs-sm)}
.r-count{margin:0;padding-top:8px;padding-bottom:8px}
.r-pager{display:flex;justify-content:flex-end;align-items:center;gap:12px;padding:12px 20px;border-top:1px solid var(--r-rule)}
</style>

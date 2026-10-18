<script setup>
import {ref, computed, onMounted, watch} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import DatasetDetail from '../components/DatasetDetail.vue';
import {api} from '../api.js';
import {route, setQuery} from '../router.js';
import {store, refreshDatasets, refreshLocations} from '../store.js';
import {num, dateLabel, sortPeriods} from '../constants.js';

const file = ref(null);
const fileInput = ref(null);
const uploading = ref(false);
const uploadErrors = ref([]);
const error = ref(null);
const notice = ref('');
const loading = ref(true);
const selected = computed(() => typeof route.query.dataset === 'string' ? route.query.dataset : '');

onMounted(async () => {
  try { await Promise.all([refreshDatasets(), refreshLocations()]); } catch (e) { error.value = e; }
  finally { loading.value = false; }
});

function pick(e) { file.value = e.target.files?.[0] || null; uploadErrors.value = []; notice.value = ''; }
const tooBig = computed(() => file.value && file.value.size > 25 * 1024 * 1024);
const badType = computed(() => file.value && !/\.(xlsx|csv)$/i.test(file.value.name));

async function upload() {
  if (!file.value || tooBig.value || badType.value) return;
  uploading.value = true; error.value = null; uploadErrors.value = []; notice.value = '';
  const form = new FormData();
  form.append('file', file.value, file.value.name);
  try {
    const ds = await api('/datasets/upload', {method: 'POST', form});
    notice.value = `Uploaded ${ds?.name || file.value.name}: ${num(ds?.employee_count)} employees, ${(ds?.periods || []).length} period(s).`;
    file.value = null; if (fileInput.value) fileInput.value.value = '';
    await Promise.all([refreshDatasets(), refreshLocations()]);
    if (ds?.id) setQuery({dataset: ds.id});
  } catch (e) {
    if (e.status === 422 && Array.isArray(e.body?.errors)) uploadErrors.value = e.body.errors;
    else error.value = e;
  } finally { uploading.value = false; }
}
watch(selected, () => { notice.value = ''; });
</script>

<template>
  <div>
    <template v-if="!selected">
      <div class="r-page-head">
        <div><h1>Data</h1><p>Workforce datasets: employees, monthly wages, attendance and events. Blank cells stay “not supplied”; they are never read as zero.</p></div>
      </div>
      <ApiAlert :error="error" @dismiss="error = null" />
      <div class="r-data-top">
        <section class="r-card" aria-labelledby="r-up-h">
          <h2 id="r-up-h">Upload a dataset</h2>
          <ol class="r-small r-muted r-up-steps">
            <li><a href="/api/v2/templates/input.xlsx" download>Download the Records input template</a> (sheets: Locations, Employees, Monthly, Attendance, Events).</li>
            <li>Fill it from your payroll and attendance exports.</li>
            <li>Upload the .xlsx (or a .csv in the same layout).</li>
          </ol>
          <form class="r-up-form" @submit.prevent="upload">
            <label class="r-field"><span>Workbook</span><input ref="fileInput" type="file" accept=".xlsx,.csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,text/csv" @change="pick" aria-describedby="r-up-hint" /></label>
            <p id="r-up-hint" class="r-xs r-muted">
              <template v-if="badType"><span class="r-field-error">Choose an .xlsx or .csv file.</span></template>
              <template v-else-if="tooBig"><span class="r-field-error">This file is larger than 25 MB.</span></template>
              <template v-else-if="file">{{ file.name }} · {{ (file.size / 1024).toFixed(0) }} KB</template>
              <template v-else>No file chosen.</template>
            </p>
            <button type="submit" class="r-btn r-primary" :disabled="!file || uploading || tooBig || badType">{{ uploading ? 'Uploading…' : 'Upload and check' }}</button>
          </form>
          <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
        </section>
        <section class="r-card r-soft-card" aria-labelledby="r-classic-h">
          <h2 id="r-classic-h">Client file in another layout?</h2>
          <p class="r-small r-muted">For arbitrary payroll workbooks, use the classic mapping workspace to map columns field by field, review findings and keep reusable client mapping templates.</p>
          <RLink to="/app/classic" class="r-btn">Open classic mapping workspace</RLink>
        </section>
      </div>

      <section v-if="uploadErrors.length" class="r-card r-flush r-section r-up-errors" aria-labelledby="r-ue-h">
        <div class="r-card-head"><h2 id="r-ue-h">The file was not accepted: {{ uploadErrors.length }} problem{{ uploadErrors.length === 1 ? '' : 's' }}</h2><span class="r-badge r-err">Nothing was imported</span></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Upload errors">
          <table class="r-table">
            <thead><tr><th scope="col">Sheet</th><th scope="col" class="r-num">Row</th><th scope="col">Column</th><th scope="col">Problem</th></tr></thead>
            <tbody><tr v-for="(e, i) in uploadErrors" :key="i"><td>{{ e.sheet || '—' }}</td><td class="r-num">{{ e.row ?? '—' }}</td><td>{{ e.column || '—' }}</td><td>{{ e.message }}</td></tr></tbody>
          </table>
        </div>
        <p class="r-small r-muted r-card-body">Fix these rows in your workbook and upload it again.</p>
      </section>

      <section class="r-card r-flush r-section" aria-labelledby="r-ds-h">
        <div class="r-card-head"><h2 id="r-ds-h">Datasets</h2><span class="r-badge">{{ store.datasets?.length || 0 }}</span></div>
        <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
        <div v-else-if="!store.datasets?.length" class="r-empty"><strong>No datasets yet</strong>Upload a workbook above or <RLink to="/app/onboarding">load the demo company</RLink>.</div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Datasets table">
          <table class="r-table">
            <thead><tr><th scope="col">Name</th><th scope="col">Origin</th><th scope="col" class="r-num">Employees</th><th scope="col">Periods</th><th scope="col">Created</th><th scope="col"><span class="r-sr">Open</span></th></tr></thead>
            <tbody>
              <tr v-for="d in store.datasets" :key="d.id">
                <td><strong>{{ d.name }}</strong></td>
                <td><span v-if="d.origin === 'sample'" class="r-demo-chip">Synthetic demo data</span><span v-else class="r-badge r-outline">{{ d.origin }}</span></td>
                <td class="r-num">{{ num(d.employee_count) }}</td>
                <td class="r-small">{{ sortPeriods(d.periods).join(', ') || '—' }}</td>
                <td class="r-small">{{ dateLabel(d.created_at) }}</td>
                <td><RLink :to="'/app/data?dataset=' + encodeURIComponent(d.id)" class="r-btn r-sm">Open</RLink></td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>
    <DatasetDetail v-else :id="selected" :key="selected" />
  </div>
</template>

<style>
.r-data-top{display:grid;grid-template-columns:minmax(0,1.6fr) minmax(0,1fr);gap:16px}
@media (max-width:900px){.r-data-top{grid-template-columns:1fr}}
.r-up-steps{padding-left:1.2em}
.r-up-form{display:flex;flex-direction:column;gap:6px;align-items:flex-start}
.r-up-form .r-field{width:100%}
.r-soft-card{background:var(--r-surface)}
.r-up-errors{border-color:#EBC3BD}
</style>

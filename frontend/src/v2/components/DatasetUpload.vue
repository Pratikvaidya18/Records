<script setup>
// Upload a workbook in the Records input template (POST /datasets/upload).
// Used by the Data page and the Sources step of a Records run.
import {ref, computed} from 'vue';
import RLink from './RLink.vue';
import ApiAlert from './ApiAlert.vue';
import {api} from '../api.js';
import {can} from '../nav.js';
import {refreshDatasets, refreshLocations} from '../store.js';
import {num} from '../constants.js';
import {publicSetting, UPLOAD_DEFAULT_BYTES, uploadLimits} from '../settings.js'; // workstream K: effective upload limit; U: column and row caps
import TemplateBuilder from './TemplateBuilder.vue'; // workstream T: tailored template and upload check
import ReadinessLedger from './ReadinessLedger.vue'; // workstream T: readiness ledger after upload

const emit = defineEmits(['uploaded']);
const props = defineProps({showLedger: {type: Boolean, default: true}}); // the Data page shows the ledger on the dataset page
const file = ref(null);
const fileInput = ref(null);
const uploading = ref(false);
const uploadErrors = ref([]);
const error = ref(null);
const notice = ref('');
const readiness = ref(null); // workstream T: the uploaded dataset, checked against the scope

function pick(e) { file.value = e.target.files?.[0] || null; uploadErrors.value = []; notice.value = ''; }
// The API's limit is the uploads.max_bytes setting (50 MB built in; settings.js reads the effective value).
const limitBytes = computed(() => Number(publicSetting('uploads.max_bytes', UPLOAD_DEFAULT_BYTES)) || UPLOAD_DEFAULT_BYTES);
const tooBig = computed(() => file.value && file.value.size > limitBytes.value);
const badType = computed(() => file.value && !/\.(xlsx|csv|xls|xlsb|ods)$/i.test(file.value.name)); // workstream U: legacy workbooks are converted server-side (intake_formats.go)

async function upload() {
  if (!file.value || tooBig.value || badType.value) return;
  uploading.value = true; error.value = null; uploadErrors.value = []; notice.value = '';
  const form = new FormData();
  form.append('file', file.value, file.value.name);
  try {
    const ds = await api('/datasets/upload', {method: 'POST', form});
    notice.value = `Uploaded ${ds?.name || file.value.name}: ${num(ds?.employee_count)} employees, ${(ds?.periods || []).length} period(s).`;
    file.value = null; if (fileInput.value) fileInput.value.value = '';
    await Promise.all([refreshDatasets(), refreshLocations()]).catch(() => {});
    emit('uploaded', ds);
    readiness.value = ds;
  } catch (e) {
    if (e.status === 422 && Array.isArray(e.body?.errors)) uploadErrors.value = e.body.errors;
    else error.value = e;
  } finally { uploading.value = false; }
}
</script>

<template>
  <div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <div class="r-data-top">
      <section class="r-card" aria-labelledby="r-up-h">
        <h2 id="r-up-h">Upload a dataset</h2>
        <ol class="r-small r-muted r-up-steps">
          <li>Build your template below: it asks only for the columns your registers need. The <a href="/api/v2/templates/input.xlsx" download>complete template</a> (every column) stays available.</li>
          <li>Fill it from your payroll and attendance exports.</li>
          <li>Upload the .xlsx (or a .csv in the same layout).</li>
        </ol>
        <form class="r-up-form" @submit.prevent="upload">
          <label class="r-field"><span>Workbook</span><input ref="fileInput" type="file" accept=".xlsx,.csv,.xls,.xlsb,.ods,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,text/csv" @change="pick" aria-describedby="r-up-hint" /></label>
          <p id="r-up-hint" class="r-xs r-muted">
            <template v-if="badType"><span class="r-field-error">Choose an .xlsx, .xls, .xlsb, .ods or .csv file.</span></template>
            <template v-else-if="tooBig"><span class="r-field-error">This file is larger than {{ Math.round(limitBytes / 1048576) }} MB, the upload limit.</span></template>
            <template v-else-if="file">{{ file.name }} · {{ (file.size / 1024).toFixed(0) }} KB</template>
            <template v-else>No file chosen.</template>
            <span class="r-up-limits" data-test="upload-limits"> Up to {{ Math.round(limitBytes / 1048576) }} MB, {{ uploadLimits().columns.toLocaleString('en-IN') }} columns and {{ uploadLimits().rows.toLocaleString('en-IN') }} rows per sheet.</span>
          </p>
          <button type="submit" class="r-btn r-primary" :disabled="!file || uploading || tooBig || badType || !can('source.write')">{{ uploading ? 'Uploading…' : 'Upload and check' }}</button>
        </form>
        <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
      </section>
      <section class="r-card r-soft-card" aria-labelledby="r-classic-h" data-tour="classic-mapping">
        <h2 id="r-classic-h">Client file in another layout?</h2>
        <p class="r-small r-muted">For arbitrary payroll workbooks, use the classic mapping workspace to map columns field by field, review findings and keep reusable client mapping templates.</p>
        <RLink to="/records/workspace/classic-mapping" class="r-btn r-classic-open">Open classic mapping workspace</RLink>
      </section>
    </div>

    <div v-if="readiness && props.showLedger" class="r-section"><ReadinessLedger refresh :dataset-id="readiness.id" :periods="readiness.periods || []" /></div>

    <div class="r-section"><TemplateBuilder /></div>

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
  </div>
</template>

<style>
.r-data-top{display:grid;grid-template-columns:minmax(0,1.6fr) minmax(0,1fr);gap:16px}
.r-up-steps{padding-left:1.2em}
.r-up-form{display:flex;flex-direction:column;gap:6px;align-items:flex-start}
.r-up-form .r-field{width:100%}
.r-up-errors{border-color:#EBC3BD}
/* the narrow side card: its action takes the card's width rather than spilling out */
.r-soft-card .r-classic-open{display:flex;width:100%}
@media (max-width:1280px){.r-data-top{grid-template-columns:minmax(0,1fr)}}
</style>

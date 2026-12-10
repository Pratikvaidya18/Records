<script setup>
// Upload a workbook in the Records input template (POST /datasets/upload).
// Used by the Data page and the Sources step of a Records run.
import {ref, computed} from 'vue';
import RLink from './RLink.vue';
import ApiAlert from './ApiAlert.vue';
import PrivacyConsent from './PrivacyConsent.vue';
import {NOTICE_VERSION} from '../privacyNotice.js';
import {api} from '../api.js';
import {can, P} from '../nav.js';
import {refreshDatasets, refreshLocations} from '../store.js';
import {num} from '../constants.js';

const emit = defineEmits(['uploaded']);
const file = ref(null);
const fileInput = ref(null);
const uploading = ref(false);
const uploadErrors = ref([]);
const error = ref(null);
const notice = ref('');
const consent = ref(false);

function pick(e) { file.value = e.target.files?.[0] || null; uploadErrors.value = []; notice.value = ''; }
// The API accepts at most 10 MB (backend/platform/datasets.go maxUploadBytes).
const tooBig = computed(() => file.value && file.value.size > 10 * 1024 * 1024);
const badType = computed(() => file.value && !/\.(xlsx|csv)$/i.test(file.value.name));

async function upload() {
  if (!file.value || tooBig.value || badType.value || !consent.value) return;
  uploading.value = true; error.value = null; uploadErrors.value = []; notice.value = '';
  const form = new FormData();
  form.append('consent', 'true');
  form.append('notice_version', NOTICE_VERSION);
  form.append('file', file.value, file.value.name);
  try {
    const ds = await api('/datasets/upload', {method: 'POST', form});
    notice.value = `Uploaded ${ds?.name || file.value.name}: ${num(ds?.employee_count)} employees, ${(ds?.periods || []).length} period(s).`;
    file.value = null; if (fileInput.value) fileInput.value.value = '';
    await Promise.all([refreshDatasets(), refreshLocations()]).catch(() => {});
    emit('uploaded', ds);
  } catch (e) {
    if (e.status === 422 && Array.isArray(e.body?.errors)) uploadErrors.value = e.body.errors;
    else if (e.status === 403 && e.code === 'out_of_scope') error.value = {message: 'This file names a location outside the client you are working on (or outside your access), so nothing was saved. Switch to the client that owns that location, or add the location to the Locations sheet so it is created in the current client.'};
    // any other 403 can be a missing right or an unassigned client: show the
    // server's reason (rightsMessage in api.js), not one fixed "not allowed"
    // line.
    else error.value = e;
  } finally { uploading.value = false; }
}
</script>

<template>
  <div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <div class="r-data-top">
      <section class="r-card" aria-labelledby="r-up-h">
        <h2 id="r-up-h">Records workbook</h2>
        <p class="r-small r-muted">Use this only for the Records workbook. A payroll file in any other layout is not accepted here.</p>
        <ol class="r-small r-muted r-up-steps">
          <li><a href="/api/v2/templates/input.xlsx" download>Download the Records workbook</a>.</li>
          <li>Fill the sheets from your payroll and attendance.</li>
          <li>Upload it. It becomes the dataset for this run.</li>
        </ol>
        <form class="r-up-form" @submit.prevent="upload">
          <label class="r-field"><span>Records workbook</span><input ref="fileInput" type="file" accept=".xlsx,.csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,text/csv" @change="pick" aria-describedby="r-up-hint" /></label>
          <p id="r-up-hint" class="r-xs r-muted">
            <template v-if="!can('source.write')"><span class="r-field-error">This sign-in cannot upload. Sign out and sign in again, or use the company account.</span></template>
            <template v-else-if="badType"><span class="r-field-error">Choose an .xlsx or .csv file.</span></template>
            <template v-else-if="tooBig"><span class="r-field-error">This file is larger than 10 MB, the upload limit.</span></template>
            <template v-else-if="file">{{ file.name }} · {{ (file.size / 1024).toFixed(0) }} KB</template>
            <template v-else>No file chosen.</template>
          </p>
          <PrivacyConsent id="r-up-consent" v-model="consent" context="upload" />
          <button type="submit" class="r-btn r-primary" :disabled="!file || !consent || uploading || tooBig || badType || !can('source.write')">{{ uploading ? 'Uploading…' : 'Upload and use this dataset' }}</button>
        </form>
        <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }} This dataset is selected for the run.</p>
        <p class="r-small r-muted">Not the Records workbook? <RLink :to="P.run('mapping')">Map your own file</RLink>. Known headings are matched there.</p>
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
      <p class="r-small r-muted r-card-body">Nothing was saved. Fix these rows, or <RLink :to="P.run('mapping')">map your own file</RLink> if this is not the Records workbook.</p>
    </section>
  </div>
</template>

<style>
.r-data-top{display:grid;grid-template-columns:minmax(0,1.6fr) minmax(0,1fr);gap:16px}
@media (max-width:900px){.r-data-top{grid-template-columns:minmax(0,1fr)}}
.r-up-steps{padding-left:1.2em}
.r-up-form{display:flex;flex-direction:column;gap:6px;align-items:flex-start}
.r-up-form .r-field{width:100%}
.r-up-errors{border-color:#EBC3BD}
</style>

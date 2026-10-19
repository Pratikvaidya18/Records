<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-LOC-02 Bulk upload locations: XLSX with the owner's template columns.
// All-or-nothing: any error (missing column, duplicate code, invalid pincode)
// saves nothing and lists every problem by row.
import {ref, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api, downloadFile} from '../api.js';
import {route} from '../router.js';
import {can} from '../nav.js';
import {companyPath, resolveEntityId, errorList} from './ui.js';
import CompanyTabs from './CompanyTabs.vue';

const ent = ref(null), error = ref(null), errs = ref([]), file = ref(null), over = ref(false), busy = ref(false), done = ref(null);
onMounted(async () => { try { const r = await resolveEntityId(route.params.organizationId || ''); ent.value = r.items.find(x => x.id === r.id); } catch (e) { error.value = e; } });
function pick(f) {
  errs.value = []; done.value = null;
  if (!f) return;
  if (!/\.xlsx$/i.test(f.name)) { errs.value = ['Upload an .xlsx file (download the sample template).']; return; }
  if (f.size > 2 * 1024 * 1024) { errs.value = ['The file is larger than 2 MB.']; return; }
  file.value = f;
}
function onDrop(e) { over.value = false; pick(e.dataTransfer?.files?.[0]); }
async function upload() {
  busy.value = true; errs.value = []; error.value = null;
  try {
    const form = new FormData(); form.append('file', file.value);
    done.value = await api(`/entities/${encodeURIComponent(ent.value.id)}/locations/upload`, {method: 'POST', form});
    file.value = null;
  } catch (e) { if (e.status >= 500 || e.status === 0) error.value = e; else errs.value = errorList(e); }
  finally { busy.value = false; }
}
async function template() { try { await downloadFile('/templates/locations.xlsx', 'records-locations-template.xlsx'); } catch (e) { error.value = e; } }
const COLS = ['Location Code*', 'Location Name*', 'Address*', 'Pincode*', 'State (optional if pincode resolves)', 'City', 'District', 'Activity Type*', 'Establishment Type*', 'Start Date (recommended)', 'Scenario tags', 'Headcount band'];
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Locations<template v-if="ent"> · {{ ent.name }}</template></p><h1>Bulk upload locations</h1><p>Your location universe in one file. Nothing is saved unless every row is valid.</p></div>
      <button type="button" class="r-btn" @click="template">Download sample template</button>
    </div>
    <CompanyTabs v-if="ent" :entity-id="ent.id" :name="ent.name" />
    <ApiAlert :error="error" @dismiss="error = null" />
    <div v-if="done" class="r-alert r-ok" role="status"><span class="r-alert-icon" aria-hidden="true">✓</span><div><strong>{{ done.message }}</strong> {{ done.items.length }} location{{ done.items.length === 1 ? '' : 's' }} added.
      <RLink to="/records/workspace/jurisdictions" class="r-alert-link">Confirm jurisdiction mapping</RLink> · <RLink :to="companyPath(ent.id, '/locations')">View locations</RLink></div></div>
    <div v-if="errs.length" class="r-alert r-err" role="alert" data-test="upload-errors"><span class="r-alert-icon" aria-hidden="true">!</span><div><strong>Nothing was saved.</strong> Correct the file and upload it again.<ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div></div>
    <p v-if="!can('location.manage')" class="r-alert r-warn" role="note">Your role cannot add locations.</p>
    <div v-else class="o-two">
      <section class="r-card" aria-labelledby="lu-h">
        <h2 id="lu-h">Upload</h2>
        <label class="o-drop" :class="{over}" @dragover.prevent="over = true" @dragleave="over = false" @drop.prevent="onDrop">
          <strong>Drop XLSX here</strong><span class="o-sub">or choose a file (max 2 MB)</span>
          <input type="file" accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" class="r-section-sm" data-test="loc-file" @change="pick($event.target.files[0])" />
        </label>
        <p v-if="file" class="r-small r-section-sm">Ready: <strong>{{ file.name }}</strong> ({{ Math.ceil(file.size / 1024) }} KB)</p>
        <div class="r-row r-section-sm"><button type="button" class="r-btn r-primary" :disabled="!file || busy || !ent" :title="file ? '' : 'Choose a file first'" data-test="loc-upload" @click="upload">{{ busy ? 'Uploading…' : 'Upload locations' }}</button></div>
      </section>
      <section class="r-card" aria-labelledby="lu-cols">
        <h2 id="lu-cols">Template columns</h2>
        <ul class="r-small o-errlist" style="color:inherit"><li v-for="c in COLS" :key="c">{{ c }}</li></ul>
        <p class="r-xs r-muted r-section-sm">Activity: office, factory, warehouse, store, project. Establishment: se (Shops &amp; Establishments), factory, construction, other. Scenario tags: pe, contractor, bocw separated by ;.</p>
      </section>
    </div>
  </div>
</template>

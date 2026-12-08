<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-LOC-02 Bulk upload: one workbook with Entities, Locations, Contractors
// and Registrations sheets, for 1 to 20,000 locations. The server validates
// it in the background (progress shown), reports every problem by sheet and
// row (downloadable CSV) and saves nothing until the person commits a clean
// plan. Rows upsert by company and location code, so a corrected file can be
// uploaded again.
import {ref, computed, onMounted, onUnmounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api, downloadFile} from '../api.js';
import {route} from '../router.js';
import {can} from '../nav.js';
import {useUnsaved} from '../workContext.js';
import {num} from '../constants.js';
import {companyPath, resolveEntityId, errorList} from './ui.js';
import CompanyTabs from './CompanyTabs.vue';

const ent = ref(null), error = ref(null), errs = ref([]), file = ref(null), over = ref(false), busy = ref(''), job = ref(null);
let timer = null;
useUnsaved('location-import', 'Validated import not yet committed', () => job.value?.status === 'ready', () => {});
onMounted(async () => { try { const r = await resolveEntityId(route.params.organizationId || ''); ent.value = r.items.find(x => x.id === r.id); } catch (e) { error.value = e; } });
onUnmounted(() => clearTimeout(timer));
function pick(f) {
  errs.value = []; job.value = null;
  if (!f) return;
  if (!/\.xlsx$/i.test(f.name)) { errs.value = ['Upload an .xlsx workbook (download the template).']; return; }
  if (f.size > 25 * 1024 * 1024) { errs.value = ['The file is larger than 25 MB. Split it into several files.']; return; }
  file.value = f;
}
function onDrop(e) { over.value = false; pick(e.dataTransfer?.files?.[0]); }
async function poll(id) {
  try {
    job.value = await api(`/onboarding/imports/${encodeURIComponent(id)}`);
    if (['queued', 'validating', 'committing'].includes(job.value.status)) timer = setTimeout(() => poll(id), 700);
  } catch (e) { error.value = e; }
}
async function validate() {
  busy.value = 'validate'; errs.value = []; error.value = null;
  try {
    const form = new FormData(); form.append('file', file.value);
    job.value = await api('/onboarding/imports', {method: 'POST', form});
    await poll(job.value.id);
  } catch (e) { if (e.status >= 500 || e.status === 0) error.value = e; else errs.value = errorList(e); }
  finally { busy.value = ''; }
}
async function commit() {
  busy.value = 'commit'; error.value = null;
  try { job.value = await api(`/onboarding/imports/${encodeURIComponent(job.value.id)}/commit`, {method: 'POST'}); file.value = null; }
  catch (e) { error.value = e; await poll(job.value.id); }
  finally { busy.value = ''; }
}
async function report() { try { await downloadFile(`/onboarding/imports/${encodeURIComponent(job.value.id)}/errors.csv`, `import-${job.value.id}-errors.csv`); } catch (e) { error.value = e; } }
async function template() { try { await downloadFile('/templates/onboarding.xlsx', 'records-onboarding-template.xlsx'); } catch (e) { error.value = e; } }
const running = computed(() => ['queued', 'validating', 'committing'].includes(job.value?.status));
const c = computed(() => job.value?.counts || {});
const SHEETS = [
  ['Entities', 'Company Code*, Legal Name*, Common Name, PAN, GSTIN, CIN, Legal Form, Registered Address, State, Parent Company Code, Industry, Country'],
  ['Locations', 'Location Code*, Location Name*, Company Code, Establishment Code, Address*, Pincode*, State, City, District, MW Zone, Establishment Types* (; separated), Appropriate Government, Activity Type, Industry Tags, Headcount band, Start Date, Principal Employer, ISMW Licence, ISMW Home States, BOCW Project, BOCW Estimated Cost, BOCW Start, BOCW End, BOCW Cess Registration'],
  ['Contractors', 'Location Code*, Contractor Name*, Address, Licence No, Licence Valid To, Nature of Work, Max Workers'],
  ['Registrations', 'Location Code*, Registration Key*, Number*, Valid To'],
];
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Locations<template v-if="ent"> · {{ ent.name }}</template></p><h1>Bulk upload locations</h1>
        <p>Your whole location universe in one workbook: companies, locations of any type, contractors and registrations. Nothing is saved until you commit a file with no problems.</p></div>
      <button type="button" class="r-btn" data-test="onboarding-template" @click="template">Download template</button>
    </div>
    <CompanyTabs v-if="ent" :entity-id="ent.id" :name="ent.name" />
    <ApiAlert :error="error" @dismiss="error = null" />
    <div v-if="errs.length" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div>
    <p v-if="!can('location.manage')" class="r-alert r-warn" role="note">Your role cannot add locations.</p>
    <div v-else class="o-two">
      <section class="r-card" aria-labelledby="lu-h">
        <h2 id="lu-h">1. Choose the workbook</h2>
        <label class="o-drop" :class="{over}" @dragover.prevent="over = true" @dragleave="over = false" @drop.prevent="onDrop">
          <strong>Drop XLSX here</strong><span class="o-sub">or choose a file (up to 25 MB, 20,000 locations)</span>
          <input type="file" accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" class="r-section-sm" data-test="loc-file" @change="pick($event.target.files[0])" />
        </label>
        <p v-if="file" class="r-small r-section-sm">Ready: <strong>{{ file.name }}</strong> ({{ Math.ceil(file.size / 1024) }} KB)</p>
        <div class="r-row r-section-sm"><button type="button" class="r-btn r-primary" :disabled="!file || Boolean(busy) || running" :title="file ? '' : 'Choose a file first'" data-test="loc-upload" @click="validate">{{ busy === 'validate' ? 'Uploading…' : '2. Check the file' }}</button></div>

        <div v-if="job" class="r-section" data-test="import-job">
          <h2>{{ {queued: 'Waiting to check', validating: 'Checking…', ready: 'Ready to commit', invalid: 'Problems found', committing: 'Saving…', done: 'Saved', failed: 'Failed'}[job.status] || job.status }}</h2>
          <div v-if="running" role="status" aria-live="polite"><div class="r-progress"><span :style="{width: job.rows ? Math.min(100, Math.round(100 * job.processed / Math.max(job.rows, 1))) + '%' : '15%'}"></span></div>
            <p class="r-xs r-muted">{{ job.rows ? num(job.processed) + ' of ' + num(job.rows) + ' location rows checked' : 'Reading the workbook…' }}</p></div>
          <dl v-if="job.status !== 'queued' && job.status !== 'validating'" class="o-kv r-section-sm" data-test="import-counts">
            <div><dt>Locations</dt><dd>{{ num(c.locations || 0) }} <span class="r-xs r-muted">({{ num(c.locations_new || 0) }} new, {{ num(c.locations_updated || 0) }} updated, {{ num(c.locations_unchanged || 0) }} unchanged)</span></dd></div>
            <div><dt>Companies</dt><dd>{{ num(c.entities || 0) }} <span class="r-xs r-muted">({{ num(c.entities_new || 0) }} new, {{ num(c.entities_updated || 0) }} updated)</span></dd></div>
            <div><dt>Contractors</dt><dd>{{ num(c.contractors || 0) }}</dd></div><div><dt>Registrations</dt><dd>{{ num(c.registrations || 0) }}</dd></div>
            <div v-if="c.establishments_new"><dt>New establishments</dt><dd>{{ num(c.establishments_new) }}</dd></div>
          </dl>
          <p v-if="job.message" class="r-small" :class="job.status === 'invalid' || job.status === 'failed' ? 'r-err-text' : ''">{{ job.message }}</p>
          <template v-if="job.status === 'invalid'">
            <ul class="o-errlist" data-test="upload-errors"><li v-for="m in job.errors" :key="m">{{ m }}</li></ul>
            <p v-if="job.error_count > job.errors.length" class="r-xs r-muted">Showing {{ job.errors.length }} of {{ num(job.error_count) }}.</p>
            <button type="button" class="r-btn r-sm r-section-sm" data-test="error-report" @click="report">Download the error report (CSV)</button>
          </template>
          <button v-if="job.status === 'ready'" type="button" class="r-btn r-primary r-section-sm" :disabled="busy === 'commit'" data-test="import-commit" @click="commit">{{ busy === 'commit' ? 'Saving…' : '3. Commit ' + num(c.locations || 0) + ' locations' }}</button>
          <p v-if="job.status === 'done'" class="r-alert r-ok r-section-sm" role="status">Locations uploaded. Confirm jurisdiction mapping next. <RLink to="/records/workspace/jurisdictions" class="r-alert-link">Jurisdiction mapping</RLink> · <RLink :to="companyPath(ent.id, '/locations')">View locations</RLink></p>
        </div>
      </section>
      <section class="r-card" aria-labelledby="lu-cols">
        <h2 id="lu-cols">Workbook sheets</h2>
        <dl class="r-stack"><div v-for="[n, cols] in SHEETS" :key="n"><dt class="r-label">{{ n }}</dt><dd class="r-xs r-muted r-m0">{{ cols }}</dd></div></dl>
        <p class="r-xs r-muted r-section-sm">Establishment types: shop, commercial, factory, contractor_site, bocw_site, ismw, plantation, mine, motor_transport, beedi_cigar, other. S&amp;E is not a separate type: S&amp;E, Shops &amp; Establishments, Shop and Commercial are accepted and saved as shop and commercial (in the bulk Establishment Type column they mean se). Appropriate government: state or central. Dates are YYYY-MM-DD; the state may be blank when the pincode identifies it.</p>
      </section>
    </div>
  </div>
</template>

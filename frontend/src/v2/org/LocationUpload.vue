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
import {companyPath, resolveEntityId, errorList, LOCATION_HINTS} from './ui.js';
import CompanyTabs from './CompanyTabs.vue';

const ent = ref(null), error = ref(null), errs = ref([]), file = ref(null), over = ref(false), busy = ref(''), job = ref(null);
let timer = null;
useUnsaved('location-import', 'Validated import not yet committed', () => job.value?.status === 'ready', () => {});
const meta = ref(null);
onMounted(async () => {
  try {
    const r = await resolveEntityId(route.params.organizationId || ''); ent.value = r.items.find(x => x.id === r.id);
    // allowed values from the server (one source with the row errors)
    meta.value = await api(`/entities/${encodeURIComponent(r.id)}/locations?limit=1`).catch(() => null);
  } catch (e) { error.value = e; }
});
const ESTABLISHMENT_FALLBACK = ['shop', 'commercial', 'factory', 'contractor_site', 'bocw_site', 'ismw', 'plantation', 'mine', 'motor_transport', 'beedi_cigar', 'other'];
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
const one = ref({file: null, busy: false, result: null, errs: []});
function pickOne(f) { one.value = {...one.value, file: f || null, result: null, errs: []}; }
async function uploadOne() {
  const o = one.value; o.busy = true; o.result = null; o.errs = []; error.value = null;
  try {
    const form = new FormData(); form.append('file', o.file);
    o.result = await api(`/entities/${encodeURIComponent(ent.value.id)}/locations/upload`, {method: 'POST', form});
    o.file = null;
  } catch (e) { if (e.status >= 500 || e.status === 0) error.value = e; else o.errs = errorList(e); }
  finally { o.busy = false; }
}
async function oneTemplate() { try { await downloadFile('/templates/locations.xlsx', 'records-locations-template.xlsx'); } catch (e) { error.value = e; } }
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
        <p><strong>Onboarding workbook (many companies):</strong> your whole location universe in one file: companies, locations of any type, contractors and registrations. Nothing is saved until you commit a file with no problems. For the locations of just one company, with weekly offs, use the single-company sheet further down this page.</p></div>
      <button type="button" class="r-btn" data-test="onboarding-template" @click="template">Download Onboarding workbook template</button>
    </div>
    <CompanyTabs v-if="ent" :entity-id="ent.id" :name="ent.name" />
    <ApiAlert :error="error" @dismiss="error = null" />
    <div v-if="errs.length" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div>
    <p v-if="!can('location.manage')" class="r-alert r-warn" role="note">Your role cannot add locations.</p>
    <div v-else class="o-two">
      <section class="r-card" aria-labelledby="lu-h">
        <h2 id="lu-h">1. Choose the Onboarding workbook</h2>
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
      <section v-if="ent" class="r-card" aria-labelledby="lu-one" data-test="single-company-upload">
        <h2 id="lu-one">Single company: Locations &amp; Weekly offs sheet</h2>
        <p class="r-small">For <strong>{{ ent.name }}</strong> only. One <em>Locations</em> sheet (Weekly Off accepts 5-day, 6-day or staggered) and an optional <em>Weekly offs</em> sheet for patterns such as 2nd-4th-sat and for rules by department or employee category. It cannot add contractors, registrations or other companies: use the Onboarding workbook for those.</p>
        <div class="r-row r-section-sm"><button type="button" class="r-btn" data-test="locations-template" @click="oneTemplate">Download Locations &amp; Weekly offs template</button></div>
        <label class="o-drop r-section-sm"><strong>Choose the Locations &amp; Weekly offs file</strong><span class="o-sub">.xlsx, up to 25 MB</span>
          <input type="file" accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" data-test="one-file" @change="pickOne($event.target.files[0])" /></label>
        <div class="r-row r-section-sm"><button type="button" class="r-btn r-primary" :disabled="!one.file || one.busy" data-test="one-upload" @click="uploadOne">{{ one.busy ? 'Uploading…' : 'Upload for ' + ent.name }}</button></div>
        <ul v-if="one.errs.length" class="o-errlist" data-test="one-errors"><li v-for="m in one.errs" :key="m">{{ m }}</li></ul>
        <p v-if="one.result" class="r-alert r-ok r-section-sm" role="status" data-test="one-result">{{ one.result.message }}</p>
      </section>
      <section class="r-card" aria-labelledby="lu-cols">
        <h2 id="lu-cols">Onboarding workbook sheets</h2>
        <dl class="r-stack"><div v-for="[n, cols] in SHEETS" :key="n"><dt class="r-label">{{ n }}</dt><dd class="r-xs r-muted r-m0">{{ cols }}</dd></div></dl>
        <ul class="r-xs r-muted r-section-sm" data-test="upload-hints">
          <li>Location Code: {{ meta?.location_code_hint || LOCATION_HINTS.code }}. Unique across the workspace, not only the client.</li>
          <li>Establishment types (separate with ;): {{ (meta?.establishment_types || ESTABLISHMENT_FALLBACK).join(', ') }}. {{ meta?.se_hint || LOCATION_HINTS.se }}</li>
          <li v-if="meta?.industry_tags?.length">Industry tags (separate with ;): {{ meta.industry_tags.join(', ') }}.</li>
          <li v-if="meta?.scenario_tags?.length">Scenario tags (separate with ;): {{ meta.scenario_tags.join(', ') }} (pe = principal employer).</li>
          <li>Appropriate government: state or central. Dates are YYYY-MM-DD; the state may be blank when the pincode identifies it.</li>
        </ul>
      </section>
    </div>
  </div>
</template>

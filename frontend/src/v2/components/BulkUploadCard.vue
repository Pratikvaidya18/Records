<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Workstream U: the bulk upload card placed on every screen that edits many
// rows of one kind (docs/project/BULK_UPLOADS.md). Download the template,
// upload the file, read the preview (add / update / unchanged / error per
// row), download the error report, then commit. The server decides what the
// caller may do; the card only reflects it.
import {ref, computed, onMounted, onBeforeUnmount} from 'vue';
import ApiAlert from './ApiAlert.vue';
import {api, downloadFile} from '../api.js';
import {loadEnvSettings, uploadLimits} from '../settings.js'; // live upload caps (settings registry)

const props = defineProps({
  kind: {type: String, required: true},
  pollMs: {type: Number, default: 700},
});
const emit = defineEmits(['committed']);

const ACCEPT = '.xlsx,.csv,.xls,.xlsb,.ods,.docx,.html,.htm,.pdf';
const kindInfo = ref(null);
const formats = ref([]);
const loading = ref(true);
const hidden = ref(false);
const file = ref(null);
const fileInput = ref(null);
const expectedRows = ref('');
const job = ref(null);
const intake = ref(null);
const busy = ref(false);
const error = ref(null);
const errorsOnly = ref(false);
let timer = null;
let alive = true;

const limits = computed(() => uploadLimits());
const tooBig = computed(() => !!file.value && file.value.size > limits.value.bytes);
const counts = computed(() => job.value?.counts || {});
const changes = computed(() => (counts.value.add || 0) + (counts.value.update || 0));
const working = computed(() => ['queued', 'validating', 'committing'].includes(job.value?.status));
const rows = computed(() => (job.value?.results || []).filter(r => !errorsOnly.value || r.action === 'error'));
const canCommit = computed(() => kindInfo.value?.can_commit && job.value?.status === 'ready' && changes.value > 0 && !busy.value);
const required = computed(() => (kindInfo.value?.columns || []).filter(c => c.required).map(c => c.name));
const base = computed(() => `/bulk/${props.kind}`);
const actionClass = a => ({add: 'r-ok', update: 'r-info', unchanged: 'r-outline', error: 'r-err'}[a] || 'r-outline');
const actionLabel = a => ({add: 'Add', update: 'Update', unchanged: 'Unchanged', error: 'Error'}[a] || a);

onMounted(async () => {
  try {
    const [kinds, fmts] = await Promise.all([api('/bulk/kinds'), api('/intake/formats').catch(() => null), loadEnvSettings()]);
    kindInfo.value = (kinds?.items || []).find(k => k.id === props.kind) || null;
    hidden.value = !kindInfo.value;
    formats.value = fmts?.formats || [];
  } catch {
    hidden.value = true; // the screen itself reports access and outages; the card stays out of the way
  } finally { loading.value = false; }
});
onBeforeUnmount(() => { alive = false; clearTimeout(timer); });

function pick(e) {
  file.value = e.target.files?.[0] || null;
  job.value = null; intake.value = null; error.value = null;
}

async function template(prefill) {
  error.value = null;
  try { await downloadFile(`${base.value}/template.xlsx${prefill ? '?prefill=1' : ''}`, `records-${props.kind.replace(/_/g, '-')}-template.xlsx`); }
  catch (e) { error.value = e; }
}

function poll() {
  clearTimeout(timer);
  if (!alive || !job.value || !working.value) return;
  timer = setTimeout(async () => {
    try {
      job.value = await api(`${base.value}/imports/${job.value.id}`);
      if (job.value.status === 'done') emit('committed', job.value);
    } catch (e) { error.value = e; return; }
    poll();
  }, props.pollMs);
}

async function upload() {
  if (!file.value || tooBig.value) return;
  busy.value = true; error.value = null; job.value = null; intake.value = null;
  const form = new FormData();
  form.append('file', file.value, file.value.name);
  if (expectedRows.value.trim()) form.append('expected_rows', expectedRows.value.trim());
  try {
    const r = await api(`${base.value}/imports`, {method: 'POST', form});
    intake.value = r?.intake || null;
    job.value = r;
    poll();
  } catch (e) {
    intake.value = e.body?.intake || null;
    error.value = e;
  } finally { busy.value = false; }
}

async function commit() {
  if (!canCommit.value) return;
  busy.value = true; error.value = null;
  try {
    job.value = await api(`${base.value}/imports/${job.value.id}/commit`, {method: 'POST'});
    poll();
  } catch (e) { error.value = e; } finally { busy.value = false; }
}

async function report(which) {
  try { await downloadFile(`${base.value}/imports/${job.value.id}/${which}.csv`, `bulk-${props.kind}-${which}.csv`); }
  catch (e) { error.value = e; }
}

function reset() {
  job.value = null; intake.value = null; file.value = null; expectedRows.value = '';
  if (fileInput.value) fileInput.value.value = '';
}
</script>

<template>
  <section v-if="!hidden" class="r-card r-bulk" :aria-labelledby="`r-bulk-${kind}`" data-test="bulk-card">
    <div class="r-bulk-head">
      <div>
        <h3 :id="`r-bulk-${kind}`" class="r-bulk-title">Bulk upload{{ kindInfo ? ': ' + kindInfo.title.toLowerCase() : '' }}</h3>
        <p v-if="kindInfo" class="r-muted r-bulk-sub">
          One row per item. Required columns: {{ required.join(', ') }}. Up to {{ Math.min(kindInfo.max_rows, limits.rows).toLocaleString('en-IN') }} rows and {{ Math.round(limits.bytes / 1048576) }} MB.
          Nothing is saved until you commit, and a file with any error saves nothing.
        </p>
        <p v-else-if="loading" class="r-muted">Loading…</p>
      </div>
      <div v-if="kindInfo" class="r-bulk-actions">
        <button type="button" class="r-btn r-soft" @click="template(false)">Download template</button>
        <button v-if="kindInfo.prefill" type="button" class="r-btn r-soft" @click="template(true)">Template with my open items</button>
      </div>
    </div>

    <ApiAlert :error="error" @dismiss="error = null" />

    <div v-if="kindInfo && !kindInfo.can_commit" class="r-alert r-info" role="status">
      You can check a file and read its preview; saving it needs the <code>{{ kindInfo.capability }}</code> permission.
    </div>

    <form v-if="kindInfo" class="r-bulk-form" @submit.prevent="upload">
      <label class="r-field">
        <span>File</span>
        <input ref="fileInput" type="file" :accept="ACCEPT" aria-label="Bulk upload file" @change="pick">
      </label>
      <label class="r-field r-bulk-expected">
        <span>Expected rows <small>(optional control total)</small></span>
        <input v-model="expectedRows" type="text" inputmode="numeric" placeholder="e.g. 120" aria-label="Expected rows">
      </label>
      <button type="submit" class="r-btn r-primary" :disabled="!file || tooBig || busy || working">Check file</button>
      <p v-if="tooBig" class="r-field-error" data-test="bulk-too-big">This file is larger than {{ Math.round(limits.bytes / 1048576) }} MB, the upload limit.</p>
    </form>

    <details v-if="formats.length" class="r-bulk-formats">
      <summary>Supported files</summary>
      <ul>
        <li v-for="f in formats" :key="f.format"><strong>{{ f.format }}</strong> <span class="r-muted">{{ f.extensions }}</span> —
          <span :class="f.status === 'not_available' ? 'r-badge r-warn' : 'r-badge r-outline'">{{ f.status.replace(/_/g, ' ') }}</span> {{ f.how }}</li>
      </ul>
    </details>

    <p v-if="intake && (intake.converted_from || intake.control_totals)" class="r-bulk-intake r-muted" data-test="bulk-intake">
      <span v-if="intake.converted_from">Converted from {{ intake.converted_from.toUpperCase() }} ({{ intake.conversion }}). </span>
      <span v-if="intake.control_totals">Rows read: {{ intake.control_totals.rows }}<template v-if="intake.control_totals.status !== 'not_provided'"> — control total {{ intake.control_totals.status }}</template>.</span>
    </p>

    <div v-if="job" class="r-bulk-job" aria-live="polite">
      <p v-if="working" class="r-bulk-progress">
        {{ job.status === 'committing' ? 'Saving' : 'Checking' }}… {{ job.processed || 0 }} of {{ job.rows || '?' }} rows
        <progress :value="job.processed || 0" :max="job.rows || 1" aria-label="Progress" />
      </p>
      <p v-else class="r-bulk-msg" data-test="bulk-message">{{ job.message }}</p>
      <ul v-if="job.file_errors?.length" class="r-bulk-file-errors">
        <li v-for="m in job.file_errors" :key="m">{{ m }}</li>
      </ul>
      <div v-if="!working && job.rows" class="r-bulk-counts">
        <span class="r-badge r-ok">{{ counts.add || 0 }} add</span>
        <span class="r-badge r-info">{{ counts.update || 0 }} update</span>
        <span class="r-badge r-outline">{{ counts.unchanged || 0 }} unchanged</span>
        <span class="r-badge" :class="counts.error ? 'r-err' : 'r-outline'">{{ counts.error || 0 }} error</span>
      </div>
      <div v-if="!working && job.rows" class="r-bulk-actions">
        <label class="r-bulk-toggle"><input v-model="errorsOnly" type="checkbox"> Errors only</label>
        <button v-if="counts.error || job.file_errors?.length" type="button" class="r-btn r-soft" @click="report('errors')">Download error report</button>
        <button type="button" class="r-btn r-ghost" @click="report('results')">Download all results</button>
        <button v-if="job.status === 'ready'" type="button" class="r-btn r-primary" :disabled="!canCommit" @click="commit">
          {{ changes ? `Commit ${changes} change${changes === 1 ? '' : 's'}` : 'Nothing to save' }}
        </button>
        <button v-if="['done', 'invalid', 'failed', 'expired'].includes(job.status)" type="button" class="r-btn r-ghost" @click="reset">Upload another file</button>
      </div>
      <div v-if="!working && rows.length" class="r-table-wrap" tabindex="0">
        <table class="r-table r-bulk-table">
          <caption class="r-sr-only">Preview of every row</caption>
          <thead><tr><th scope="col">Row</th><th scope="col">Item</th><th scope="col">Result</th><th scope="col">Details</th></tr></thead>
          <tbody>
            <tr v-for="r in rows" :key="r.row + r.key">
              <td>{{ r.row }}</td>
              <td>{{ r.key }}</td>
              <td><span class="r-badge" :class="actionClass(r.action)">{{ actionLabel(r.action) }}</span></td>
              <td>{{ (r.messages || r.changes || []).join('; ') }}</td>
            </tr>
          </tbody>
        </table>
        <p v-if="job.results_truncated" class="r-muted">The first 500 rows are shown, errors first; download all results for the rest.</p>
      </div>
    </div>
  </section>
</template>

<style scoped>
.r-bulk{display:flex;flex-direction:column;gap:12px;margin-top:16px}
.r-bulk-head{display:flex;flex-wrap:wrap;justify-content:space-between;gap:12px;align-items:flex-start}
.r-bulk-title{margin:0;font-size:var(--r-fs-md,17px)}
.r-bulk-sub{margin:4px 0 0;max-width:70ch}
.r-bulk-actions{display:flex;flex-wrap:wrap;gap:8px;align-items:center}
.r-bulk-form{display:flex;flex-wrap:wrap;gap:12px;align-items:flex-end}
.r-bulk-form .r-field{flex:1 1 220px}
.r-bulk-expected{max-width:220px}
.r-bulk-formats ul{margin:6px 0 0;padding-left:18px;display:flex;flex-direction:column;gap:4px}
.r-bulk-counts{display:flex;flex-wrap:wrap;gap:6px}
.r-bulk-toggle{display:inline-flex;gap:6px;align-items:center;font-size:var(--r-fs-sm)}
.r-bulk-file-errors{color:var(--r-err);margin:0;padding-left:18px}
.r-bulk-progress progress{width:160px;vertical-align:middle;margin-left:8px}
.r-bulk-table td{vertical-align:top}
.r-sr-only{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0)}
@media (max-width:640px){.r-bulk-expected{max-width:none}}
</style>

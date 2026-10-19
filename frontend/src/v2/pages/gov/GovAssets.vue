<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-TPL-01 Template asset library: ingest the owner's template ZIP (only
// .xlsx/.docx/.xls; no path tricks), browse by Common/Central/State folder,
// preview the first sheet and open a template in the mapping studio.
import {computed, onMounted, reactive, ref} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api} from '../../api.js';
import {navigate} from '../../router.js';
import {can} from '../../nav.js';
import {g} from '../../gov.js';

const data = ref(null);
const error = ref(null);
const notice = ref('');
const f = reactive({folder: '', type: '', origin: '', q: '', page: 1});
const file = ref(null);
const busy = ref(false);
const pv = ref(null);
async function load() {
  try { const qs = new URLSearchParams(Object.entries(f).filter(([, v]) => v !== '').map(([k, v]) => [k, String(v)])); data.value = await g('/rr/assets?' + qs); }
  catch (e) { error.value = e; }
}
onMounted(load);
const tops = computed(() => Object.keys(data.value?.tree || {}).sort());
async function ingest() {
  busy.value = true; error.value = null;
  try { const fd = new FormData(); fd.append('file', file.value); const r = await api('/gov/rr/assets/zip', {method: 'POST', form: fd}); notice.value = `Ingested ${r.ingested} template file(s); skipped ${r.skipped.length}${r.skipped.length ? ': ' + r.skipped.slice(0, 5).join(', ') : ''}.`; f.origin = 'zip'; await load(); }
  catch (e) { error.value = e; } finally { busy.value = false; }
}
async function preview(a) { try { pv.value = await g('/rr/assets/' + encodeURIComponent(a.asset_id) + '/preview'); } catch (e) { error.value = e; } }
async function studio(a) {
  try { const l = await g('/rr/assets/' + encodeURIComponent(a.asset_id) + '/layout', {method: 'POST', body: {}}); navigate('/records/workspace/governance/templates/studio?layout=' + l.id + '&step=bind'); }
  catch (e) { error.value = e; }
}
</script>
<template>
  <div class="gv-page">
    <div class="r-page-head"><div><p class="r-eyebrow">Templates · ADM-TPL-01</p><h1>Template asset library</h1><p>The owner's template files: the inventory listed in the master workbook, plus any ZIP ingested here. Open an ingested workbook in the mapping studio to build a format from it.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <section v-if="can('layout.write')" class="r-card" aria-labelledby="ga-up"><h2 id="ga-up">Ingest a template ZIP</h2>
      <p class="r-small r-muted">Folders are read as Common/Central/State, then Act. Only .xlsx, .docx and .xls files are kept (5 MB each); anything else is listed as skipped.</p>
      <div class="r-row"><input type="file" accept=".zip" aria-label="Template ZIP" @change="file = $event.target.files[0]" /><button type="button" class="r-btn r-primary" :disabled="!file || busy" @click="ingest">{{ busy ? 'Ingesting…' : 'Upload and index' }}</button></div></section>
    <div class="ga-grid">
      <nav class="r-card ga-tree" aria-label="Folders"><h2 class="gb-side-h">Folders</h2>
        <button type="button" class="r-link-btn" @click="f.folder = ''; f.page = 1; load()">All</button>
        <details v-for="t in tops" :key="t"><summary><button type="button" class="r-link-btn" @click="f.folder = t + '/'; f.page = 1; load()">{{ t }}</button></summary>
          <ul><li v-for="(n, sub) in data.tree[t]" :key="sub"><button type="button" class="r-link-btn r-small" @click="f.folder = t + '/' + (sub ? sub + '/' : ''); f.page = 1; load()">{{ sub || '(files)' }} ({{ n }})</button></li></ul></details></nav>
      <section class="r-card r-flush" aria-label="Template assets">
        <div class="ol-filters gb-pad">
          <label class="r-field ol-q"><span>Search by form ID or name</span><input v-model="f.q" type="search" aria-label="Search templates" @change="f.page = 1; load()" /></label>
          <label class="r-field"><span>File type</span><select v-model="f.type" aria-label="File type" @change="load"><option value="">All</option><option>xlsx</option><option>docx</option><option>xls</option></select></label>
          <label class="r-field"><span>Origin</span><select v-model="f.origin" aria-label="Origin" @change="load"><option value="">All</option><option value="zip">Ingested ZIP</option><option value="inventory">Owner inventory</option></select></label>
        </div>
        <p class="r-small gb-pad">{{ data?.total ?? 0 }} file(s){{ f.folder ? ' in ' + f.folder : '' }}</p>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Template assets table"><table class="r-table"><thead><tr><th scope="col">File</th><th scope="col">State</th><th scope="col">Act</th><th scope="col">Form ID</th><th scope="col">Type</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead><tbody>
          <tr v-for="a in data?.items || []" :key="a.asset_id"><td><strong>{{ a.file_name }}</strong><br><span class="r-xs r-muted">{{ a.zip_path }} · {{ a.origin === 'zip' ? 'ingested' : 'inventory' }}</span></td><td>{{ a.inferred_state }}</td><td>{{ a.inferred_act }}</td><td>{{ a.inferred_form_id }}</td><td>{{ a.file_type }}</td>
            <td class="r-nowrap"><button type="button" class="r-btn r-sm" @click="preview(a)">Preview</button> <button v-if="a.origin === 'zip' && a.file_type === 'xlsx' && can('layout.write')" type="button" class="r-btn r-sm r-primary" @click="studio(a)">Open in mapping studio</button></td></tr>
        </tbody></table></div>
        <div class="r-row gb-pad"><button type="button" class="r-btn r-sm" :disabled="f.page <= 1" @click="f.page--; load()">Previous</button><span class="r-small">Page {{ f.page }}</span><button type="button" class="r-btn r-sm" :disabled="f.page * 50 >= (data?.total || 0)" @click="f.page++; load()">Next</button></div>
      </section>
    </div>
    <section v-if="pv" class="r-card r-section-sm" aria-live="polite"><div class="r-spread"><h2 class="r-m0">{{ pv.asset.file_name }}</h2><button type="button" class="r-btn r-sm r-ghost" @click="pv = null">Close</button></div>
      <p v-if="!pv.available" class="r-small">{{ pv.reason }}</p>
      <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="First sheet snapshot"><p class="r-small">First sheet: {{ pv.sheet }}</p><table class="r-table gb-sheet"><tbody><tr v-for="(row, i) in pv.rows" :key="i"><th scope="row">{{ i + 1 }}</th><td v-for="(c, j) in row" :key="j">{{ c }}</td></tr></tbody></table></div></section>
  </div>
</template>
<style>
.ga-grid{display:grid;grid-template-columns:240px minmax(0,1fr);gap:14px;align-items:start;margin-top:14px}
.ga-tree{max-height:70vh;overflow:auto}
.ga-tree ul{list-style:none;padding-left:12px}
@media (max-width: 900px){.ga-grid{grid-template-columns:1fr}}
</style>

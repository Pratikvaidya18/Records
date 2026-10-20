<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// RUN06 Input templates and synonyms, with the owner's CL-RUN-06 synonyms
// dictionary and CL-RUN-07 mapping manager. Saved client mapping templates
// are named and versioned (replace saves a new version; restore copies an
// old one forward; compare shows the changes; approve needs every
// mandatory field mapped and no conflicts). Synonyms are private to the
// organisation; sharing one with every organisation is only submitted for
// governed review. The owner's synonym dictionary and the Records header
// dictionary are shown read-only.
import {ref, computed, onMounted, watch} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import RecordsDictionary from '../components/mapping/RecordsDictionary.vue';
import '../components/review/review.css';
import {api} from '../api.js';
import {P, can} from '../nav.js';
import {route, setQuery} from '../router.js';
import {dateLabel} from '../constants.js';
import {DATA_TYPE_LABEL} from '../review.js';

const TABS = [{id: 'templates', label: 'Mapping templates'}, {id: 'manager', label: 'Mapping manager'}, {id: 'synonyms', label: 'Synonyms dictionary'}, {id: 'records', label: 'Records input template'}];
const props = defineProps({initialTab: {type: String, default: ''}});
const tab = ref(TABS.some(t => t.id === route.query.tab) ? route.query.tab : props.initialTab || 'templates');
watch(tab, v => setQuery({tab: v}));
const error = ref(null);
const notice = ref('');

// ---- templates ----
const templates = ref(null);
const open = ref(null);
const cmp = ref({from: 0, to: 0, changes: null});
async function loadTemplates() { try { templates.value = (await api('/mapping/templates')).templates || []; } catch (e) { error.value = e; templates.value = []; } }
async function openTpl(id) {
  error.value = null;
  try { open.value = await api('/mapping/templates/' + id); const v = open.value.versions; cmp.value = {from: v[1]?.version || v[0].version, to: v[0].version, changes: null}; } catch (e) { error.value = e; }
}
async function compare() {
  try { cmp.value.changes = (await api(`/mapping/templates/${open.value.id}/compare?from=${cmp.value.from}&to=${cmp.value.to}`)).changes; } catch (e) { error.value = e; }
}
async function restore(v) {
  if (!window.confirm(`Restore version ${v} as a new version ${open.value.version + 1}? Nothing is overwritten.`)) return;
  try { open.value = await api(`/mapping/templates/${open.value.id}/restore`, {method: 'POST', body: {version: v, expected_version: open.value.version}}); notice.value = `Restored v${v} as v${open.value.version}.`; loadTemplates(); } catch (e) { error.value = e; }
}
async function approve() {
  try { open.value = await api(`/mapping/templates/${open.value.id}/approve`, {method: 'POST', body: {version: open.value.version}}); notice.value = `Mapping v${open.value.version} approved.`; loadTemplates(); loadManager(); } catch (e) { error.value = e; }
}
async function del() {
  if (!window.confirm(`Delete “${open.value.name}” and all its versions? Datasets already converted keep their provenance.`)) return;
  try { await api('/mapping/templates/' + open.value.id, {method: 'DELETE'}); open.value = null; loadTemplates(); } catch (e) { error.value = e; }
}

// ---- manager ----
const mgr = ref(null);
const mgrTab = ref('');
async function loadManager() { try { mgr.value = await api('/mapping/manager' + (mgrTab.value ? '?data_type=' + mgrTab.value : '')); } catch (e) { error.value = e; } }
watch(mgrTab, loadManager);

// ---- synonyms ----
const syns = ref([]);
const synNote = ref('');
const ref0 = ref(null);
const synForm = ref({label: '', target: ''});
const fields = ref([]);
const synSearch = ref('');
const bulk = ref('');
// Learned synonyms come from hand-made decisions on convert; they can be
// edited, forgotten and their history read.
const synOrigin = ref('');
const synEdit = ref({id: '', target: ''});
watch(synOrigin, () => loadSyns());
async function loadSyns() {
  try { const r = await api('/mapping/synonyms' + (synOrigin.value ? '?origin=' + synOrigin.value : '')); syns.value = r.synonyms; synNote.value = r.note; } catch (e) { error.value = e; }
  try { if (!ref0.value) ref0.value = await api('/mapping/reference'); } catch { /* optional */ }
  try { if (!fields.value.length) fields.value = (await api('/mapping/fields')).fields; } catch { /* optional */ }
}
async function addSyn(label = synForm.value.label, target = synForm.value.target) {
  error.value = null;
  try { await api('/mapping/synonyms', {method: 'POST', body: {label, target}}); synForm.value = {label: '', target: ''}; await loadSyns(); return true; } catch (e) { error.value = e; return false; }
}
async function importBulk() {
  let n = 0;
  for (const line of bulk.value.split('\n')) { const [l, t] = line.split(','); if (l?.trim() && t?.trim() && await addSyn(l.trim(), t.trim())) n++; }
  notice.value = `${n} synonym(s) imported.`; bulk.value = '';
}
function exportCsv() {
  const rows = [['canonical_field', 'synonym_header', 'data_type', 'notes'], ...syns.value.map(s => [s.target, s.label, fields.value.find(f => f.id === s.target)?.data_type || '', s.sharing])];
  const blob = new Blob([rows.map(r => r.map(x => `"${String(x).replace(/"/g, '""')}"`).join(',')).join('\n')], {type: 'text/csv'});
  const a = document.createElement('a'); a.href = URL.createObjectURL(blob); a.download = 'records-synonyms.csv'; a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 10000);
}
async function delSyn(s) { try { await api('/mapping/synonyms/' + s.id, {method: 'DELETE'}); notice.value = s.origin === 'learned' ? `Forgot the learned mapping for “${s.label}”.` : ''; loadSyns(); } catch (e) { error.value = e; } }
async function saveSynEdit(s) {
  const t = synEdit.value.target;
  try { await api('/mapping/synonyms/' + s.id, {method: 'PUT', body: t === '__ignore__' ? {ignore: true} : {target: t}}); synEdit.value = {id: '', target: ''}; loadSyns(); } catch (e) { error.value = e; }
}
const synTargetText = s => s.status === 'ambiguous' ? 'ambiguous: ' + (s.candidates || []).join(' or ') : s.ignore ? 'leave unused' : s.target;
async function submitSyn(s) { try { const r = await api(`/mapping/synonyms/${s.id}/submit`, {method: 'POST'}); notice.value = r.review_note; loadSyns(); } catch (e) { error.value = e; } }
const ownerSyns = computed(() => {
  const s = synSearch.value.trim().toLowerCase();
  return (ref0.value?.synonyms || []).filter(x => !s || [x.synonym_header, x.canonical_field, x.records_target].join(' ').toLowerCase().includes(s));
});

onMounted(() => { loadTemplates(); loadManager(); loadSyns(); });
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Prepare</p><h1>Input templates and synonyms</h1><p>Reusable, versioned client mappings and synonyms, private to your organisation.</p></div>
      <RLink :to="P.run('mapping')" class="r-btn r-primary">Map a file</RLink>
    </div>
    <div class="rv-tabs" role="tablist" aria-label="Templates and synonyms">
      <button v-for="t in TABS" :key="t.id" type="button" role="tab" :aria-selected="tab === t.id" @click="tab = t.id">{{ t.label }}</button>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok r-small" role="status"><span class="r-alert-icon" aria-hidden="true">✓</span><span>{{ notice }}</span></p>

    <div v-if="tab === 'templates'" class="rv-grid">
      <section class="r-card r-flush" aria-labelledby="it-t-h">
        <div class="r-card-head"><h2 id="it-t-h">Saved mapping templates</h2><span class="r-badge">{{ templates?.length ?? 0 }}</span></div>
        <p v-if="templates && !templates.length" class="r-card-body r-empty"><strong>No templates yet</strong>Map a client file and save it as a template; the next file in the same layout is proposed from it.</p>
        <ul v-else class="r-actions-list" data-test="template-list">
          <li v-for="t in templates || []" :key="t.id"><span><strong>{{ t.name }}</strong> <span class="r-badge" :class="t.approved ? 'r-ok' : 'r-outline'">v{{ t.version }}{{ t.approved ? ' approved' : '' }}</span><br>
            <span class="r-xs r-muted">{{ t.mapped }} of {{ t.columns }} columns mapped · {{ t.versions_count }} version(s) · {{ t.scope }} · last used {{ t.last_used_at ? dateLabel(t.last_used_at) : 'never' }}<template v-if="t.effective_from"> · from {{ t.effective_from }}</template></span></span>
            <button type="button" class="r-btn r-sm" @click="openTpl(t.id)">Open</button></li>
        </ul>
      </section>
      <section v-if="open" class="r-card" aria-labelledby="it-o-h" data-test="template-detail">
        <h2 id="it-o-h">{{ open.name }} <span class="r-badge">v{{ open.version }}</span></h2>
        <p class="r-small" data-test="tpl-gate">Mandatory mapped: <strong>{{ open.gate.mandatory_mapped }}/{{ open.gate.mandatory_total }}</strong> · Conflicts: {{ open.gate.conflicts }}<template v-if="open.gate.missing.length"> · missing {{ open.gate.missing.join(', ') }}</template></p>
        <div class="r-row">
          <button v-if="can('mapping.write')" type="button" class="r-btn r-primary r-sm" :disabled="open.approved || !open.gate.can_approve" @click="approve">{{ open.approved ? `v${open.version} approved` : `Approve mapping v${open.version}` }}</button>
          <button v-if="can('mapping.write')" type="button" class="r-btn r-sm r-ghost" @click="del">Delete template</button>
        </div>
        <h3>Versions</h3>
        <ul class="rv-hist"><li v-for="v in open.versions" :key="v.version" :class="v.approved_at ? 'approved' : ''"><strong>v{{ v.version }}</strong> · {{ dateLabel(v.saved_at) }} by {{ v.saved_by_name }}<template v-if="v.note"> — {{ v.note }}</template><template v-if="v.approved_at"> · approved by {{ v.approved_by_name }}</template>
          <button v-if="v.version !== open.version && can('mapping.write')" type="button" class="r-link-btn r-xs" @click="restore(v.version)">Restore</button></li></ul>
        <h3>Compare versions</h3>
        <div class="rv-filters">
          <label class="r-field"><span class="r-label">From</span><select v-model.number="cmp.from"><option v-for="v in open.versions" :key="v.version" :value="v.version">v{{ v.version }}</option></select></label>
          <label class="r-field"><span class="r-label">To</span><select v-model.number="cmp.to"><option v-for="v in open.versions" :key="v.version" :value="v.version">v{{ v.version }}</option></select></label>
          <button type="button" class="r-btn r-sm" @click="compare">Compare</button>
        </div>
        <p v-if="cmp.changes && !cmp.changes.length" class="r-small r-muted">No differences.</p>
        <ul v-else-if="cmp.changes" class="r-small" data-test="tpl-compare"><li v-for="c in cmp.changes" :key="c.column"><strong>{{ c.column }}</strong>: {{ c.change }}<template v-if="c.from !== undefined"> from {{ c.from || 'unused' }}</template><template v-if="c.to !== undefined"> to {{ c.to || 'unused' }}</template></li></ul>
        <h3>Current mapping</h3>
        <ul class="r-small"><li v-for="(t, h) in open.mappings" :key="h"><span class="r-mono">{{ h }}</span> → {{ t || 'unused' }}<template v-if="open.transforms?.[t]"> ({{ open.transforms[t].kind }})</template></li></ul>
      </section>
    </div>

    <section v-if="tab === 'manager'" class="r-card r-flush" aria-labelledby="it-m-h">
      <div class="r-card-head"><h2 id="it-m-h">Mapping manager</h2>
        <div class="rv-tabs r-m0" role="tablist" aria-label="Data type"><button type="button" role="tab" :aria-selected="mgrTab === ''" @click="mgrTab = ''">All</button><button v-for="t in mgr?.tabs || []" :key="t" type="button" role="tab" :aria-selected="mgrTab === t" @click="mgrTab = t">{{ DATA_TYPE_LABEL[t] }}</button></div></div>
      <ul v-if="mgr?.templates?.length" class="r-actions-list"><li v-for="g in mgr.templates" :key="g.id"><span><strong>{{ g.name }}</strong> v{{ g.version }} · Mandatory mapped {{ g.mandatory_mapped }}/{{ g.mandatory_total }} · Conflicts {{ g.conflicts }}</span><span class="r-badge" :class="g.approved ? 'r-ok' : g.can_approve ? 'r-info' : 'r-warn'">{{ g.approved ? 'Approved' : g.can_approve ? 'Ready to approve' : 'Gate not met' }}</span></li></ul>
      <p v-if="mgr && !mgr.rows.length" class="r-card-body r-small r-muted">No saved mapping rows yet.</p>
      <div v-else-if="mgr" class="r-table-wrap" tabindex="0" role="region" aria-label="Mapping rows">
        <table class="r-table" data-test="manager-table">
          <thead><tr><th scope="col">company_code</th><th scope="col">data_type</th><th scope="col">source_file</th><th scope="col">source_sheet</th><th scope="col">source_column</th><th scope="col">canonical_field</th><th scope="col">transform</th><th scope="col">is_mandatory</th><th scope="col">mapping_version</th><th scope="col">effective_from</th></tr></thead>
          <tbody><tr v-for="(r, i) in mgr.rows" :key="i"><td class="r-xs">{{ r.company_code }}</td><td>{{ DATA_TYPE_LABEL[r.data_type] }}</td><td>{{ r.source_file || '—' }}</td><td>{{ r.source_sheet || '—' }}</td><td class="r-mono r-xs">{{ r.source_column }}</td>
            <td class="r-mono r-xs">{{ r.canonical_field }}<span v-if="r.owner_field" class="r-muted"> ({{ r.owner_field }})</span></td><td>{{ r.transform || '—' }}</td><td>{{ r.is_mandatory }}</td><td>v{{ r.mapping_version }}{{ r.approved ? ' ✓' : '' }}</td><td>{{ r.effective_from || '—' }}</td></tr></tbody>
        </table>
      </div>
    </section>

    <div v-if="tab === 'synonyms'" class="r-stack">
      <section class="r-card" aria-labelledby="it-s-h">
        <h2 id="it-s-h">Your organisation’s synonyms</h2>
        <p class="r-small r-muted">{{ synNote }}</p>
        <form v-if="can('mapping.write')" class="rv-form-row" @submit.prevent="addSyn()">
          <label class="r-field"><span class="r-label">synonym_header</span><input v-model="synForm.label" required maxlength="120" placeholder="e.g. Pay Days" /></label>
          <label class="r-field"><span class="r-label">canonical_field</span><select v-model="synForm.target" required><option value="" disabled>Choose</option><option v-for="f in fields" :key="f.id" :value="f.id">{{ f.label }} ({{ f.id }})</option></select></label>
          <div class="r-field"><span class="r-label">&nbsp;</span><button type="submit" class="r-btn r-primary">Add synonym row</button></div>
        </form>
        <label class="r-field it-origin"><span class="r-label">Show</span><select v-model="synOrigin" aria-label="Synonym origin"><option value="">All synonyms</option><option value="learned">Learned from your choices</option><option value="manual">Added by hand</option></select></label>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Organisation synonyms">
          <table class="r-table" data-test="synonym-table">
            <thead><tr><th scope="col">canonical_field</th><th scope="col">synonym_header</th><th scope="col">data_type</th><th scope="col">origin</th><th scope="col">notes</th><th scope="col"></th></tr></thead>
            <tbody><tr v-if="!syns.length"><td colspan="6" class="r-muted r-small">No synonyms yet.</td></tr>
              <tr v-for="s in syns" :key="s.id" :data-origin="s.origin"><td class="r-mono r-xs">
                  <template v-if="synEdit.id === s.id"><select v-model="synEdit.target" :aria-label="'New field for ' + s.label"><option value="__ignore__">Leave unused</option><option v-for="f in fields" :key="f.id" :value="f.id">{{ f.label }} ({{ f.id }})</option></select> <button type="button" class="r-link-btn r-xs" :disabled="!synEdit.target" @click="saveSynEdit(s)">Save</button></template>
                  <template v-else>{{ synTargetText(s) }}</template></td>
                <td>{{ s.label }}</td><td>{{ DATA_TYPE_LABEL[fields.find(f => f.id === s.target)?.data_type] || '—' }}</td>
                <td class="r-xs"><span class="r-badge" :class="s.origin === 'learned' ? 'r-info' : 'r-outline'">{{ s.origin === 'learned' ? 'Learned' : 'Added by hand' }}</span><span v-if="s.origin === 'learned'"> · confirmed {{ s.confirmations }}×</span><span v-if="s.scope === 'client (private)'"> · this client</span></td>
                <td class="r-xs">{{ s.sharing === 'submitted_for_review' ? 'Submitted for governed review ' + dateLabel(s.submitted_at) : 'Private to this organisation' }} · {{ s.origin === 'learned' ? s.provenance : 'added by ' + s.created_by_name }}
                  <details v-if="s.history?.length" class="r-xs"><summary>History ({{ s.history.length }})</summary><ol><li v-for="(h, i) in s.history" :key="i">{{ h.ignore ? 'leave unused' : h.target }} · {{ h.by_name }} · {{ dateLabel(h.at) }} · {{ h.via }}</li></ol></details></td>
                <td class="r-nowrap"><button v-if="s.sharing === 'private' && can('mapping.write')" type="button" class="r-link-btn r-xs" @click="submitSyn(s)">Share globally (submit for review)</button> <button v-if="can('mapping.write')" type="button" class="r-link-btn r-xs" @click="synEdit = {id: s.id, target: s.ignore ? '__ignore__' : s.target}">Edit</button> <button v-if="can('mapping.write')" type="button" class="r-link-btn r-xs" @click="delSyn(s)">{{ s.origin === 'learned' ? 'Forget this' : 'Delete' }}</button></td></tr></tbody>
          </table>
        </div>
        <details class="r-section"><summary class="r-small">Bulk import and export</summary>
          <label class="r-field"><span class="r-label">One “synonym_header,canonical_field” per line</span><textarea v-model="bulk" rows="3"></textarea></label>
          <div class="r-row"><button type="button" class="r-btn r-sm" :disabled="!bulk.trim() || !can('mapping.write')" @click="importBulk">Bulk import</button><button type="button" class="r-btn r-sm" @click="exportCsv">Export CSV</button></div></details>
      </section>
      <section class="r-card r-flush" aria-labelledby="it-o2-h">
        <div class="r-card-head"><h2 id="it-o2-h">Owner synonym dictionary ({{ ref0?.synonyms?.length || 0 }})</h2><span class="r-badge r-warn">owner supplied, unverified</span></div>
        <div class="r-card-body"><input type="search" v-model="synSearch" placeholder="Search the dictionary" aria-label="Search the owner dictionary" /></div>
        <div class="r-table-wrap rv-scroll" tabindex="0" role="region" aria-label="Owner synonym dictionary">
          <table class="r-table"><thead><tr><th scope="col">canonical_field</th><th scope="col">synonym_header</th><th scope="col">data_type</th><th scope="col">confidence</th><th scope="col">Records field</th></tr></thead>
            <tbody><tr v-for="(s, i) in ownerSyns" :key="i"><td class="r-mono r-xs">{{ s.canonical_field }}</td><td>{{ s.synonym_header }}</td><td>{{ s.domain }}</td><td>{{ s.confidence }}</td><td class="r-mono r-xs">{{ s.records_target || 'not supported yet' }}</td></tr></tbody></table>
        </div>
        <p class="r-xs r-muted r-card-body" v-if="ref0">Source: {{ ref0.sources?.[0]?.file }} (sha256 {{ ref0.sources?.[0]?.sha256?.slice(0, 12) }}…). The Records field is our crosswalk.</p>
      </section>
      <RecordsDictionary />
    </div>

    <section v-if="tab === 'records'" class="r-card r-raised" aria-labelledby="it-r-h">
      <h2 id="it-r-h">Records input template</h2>
      <p class="r-small">One workbook with sheets for Locations, Employees, Monthly wages, Attendance and Events, optional Accidents, Maternity and Bonus, plus a README sheet that describes every column. Leave a cell blank when a fact is not known — blank is never treated as zero. Files in this template need no mapping.</p>
      <div class="r-row"><a class="r-btn r-primary" href="/api/v2/templates/input.xlsx" download>Download template (.xlsx)</a><RLink :to="P.run('sources')" class="r-btn">Upload in a run</RLink><RLink :to="P.classic" class="r-btn r-ghost">Classic mapping workspace</RLink></div>
    </section>
  </div>
</template>

<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-LIB-01 Master obligation library: the owner's register and return
// obligations (REGISTER_MASTER 1,519 · RETURNS_MASTER 134, owner supplied,
// unverified) with each one's template status. Edits are drafts published
// through releases (maker-checker).
import {onMounted, reactive, ref, watch} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {navigate} from '../../router.js';
import {g, STATUS_TONE, TEMPLATE_TEXT} from '../../gov.js';

const sum = ref(null);
const rows = ref([]);
const total = ref(0);
const loading = ref(true);
const error = ref(null);
const f = reactive({kind: 'register', state: '', act: '', frequency: '', auto_generation: '', status: '', mapped: '', q: '', page: 1});
async function load() {
  loading.value = true; error.value = null;
  try {
    const qs = new URLSearchParams(Object.entries(f).filter(([, v]) => v !== '' && v != null).map(([k, v]) => [k, String(v)]));
    const r = await g('/rr/obligations?' + qs);
    rows.value = r.items; total.value = r.total;
  } catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(async () => { try { sum.value = await g('/rr/summary'); } catch (e) { error.value = e; } load(); });
let t;
watch(() => [f.kind, f.state, f.act, f.frequency, f.auto_generation, f.status, f.mapped], () => { f.page = 1; load(); });
watch(() => f.q, () => { clearTimeout(t); t = setTimeout(() => { f.page = 1; load(); }, 300); });
function reset() { Object.assign(f, {state: '', act: '', frequency: '', auto_generation: '', status: '', mapped: '', q: '', page: 1}); }
const edit = key => navigate('/records/workspace/governance/library/obligation?key=' + encodeURIComponent(key));
function exportPage() {
  const cols = ['key', 'name', 'form_id', 'act', 'state', 'frequency', 'appropriate_government', 'establishment_type', 'scenario', 'auto_generation', 'template_status', 'linked_format_id'];
  const esc = v => '"' + String(v ?? '').replace(/"/g, '""') + '"';
  const csv = [cols.join(','), ...rows.value.map(r => cols.map(c => esc(r[c])).join(','))].join('\n');
  const a = document.createElement('a'); a.href = URL.createObjectURL(new Blob([csv], {type: 'text/csv'})); a.download = `obligations-page-${f.page}.csv`; a.click();
}
</script>

<template>
  <div class="gv-page">
    <div class="r-page-head"><div><p class="r-eyebrow">Library · ADM-LIB-01</p><h1>Master obligation library</h1>
      <p>Every register and return obligation from the owner's master tracker, linked to a format in the Records library where the form number and state match.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="sum" class="r-alert r-info">Source: {{ sum.source.file }} (sha256 {{ sum.source.sha256.slice(0, 12) }}…) · <strong>{{ sum.source.status.replace(/_/g, ' ') }}</strong>. {{ sum.source.note }}</p>
    <div v-if="sum" class="ol-stats">
      <div v-for="(n, st) in sum.counts[f.kind || 'register']" :key="st" class="r-card ol-stat"><span class="r-badge" :class="STATUS_TONE[st] || 'r-outline'">{{ TEMPLATE_TEXT[st] || st }}</span><strong>{{ n }}</strong></div>
    </div>
    <section class="r-card ol-filters" aria-label="Filters">
      <label class="r-field"><span>Kind</span><select v-model="f.kind" aria-label="Kind"><option value="register">Registers</option><option value="return">Returns</option><option value="">Both</option></select></label>
      <label class="r-field"><span>State</span><select v-model="f.state" aria-label="State"><option value="">All</option><option v-for="s in sum?.states || []" :key="s" :value="s">{{ s }}</option></select></label>
      <label class="r-field"><span>Act</span><select v-model="f.act" aria-label="Act"><option value="">All</option><option v-for="s in sum?.acts || []" :key="s" :value="s">{{ s }}</option></select></label>
      <label class="r-field"><span>Frequency</span><select v-model="f.frequency" aria-label="Frequency"><option value="">All</option><option v-for="s in ['Monthly', 'Ongoing', 'Annual', 'On Event', 'Quarterly', 'Half-Yearly', 'One-time']" :key="s">{{ s }}</option></select></label>
      <label class="r-field"><span>Auto-generation</span><select v-model="f.auto_generation" aria-label="Auto-generation"><option value="">All</option><option value="Y">Yes</option><option value="N">No</option></select></label>
      <label class="r-field"><span>Template</span><select v-model="f.mapped" aria-label="Template mapped"><option value="">All</option><option value="mapped">Mapped</option><option value="unmapped">Unmapped</option></select></label>
      <label class="r-field ol-q"><span>Search</span><input v-model="f.q" type="search" aria-label="Search obligations" placeholder="Register name, form, act or key" /></label>
      <button type="button" class="r-btn r-ghost" @click="reset">Reset filters</button>
    </section>
    <section class="r-card r-flush" aria-label="Obligations">
      <div class="r-panel-head gv-ph r-spread"><h2>{{ total }} obligation(s)</h2><button type="button" class="r-btn r-sm" :disabled="!rows.length" @click="exportPage">Export this page (CSV)</button></div>
      <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Obligations table"><table class="r-table ol-table">
        <thead><tr><th scope="col">Register name</th><th scope="col">Form ID</th><th scope="col">Applicable Act</th><th scope="col">State</th><th scope="col">Frequency</th><th scope="col">Appropriate Government</th><th scope="col">Establishment / scenario</th><th scope="col">Auto-gen</th><th scope="col">Template</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
        <tbody>
          <tr v-for="r in rows" :key="r.key">
            <td><strong>{{ r.name }}</strong><span v-if="r.retire_from" class="r-badge r-warn">retires {{ r.retire_from }}</span><span v-if="r.pending_drafts" class="r-badge r-info">{{ r.pending_drafts }} draft change(s)</span></td>
            <td>{{ r.form_id }}</td><td class="r-small">{{ r.act }}</td><td>{{ r.state }}</td><td>{{ r.frequency }}</td><td>{{ r.appropriate_government }}</td>
            <td class="r-small">{{ r.establishment_type }}<br><span class="r-muted">{{ r.scenario }}</span></td><td>{{ r.auto_generation }}</td>
            <td><span class="r-badge" :class="STATUS_TONE[r.template_status]">{{ TEMPLATE_TEXT[r.template_status] }}</span><br><span class="r-xs r-muted">{{ r.linked_format_id || 'score ' + r.match_score }}</span></td>
            <td><button type="button" class="r-btn r-sm" :aria-label="'Open ' + r.name + ' ' + r.state" @click="edit(r.key)">Open</button></td>
          </tr>
          <tr v-if="!rows.length"><td colspan="10" class="r-empty">No obligation matches these filters.</td></tr>
        </tbody>
      </table></div>
      <div class="r-row gb-pad"><button type="button" class="r-btn r-sm" :disabled="f.page <= 1" @click="f.page--; load()">Previous</button><span class="r-small">Page {{ f.page }} of {{ Math.max(1, Math.ceil(total / 50)) }}</span><button type="button" class="r-btn r-sm" :disabled="f.page * 50 >= total" @click="f.page++; load()">Next</button></div>
    </section>
  </div>
</template>

<style>
.ol-stats{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:10px;margin-bottom:12px}
.ol-stat{display:flex;justify-content:space-between;align-items:center;padding:12px 14px}
.ol-stat strong{font-size:22px}
.ol-filters{display:flex;flex-wrap:wrap;gap:10px;align-items:end;margin-bottom:12px}
.ol-filters .r-field{min-width:140px}
.ol-q{flex:1;min-width:220px}
.ol-table td{vertical-align:top}
</style>

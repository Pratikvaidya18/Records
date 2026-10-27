<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Returns & reminders: statutory remittances and returns per location and
// period (GET /returns?from&to), with what a person has recorded against each
// (POST /returns/:id/status). Due dates come from the server with provenance;
// what is not computed is listed, not hidden.
import ModulePrompt from '../components/integrations/ModulePrompt.vue'; // workstream I
import {ref, reactive, computed, onMounted, nextTick} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import ProvBadge from '../components/ProvBadge.vue';
import ReturnFile from '../components/ReturnFile.vue';
import {SVC, workbenchFormsOf} from '../managed.js'; // phase 2 C: workbench links
import {api, asList} from '../api.js';
import {route, setQuery} from '../router.js';
import {store, refreshLocations} from '../store.js';
import {P, can} from '../nav.js';
import {RETURN_STATUS, RETURN_MARKS, actLabel, periodLabel, dateLabel, monthOf} from '../constants.js';
import BulkUploadCard from '../components/BulkUploadCard.vue'; // workstream U: bulk upload

// mode: 'overview' (RET01) lists obligations; 'reminders' (RET03) also records preparation and filing evidence.
const props = defineProps({mode: {type: String, default: 'reminders'}});
const q = route.query;
const from = ref(typeof q.from === 'string' && /^\d{4}-\d{2}$/.test(q.from) ? q.from : monthOf(new Date(), -1));
const to = ref(typeof q.to === 'string' && /^\d{4}-\d{2}$/.test(q.to) ? q.to : monthOf(new Date(), 2));
const fLoc = ref(typeof q.location === 'string' ? q.location : '');
const fStatus = ref(typeof q.status === 'string' ? q.status : '');
const items = ref([]);
const unsupported = ref([]);
const note = ref('');
const loading = ref(false);
const loaded = ref(false);
const error = ref(null);
const notice = ref('');
const editing = ref(null);     // {id, status}
const form = reactive({reference: '', note: ''});
const saving = ref(false);
const saveError = ref(null);

async function load() {
  if (to.value < from.value) to.value = from.value;
  loading.value = true; error.value = null;
  setQuery({from: from.value, to: to.value});
  try {
    const r = await api(`/returns?from=${encodeURIComponent(from.value)}&to=${encodeURIComponent(to.value)}`);
    items.value = asList(r, 'items');
    unsupported.value = Array.isArray(r?.unsupported) ? r.unsupported : [];
    note.value = r?.note || '';
    loaded.value = true;
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
onMounted(() => { if (!store.locations) refreshLocations().catch(() => {}); load(); });

const locOptions = computed(() => {
  const m = new Map();
  for (const i of [...items.value, ...unsupported.value]) if (i.location_id) m.set(i.location_id, i.location_name || i.location_id);
  return [...m];
});
const shown = computed(() => items.value
  .filter(i => (!fLoc.value || i.location_id === fLoc.value) && (!fStatus.value || i.status === fStatus.value))
  .sort((a, b) => String(a.due_date).localeCompare(String(b.due_date)) || String(a.location_name).localeCompare(String(b.location_name))));
const byMonth = computed(() => {
  const g = new Map();
  for (const i of shown.value) { const k = String(i.due_date || '').slice(0, 7) || 'undated'; if (!g.has(k)) g.set(k, []); g.get(k).push(i); }
  return [...g];
});
const counts = computed(() => items.value.reduce((m, i) => (m[i.status] = (m[i.status] || 0) + 1, m), {}));
const shownUnsupported = computed(() => unsupported.value.filter(u => !fLoc.value || u.location_id === fLoc.value));
function filterChanged() { setQuery({location: fLoc.value, status: fStatus.value}); }

async function startMark(item, status) {
  editing.value = {id: item.id, status};
  form.reference = status === 'due' ? '' : item.reference || ''; form.note = status === 'due' ? '' : item.note || '';
  saveError.value = null; notice.value = ''; refMissing.value = false;
  await nextTick();
  document.getElementById('rt-ref')?.focus();
}
const refMissing = ref(false);
async function save(item) {
  if (!editing.value || saving.value) return;
  refMissing.value = editing.value.status === 'acknowledged' && !form.reference.trim();
  if (refMissing.value) { document.getElementById('rt-ref')?.focus(); return; }
  saving.value = true; saveError.value = null;
  try {
    const updated = await api(`/returns/${encodeURIComponent(item.id)}/status`, {method: 'POST', body: {status: editing.value.status, reference: form.reference.trim(), note: form.note.trim()}});
    const i = items.value.findIndex(x => x.id === item.id);
    if (i >= 0) {
      const merged = {...items.value[i], ...(updated || {}), status: updated?.status || editing.value.status};
      // Reopening clears what was recorded; the API omits the emptied reference and note.
      if (editing.value.status === 'due') { merged.reference = updated?.reference || ''; merged.note = updated?.note || ''; }
      items.value[i] = merged;
    }
    const st = updated?.status || editing.value.status;
    notice.value = `${item.obligation} · ${item.location_name || ''} recorded as ${RETURN_STATUS[st]?.label.toLowerCase() || st}.`;
    editing.value = null;
    store.returnsVersion++;
  } catch (e) { saveError.value = e; }
  finally { saving.value = false; }
}
const monthTitle = k => k === 'undated' ? 'No due date' : 'Due in ' + periodLabel(k);
const dayOf = d => { const m = /^\d{4}-\d{2}-(\d{2})/.exec(d || ''); return m ? Number(m[1]) : '—'; };
const monOf = d => periodLabel(String(d || '').slice(0, 7)).split(' ')[0];
</script>

<template>
  <div>
    <div class="r-page-head" data-tour="returns-overview">
      <div><p class="r-eyebrow">Returns</p><h1>{{ mode === 'overview' ? 'Returns overview' : 'Obligations, reminders and filing evidence' }}</h1><p>{{ mode === 'overview' ? 'Statutory remittances and returns for your locations, by period, with the source of every due date.' : 'Record what was prepared, filed and acknowledged for each obligation, with the reference.' }}</p></div>
      <div class="r-row"><RLink v-if="mode === 'overview'" :to="P.reminders + (route.query.from ? '?from=' + from + '&to=' + to : '')" class="r-btn r-primary">Record filing evidence</RLink><RLink v-else :to="P.returns" class="r-btn">Returns overview</RLink></div>
    </div>

    <div class="r-alert r-warn r-returns-note" role="note" data-test="not-filed-note">
      <span class="r-alert-icon" aria-hidden="true">!</span>
      <div><strong>A generated or downloaded file is not a filed return.</strong> Records prepares registers and tracks what you record here; it does not file anything with an authority. Mark an item as filed only after you have filed it, and keep the authority’s acknowledgement.</div>
    </div>
    <ModulePrompt need="challan" /><!-- workstream I -->

    <section v-if="mode === 'overview'" class="r-card r-soft-card r-section-b" aria-labelledby="r-direct-h">
      <h2 id="r-direct-h" class="r-m0">Prepare a return directly</h2>
      <p class="r-small">Annual and half-yearly returns (CLRA, ISMW, Minimum Wages, Bonus, Maharashtra S&amp;E, Labour Code returns) are prepared field by field in the return workbench from the owner’s templates, prefilled from your data and editable. No register run is needed. Prepared from your data; Records does not file returns.</p>
      <div class="r-row"><RLink to="/records/workspace/returns/new" class="r-btn r-primary">Open the return workbench</RLink><RLink to="/records/workspace/returns/evidence" class="r-btn">Evidence vault</RLink><RLink to="/records/workspace/returns/queue" class="r-btn">Returns queue</RLink><RLink to="/records/workspace/returns/summary" class="r-btn">Returns summary</RLink></div>
    </section>

    <form class="r-card r-ret-filters" aria-label="Returns period" @submit.prevent="load">
      <label class="r-field"><span>From</span><input v-model="from" type="month" required /></label>
      <label class="r-field"><span>To</span><input v-model="to" type="month" :min="from" required /></label>
      <button type="submit" class="r-btn" :disabled="loading">{{ loading ? 'Loading…' : 'Show' }}</button>
      <label class="r-field"><span>Location</span><select v-model="fLoc" aria-label="Location" @change="filterChanged"><option value="">All locations</option><option v-for="[id, name] in locOptions" :key="id" :value="id">{{ name }}</option></select></label>
      <label class="r-field"><span>Status</span><select v-model="fStatus" aria-label="Status" @change="filterChanged"><option value="">Any status</option><option v-for="(s, k) in RETURN_STATUS" :key="k" :value="k">{{ s.label }}</option></select></label>
    </form>

    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="note" class="r-small r-muted r-section" data-test="returns-note">{{ note }}</p>

    <div v-if="loaded" class="r-ret-counts" aria-label="Status counts">
      <span v-for="(s, k) in RETURN_STATUS" :key="k" class="r-badge" :class="s.cls">{{ s.label }} {{ counts[k] || 0 }}</span>
    </div>

    <p v-if="loading && !loaded" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading obligations…</p>
    <div v-else-if="loaded && !items.length" class="r-card r-empty r-section"><strong>No obligations computed for {{ periodLabel(from) }} – {{ periodLabel(to) }}</strong>
      <template v-if="store.locations && !store.locations.length">Add a location first: obligations follow each location’s state and establishment type. <RLink to="/records/workspace/locations">Manage locations</RLink></template>
      <template v-else>See “Not computed” below for what Records does not schedule.</template></div>
    <div v-else-if="loaded && !shown.length" class="r-card r-empty r-section"><strong>Nothing matches these filters</strong></div>

    <section v-for="[month, list] in byMonth" :key="month" class="r-card r-flush r-section r-ret-month" :aria-label="monthTitle(month)">
      <div class="r-card-head"><h2>{{ monthTitle(month) }}</h2><span class="r-badge">{{ list.length }}</span></div>
      <ul class="r-ret-list">
        <li v-for="i in list" :key="i.id" class="r-ret-item" :data-return="i.id">
          <div class="r-date-sq" aria-hidden="true"><small>{{ monOf(i.due_date) }}</small>{{ dayOf(i.due_date) }}</div>
          <div class="r-ret-main">
            <div class="r-ret-title"><strong>{{ i.obligation }}</strong> <span class="r-badge" :class="RETURN_STATUS[i.status]?.cls" data-test="return-status">{{ RETURN_STATUS[i.status]?.label || i.status }}</span>
              <span v-if="i.computed_status && i.computed_status !== i.status" class="r-xs r-muted">by date: {{ RETURN_STATUS[i.computed_status]?.label.toLowerCase() || i.computed_status }}</span></div>
            <p class="r-small r-m0">{{ i.location_name }}<template v-if="i.state"> · {{ i.state }}</template> · period {{ periodLabel(i.period) }} · due {{ dateLabel(i.due_date) }}</p>
            <p class="r-xs r-muted r-m0">{{ i.authority || 'Authority not recorded' }}<template v-if="i.act_code"> · {{ actLabel(i.act_code) }}</template></p>
            <p class="r-xs r-m0 r-ret-prov"><ProvBadge :rule="i.provenance" /> <span class="r-muted">{{ i.provenance?.source }}</span><template v-if="i.provenance?.note"><span class="r-muted"> — {{ i.provenance.note }}</span></template></p>
            <p v-if="i.conflict" class="r-xs r-m0" data-test="return-conflict"><span class="r-badge r-warn">Sources disagree</span> {{ i.conflict }} — check the due date with the authority.</p>
            <p v-if="i.portal_only || i.format_note" class="r-xs r-m0 r-muted" data-test="return-portal-only">{{ i.format_note || 'portal only, no printable format' }}: file it on the authority’s portal.</p>
            <p v-if="i.reference || i.note" class="r-xs r-m0">Recorded<template v-if="i.reference">: reference <span class="r-mono">{{ i.reference }}</span></template><template v-if="i.note"> · {{ i.note }}</template><template v-if="i.updated_at"> · {{ dateLabel(i.updated_at) }}</template></p>

            <form v-if="editing?.id === i.id" class="r-soft r-ret-form" :aria-label="'Record ' + (RETURN_STATUS[editing.status]?.label || '') + ' for ' + i.obligation" @submit.prevent="save(i)">
              <p class="r-small r-m0"><strong>{{ editing.status === 'due' ? 'Reopen as due' : RETURN_MARKS.find(m => m.status === editing.status)?.label }}</strong> — {{ editing.status === 'prepared' ? 'the return is ready for signature; nothing has been filed.' : editing.status === 'filed' ? 'you filed it with the authority. Enter the challan or acknowledgement number.' : editing.status === 'acknowledged' ? 'the authority acknowledged it. The acknowledgement reference is required.' : 'clears what was recorded; the status follows the due date again.' }}</p>
              <div class="r-form-grid">
                <label class="r-field"><span>Reference number <small class="r-muted">{{ editing.status === 'acknowledged' ? 'required' : editing.status === 'filed' ? 'challan / ARN' : 'optional' }}</small></span><input id="rt-ref" v-model="form.reference" maxlength="120" autocomplete="off" :aria-invalid="refMissing ? 'true' : null" :aria-describedby="refMissing ? 'rt-ref-e' : null" /><span v-if="refMissing" id="rt-ref-e" class="r-field-error">Enter the acknowledgement reference.</span></label>
                <label class="r-field"><span>Note <small class="r-muted">optional</small></span><input id="rt-note" v-model="form.note" maxlength="500" autocomplete="off" /></label>
              </div>
              <ApiAlert :error="saveError" @dismiss="saveError = null" />
              <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="saving">{{ saving ? 'Saving…' : 'Save' }}</button><button type="button" class="r-btn r-ghost" @click="editing = null">Cancel</button></div>
            </form>
            <p v-else-if="mode === 'overview'" class="r-xs r-m0"><RLink :to="P.reminders">Record evidence for this obligation</RLink></p>
            <div v-else-if="can('return.write')" class="r-row r-ret-actions">
              <button v-for="m in RETURN_MARKS" :key="m.status" type="button" class="r-btn r-sm" :disabled="i.status === m.status" @click="startMark(i, m.status)">{{ m.label }}</button>
              <button v-if="['prepared', 'filed', 'acknowledged'].includes(i.status)" type="button" class="r-link-btn r-xs" @click="startMark(i, 'due')">Reopen as due</button>
            </div>
            <p class="r-xs r-m0 r-ret-wb"><RLink :to="'/records/workspace/returns/' + i.id">Open workspace</RLink><template v-for="fid in workbenchFormsOf(i)" :key="fid"> · <RLink :to="SVC.newWorkbench(fid, i.location_id, i.period, i.id)">Open workbench ({{ fid }})</RLink></template></p>
            <ReturnFile :item="i" />
          </div>
        </li>
      </ul>
    </section>

    <section v-if="loaded" class="r-card r-section" aria-labelledby="r-unsup-h">
      <h2 id="r-unsup-h">Not computed</h2>
      <p class="r-small r-muted">Records does not schedule these for your locations. They are not “nothing due” — check them separately.</p>
      <ul v-if="shownUnsupported.length" class="r-unsup-list" data-test="unsupported">
        <li v-for="(u, n) in shownUnsupported" :key="n"><strong>{{ u.obligation }}</strong> · {{ u.location_name || u.location_id }}<template v-if="u.state"> ({{ u.state }})</template><br><span class="r-small r-muted">{{ u.reason }}</span></li>
      </ul>
      <p v-else class="r-small">The server listed nothing as unsupported for this range.</p>
    </section>
    <BulkUploadCard kind="return_filings" />
  </div>
</template>

<style>
.r-returns-note{font-size:var(--r-fs-base);margin-bottom:18px}
.r-ret-filters{padding:18px 20px;display:grid;grid-template-columns:repeat(2,minmax(0,1fr)) auto repeat(2,minmax(0,1.2fr));gap:12px;align-items:end}
@media (max-width:900px){.r-ret-filters{grid-template-columns:repeat(2,minmax(0,1fr))}}
.r-ret-counts{display:flex;flex-wrap:wrap;gap:8px;margin:14px 0 4px}
.r-ret-list{list-style:none;margin:0;padding:0}
.r-ret-item{display:flex;gap:16px;padding:18px 24px;border-top:1px solid var(--r-rule);transition:background var(--r-dur) var(--r-ease)}
.r-ret-item:hover{background:#FCFDFE}
.r-ret-title strong{color:var(--r-head);font-weight:600;font-size:16px}
.r-ret-item:first-child{border-top:0}
.r-ret-item .r-date-sq{width:56px;height:62px;font-size:22px;border-radius:11px}
.r-ret-item .r-date-sq small{font-size:10.5px}
.r-ret-main{flex:1;min-width:0;display:flex;flex-direction:column;gap:4px}
.r-ret-title{display:flex;flex-wrap:wrap;gap:8px;align-items:center}
.r-ret-actions{margin-top:6px}
.r-ret-form{margin-top:8px}
.r-ret-prov{display:flex;gap:6px;align-items:center;flex-wrap:wrap}
.r-ret-prov span,.r-ret-main p{overflow-wrap:anywhere;min-width:0}
.r-unsup-list{padding-left:1.1em;display:flex;flex-direction:column;gap:8px}
.r-m0{margin:0}
.r-section-b{margin-bottom:16px}
</style>

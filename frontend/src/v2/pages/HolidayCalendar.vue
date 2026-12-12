<script setup>
// Settings → Holiday calendar. The organisation enters its own holidays,
// one by one or by importing the Excel template or an .ics file, and the
// notices of each location use them for that year. Every import is
// previewed (new rows, duplicates, errors, skipped lines) before anything is
// saved. Only 2026 has a packaged calendar (owner supplied, unverified); it is
// kept for a location that no entry reaches, and any other year with nothing
// entered prints blank with an advisory. The year switcher lists the years
// that have entries, the packaged calendars and this year. Rights are granular access
// (holiday_calendar.read / holiday_calendar.manage); the server enforces them.
import {ref, computed, watch, onMounted} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {can} from '../nav.js';
import {clientListAllowed} from '../clientScope.js'; // O-7
import {loadFilters, saveFilters} from '../journey.js';

const saved = loadFilters('holiday-calendar', 'org') || {};
const year = ref(Number(saved.year) || new Date().getFullYear());
const view = ref(null);
const loading = ref(true);
const busy = ref(false);
const error = ref(null);
const notice = ref('');
const q = ref(saved.q || ''), fState = ref(saved.state || ''), fScope = ref(saved.scope || ''), fType = ref(saved.type || '');
watch([q, fState, fScope, fType, year], () => saveFilters('holiday-calendar', 'org', {q: q.value, state: fState.value, scope: fScope.value, type: fType.value, year: year.value}));

const draft = ref(null);       // add / edit form
const confirmId = ref('');
const preview = ref(null);     // import preview
const pending = ref(null);     // {kind: 'xlsx'|'ics'|'seed', file, opts}
const icsSetup = ref(null);    // .ics options before choosing the file
const xlsxInput = ref(null), icsInput = ref(null);
const locations = ref([]), clients = ref([]);

const manage = computed(() => view.value ? view.value.can_manage === true : can('holiday_calendar.manage'));
const items = computed(() => view.value?.items || []);
const years = computed(() => view.value?.years || [year.value]);
const status = computed(() => view.value?.status || {});
const facets = computed(() => view.value?.facets || {states: [], scopes: [], types: []});
const types = computed(() => view.value?.types || ['national', 'state', 'festival', 'local', 'restricted']);
const scopes = computed(() => view.value?.scopes || ['global', 'state', 'client', 'establishment']);
const states = computed(() => view.value?.states || []);
const filtered = computed(() => Boolean(q.value.trim() || fState.value || fScope.value || fType.value));
const rows = computed(() => items.value.filter(h =>
  (!q.value.trim() || h.name.toLowerCase().includes(q.value.trim().toLowerCase())) &&
  (!fState.value || h.state === fState.value) && (!fScope.value || h.scope === fScope.value) && (!fType.value || h.type === fType.value)));
const SCOPE_LABEL = {global: 'Every location', state: 'State', client: 'Client', establishment: 'Establishment'};
const scopeText = h => h.scope === 'state' ? `State · ${h.state}` : h.scope === 'client' ? `Client · ${h.client_name || h.client_id}` : h.scope === 'establishment' ? `Establishment · ${h.location_name || h.location_id}` : SCOPE_LABEL.global;
const printDate = iso => { const [y, m, d] = String(iso || '').split('-'); return d ? `${d}-${m}-${y}` : iso; };
const dayOf = iso => { try { return new Date(iso + 'T00:00:00Z').toLocaleDateString('en-IN', {weekday: 'long', timeZone: 'UTC'}); } catch { return ''; } };

async function refresh() {
  loading.value = true; error.value = null;
  try { view.value = await api(`/holiday-calendar?year=${encodeURIComponent(year.value)}`); }
  catch (e) { error.value = e; }
  finally { loading.value = false; }
}
async function loadRefs() {
  try { locations.value = await clientListAllowed('location.read') ? (await api('/locations')).locations || [] : []; } catch { locations.value = []; }
  try { clients.value = (await api('/entities')).items || []; } catch { clients.value = []; }
}
function setYear(y) { year.value = Number(y); notice.value = ''; refresh(); }
function blank() { return {date: '', name: '', type: '', scope: 'state', state: fState.value || '', client_id: '', location_id: ''}; }
function startAdd() { draft.value = {id: '', ...blank()}; notice.value = ''; if (!locations.value.length) loadRefs(); }
function startEdit(h) { draft.value = {id: h.id, date: h.date, name: h.name, type: h.type, scope: h.scope, state: h.state || '', client_id: h.client_id || '', location_id: h.location_id || ''}; if (!locations.value.length) loadRefs(); }
async function saveDraft() {
  busy.value = true; error.value = null; notice.value = '';
  const d = draft.value;
  const body = {date: d.date, name: d.name, type: d.type, scope: d.scope, state: d.scope === 'state' ? d.state : '', client_id: d.scope === 'client' ? d.client_id : '', location_id: d.scope === 'establishment' ? d.location_id : ''};
  try {
    if (d.id) await api(`/holiday-calendar/${encodeURIComponent(d.id)}`, {method: 'PUT', body});
    else await api('/holiday-calendar', {method: 'POST', body});
    notice.value = d.id ? 'Holiday saved.' : 'Holiday added.';
    draft.value = null;
    const y = Number(String(body.date).slice(0, 4));
    if (y && y !== year.value) year.value = y;
    await refresh();
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
async function remove(h) {
  if (confirmId.value !== h.id) { confirmId.value = h.id; return; }
  busy.value = true; error.value = null;
  try { await api(`/holiday-calendar/${encodeURIComponent(h.id)}`, {method: 'DELETE'}); confirmId.value = ''; notice.value = `${h.name} (${printDate(h.date)}) deleted.`; await refresh(); }
  catch (e) { error.value = e; }
  finally { busy.value = false; }
}

// ---- imports: preview first, then commit the same file ----
function formFor(p, mode) {
  const form = new FormData();
  form.append('file', p.file);
  form.append('mode', mode);
  for (const [k, v] of Object.entries(p.opts || {})) if (v !== '' && v != null) form.append(k, String(v));
  return form;
}
async function runPreview(p) {
  busy.value = true; error.value = null; notice.value = ''; preview.value = null;
  try {
    preview.value = p.kind === 'seed'
      ? await api('/holiday-calendar/seed', {method: 'POST', body: {year: year.value, mode: 'preview'}})
      : await api('/holiday-calendar/import', {method: 'POST', form: formFor(p, 'preview')});
    pending.value = p;
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
function pickXlsx(ev) {
  const f = ev.target.files?.[0];
  if (xlsxInput.value) xlsxInput.value.value = '';
  if (f) runPreview({kind: 'xlsx', file: f, opts: {}});
}
function startIcs() { icsSetup.value = {type: 'festival', scope: 'state', state: fState.value || '', client_id: '', location_id: '', year_from: year.value, year_to: year.value}; if (!locations.value.length) loadRefs(); }
function chooseIcs() { icsInput.value?.click(); }
function pickIcs(ev) {
  const f = ev.target.files?.[0];
  if (icsInput.value) icsInput.value.value = '';
  if (!f) return;
  const o = icsSetup.value;
  const opts = {type: o.type, scope: o.scope, state: o.scope === 'state' ? o.state : '', client_id: o.scope === 'client' ? o.client_id : '', location_id: o.scope === 'establishment' ? o.location_id : '', year_from: o.year_from, year_to: o.year_to};
  icsSetup.value = null;
  runPreview({kind: 'ics', file: f, opts});
}
async function commit() {
  const p = pending.value;
  if (!p) return;
  busy.value = true; error.value = null;
  try {
    const r = p.kind === 'seed'
      ? await api('/holiday-calendar/seed', {method: 'POST', body: {year: year.value, mode: 'commit'}})
      : await api('/holiday-calendar/import', {method: 'POST', form: formFor(p, 'commit')});
    notice.value = r.message;
    preview.value = null; pending.value = null;
    await refresh();
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
function cancelPreview() { preview.value = null; pending.value = null; }
const STATUS_LABEL = {new: 'New', duplicate: 'Already in the calendar', duplicate_in_file: 'Repeated in the file', error: 'Error'};
const errorLines = computed(() => error.value?.body?.errors || []);
onMounted(refresh);
</script>

<template>
  <section class="r-page" data-test="holiday-calendar">
    <div class="r-page-head">
      <div>
        <h1>Holiday calendar</h1>
        <p class="r-lead" data-test="hc-lead">The holidays your notices print, entered by you. Add one at a time, or import the Excel template or an .ics calendar. For one date, an establishment entry replaces a client entry, which replaces a state entry, which replaces an entry for every location.</p>
      </div>
      <div v-if="manage" class="r-actions">
        <button type="button" class="r-btn" data-test="hc-add" @click="startAdd">Add a holiday</button>
        <label class="r-btn r-ghost">Import Excel<input ref="xlsxInput" type="file" accept=".xlsx" hidden data-test="hc-import-xlsx" @change="pickXlsx" /></label>
        <button type="button" class="r-btn r-ghost" data-test="hc-import-ics" @click="startIcs">Import .ics</button>
        <a class="r-btn r-ghost" href="/api/v2/holiday-calendar/template.xlsx" data-test="hc-template">Download template</a>
      </div>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <ul v-if="errorLines.length" class="r-errors" data-test="hc-errors"><li v-for="(m, i) in errorLines" :key="i">{{ m }}</li></ul>
    <p v-if="notice" class="r-notice" role="status" data-test="hc-notice">{{ notice }}</p>

    <div class="r-hc-year" role="group" aria-label="Year">
      <button type="button" class="r-btn r-sm r-ghost" aria-label="Previous year" data-test="hc-prev" @click="setYear(year - 1)">‹</button>
      <select :value="year" aria-label="Year" data-test="hc-year" @change="setYear($event.target.value)">
        <option v-for="y in years" :key="y" :value="y">{{ y }}</option>
      </select>
      <button type="button" class="r-btn r-sm r-ghost" aria-label="Next year" data-test="hc-next" @click="setYear(year + 1)">›</button>
      <span class="r-small r-muted" data-test="hc-status">{{ status.note }}</span>
      <button v-if="manage && status.source === 'pack'" type="button" class="r-btn r-sm r-ghost" data-test="hc-seed" :disabled="busy" @click="runPreview({kind: 'seed'})">Import the packaged {{ year }} calendar</button>
    </div>

    <section v-if="icsSetup" class="r-card" role="dialog" aria-label="Import .ics" data-test="hc-ics-setup">
      <h2 class="r-section">Import an .ics calendar</h2>
      <p class="r-small r-muted">An .ics file has no holiday type or place. Choose them here; yearly repeating events are listed only for the years you choose.</p>
      <div class="r-grid">
        <label>Type <select v-model="icsSetup.type" data-test="hc-ics-type"><option v-for="t in types" :key="t" :value="t">{{ t }}</option></select></label>
        <label>Applies to <select v-model="icsSetup.scope" data-test="hc-ics-scope"><option v-for="s in scopes" :key="s" :value="s">{{ SCOPE_LABEL[s] }}</option></select></label>
        <label v-if="icsSetup.scope === 'state'">State <select v-model="icsSetup.state" data-test="hc-ics-state"><option value="" disabled>Choose</option><option v-for="s in states" :key="s" :value="s">{{ s }}</option></select></label>
        <label v-if="icsSetup.scope === 'client'">Client <select v-model="icsSetup.client_id"><option value="" disabled>Choose</option><option v-for="c in clients" :key="c.id" :value="c.id">{{ c.name }}</option></select></label>
        <label v-if="icsSetup.scope === 'establishment'">Location <select v-model="icsSetup.location_id"><option value="" disabled>Choose</option><option v-for="l in locations" :key="l.id" :value="l.id">{{ l.name }}</option></select></label>
        <label>From year <input v-model.number="icsSetup.year_from" type="number" min="1900" max="9999" data-test="hc-ics-from" /></label>
        <label>To year <input v-model.number="icsSetup.year_to" type="number" min="1900" max="9999" data-test="hc-ics-to" /></label>
      </div>
      <input ref="icsInput" type="file" accept=".ics,text/calendar" hidden data-test="hc-ics-file" @change="pickIcs" />
      <div class="r-actions">
        <button type="button" class="r-btn" data-test="hc-ics-choose" @click="chooseIcs">Choose the .ics file</button>
        <button type="button" class="r-btn r-ghost" @click="icsSetup = null">Cancel</button>
      </div>
    </section>

    <section v-if="preview" class="r-card" role="dialog" aria-label="Import preview" data-test="hc-preview">
      <h2 class="r-section">Check before importing{{ preview.file ? ' — ' + preview.file : '' }}</h2>
      <p data-test="hc-preview-summary">{{ preview.message }}</p>
      <p v-if="preview.counts.error" class="r-errors" data-test="hc-preview-blocked">Fix the rows with errors and import the file again. Nothing has been saved.</p>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Preview rows">
        <table class="r-table" data-test="hc-preview-table">
          <thead><tr><th scope="col">Line</th><th scope="col">Date</th><th scope="col">Holiday</th><th scope="col">Type</th><th scope="col">Applies to</th><th scope="col">Result</th></tr></thead>
          <tbody>
            <tr v-for="(r, i) in preview.rows" :key="i" :class="'r-hc-' + r.status" data-test="hc-preview-row">
              <td>{{ r.line || '' }}</td><td>{{ printDate(r.date) }}</td><td>{{ r.name }}</td><td>{{ r.type }}</td><td>{{ scopeText(r) }}</td>
              <td>{{ STATUS_LABEL[r.status] }}<template v-if="r.errors"><br><span class="r-xs">{{ r.errors.join('; ') }}</span></template></td>
            </tr>
          </tbody>
        </table>
      </div>
      <details v-if="preview.skipped.length" data-test="hc-preview-skipped"><summary>{{ preview.skipped.length }} line(s) skipped</summary>
        <ul><li v-for="(s, i) in preview.skipped" :key="i">{{ s.line ? 'Line ' + s.line + ': ' : '' }}{{ s.reason }}</li></ul>
      </details>
      <div class="r-actions">
        <button type="button" class="r-btn" data-test="hc-commit" :disabled="busy || preview.counts.error > 0 || preview.counts.new === 0" @click="commit">Import {{ preview.counts.new }} new holiday{{ preview.counts.new === 1 ? '' : 's' }}</button>
        <button type="button" class="r-btn r-ghost" data-test="hc-cancel" @click="cancelPreview">Cancel</button>
      </div>
    </section>

    <form v-if="draft" class="r-card" data-test="hc-draft" @submit.prevent="saveDraft">
      <h2 class="r-section">{{ draft.id ? 'Edit holiday' : 'Add a holiday' }}</h2>
      <div class="r-grid">
        <label>Date <input v-model="draft.date" type="date" required data-test="hc-f-date" /></label>
        <label>Holiday name <input v-model="draft.name" maxlength="160" required data-test="hc-f-name" /></label>
        <label>Type <select v-model="draft.type" required data-test="hc-f-type"><option value="" disabled>Choose</option><option v-for="t in types" :key="t" :value="t">{{ t }}</option></select></label>
        <label>Applies to <select v-model="draft.scope" data-test="hc-f-scope"><option v-for="s in scopes" :key="s" :value="s">{{ SCOPE_LABEL[s] }}</option></select></label>
        <label v-if="draft.scope === 'state'">State <select v-model="draft.state" required data-test="hc-f-state"><option value="" disabled>Choose</option><option v-for="s in states" :key="s" :value="s">{{ s }}</option></select></label>
        <label v-if="draft.scope === 'client'">Client <select v-model="draft.client_id" required data-test="hc-f-client"><option value="" disabled>Choose</option><option v-for="c in clients" :key="c.id" :value="c.id">{{ c.name }}</option></select></label>
        <label v-if="draft.scope === 'establishment'">Location <select v-model="draft.location_id" required data-test="hc-f-location"><option value="" disabled>Choose</option><option v-for="l in locations" :key="l.id" :value="l.id">{{ l.name }}</option></select></label>
      </div>
      <div class="r-actions">
        <button type="submit" class="r-btn" :disabled="busy" data-test="hc-save">Save</button>
        <button type="button" class="r-btn r-ghost" @click="draft = null">Cancel</button>
      </div>
    </form>

    <section class="r-card r-flush" aria-label="Holidays">
      <div v-if="!loading && (view?.total || 0) > 0" class="r-hc-filters" role="search" aria-label="Find holidays">
        <input v-model="q" type="search" aria-label="Search holidays" placeholder="Search holiday name" data-test="hc-search" />
        <select v-if="facets.states.length > 1" v-model="fState" aria-label="State" data-test="hc-filter-state"><option value="">All states</option><option v-for="f in facets.states" :key="f.value" :value="f.value">{{ f.value }} ({{ f.count }})</option></select>
        <select v-if="facets.scopes.length > 1" v-model="fScope" aria-label="Applies to" data-test="hc-filter-scope"><option value="">All levels</option><option v-for="f in facets.scopes" :key="f.value" :value="f.value">{{ SCOPE_LABEL[f.value] || f.value }} ({{ f.count }})</option></select>
        <select v-if="facets.types.length > 1" v-model="fType" aria-label="Type" data-test="hc-filter-type"><option value="">All types</option><option v-for="f in facets.types" :key="f.value" :value="f.value">{{ f.value }} ({{ f.count }})</option></select>
        <span class="r-xs r-muted" data-test="hc-count">{{ filtered ? `${rows.length} of ${view.total}` : view.total }} holiday{{ view.total === 1 ? '' : 's' }}</span>
      </div>
      <p v-if="loading" class="r-empty" role="status">Loading…</p>
      <p v-else-if="!(view?.total)" class="r-empty" data-test="hc-empty">No holidays entered for {{ year }}.<template v-if="manage"> Add one, or import the Excel template or an .ics calendar.</template></p>
      <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Holidays table">
        <table class="r-table" data-test="hc-table">
          <thead><tr><th scope="col">Date</th><th scope="col">Day</th><th scope="col">Holiday</th><th scope="col">Type</th><th scope="col">Applies to</th><th scope="col">Source</th><th v-if="manage" scope="col"><span class="r-sr">Actions</span></th></tr></thead>
          <tbody>
            <tr v-for="h in rows" :key="h.id" data-test="hc-row">
              <td class="r-nowrap">{{ printDate(h.date) }}</td><td>{{ dayOf(h.date) }}</td><td>{{ h.name }}</td><td>{{ h.type }}</td><td>{{ scopeText(h) }}</td><td class="r-small">{{ h.source }}</td>
              <td v-if="manage" class="r-nowrap">
                <button type="button" class="r-btn r-sm" :aria-label="'Edit ' + h.name" @click="startEdit(h)">Edit</button>
                <button type="button" class="r-btn r-sm r-danger" :disabled="busy" :aria-label="(confirmId === h.id ? 'Confirm delete ' : 'Delete ') + h.name" data-test="hc-delete" @click="remove(h)">{{ confirmId === h.id ? 'Confirm delete' : 'Delete' }}</button>
                <button v-if="confirmId === h.id" type="button" class="r-btn r-sm r-ghost" @click="confirmId = ''">Keep</button>
              </td>
            </tr>
          </tbody>
        </table>
        <p v-if="!rows.length" class="r-empty">No holiday matches. <button type="button" class="r-link-btn" @click="q = ''; fState = ''; fScope = ''; fType = ''">Clear the filters</button></p>
      </div>
    </section>
  </section>
</template>

<style scoped>
.r-hc-year{display:flex;flex-wrap:wrap;gap:8px;align-items:center;margin:12px 0}
.r-hc-filters{display:grid;grid-template-columns:minmax(0,2fr) repeat(3,minmax(0,1fr)) auto;gap:8px;align-items:center;padding:12px 16px;border-bottom:1px solid var(--r-rule)}
.r-hc-filters input,.r-hc-filters select{min-width:0;width:100%}
.r-hc-error td{color:var(--r-danger, #b00020)}
.r-hc-duplicate td,.r-hc-duplicate_in_file td{opacity:.7}
@media (max-width:640px){.r-hc-filters{grid-template-columns:1fr}}
</style>

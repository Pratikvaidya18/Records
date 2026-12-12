<script setup>
// Notice data of one location (GET/PUT /locations/{id}/notice-data): the
// facts statutory display notices print — authorities, hours, wage rates,
// rest days, shifts, Internal Committee, holidays — with the defaults taken
// from the location, organisation, dataset or the pack's 2026 calendar, and
// which notices apply as a result.
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {route} from '../router.js';
import {can, P} from '../nav.js';

const view = ref(null);
const fields = ref({});
const lists = ref({});
const loading = ref(true);
const saving = ref(false);
const error = ref(null);
const notice = ref('');
const locId = computed(() => route.params.locationId || '');
const editable = computed(() => can('location.manage'));
const schema = computed(() => view.value?.schema || {groups: [], fields: [], lists: []});
const groups = computed(() => schema.value.groups.map(g => ({name: g, fields: schema.value.fields.filter(f => f.group === g)})).filter(g => g.fields.length));
const eff = computed(() => view.value?.effective?.fields || {});
const SOURCE = {notice_data: 'notice data', 'location.address': 'location address', 'location.city': 'location city', 'location.registrations': 'location registrations',
  'location.manager_name': 'location manager', 'location.headcount': 'location headcount', organisation: 'organisation', default: 'default', calendar: 'calendar'};
const sourceLabel = s => SOURCE[s] || s;
// karma_calendar_2026 is the stored value of "use the holiday calendar"; the year comes from the notice data, not from the value.
const enumLabel = (f, v) => f.key === 'holidays_source' ? (v === 'karma_calendar_2026' ? 'Holiday calendar for the year (Settings → Holiday calendar)' : v === 'own_list' ? 'Own list (holiday table below)' : v) : v;

function load(v) {
  view.value = v;
  fields.value = {...(v?.data?.fields || {})};
  const l = {};
  for (const s of v?.schema?.lists || []) l[s.key] = (v.data?.lists?.[s.key] || []).map(r => ({...r}));
  lists.value = l;
}
async function refresh() {
  loading.value = true; error.value = null;
  try { load(await api(`/locations/${encodeURIComponent(locId.value)}/notice-data`)); }
  catch (e) { error.value = e; }
  finally { loading.value = false; }
}
onMounted(refresh);

function defaultHint(f) {
  const e = eff.value[f.key];
  if (fields.value[f.key]) return '';
  if (e && e.source !== 'notice_data') return `Blank uses: ${enumLabel(f, e.value)} (from ${sourceLabel(e.source)})`;
  return f.default ? `Blank: ${f.default}` : 'Blank prints a blank line';
}
// C-02: a list can have a source but no rows — e.g. wage_rates is
// "gap: Set the minimum-wage zone" and effective.lists carries no wage_rates
// key. Never read .length of a missing list; show the gap as a message.
const effectiveRows = key => { const r = view.value?.effective?.lists?.[key]; return Array.isArray(r) ? r.length : 0; };
const listGap = key => {
  const s = view.value?.effective?.list_sources?.[key];
  return typeof s === 'string' && s.startsWith('gap: ') ? s.slice(5) : '';
};
const storedRows = key => view.value?.data?.lists?.[key]?.length || 0;
const CLEAR_NOTE = 'These rows were entered or uploaded for this location. They are printed instead of the minimum-wage rates, and the notice footer says so. Clear them to print the rates again.';
async function clearList(key) {
  saving.value = true; error.value = null; notice.value = '';
  try {
    load(await api(`/locations/${encodeURIComponent(locId.value)}/notice-data/clear`, {method: 'POST', body: {list: key}}));
    notice.value = 'Entered rows cleared.';
  } catch (e) { error.value = e; }
  finally { saving.value = false; }
}
const addRow = key => { lists.value[key].push({}); };
const removeRow = (key, i) => { lists.value[key].splice(i, 1); };

async function save() {
  saving.value = true; error.value = null; notice.value = '';
  const body = {fields: {}, lists: {}};
  for (const [k, v] of Object.entries(fields.value)) if (v !== '' && v !== null && v !== undefined) body.fields[k] = String(v);
  for (const [k, rows] of Object.entries(lists.value)) {
    const clean = rows.map(r => Object.fromEntries(Object.entries(r).filter(([, v]) => v !== '' && v != null).map(([c, v]) => [c, String(v)]))).filter(r => Object.keys(r).length);
    if (clean.length) body.lists[k] = clean;
  }
  try {
    load(await api(`/locations/${encodeURIComponent(locId.value)}/notice-data`, {method: 'PUT', body}));
    notice.value = 'Notice data saved.';
  } catch (e) { error.value = e; }
  finally { saving.value = false; }
}
const calendarNote = computed(() => {
  const c = view.value?.holiday_calendar;
  if (!c) return '';
  if (c.gap) return `${c.label}. ${c.gap.charAt(0).toUpperCase() + c.gap.slice(1)}: the holiday table prints blank.`;
  return `${c.label}. ${c.holidays_for_state} holidays listed for ${view.value.location?.state}.`;
});
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow"><RLink :to="P.locations">Locations</RLink></p>
        <h1>Notice data{{ view?.location ? ' — ' + view.location.name : '' }}</h1>
        <p>The facts statutory display notices and abstracts print for this location. Leave a value blank to use the default shown; anything still blank prints as a blank line to fill by hand — nothing is invented.</p></div>
      <RLink to="/records/workspace/inspection-packs/new" class="r-btn">Generate notices</RLink>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading notice data…</p>

    <template v-else-if="view">
      <section v-if="view.applicability" class="r-card r-flush" aria-labelledby="r-nd-app">
        <div class="r-card-head"><h2 id="r-nd-app">Notices that apply</h2><span class="r-small r-muted">{{ view.applicability.state }} · {{ view.applicability.sphere }} sphere · {{ view.applicability.employees || 'no' }} employees</span></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Notices that apply to this location">
          <table class="r-table">
            <thead><tr><th scope="col">Notice</th><th scope="col">Why it applies</th><th scope="col">Languages and text status</th></tr></thead>
            <tbody><tr v-for="it in view.applicability.items" :key="it.item_id">
              <td><strong>{{ it.item_id }}</strong><br><span class="r-small">{{ it.title }}</span><span v-if="it.draft" class="r-badge r-warn r-mr">Draft rules</span></td>
              <td class="r-small">{{ it.reason }}</td>
              <td class="r-small"><div v-for="l in it.languages" :key="l.lang">{{ l.lang_name }}{{ l.text_status ? ': ' + l.text_status : '' }}</div></td></tr></tbody>
          </table>
        </div>
        <ul v-if="view.applicability.gaps?.length" class="r-small r-nd-gaps"><li v-for="g in view.applicability.gaps" :key="g">Gap: {{ g }}</li></ul>
        <p v-if="view.generator?.pdf === false && view.generator?.pdf_note" class="r-small r-muted r-card-body">{{ view.generator.pdf_note }}</p>
      </section>

      <form class="r-section" aria-label="Notice data" @submit.prevent="save">
        <p v-if="!editable" class="r-alert r-warn r-small"><span class="r-alert-icon" aria-hidden="true">!</span><span>Read only: changing notice data needs an administrator (location.manage).</span></p>
        <fieldset v-for="g in groups" :key="g.name" class="r-card r-nd-group" :disabled="!editable">
          <legend class="r-label">{{ g.name }}</legend>
          <div class="r-form-grid">
            <label v-for="f in g.fields" :key="f.key" class="r-field" :class="{'r-nd-wide': f.kind === 'long_text'}">
              <span>{{ f.label }}</span>
              <select v-if="f.kind === 'enum' || f.kind === 'yes_no'" v-model="fields[f.key]">
                <option value="">(blank)</option>
                <option v-for="o in f.enum" :key="o" :value="o">{{ enumLabel(f, o) }}</option>
              </select>
              <textarea v-else-if="f.kind === 'long_text'" v-model="fields[f.key]" rows="2"></textarea>
              <input v-else-if="f.kind === 'date'" type="date" v-model="fields[f.key]" />
              <input v-else-if="f.kind === 'int'" type="number" min="0" step="1" v-model="fields[f.key]" />
              <input v-else type="text" v-model="fields[f.key]" />
              <small class="r-muted">{{ f.help ? f.help + '. ' : '' }}{{ defaultHint(f) }}</small>
            </label>
          </div>
          <p v-if="g.name === 'Hours and holidays' && calendarNote" class="r-xs r-muted" data-test="nd-calendar-note">{{ calendarNote }} <RLink :to="P.holidayCalendar">Open the holiday calendar</RLink></p>
        </fieldset>

        <fieldset v-for="l in schema.lists" :key="l.key" class="r-card r-nd-group" :disabled="!editable">
          <legend class="r-label">{{ l.label }}</legend>
          <p v-if="l.help" class="r-xs r-muted">{{ l.help }}</p>
          <p v-if="!lists[l.key]?.length && listGap(l.key)" class="r-xs r-muted" data-test="list-gap">No rows to print yet: {{ listGap(l.key) }}</p>
          <p v-else-if="!lists[l.key]?.length && view.effective?.list_sources?.[l.key]" class="r-xs r-muted">Blank uses {{ effectiveRows(l.key) }} row(s) from {{ view.effective.list_sources[l.key] }}.</p>
          <div v-if="lists[l.key]?.length" class="r-table-wrap" tabindex="0" role="region" :aria-label="l.label + ' table'">
            <table class="r-table r-nd-table">
              <thead><tr><th scope="col">#</th><th v-for="c in l.columns" :key="c.key" scope="col">{{ c.label }}</th><th scope="col"><span class="r-sr">Remove</span></th></tr></thead>
              <tbody><tr v-for="(row, i) in lists[l.key]" :key="i">
                <td>{{ i + 1 }}</td>
                <td v-for="c in l.columns" :key="c.key">
                  <select v-if="c.kind === 'enum'" v-model="row[c.key]" :aria-label="`${l.label} row ${i + 1} ${c.label}`"><option value="">(blank)</option><option v-for="o in c.enum" :key="o" :value="o">{{ o }}</option></select>
                  <input v-else-if="c.kind === 'date'" type="date" v-model="row[c.key]" :aria-label="`${l.label} row ${i + 1} ${c.label}`" />
                  <input v-else type="text" v-model="row[c.key]" :aria-label="`${l.label} row ${i + 1} ${c.label}`" />
                </td>
                <td><button type="button" class="r-btn r-sm r-ghost" @click="removeRow(l.key, i)" :aria-label="`Remove ${l.label} row ${i + 1}`">Remove</button></td>
              </tr></tbody>
            </table>
          </div>
          <button type="button" class="r-btn r-sm" @click="addRow(l.key)" :aria-label="`Add a row to ${l.label}`">Add row</button>
          <template v-if="editable && storedRows(l.key)">
            <button type="button" class="r-btn r-sm r-ghost" :disabled="saving" :data-test="`clear-${l.key}`" @click="clearList(l.key)">Clear entered rows</button>
            <p v-if="l.key === 'wage_rates'" class="r-xs r-muted" data-test="clear-wage-note">{{ CLEAR_NOTE }}</p>
          </template>
        </fieldset>

        <div class="r-form-actions">
          <button type="submit" class="r-btn r-primary" :disabled="saving || !editable">{{ saving ? 'Saving…' : 'Save notice data' }}</button>
        </div>
      </form>
    </template>
  </div>
</template>

<style>
.r-nd-group{margin-top:16px}
.r-nd-group legend{font-weight:700;padding:0 6px}
.r-nd-wide{grid-column:1/-1}
.r-nd-table input,.r-nd-table select{min-width:110px}
.r-nd-gaps{margin:8px 16px;padding-left:18px}
</style>

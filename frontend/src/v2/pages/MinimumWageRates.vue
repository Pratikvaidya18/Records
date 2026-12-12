<script setup>
// Team gaps item 10: the organisation's minimum-wage rates (MW_Rate_Master).
// Everyone with workspace.read sees the table and its change log; people
// with organization.manage add rows or upload the monthly file. A revision
// is a new dated row: the server closes the earlier row the day before and
// never overwrites a saved period. Rates are never filled in here: a rate
// not entered is worked out on 26 days by the server and shown as derived.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {can} from '../nav.js';
import {MW_TITLE, MW_LEAD, MW_COLUMNS, MW_RATE_HELPER, MW_ZONE_HELPER, MW_UPLOAD, MW_EMPTY, MW_SKILLS, mwSaved} from './mwRatesCopy.js';

const view = ref(null);
const loading = ref(true);
const saving = ref(false);
const error = ref(null);
const notice = ref('');
const draft = ref(null);
const fileInput = ref(null);
const editable = computed(() => view.value ? view.value.can_edit !== false && can('organization.manage') : can('organization.manage'));
const rows = computed(() => view.value?.rows || []);
const log = computed(() => view.value?.log || []);
const zones = computed(() => view.value?.zones || {});
const states = computed(() => Object.keys(zones.value).sort());
const draftZones = computed(() => {
  const s = (draft.value?.state || '').trim().toLowerCase();
  const k = Object.keys(zones.value).find(x => x.toLowerCase() === s);
  return k ? zones.value[k] : [];
});

function blankRow() {
  return {state: '', zone: '', scheduled_employment: '', skill_category: '', effective_from: '', effective_to: '', mw_rate_daily: '', mw_rate_monthly: '', source_ref: ''};
}
const shown = (r, key) => {
  if (key === 'mw_rate_daily' && r.derived === 'daily') return r.derived_daily;
  if (key === 'mw_rate_monthly' && r.derived === 'monthly') return r.derived_monthly;
  return r[key] || '';
};
const isDerived = (r, key) => (key === 'mw_rate_daily' && r.derived === 'daily') || (key === 'mw_rate_monthly' && r.derived === 'monthly');
const when = s => { try { return new Date(s).toLocaleString('en-IN', {dateStyle: 'medium', timeStyle: 'short'}); } catch { return s; } };

async function refresh() {
  loading.value = true; error.value = null;
  try { view.value = await api('/masters/mw_rates'); }
  catch (e) { error.value = e; }
  finally { loading.value = false; }
}
function startAdd() { draft.value = blankRow(); notice.value = ''; }
async function saveDraft() {
  saving.value = true; error.value = null; notice.value = '';
  try {
    const r = await api('/masters/mw_rates', {method: 'PUT', body: {rows: [draft.value]}});
    notice.value = r.message || mwSaved(r.change?.added || 0);
    draft.value = null;
    await refresh();
  } catch (e) { error.value = e; }
  finally { saving.value = false; }
}
async function upload(ev) {
  const f = ev.target.files?.[0];
  if (!f) return;
  saving.value = true; error.value = null; notice.value = '';
  try {
    const form = new FormData();
    form.append('file', f);
    const r = await api('/masters/mw_rates/upload', {method: 'POST', form});
    notice.value = r.message || mwSaved(r.change?.added || 0);
    await refresh();
  } catch (e) { error.value = e; }
  finally { saving.value = false; if (fileInput.value) fileInput.value.value = ''; }
}
const entered = computed(() => view.value?.entered_wage_rate_locations || []);
const errorLines = computed(() => error.value?.body?.errors || []);
onMounted(refresh);
</script>

<template>
  <section class="r-page" data-test="mw-rates">
    <div class="r-page-head">
      <div>
        <h1>{{ MW_TITLE }}</h1>
        <p class="r-lead" data-test="mw-lead">{{ MW_LEAD }}</p>
      </div>
      <div v-if="editable" class="r-actions">
        <button type="button" class="r-btn" data-test="mw-add" @click="startAdd">Add a row</button>
        <label class="r-btn r-ghost">
          {{ MW_UPLOAD }}
          <input ref="fileInput" type="file" accept=".xlsx,.csv" hidden data-test="mw-upload" @change="upload" />
        </label>
        <a class="r-btn r-ghost" href="/api/v2/masters/template.xlsx">Download the template</a>
      </div>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <ul v-if="errorLines.length" class="r-errors" data-test="mw-errors"><li v-for="(m, i) in errorLines" :key="i">{{ m }}</li></ul>
    <p v-if="notice" class="r-notice" role="status" data-test="mw-notice">{{ notice }}</p>
    <p class="r-small r-muted" data-test="mw-rate-helper">{{ MW_RATE_HELPER }}</p>

    <form v-if="draft" class="r-card" data-test="mw-draft" @submit.prevent="saveDraft">
      <div class="r-grid">
        <label>State <input v-model="draft.state" list="mw-states" required data-test="mw-f-state" /></label>
        <label>Zone
          <input v-model="draft.zone" list="mw-zones" data-test="mw-f-zone" />
          <small class="r-small r-muted" data-test="mw-zone-helper">{{ MW_ZONE_HELPER }}</small>
        </label>
        <label>Scheduled employment <input v-model="draft.scheduled_employment" data-test="mw-f-sched" /></label>
        <label>Skill category
          <select v-model="draft.skill_category" required data-test="mw-f-skill">
            <option value="" disabled>Choose</option>
            <option v-for="s in MW_SKILLS" :key="s" :value="s">{{ s }}</option>
          </select>
        </label>
        <label>Effective from <input v-model="draft.effective_from" type="date" required data-test="mw-f-from" /></label>
        <label>Effective to <input v-model="draft.effective_to" type="date" data-test="mw-f-to" /></label>
        <label>Rate per day <input v-model="draft.mw_rate_daily" inputmode="decimal" data-test="mw-f-daily" /></label>
        <label>Rate per month <input v-model="draft.mw_rate_monthly" inputmode="decimal" data-test="mw-f-monthly" /></label>
        <label>Source reference <input v-model="draft.source_ref" placeholder="G.O. or notification number and date" data-test="mw-f-ref" /></label>
      </div>
      <datalist id="mw-states"><option v-for="s in states" :key="s" :value="s" /></datalist>
      <datalist id="mw-zones"><option v-for="z in draftZones" :key="z" :value="z" /></datalist>
      <div class="r-actions">
        <button type="submit" class="r-btn" :disabled="saving" data-test="mw-save">Save</button>
        <button type="button" class="r-btn r-ghost" @click="draft = null">Cancel</button>
      </div>
    </form>

    <p v-if="loading" class="r-muted">Loading…</p>
    <p v-else-if="!rows.length" class="r-empty" data-test="mw-empty">{{ MW_EMPTY }}</p>
    <table v-else class="r-table" data-test="mw-table">
      <thead><tr><th v-for="c in MW_COLUMNS" :key="c[0]" scope="col">{{ c[1] }}</th></tr></thead>
      <tbody>
        <tr v-for="(r, i) in rows" :key="i" data-test="mw-row">
          <td v-for="c in MW_COLUMNS" :key="c[0]">
            {{ shown(r, c[0]) }}<span v-if="isDerived(r, c[0])" class="r-tag" data-test="mw-derived"> derived</span>
          </td>
        </tr>
      </tbody>
    </table>

    <section v-if="entered.length" class="r-card" data-test="mw-entered">
      <h2 class="r-section">Locations that print entered rates</h2>
      <p class="r-small r-muted">These locations have wage rows entered or uploaded in their notice data. Those rows are printed on their notices instead of the rates above, and the notice footer says so. {{ view.entered_rule }}</p>
      <ul>
        <li v-for="l in entered" :key="l.location_id" data-test="mw-entered-row">
          {{ l.name }} ({{ l.state }}), {{ l.rows }} row(s)
          <a :href="`/records/workspace/locations/${encodeURIComponent(l.location_id)}/notice-data`">Open notice data to clear</a>
        </li>
      </ul>
    </section>

    <template v-if="log.length">
      <h2 class="r-section">Change log</h2>
      <table class="r-table" data-test="mw-log">
        <thead><tr><th scope="col">Version</th><th scope="col">When</th><th scope="col">By</th><th scope="col">Change</th><th scope="col">File</th></tr></thead>
        <tbody>
          <tr v-for="c in log" :key="c.version">
            <td>{{ c.version }}</td><td>{{ when(c.at) }}</td><td>{{ c.by }}</td>
            <td>{{ c.action === 'replace' ? 'Table replaced' : `${c.added} added, ${c.superseded} superseded, ${c.unchanged} unchanged` }}</td>
            <td>{{ c.source || '' }}</td>
          </tr>
        </tbody>
      </table>
    </template>
  </section>
</template>

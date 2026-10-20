<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Tailored input template builder (workstream T). The scope defaults from the
// header work context (entity, locations, period); the server resolves the
// registers and returns that apply (scope overrides included) and answers
// with only the columns they need (POST /templates/requirements). The
// download posts the same scope to /templates/input.xlsx. Consultant and
// contractor portfolios get one download per client or employer.
import {ref, reactive, computed, watch, onMounted, onUnmounted} from 'vue';
import ApiAlert from './ApiAlert.vue';
import {api} from '../api.js';
import {store} from '../store.js';
import {wctx, loadContext, entityNoun} from '../workContext.js';

const props = defineProps({
  heading: {type: String, default: 'Build your input template'},
  headingLevel: {type: Number, default: 2},
});

const PRESETS = [
  {id: '', label: 'Everything that applies'},
  {id: 'labour', label: 'Labour inspection'},
  {id: 'factory', label: 'Factory inspection'},
  {id: 'clra', label: 'Contract labour (CLRA)'},
  {id: 'pf', label: 'PF inspection'},
  {id: 'esi', label: 'ESI inspection'},
  {id: 'pt_lwf', label: 'Professional tax and LWF'},
  {id: 'bocw', label: 'Building and construction (BOCW)'},
];
const TIERS = [{id: '', label: 'My plan'}, {id: 'free', label: 'Free checks'}, {id: 'basic', label: 'Basic'}, {id: 'premium', label: 'Premium'}, {id: 'platinum', label: 'Platinum'}];
const CLASS_LABEL = {required: 'Required', conditional: 'Only if it applies', optional: 'Optional (checks)'};

const thisMonth = () => new Date().toISOString().slice(0, 7);
const scope = reactive({entity_id: '', location_ids: [], period_from: '', period_to: '', preset: '', tier: ''});
const req = ref(null);
const loading = ref(false);
const error = ref(null);
const downloading = ref('');
const dlError = ref(null);
const uid = 'tb' + Math.random().toString(36).slice(2, 8);

const entities = computed(() => wctx.entities || []);
const allLocations = computed(() => (wctx.locations?.length ? wctx.locations : (store.locations || [])));
const locations = computed(() => {
  const e = entities.value.find(x => x.id === scope.entity_id);
  return e ? allLocations.value.filter(l => (e.location_ids || []).includes(l.id)) : allLocations.value;
});
const toFill = computed(() => (req.value?.counts?.key || 0) + (req.value?.counts?.required || 0));
const portfolio = computed(() => ['consultant', 'contractor'].includes(wctx.orgKind) && entities.value.length > 1);

function defaults() {
  const c = wctx.context || {};
  scope.entity_id = c.entity_id || '';
  scope.location_ids = [...(c.location_ids || [])];
  const p = c.period || (store.datasets || []).flatMap(d => d.periods || []).sort().at(-1) || thisMonth();
  scope.period_from = p; scope.period_to = p;
}

function body(extra = {}) {
  const b = {period_from: scope.period_from, period_to: scope.period_to || scope.period_from};
  if (scope.entity_id) b.entity_id = scope.entity_id;
  if (scope.location_ids.length) b.location_ids = [...scope.location_ids];
  if (scope.preset) b.preset = scope.preset;
  if (scope.tier) b.tier = scope.tier;
  return {...b, ...extra};
}

let seq = 0;
async function refresh() {
  if (!scope.period_from) return;
  const mine = ++seq;
  loading.value = true; error.value = null;
  try {
    const r = await api('/templates/requirements', {method: 'POST', body: body()});
    if (mine === seq) req.value = r;
  } catch (e) { if (mine === seq) { error.value = e; req.value = null; } }
  finally { if (mine === seq) loading.value = false; }
}

let timer = null;
watch(() => JSON.stringify(scope), () => { clearTimeout(timer); timer = setTimeout(refresh, 250); });
watch(() => scope.entity_id, () => { scope.location_ids = scope.location_ids.filter(id => locations.value.some(l => l.id === id)); });
onUnmounted(() => clearTimeout(timer));

async function save(path, payload, filename, key) {
  downloading.value = key; dlError.value = null;
  try {
    const res = await api(path, {method: payload ? 'POST' : 'GET', body: payload || undefined, raw: true, headers: {Accept: '*/*'}});
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url; a.download = filename; a.rel = 'noopener';
    document.body.appendChild(a); a.click(); a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 30000);
  } catch (e) { dlError.value = e; }
  finally { downloading.value = ''; }
}
const fileFor = (b, who = '') => `records-input-template-${who ? who.replace(/[^A-Za-z0-9]+/g, '-').toLowerCase() + '-' : ''}${b.period_from}${b.period_to !== b.period_from ? '-to-' + b.period_to : ''}.xlsx`;
const download = () => save('/templates/input.xlsx', body(), fileFor(body()), 'mine');
const downloadComplete = () => save('/templates/input.xlsx?complete=1', null, 'records-input-template-complete.xlsx', 'complete');
const downloadFor = e => { const b = body({entity_id: e.id}); delete b.location_ids; return save('/templates/input.xlsx', b, fileFor(b, e.name), e.id); };

function toggleLoc(id) {
  const i = scope.location_ids.indexOf(id);
  if (i >= 0) scope.location_ids.splice(i, 1); else scope.location_ids.push(id);
}

onMounted(async () => {
  await loadContext().catch(() => {});
  defaults();
  await refresh();
});
</script>

<template>
  <section class="r-card r-tb" :aria-labelledby="uid + '-h'" data-test="template-builder">
    <component :is="'h' + props.headingLevel" :id="uid + '-h'">{{ heading }}</component>
    <p class="r-small r-muted">Only the columns the registers and returns in your scope need. Header names stay the same as the complete template, so the filled file uploads as usual.</p>
    <ApiAlert :error="dlError" @dismiss="dlError = null" />

    <div class="r-tb-grid">
      <label v-if="entities.length > 1" class="r-field"><span>{{ entityNoun[0].toUpperCase() + entityNoun.slice(1) }}</span>
        <select v-model="scope.entity_id" data-test="tb-entity">
          <option value="">All in my access</option>
          <option v-for="e in entities" :key="e.id" :value="e.id">{{ e.name }}</option>
        </select>
      </label>
      <label class="r-field"><span>From month</span><input v-model="scope.period_from" type="month" data-test="tb-from" /></label>
      <label class="r-field"><span>To month</span><input v-model="scope.period_to" type="month" :min="scope.period_from" data-test="tb-to" /></label>
      <label class="r-field"><span>Registers for</span>
        <select v-model="scope.preset" data-test="tb-preset"><option v-for="p in PRESETS" :key="p.id" :value="p.id">{{ p.label }}</option></select>
      </label>
      <label class="r-field"><span>Checks</span>
        <select v-model="scope.tier" data-test="tb-tier"><option v-for="t in TIERS" :key="t.id" :value="t.id">{{ t.label }}</option></select>
      </label>
    </div>
    <fieldset v-if="locations.length > 1" class="r-tb-locs">
      <legend class="r-label">Locations <small class="r-muted">— none ticked means all {{ locations.length }}</small></legend>
      <div class="r-checks" role="group" aria-label="Locations">
        <button v-for="l in locations" :key="l.id" type="button" class="r-chip" :aria-pressed="scope.location_ids.includes(l.id)" @click="toggleLoc(l.id)">{{ l.name }}</button>
      </div>
    </fieldset>

    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading && !req" class="r-small r-muted" role="status">Working out which columns you need…</p>

    <div v-if="req" class="r-tb-result" :aria-busy="loading">
      <p class="r-tb-summary" data-test="tb-summary" role="status">
        <template v-if="req.forms.length">You need to fill <strong>{{ toFill }} columns</strong> for <strong>{{ req.forms.length }} register{{ req.forms.length === 1 ? '' : 's' }} and returns</strong>.</template>
        <template v-else>No register or return applies to this scope, so there is nothing to fill. Check the locations, months and Acts.</template>
      </p>
      <p v-if="req.forms.length" class="r-xs r-muted" data-test="tb-counts">
        {{ req.counts.conditional }} more only when they apply (leavers, overtime, fines, accidents, maternity, bonus) · {{ req.counts.optional }} optional, used only by checks ·
        the complete template has {{ req.counts.complete_columns }}.
      </p>

      <details class="r-tb-details" data-test="tb-forms">
        <summary>Registers and returns in this template ({{ req.forms.length }})</summary>
        <ul class="r-small"><li v-for="f in req.forms" :key="f.format_id">{{ f.label }} — <span class="r-muted">{{ f.title }}</span></li></ul>
        <template v-if="req.skipped_by_override?.length">
          <p class="r-small"><strong>Left out by a scope override:</strong></p>
          <ul class="r-small" data-test="tb-skipped"><li v-for="k in req.skipped_by_override" :key="k.format_id + k.location_id">{{ k.label }} ({{ k.state === 'held_by_scope_override' ? 'held' : 'excluded' }})</li></ul>
        </template>
      </details>

      <details v-for="s in req.sheets" :key="s.name" class="r-tb-details" :data-test="'tb-sheet-' + s.name">
        <summary>{{ s.name }} — {{ s.columns.length }} column{{ s.columns.length === 1 ? '' : 's' }}<span v-if="s.event" class="r-badge r-tb-event">Fill only if this happened</span></summary>
        <div class="r-table-wrap" tabindex="0" role="region" :aria-label="s.name + ' columns'">
          <table class="r-table r-tb-table">
            <thead><tr><th scope="col">Column</th><th scope="col">What to enter</th><th scope="col">Requirement</th><th scope="col">Needed for</th></tr></thead>
            <tbody>
              <tr v-for="c in s.columns" :key="c.column">
                <td><code>{{ c.column }}</code></td>
                <td>{{ c.label }}</td>
                <td>{{ c.key ? 'Row key' : CLASS_LABEL[c.class] }}<span v-if="c.condition && !c.key" class="r-xs r-muted"> — {{ c.condition }}</span></td>
                <td class="r-xs">{{ c.needed_by.join(', ') }}<template v-if="c.checked_by?.length">{{ c.needed_by.length ? '; ' : '' }}checks {{ c.checked_by.join(', ') }}</template></td>
              </tr>
            </tbody>
          </table>
        </div>
      </details>

      <div v-if="req.location_fields?.some(f => f.missing_at.length)" class="r-alert r-warn r-small" data-test="tb-locfields">
        Some details the registers print are kept on the location record and are missing:
        <ul><li v-for="f in req.location_fields.filter(x => x.missing_at.length)" :key="f.column">{{ f.label }} — {{ f.missing_at.join(', ') }}</li></ul>
      </div>
    </div>

    <div class="r-row r-tb-actions">
      <button type="button" class="r-btn r-primary" :disabled="!req || !req.forms.length || downloading === 'mine'" data-test="tb-download" @click="download">
        {{ downloading === 'mine' ? 'Preparing…' : 'Download my template' }}
      </button>
      <button type="button" class="r-btn r-ghost" :disabled="downloading === 'complete'" data-test="tb-complete" @click="downloadComplete">Download complete template</button>
    </div>

    <div v-if="portfolio" class="r-tb-portfolio" data-test="tb-portfolio">
      <p class="r-label">One template per {{ entityNoun }}</p>
      <ul class="r-tb-plist">
        <li v-for="e in entities" :key="e.id">
          <span>{{ e.name }}</span>
          <button type="button" class="r-btn r-sm" :disabled="downloading === e.id" :data-test="'tb-dl-' + e.id" @click="downloadFor(e)">{{ downloading === e.id ? 'Preparing…' : 'Download' }}</button>
        </li>
      </ul>
    </div>
  </section>
</template>

<style>
.r-tb-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:10px 14px;margin:10px 0}
.r-tb-locs{border:0;padding:0;margin:0 0 10px}
.r-tb-summary{font-size:1.02rem;margin:10px 0 2px}
.r-tb-details{border-top:1px solid var(--r-line,#E6E1D8);padding:8px 0}
.r-tb-details summary{cursor:pointer;font-weight:600}
.r-tb-event{margin-left:8px}
.r-tb-table td{vertical-align:top}
.r-tb-table code{font-size:.82rem;word-break:break-all}
.r-tb-actions{margin-top:12px;flex-wrap:wrap;gap:8px}
.r-tb-plist{list-style:none;padding:0;margin:6px 0 0;display:grid;gap:6px}
.r-tb-plist li{display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap}
</style>

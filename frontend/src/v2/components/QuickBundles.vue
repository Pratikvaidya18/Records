<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Quick bundles (phase 2 Q): one-click presets with what each will contain
// (registers, locations, period, credits) before anything is generated, and
// the organisation's saved presets. variant: 'full' (Home, Bundles page),
// 'compact' (MySpace) or 'rail' (right rail). With navigate=false the
// parent shows progress itself (MySpace posts it in the conversation).
import {ref, reactive, computed, onMounted} from 'vue';
import RLink from './RLink.vue';
import PackReview from './PackReview.vue';
import {api} from '../api.js';
import {navigate, route} from '../router.js';
import {P, can} from '../nav.js';
import {refreshBundles} from '../store.js';
import {actLabel, periodLabel} from '../constants.js';
import {PERIOD_RULES, loadQuick, loadSaved, runQuick, runSaved, savePreset, deletePreset, summaryLine, creditLine, scheduleLine, rangeLabel} from '../quickBundles.js';

const props = defineProps({variant: {type: String, default: 'full'}, navigate: {type: Boolean, default: true}});
const emit = defineEmits(['started']);

const data = ref(null);
const saved = ref([]);
const loading = ref(true);
const error = ref(null);
const busy = ref('');
const msg = reactive({});            // preset id → {ok|err, text, link}
const picks = reactive({period: '', contractor: '', locations: {}});
const open = ref('');                // compact/rail: the preset shown in full
const saving = reactive({id: '', name: '', schedule: false, day: 3, visibility: 'org'});

const canCreate = computed(() => can('output.create'));
const presets = computed(() => data.value?.presets || []);
const isFull = computed(() => props.variant === 'full');
const rollingRules = Object.entries(PERIOD_RULES).filter(([k]) => k !== 'fixed');

async function load() {
  loading.value = true; error.value = null;
  try {
    const [q, s] = await Promise.allSettled([loadQuick({periodRule: picks.period, contractor: picks.contractor, locations: picks.locations}), loadSaved()]);
    if (q.status === 'rejected') throw q.reason;
    data.value = q.value;
    saved.value = s.status === 'fulfilled' ? s.value : [];
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
onMounted(load);

const count = p => p.kind === 'notices' ? p.summary?.locations : p.kind === 'returns' ? p.summary?.generatable : p.kind === 'yearend' ? p.summary?.with_data : p.kind === 'employee_docs' ? p.summary?.documents : p.summary?.registers; // phase 2 O2: year-end presets; O1: employee documents
const unavailable = p => p.unavailable || (p.kind !== 'registers' && p.summary && !p.summary.available ? p.summary.reason : '') || (p.kind === 'registers' && p.summary && !p.summary.registers ? p.summary.empty : '');
const what = p => p.kind === 'yearend' ? `${p.summary?.label || ''}: ${p.summary?.with_data || 0} of ${p.summary?.location_months || 0} location-months with data, ${p.summary?.unlocked_months || 0} not locked` // phase 2 O2
  : p.kind === 'notices' ? `${p.summary?.locations || 0} location(s): ${(p.summary?.location_names || []).join(', ')}`
  : p.kind === 'returns' ? `${p.summary?.returns || 0} return(s) due for ${periodLabel(p.summary?.period)}, ${p.summary?.generatable || 0} with a file Records can prepare`
  : p.kind === 'employee_docs' ? `${p.summary?.documents || 0} document(s) for ${periodLabel(p.summary?.period)}: ${Object.entries(p.summary?.by_kind || {}).map(([k, n]) => k + ' ' + n).join(', ')}` // workstream O1
  : summaryLine(p.summary);
const actsOf = p => Object.entries(p.summary?.by_act || {}).map(([a, n]) => `${actLabel(a.toLowerCase())}: ${n}`);
const goLabel = p => p.kind === 'yearend' ? 'Open year-end' : p.kind === 'notices' ? 'Generate notices' : p.kind === 'returns' ? `Prepare ${count(p) || 0} file(s)` : p.kind === 'employee_docs' ? `Prepare ${count(p) || 0} document(s)` : `Generate (${count(p) || 0} register${count(p) === 1 ? '' : 's'})`;
const locationsFor = p => (data.value?.locations || []);

function started(p, id, total) {
  refreshBundles().catch(() => {});
  emit('started', {id, title: p.title, total});
  if (props.navigate) navigate(P.processing(id));
  else msg[p.id] = {ok: true, text: `Started: bundle ${id}.`, link: P.processing(id)};
}

async function go(p) {
  if (busy.value || unavailable(p) || !canCreate.value) return;
  busy.value = p.id; msg[p.id] = null;
  try {
    if (p.kind === 'yearend') { navigate(p.summary.link); return; } // phase 2 O2: built on the year-end screen
    if (p.kind === 'notices') {
      const r = await api('/notices/packs', {method: 'POST', body: {location_ids: p.summary.location_ids}});
      msg[p.id] = {ok: true, text: `Notices pack ${r.id} started for ${p.summary.locations} location(s).`, link: P.inspection};
    } else if (p.kind === 'employee_docs') { // workstream O1: its own generator (empdocs.go)
      const r = await api('/employee-docs/runs', {method: 'POST', body: {dataset_id: p.summary.dataset_id, location_id: p.location_id, period: p.summary.period}});
      msg[p.id] = {ok: true, text: `Preparing ${count(p)} employee document(s) for ${r.location_name}.`, link: '/records/workspace/employee-documents'};
    } else if (p.kind === 'returns') {
      let ok = 0; const fails = [];
      for (const it of p.summary.items.filter(i => i.generatable)) {
        try { await api(`/returns/${encodeURIComponent(it.id)}/generate`, {method: 'POST', body: {}}); ok++; }
        catch (e) { fails.push(`${it.obligation} (${it.location_name}): ${e.message}`); }
      }
      msg[p.id] = {ok: !fails.length, text: `${ok} return file(s) prepared.${fails.length ? ' Not prepared: ' + fails.join('; ') : ''}`, link: P.reminders};
    } else {
      const sel = {preset: p.id, period_rule: picks.period || undefined};
      if (p.pick === 'location') sel.location_id = p.location_id;
      if (p.pick === 'contractor') sel.contractor = p.contractor;
      const r = await runQuick(sel);
      started(p, r.id, r.total);
    }
  } catch (e) { msg[p.id] = {ok: false, text: e.message}; }
  finally { busy.value = ''; }
}

async function pickLocation(p, id) { picks.locations[p.id] = id; await load(); }
async function pickContractor(name) { picks.contractor = name; await load(); }
async function pickPeriod(rule) { picks.period = rule; await load(); }

function startSave(p) { Object.assign(saving, {id: p.id, name: p.title + (p.location_id ? ' — ' + (locationsFor(p).find(l => l.id === p.location_id)?.name || '') : '') + (p.contractor ? ' — ' + p.contractor : ''), schedule: false, day: 3, visibility: 'org'}); }
async function doSave(p) {
  busy.value = 'save:' + p.id; msg[p.id] = null;
  try {
    const body = {name: saving.name, base: p.id, visibility: saving.visibility, period_rule: picks.period || p.period_rule || 'last_closed_month'};
    if (p.pick === 'location') body.location_ids = [p.location_id];
    if (p.pick === 'contractor') body.contractor = p.contractor;
    if (saving.schedule) body.schedule = {monthly: true, day: Number(saving.day)};
    await savePreset(body);
    saving.id = '';
    msg[p.id] = {ok: true, text: `Saved as “${body.name}”.`};
    saved.value = await loadSaved();
  } catch (e) { msg[p.id] = {ok: false, text: e.message}; }
  finally { busy.value = ''; }
}

const savedMsg = reactive({});
async function rerun(s) {
  busy.value = 'saved:' + s.id; savedMsg[s.id] = null;
  try { const r = await runSaved(s.id); started({id: 'saved:' + s.id, title: s.name}, r.id, r.total); if (!props.navigate) savedMsg[s.id] = {ok: true, text: `Started: bundle ${r.id}.`, link: P.processing(r.id)}; }
  catch (e) { savedMsg[s.id] = {ok: false, text: e.message}; }
  finally { busy.value = ''; }
}
async function remove(s) {
  busy.value = 'del:' + s.id;
  try { await deletePreset(s.id); saved.value = saved.value.filter(x => x.id !== s.id); }
  catch (e) { savedMsg[s.id] = {ok: false, text: e.message}; }
  finally { busy.value = ''; }
}
const shown = p => isFull.value || open.value === p.id;
// Pack builder with unticking and Downloads (owner pack requirements);
// a notification about a ready background pack opens it (?downloads=1).
const review = ref(isFullVariant() && route.query?.downloads ? {start: null} : null);
function isFullVariant() { return props.variant === 'full'; }
const PURPOSE_IDS = ['labour', 'factory', 'pf', 'esi', 'clra', 'bocw', 'se', 'annual', 'audit'];
function reviewPreset(p) { review.value = {start: {shape: 'purpose', preset: p.id, location_id: p.location_id || '', contractor: p.contractor || ''}}; }
</script>

<template>
  <section v-if="isFull || presets.length || saved.length" class="r-qb" :class="'r-qb-' + variant" :aria-labelledby="'qb-h-' + variant" data-test="quick-bundles">
    <div class="r-qb-head">
      <h2 :id="'qb-h-' + variant">Quick bundles</h2>
      <label v-if="variant !== 'rail'" class="r-qb-period"><span class="r-xs r-muted">Period</span>
        <select :value="picks.period" aria-label="Period for quick bundles" @change="pickPeriod($event.target.value)">
          <option value="">Default (last closed month)</option>
          <option v-for="[k, label] in rollingRules" :key="k" :value="k">{{ label }}</option>
        </select></label>
    </div>
    <p v-if="isFull" class="r-small r-muted r-m0">One click: each shows what it will contain and what it costs before anything is generated.<template v-if="data?.context?.note"> {{ data.context.note }}</template></p>
    <div v-if="isFull && data" class="r-qb-actions"><button type="button" class="r-btn r-sm" data-test="qb-build" @click="review = review ? null : {start: null}">{{ review ? 'Hide the pack builder' : 'Build a pack: by Act, by location, a single register · Downloads' }}</button></div>
    <PackReview v-if="isFull && data && review" :key="JSON.stringify(review.start)" :locations="data.locations || []" :purposes="presets" :start="review.start" @close="review = null" />
    <p v-if="loading && !data" class="r-xs r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Working out what each pack contains…</p>
    <p v-else-if="error" class="r-small r-qb-err" role="alert">Quick bundles are not available right now ({{ error.message }}). <button type="button" class="r-link-btn" @click="load">Retry</button></p>

    <ul v-if="data" class="r-qb-list">
      <li v-for="p in presets" :key="p.id" class="r-qb-item" :class="{off: !!unavailable(p), open: shown(p)}" :data-test="'qb-' + p.id">
        <button v-if="!isFull" type="button" class="r-qb-row" :aria-expanded="open === p.id" @click="open = open === p.id ? '' : p.id">
          <strong>{{ p.title }}</strong><span class="r-xs r-muted">{{ unavailable(p) ? 'Not available' : (count(p) ?? '—') + (p.kind === 'notices' ? ' loc.' : p.kind === 'returns' ? ' files' : p.kind === 'yearend' ? ' months' : p.kind === 'employee_docs' ? ' docs' : ' reg.') }}</span>
        </button>
        <template v-else><h3>{{ p.title }}</h3></template>
        <div v-if="shown(p)" class="r-qb-body">
          <p v-if="isFull" class="r-xs r-muted r-m0">{{ p.blurb }}</p>
          <label v-if="p.pick === 'location' && !p.unavailable" class="r-qb-pick"><span class="r-xs">Location</span>
            <select :value="p.location_id" :aria-label="'Location for ' + p.title" @change="pickLocation(p, $event.target.value)">
              <option v-for="l in locationsFor(p)" :key="l.id" :value="l.id">{{ l.name }}</option>
            </select></label>
          <label v-if="p.pick === 'contractor' && data.contractors?.length" class="r-qb-pick"><span class="r-xs">Contractor</span>
            <select :value="p.contractor" :aria-label="'Contractor for ' + p.title" @change="pickContractor($event.target.value)">
              <option v-for="c in data.contractors" :key="c.name" :value="c.name">{{ c.name }}</option>
            </select></label>
          <p v-if="unavailable(p)" class="r-small r-qb-why" data-test="qb-why">{{ unavailable(p) }}</p>
          <template v-else>
            <p class="r-small r-m0" data-test="qb-what"><strong>{{ what(p) }}</strong></p>
            <p v-if="p.kind === 'registers' && actsOf(p).length" class="r-xs r-muted r-m0">{{ actsOf(p).join(' · ') }}</p>
            <p v-if="p.summary?.blocked_layouts" class="r-xs r-qb-warn r-m0">{{ p.summary.blocked_layouts }} of these formats have no data bindings yet: they will be listed as blocked, not printed empty.</p>
            <p v-if="p.summary?.previous" class="r-xs r-muted r-m0">Unchanged registers are reused from the version of {{ new Date(p.summary.previous.created_at).toLocaleDateString('en-IN') }}.</p>
            <p v-if="p.kind === 'registers'" class="r-xs r-muted r-m0" data-test="qb-credits">{{ creditLine(p.summary?.credits) }}</p>
          </template>
          <div class="r-qb-actions">
            <button type="button" class="r-btn r-sm r-primary" :disabled="!!unavailable(p) || !canCreate || !!busy" @click="go(p)">{{ busy === p.id ? 'Starting…' : goLabel(p) }}</button>
            <button v-if="p.kind === 'registers' && !unavailable(p) && canCreate && saving.id !== p.id" type="button" class="r-link-btn r-xs" @click="startSave(p)">Save as preset</button>
            <button v-if="isFull && PURPOSE_IDS.includes(p.id) && !unavailable(p) && canCreate" type="button" class="r-link-btn r-xs" :data-test="'qb-review-' + p.id" @click="reviewPreset(p)">Review and untick</button>
          </div>
          <form v-if="saving.id === p.id" class="r-qb-save" :aria-label="'Save ' + p.title + ' as a preset'" @submit.prevent="doSave(p)">
            <label class="r-field"><span>Name</span><input v-model="saving.name" maxlength="120" required /></label>
            <label class="r-check"><input v-model="saving.schedule" type="checkbox" /> Generate every month after it closes, on day
              <input v-model="saving.day" type="number" min="1" max="28" class="r-qb-day" :disabled="!saving.schedule" aria-label="Day of the month" /></label>
            <label class="r-check"><input v-model="saving.visibility" type="radio" value="org" /> Shared with the organisation</label>
            <label class="r-check"><input v-model="saving.visibility" type="radio" value="private" /> Only me</label>
            <p class="r-xs r-muted r-m0">You get an in-app notification when a scheduled pack is ready. Nothing is e-mailed.</p>
            <div class="r-row"><button type="submit" class="r-btn r-sm r-primary" :disabled="!!busy">Save preset</button><button type="button" class="r-btn r-sm r-ghost" @click="saving.id = ''">Cancel</button></div>
          </form>
          <p v-if="msg[p.id]" class="r-xs" :class="msg[p.id].ok ? 'r-qb-ok' : 'r-qb-err'" role="status">{{ msg[p.id].text }} <RLink v-if="msg[p.id].link" :to="msg[p.id].link">Open</RLink></p>
        </div>
      </li>
    </ul>

    <template v-if="data && saved.length">
      <h3 class="r-qb-sub">Saved presets</h3>
      <ul class="r-qb-saved">
        <li v-for="s in saved" :key="s.id" :data-test="'qb-saved-' + s.id">
          <div><strong>{{ s.name }}</strong> <span v-if="s.visibility === 'private'" class="r-badge">Only me</span>
            <p class="r-xs r-muted r-m0">{{ s.base_title || 'Custom' }} · {{ PERIOD_RULES[s.period_rule] || s.period_rule }}<template v-if="s.period_rule === 'fixed'"> {{ rangeLabel(s.period_from, s.period_to) }}</template></p>
            <p class="r-xs r-muted r-m0">{{ scheduleLine(s) }}</p>
            <p v-if="savedMsg[s.id]" class="r-xs" :class="savedMsg[s.id].ok ? 'r-qb-ok' : 'r-qb-err'" role="status">{{ savedMsg[s.id].text }} <RLink v-if="savedMsg[s.id].link" :to="savedMsg[s.id].link">Open</RLink></p></div>
          <div class="r-row">
            <button type="button" class="r-btn r-sm" :disabled="!canCreate || !!busy" @click="rerun(s)">{{ busy === 'saved:' + s.id ? 'Starting…' : 'Run now' }}</button>
            <button v-if="s.editable && variant !== 'rail'" type="button" class="r-btn r-sm r-ghost" :disabled="!!busy" :aria-label="'Delete preset ' + s.name" @click="remove(s)">Delete</button>
          </div>
        </li>
      </ul>
    </template>
    <ul v-if="isFull && data?.hidden?.length" class="r-qb-hidden r-xs r-muted">
      <li v-for="h in data.hidden" :key="h.id"><strong>{{ h.title }}:</strong> {{ h.reason }} <RLink :to="h.link">Returns</RLink></li>
    </ul>
  </section>
</template>

<style>
.r-qb{margin:0 0 18px}
.r-qb-head{display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap}
.r-qb h2{margin:0;font-size:17px}
.r-qb-period{display:flex;align-items:center;gap:6px}
.r-qb-period select{min-height:32px}
.r-qb-list{list-style:none;padding:0;margin:12px 0 0;display:grid;gap:10px}
.r-qb-full .r-qb-list{grid-template-columns:repeat(auto-fill,minmax(250px,1fr))}
.r-qb-item{border:1px solid var(--r-rule);border-radius:12px;background:#fff;padding:12px 14px;display:flex;flex-direction:column;gap:6px;min-width:0}
.r-qb-item.off{background:#FAFBFC}
.r-qb-item h3{margin:0;font-size:15px}
.r-qb-body{display:flex;flex-direction:column;gap:6px}
.r-qb-row{display:flex;justify-content:space-between;align-items:center;gap:8px;width:100%;background:none;border:0;padding:0;text-align:left;min-height:32px;cursor:pointer;color:var(--r-head)}
.r-qb-compact .r-qb-list{grid-template-columns:repeat(auto-fill,minmax(210px,1fr))}
.r-qb-compact .r-qb-item{padding:6px 12px}
.r-qb-compact .r-qb-item.open{grid-column:1/-1}
.r-qb-rail .r-qb-item{padding:6px 10px}
.r-qb-pick{display:flex;flex-direction:column;gap:2px}
.r-qb-pick select{min-height:32px;max-width:100%}
.r-qb-actions{display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin-top:4px}
.r-qb-why{color:var(--r-text-2);margin:0}
.r-qb-warn{color:var(--r-warn)}
.r-qb-err{color:var(--r-err)}
.r-qb-ok{color:var(--r-ok)}
.r-qb-save{display:flex;flex-direction:column;gap:6px;border-top:1px solid var(--r-rule);padding-top:8px}
.r-qb-day{width:4.5em;min-height:28px}
.r-qb-sub{font-size:14px;margin:16px 0 6px}
.r-qb-saved{list-style:none;padding:0;margin:0;display:flex;flex-direction:column;gap:8px}
.r-qb-saved>li{display:flex;justify-content:space-between;gap:10px;flex-wrap:wrap;border:1px solid var(--r-rule);border-radius:10px;padding:8px 12px;background:#fff}
.r-qb-hidden{margin:12px 0 0;padding-left:18px}
.r-qb .r-m0{margin:0}
</style>

<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Register output packs (owner requirements, phase 2 Q): choose the shape
// (Act-wise across locations, location-wise across Acts, a single register,
// or a purpose pack), review the pre-ticked contents from applicability and
// the period, untick any location, month or register, then generate. A pack
// beyond the duration rule runs in the background and is listed under
// Downloads (also shown here).
import {ref, reactive, computed, watch, onMounted} from 'vue';
import RLink from './RLink.vue';
import {api, asList, downloadFile} from '../api.js';
import {navigate} from '../router.js';
import {P, can} from '../nav.js';
import {refreshBundles} from '../store.js';
import {ACTS, actLabel, periodLabel} from '../constants.js';
import {PERIOD_RULES, summaryLine, creditLine, rangeLabel} from '../quickBundles.js';

const props = defineProps({locations: {type: Array, default: () => []}, purposes: {type: Array, default: () => []}, start: {type: Object, default: null}});
const emit = defineEmits(['close']);

const PURPOSES = ['labour', 'factory', 'pf', 'esi', 'clra', 'bocw', 'se', 'annual', 'audit'];
const sel = reactive({shape: 'act', acts: ['se'], location_id: '', format_id: '', preset: 'pf', contractor: '', period_rule: 'last_closed_month', period_from: '', period_to: ''});
const ex = reactive({location_ids: [], periods: [], format_ids: [], items: []});
const sum = ref(null);
const singleChoices = ref([]);
const error = ref(null);
const busy = ref(false);
const result = ref(null);
const downloads = ref([]);

const purposeOpts = computed(() => props.purposes.filter(p => PURPOSES.includes(p.id)));
if (props.start) Object.assign(sel, props.start);
if (!sel.location_id && props.locations[0]) sel.location_id = props.locations[0].id;

function body(withExclude = true) {
  const b = {shape: sel.shape, period_rule: sel.period_rule};
  if (sel.period_rule === 'fixed') { b.period_from = sel.period_from; b.period_to = sel.period_to; }
  if (sel.shape === 'act') b.act_codes = [...sel.acts];
  if (sel.shape === 'location' || sel.shape === 'single') b.location_id = sel.location_id;
  if (sel.shape === 'single') b.format_id = sel.format_id;
  if (sel.shape === 'purpose') {
    b.preset = sel.preset;
    const p = props.purposes.find(x => x.id === sel.preset);
    if (p?.pick === 'location') b.location_id = sel.location_id;
    if (p?.pick === 'contractor') b.contractor = sel.contractor || p.contractor;
  }
  if (withExclude && (ex.location_ids.length || ex.periods.length || ex.format_ids.length || ex.items.length)) b.exclude = JSON.parse(JSON.stringify(ex));
  return b;
}
const pickLocation = computed(() => sel.shape === 'location' || sel.shape === 'single' || (sel.shape === 'purpose' && props.purposes.find(x => x.id === sel.preset)?.pick === 'location'));

let seq = 0;
async function preview() {
  const my = ++seq; error.value = null;
  if (sel.shape === 'single' && !sel.format_id) { sum.value = null; return loadSingleChoices(); }
  try { const s = await api('/quick-bundles/preview', {method: 'POST', body: body()}); if (my === seq) sum.value = s; }
  catch (e) { if (my === seq) { error.value = e; sum.value = null; } }
}
async function loadSingleChoices() {
  if (!sel.location_id) return;
  try { const s = await api('/quick-bundles/preview', {method: 'POST', body: {shape: 'location', location_id: sel.location_id, period_rule: sel.period_rule}}); singleChoices.value = [...new Map(s.items.map(i => [i.format_id, i])).values()]; }
  catch (e) { error.value = e; }
}
watch(() => [sel.shape, sel.acts.join(','), sel.location_id, sel.format_id, sel.preset, sel.period_rule, sel.period_from, sel.period_to], () => {
  Object.assign(ex, {location_ids: [], periods: [], format_ids: [], items: []});
  if (sel.shape !== 'single') sel.format_id = '';
  preview();
});
onMounted(() => { preview(); loadDownloads(); });

// What can be unticked: built from the pre-ticked contents plus what is already unticked.
const allItems = ref([]);
watch(sum, s => { if (s && !ex.location_ids.length && !ex.periods.length && !ex.format_ids.length && !ex.items.length) allItems.value = s.items || []; });
const groups = computed(() => {
  const loc = new Map(), per = new Set(), fmt = new Map();
  for (const i of allItems.value) { loc.set(i.location_id, i.location_name); per.add(i.period); fmt.set(i.format_id, `${i.form_code} — ${i.title} (${actLabel(i.act_code)})`); }
  return {locations: [...loc], periods: [...per].sort(), formats: [...fmt]};
});
function toggle(list, v) { const a = ex[list]; const i = a.indexOf(v); if (i >= 0) a.splice(i, 1); else a.push(v); preview(); }

async function generate() {
  busy.value = true; error.value = null; result.value = null;
  try {
    const r = await api('/quick-bundles/run', {method: 'POST', body: body()});
    refreshBundles().catch(() => {});
    if (r.origin?.background) { result.value = {background: true, id: r.id}; loadDownloads(); }
    else navigate(P.processing(r.id));
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
async function loadDownloads() { try { downloads.value = asList(await api('/packs/downloads'), 'downloads'); } catch { downloads.value = []; } }
async function dl(d) { error.value = null; try { await downloadFile(d.download_path, `records-pack-${d.id}.zip`); } catch (e) { error.value = e; } }
</script>

<template>
  <section class="r-card r-pr" aria-labelledby="pr-h" data-test="pack-review">
    <div class="r-spread"><h2 id="pr-h" class="r-m0">Build a pack</h2><button type="button" class="r-btn r-sm r-ghost" @click="emit('close')">Close</button></div>
    <fieldset class="r-pr-shapes"><legend class="r-label">Shape</legend>
      <label class="r-check"><input v-model="sel.shape" type="radio" value="act" /> Act-wise, across locations</label>
      <label class="r-check"><input v-model="sel.shape" type="radio" value="location" /> Location-wise, across Acts</label>
      <label class="r-check"><input v-model="sel.shape" type="radio" value="purpose" /> Purpose (inspection, annual, audit)</label>
      <label class="r-check"><input v-model="sel.shape" type="radio" value="single" /> A single register</label>
    </fieldset>
    <div class="r-form-grid">
      <label v-if="sel.shape === 'act'" class="r-field"><span>Act</span><select v-model="sel.acts[0]" aria-label="Act"><option v-for="(label, code) in ACTS" :key="code" :value="code">{{ label }}</option></select></label>
      <label v-if="sel.shape === 'purpose'" class="r-field"><span>Purpose</span><select v-model="sel.preset" aria-label="Purpose"><option v-for="p in purposeOpts" :key="p.id" :value="p.id">{{ p.title }}</option></select></label>
      <label v-if="pickLocation" class="r-field"><span>Location</span><select v-model="sel.location_id" aria-label="Location"><option v-for="l in locations" :key="l.id" :value="l.id">{{ l.name }}</option></select></label>
      <label v-if="sel.shape === 'single'" class="r-field"><span>Register</span><select v-model="sel.format_id" aria-label="Register"><option value="">Choose…</option><option v-for="i in singleChoices" :key="i.format_id" :value="i.format_id">{{ i.form_code }} — {{ i.title }}</option></select></label>
      <label class="r-field"><span>Period</span><select v-model="sel.period_rule" aria-label="Pack period"><option v-for="(label, k) in PERIOD_RULES" :key="k" :value="k">{{ label }}</option></select></label>
      <template v-if="sel.period_rule === 'fixed'">
        <label class="r-field"><span>From (YYYY-MM)</span><input v-model.lazy="sel.period_from" placeholder="2025-10" aria-label="From month" /></label>
        <label class="r-field"><span>To (YYYY-MM)</span><input v-model.lazy="sel.period_to" placeholder="2026-09" aria-label="To month" /></label>
      </template>
    </div>
    <p v-if="error" class="r-small r-qb-err" role="alert">{{ error.message }}</p>
    <template v-if="sum">
      <p class="r-small r-m0" data-test="pr-what"><strong>{{ summaryLine(sum) }}</strong><template v-if="sum.unticked"> · {{ sum.unticked }} unticked</template></p>
      <p class="r-xs r-muted r-m0" data-test="pr-delivery">{{ sum.delivery }}</p>
      <p class="r-xs r-muted r-m0">{{ creditLine(sum.credits) }}</p>
      <p v-if="sum.empty" class="r-small r-qb-why">{{ sum.empty }}</p>
      <details v-if="allItems.length && sel.shape !== 'single'" class="r-pr-untick" open>
        <summary>Choose what goes in (everything that applies is ticked)</summary>
        <fieldset v-if="groups.locations.length > 1"><legend class="r-label">Locations</legend>
          <label v-for="[id, name] in groups.locations" :key="id" class="r-check"><input type="checkbox" :checked="!ex.location_ids.includes(id)" :aria-label="'Include ' + name" @change="toggle('location_ids', id)" /> {{ name }}</label></fieldset>
        <fieldset v-if="groups.periods.length > 1"><legend class="r-label">Months</legend>
          <label v-for="p in groups.periods" :key="p" class="r-check"><input type="checkbox" :checked="!ex.periods.includes(p)" :aria-label="'Include ' + periodLabel(p)" @change="toggle('periods', p)" /> {{ periodLabel(p) }}</label></fieldset>
        <fieldset><legend class="r-label">Registers</legend>
          <label v-for="[id, label] in groups.formats" :key="id" class="r-check"><input type="checkbox" :checked="!ex.format_ids.includes(id)" :aria-label="'Include ' + label" @change="toggle('format_ids', id)" /> {{ label }}</label></fieldset>
        <p class="r-xs r-muted r-m0">What you untick is listed in the pack's index.csv and README with your name.</p>
      </details>
      <div class="r-qb-actions">
        <button type="button" class="r-btn r-primary" :disabled="busy || !sum.registers || !can('output.create')" @click="generate">{{ busy ? 'Starting…' : (sum.background ? 'Start in the background' : 'Generate') + ` (${sum.registers} register${sum.registers === 1 ? '' : 's'})` }}</button>
      </div>
    </template>
    <p v-if="result?.background" class="r-small r-qb-ok" role="status" data-test="pr-background">Pack {{ result.id }} is running in the background. It will appear under Downloads below and you will get a notification when it is ready.</p>

    <h3 class="r-qb-sub">Downloads</h3>
    <p v-if="!downloads.length" class="r-xs r-muted">Background packs you start are listed here when they are ready.</p>
    <ul v-else class="r-qb-saved" data-test="pr-downloads">
      <li v-for="d in downloads" :key="d.id"><div><strong>{{ d.title }}</strong><p class="r-xs r-muted r-m0">{{ rangeLabel(d.period_from, d.period_to) }} · {{ d.done }} of {{ d.total }} registers · {{ d.status }}<template v-if="d.link_expires_at"> · e-mail link expires {{ new Date(d.link_expires_at).toLocaleDateString('en-IN') }}</template></p></div>
        <div class="r-row"><button v-if="d.download_path" type="button" class="r-btn r-sm" @click="dl(d)">{{ d.signed_pack ? 'Download ZIP (unsigned working copy)' : 'Download ZIP' }}</button><RLink :to="P.bundle(d.id)" class="r-btn r-sm r-ghost">Open</RLink></div></li>
    </ul>
  </section>
</template>

<style>
.r-pr{display:flex;flex-direction:column;gap:10px;margin-bottom:18px}
.r-pr-shapes{display:flex;flex-wrap:wrap;gap:6px 16px;border:0;padding:0;margin:0}
.r-pr-untick fieldset{border:0;padding:0;margin:8px 0;display:flex;flex-wrap:wrap;gap:4px 16px}
.r-pr-untick summary{cursor:pointer;font-weight:600}
</style>

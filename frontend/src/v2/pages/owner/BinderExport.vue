<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-REP-04 Download centre. One ZIP for the scope you choose. The server
// packs registers, returns and records evidence. This page does not invent
// file counts before that ZIP comes back.
import LocationPicker from '../../components/LocationPicker.vue';
import SignGate from '../../components/SignGate.vue';
import {ref, reactive, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {saveBlob} from '../../ownerH.js';
import {store, refreshLocations} from '../../store.js';

const states = computed(() => (store.locationFacets?.states || []).map(s => typeof s === 'string' ? s : s.value).filter(Boolean));

const f = reactive({from: '', to: '', registers: true, returns: true, records: true, act: '', state: ''});
const sel = ref([]), error = ref(null), busy = ref(false), done = ref('');
const last = ref(null);
const history = ref([]);
const HISTORY_KEY = 'records-download-centre';

onMounted(() => {
  if (!store.locations) refreshLocations().catch(e => { error.value = e; });
  const d = new Date();
  const p = d.toISOString().slice(0, 7);
  f.from = f.to = p;
  try { history.value = JSON.parse(sessionStorage.getItem(HISTORY_KEY) || '[]'); } catch { history.value = []; }
});

const include = computed(() => ['registers', 'returns', 'records'].filter(k => f[k]));
const months = computed(() => {
  if (!/^\d{4}-\d{2}$/.test(f.from) || !/^\d{4}-\d{2}$/.test(f.to) || f.to < f.from) return 0;
  const [fy, fm] = f.from.split('-').map(Number);
  const [ty, tm] = f.to.split('-').map(Number);
  return (ty - fy) * 12 + (tm - fm) + 1;
});
const missing = computed(() => !months.value ? 'Choose the period.' : months.value > 36 ? 'At most 36 months.' : !include.value.length ? 'Choose at least one section.' : '');
const placeLabel = computed(() => sel.value.length ? `${sel.value.length} place${sel.value.length === 1 ? '' : 's'}` : 'All places you can see');

function monthOffset(n) {
  const d = new Date();
  d.setDate(1);
  d.setMonth(d.getMonth() + n);
  return d.toISOString().slice(0, 7);
}
function preset(id) {
  if (id === 'month-registers') { f.from = f.to = monthOffset(0); f.registers = true; f.returns = false; f.records = false; }
  else if (id === 'month-all') { f.from = f.to = monthOffset(0); f.registers = f.returns = f.records = true; }
  else if (id === 'quarter') { f.from = monthOffset(-2); f.to = monthOffset(0); f.registers = f.returns = f.records = true; }
}

function remember(row) {
  history.value = [row, ...history.value].slice(0, 8);
  try { sessionStorage.setItem(HISTORY_KEY, JSON.stringify(history.value)); } catch { /* private mode */ }
}

async function run() {
  if (missing.value) return;
  busy.value = true; error.value = null; done.value = '';
  const q = new URLSearchParams({period_from: f.from, period_to: f.to, include: include.value.join(',')});
  if (sel.value.length) q.set('location_ids', sel.value.join(','));
  if (f.act.trim()) q.set('act_code', f.act.trim());
  if (f.state) q.set('state', f.state);
  const label = `${f.from} to ${f.to} · ${include.value.join(', ')} · ${placeLabel.value}${f.state ? ' · ' + f.state : ''}${f.act.trim() ? ' · ' + f.act.trim() : ''}`;
  try {
    const res = await saveBlob('/binder/export.zip?' + q, `binder-${f.from}-${f.to}.zip`);
    const files = res.headers.get('X-Records-Files') || '0';
    const full = (res.headers.get('X-Content-SHA256') || '').trim().toLowerCase();
    const sha = full.slice(0, 12);
    done.value = `Binder downloaded: ${files} files, SHA-256 ${sha}… This ZIP is a draft until you sign this exact file.`;
    last.value = {files: Number(files) || 0, sha: full, short: sha, label};
    remember({at: new Date().toISOString(), label, files});
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
async function only(section) {
  f.registers = section === 'registers';
  f.returns = section === 'returns';
  f.records = section === 'records';
  await run();
}
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Records</p><h1>Download centre</h1><p>Choose the months, the places and what to pack. One ZIP holds the registers, the returns and the records evidence that match. A file in the ZIP is a draft, not a filing and not a payment. Sign it if you want to send it to a client, an auditor, or an inspection.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />

    <section class="r-card r-stack" aria-label="Summary of this download">
      <h2 class="r-card-title">Summary guide</h2>
      <p class="r-small r-muted">This is the shape of the request, not a count of files. The file count appears only after the ZIP is built.</p>
      <p class="r-small"><strong>{{ months || '—' }}</strong> month{{ months === 1 ? '' : 's' }} · <strong>{{ placeLabel }}</strong></p>
      <ul class="r-stack" aria-label="Sections in this request">
        <li v-for="row in [['registers', 'Registers'], ['returns', 'Returns'], ['records', 'Records evidence']]" :key="row[0]">
          <span class="r-small">{{ row[1] }}</span>
          <span class="r-bar" :style="{display: 'block', height: '8px', marginTop: '4px', background: f[row[0]] ? 'var(--r-ink, #15283f)' : 'var(--r-line, #e6e1d8)', width: f[row[0]] ? '100%' : '12%', borderRadius: '4px'}"></span>
        </li>
      </ul>
      <p v-if="last" class="r-alert r-ok" role="status">Last ZIP: {{ last.files }} files. {{ last.label }}. SHA-256 {{ last.short }}… Draft until signed.</p>
      <p class="r-xs r-muted">A corrected upload for the same month replaces the draft and is not charged again. An issued file is kept, and the new revision is charged only when that revision is issued. If the establishment type changes, the issued file stays and a new obligation is opened. The issued file is not rewritten.</p>
      <p class="r-xs r-muted">Registers stay in the language they were generated in. This download does not translate them. Registers in the ZIP are PDF. An Excel copy is requested from the register on screen, not downloaded here. Records evidence follows the place and the month. It is not split by Act. Anything left out is named in README.txt inside the ZIP.</p>
    </section>

    <form class="r-card r-stack" aria-label="Download centre" @submit.prevent="run">
      <div class="r-row" role="group" aria-label="Common downloads">
        <button type="button" class="r-btn r-sm" @click="preset('month-registers')">This month, registers only</button>
        <button type="button" class="r-btn r-sm" @click="preset('month-all')">This month, everything</button>
        <button type="button" class="r-btn r-sm" @click="preset('quarter')">Last three months, everything</button>
      </div>
      <div class="h-toolbar">
        <label class="r-field"><span>From</span><input v-model="f.from" type="month" aria-label="From month" /></label>
        <label class="r-field"><span>To</span><input v-model="f.to" type="month" aria-label="To month" /></label>
      </div>
      <fieldset class="r-field"><legend>Sections</legend>
        <label class="r-check"><input v-model="f.registers" type="checkbox" /> Registers</label>
        <label class="r-check"><input v-model="f.returns" type="checkbox" /> Returns</label>
        <label class="r-check"><input v-model="f.records" type="checkbox" /> Records evidence</label>
      </fieldset>
      <fieldset class="r-field"><legend>Places (none selected means all you can see)</legend>
        <LocationPicker v-model="sel" multiple label="Places" />
      </fieldset>
      <div class="h-toolbar">
        <label class="r-field"><span>State</span>
          <select v-model="f.state" aria-label="State"><option value="">All states</option><option v-for="st in states" :key="st" :value="st">{{ st }}</option></select>
        </label>
        <label class="r-field"><span>Act code</span><input v-model="f.act" aria-label="Act code" placeholder="For example: epf, esi, clra" /></label>
      </div>
      <p class="r-xs r-muted">A bundle is included once it has been downloaded, or the plan covers it, and only when its approval rules allow download.</p>
      <div class="r-form-actions">
        <button type="submit" class="r-btn r-primary" :disabled="Boolean(missing) || busy" :title="missing">{{ busy ? 'Assembling…' : 'Download matching ZIP' }}</button>
        <button type="button" class="r-btn" :disabled="busy" @click="only('registers')">Registers only</button>
        <button type="button" class="r-btn" :disabled="busy" @click="only('returns')">Returns only</button>
        <button type="button" class="r-btn" :disabled="busy" @click="only('records')">Records only</button>
      </div>
      <p v-if="missing" class="r-xs r-muted">{{ missing }}</p>
      <p v-if="done" class="r-alert r-ok" role="status">{{ done }}</p>
    </form>
    <SignGate v-if="last?.sha" :sha="last.sha" :label="'ZIP ' + last.label" @download="run" />

    <section v-if="history.length" class="r-card" aria-label="Downloads this session">
      <h2 class="r-card-title">This session</h2>
      <ul class="r-stack">
        <li v-for="(h, i) in history" :key="i" class="r-small">{{ h.files }} files · {{ h.label }}</li>
      </ul>
    </section>
  </div>
</template>

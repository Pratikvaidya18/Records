<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-REP-04 Binder export centre: registers + returns + records evidence ZIP
// for a selected scope. Locked pack versions are preferred.
import LocationPicker from '../../components/LocationPicker.vue'; // phase 2 A: paged, searchable
import {ref, reactive, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {saveBlob} from '../../ownerH.js';
import {store, refreshLocations} from '../../store.js';
const f = reactive({from: '', to: '', registers: true, returns: true, records: true});
const sel = ref([]), error = ref(null), busy = ref(false), done = ref('');
onMounted(() => { if (!store.locations) refreshLocations().catch(e => { error.value = e; }); const d = new Date(); const p = d.toISOString().slice(0, 7); f.from = f.to = p; });
const include = computed(() => ['registers', 'returns', 'records'].filter(k => f[k]));
const missing = computed(() => !/^\d{4}-\d{2}$/.test(f.from) || !/^\d{4}-\d{2}$/.test(f.to) ? 'Choose the period.' : f.to < f.from ? 'The end is before the start.' : !include.value.length ? 'Choose at least one section.' : '');
async function run() {
  busy.value = true; error.value = null; done.value = '';
  const q = new URLSearchParams({period_from: f.from, period_to: f.to, include: include.value.join(',')});
  if (sel.value.length) q.set('location_ids', sel.value.join(','));
  try { const res = await saveBlob('/binder/export.zip?' + q, `binder-${f.from}-${f.to}.zip`); done.value = `Binder downloaded: ${res.headers.get('X-Records-Files') || 0} files, SHA-256 ${(res.headers.get('X-Content-SHA256') || '').slice(0, 12)}…`; }
  catch (e) { error.value = e; } finally { busy.value = false; }
}
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Records</p><h1>Binder export centre</h1><p>One ZIP with registers, returns and records evidence for the scope you choose, with a manifest of every file and its SHA-256.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <form class="r-card r-stack" aria-label="Binder export" @submit.prevent="run">
      <div class="h-toolbar">
        <label class="r-field"><span>From</span><input v-model="f.from" type="month" aria-label="From month" /></label>
        <label class="r-field"><span>To</span><input v-model="f.to" type="month" aria-label="To month" /></label>
      </div>
      <fieldset class="r-field"><legend>Sections</legend>
        <label class="r-check"><input v-model="f.registers" type="checkbox" /> Registers (generated packs; locked versions first)</label>
        <label class="r-check"><input v-model="f.returns" type="checkbox" /> Returns (filing status and generated return files)</label>
        <label class="r-check"><input v-model="f.records" type="checkbox" /> Records evidence (maintain-only records)</label>
      </fieldset>
      <fieldset class="r-field"><legend>Locations (none selected = all)</legend>
        <LocationPicker v-model="sel" multiple label="Locations" />
      </fieldset>
      <p class="r-xs r-muted">A bundle is included once it has been downloaded (trial allowance) or the plan covers it, and only when its approval rules allow download. Anything left out is listed in README.txt.</p>
      <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="Boolean(missing) || busy" :title="missing">{{ busy ? 'Assembling…' : 'Export binder (ZIP)' }}</button><span class="r-xs r-muted">{{ missing }}</span></div>
      <p v-if="done" class="r-alert r-ok" role="status">{{ done }}</p>
    </form>
  </div>
</template>

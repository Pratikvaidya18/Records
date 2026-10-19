<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-LOC-05 Location mapping resolver: raw location values from messy files
// (codes an upload could not match) mapped to a known location. Uploads then
// resolve them by the saved alias, the location code or the name.
import {ref, reactive, computed, onMounted} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {can} from '../nav.js';
import {dateLabel} from '../constants.js';
import {errorList} from './ui.js';

const d = ref(null), loading = ref(true), error = ref(null), errs = ref([]), notice = ref(''), busy = ref(''), test = ref('');
const pick = reactive({});
async function load(t = '') {
  loading.value = !d.value; error.value = null;
  try {
    d.value = await api('/location-resolver' + (t ? '?test=' + encodeURIComponent(t) : ''));
    for (const u of [...d.value.unresolved, ...d.value.tested]) if (!pick[u.raw_code]) pick[u.raw_code] = u.suggestions?.[0]?.location_id || '';
  } catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(() => load());
const locName = id => d.value?.locations.find(l => l.id === id)?.name || id;
async function map(raw) {
  errs.value = []; notice.value = ''; busy.value = raw;
  try { await api('/location-aliases', {method: 'POST', body: {raw_code: raw, location_id: pick[raw]}}); notice.value = `“${raw}” now resolves to ${locName(pick[raw])}.`; await load(test.value); }
  catch (e) { errs.value = errorList(e); } finally { busy.value = ''; }
}
async function unmap(a) {
  busy.value = a.id; errs.value = [];
  try { await api(`/location-aliases/${encodeURIComponent(a.id)}`, {method: 'DELETE'}); notice.value = `Mapping for “${a.raw_code}” removed.`; await load(test.value); }
  catch (e) { errs.value = errorList(e); } finally { busy.value = ''; }
}
const testRows = computed(() => (d.value?.tested || []).filter(t => !t.resolved));
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Locations</p><h1>Location mapping resolver</h1><p>Map raw location codes from client files to a known location, so uploads resolve them next time.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <div v-if="errs.length" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-else-if="d">
      <p class="r-small r-muted">{{ d.note }}</p>
      <section class="r-card r-flush" aria-labelledby="rs-un">
        <div class="r-card-head"><h2 id="rs-un">Unresolved from your uploads ({{ d.unresolved.length }})</h2></div>
        <div v-if="!d.unresolved.length" class="r-empty">Nothing unresolved. Values an upload cannot match appear here.</div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Unresolved codes"><table class="r-table" data-test="unresolved">
          <thead><tr><th scope="col">Raw value</th><th scope="col">Seen</th><th scope="col">Map to location</th><th scope="col"><span class="r-sr">Action</span></th></tr></thead>
          <tbody><tr v-for="u in d.unresolved" :key="u.norm">
            <td class="r-mono"><strong>{{ u.raw_code }}</strong></td>
            <td class="r-small">{{ u.count }}× · last {{ dateLabel(u.last_seen) }}</td>
            <td><select v-model="pick[u.raw_code]" :aria-label="'Location for ' + u.raw_code" :disabled="!can('location.manage')"><option value="">Choose…</option>
              <option v-for="s in u.suggestions" :key="'s' + s.location_id" :value="s.location_id">{{ s.name }} — suggested ({{ s.why }})</option>
              <option v-for="l in d.locations" :key="l.id" :value="l.id">{{ l.code ? l.code + ' · ' : '' }}{{ l.name }}</option></select></td>
            <td><button v-if="can('location.manage')" type="button" class="r-btn r-sm r-primary" :disabled="!pick[u.raw_code] || busy === u.raw_code" @click="map(u.raw_code)">Map</button></td>
          </tr></tbody>
        </table></div>
      </section>
      <section class="r-card r-section" aria-labelledby="rs-test">
        <h2 id="rs-test">Check raw values</h2>
        <form class="r-row" role="search" @submit.prevent="load(test)"><label class="r-field" style="flex:1;min-width:220px"><span>Values from a file, separated by commas</span><input v-model="test" placeholder="PUNE-HO, BLR 01" data-test="resolver-test" /></label><button type="submit" class="r-btn" style="align-self:flex-end">Check</button></form>
        <ul v-if="d.tested.length" class="r-actions-list r-section-sm">
          <li v-for="t in d.tested" :key="t.raw_code"><span class="r-mono">{{ t.raw_code }}</span>
            <span v-if="t.resolved" class="r-badge r-ok">Resolves</span>
            <span v-else class="r-row"><select v-model="pick[t.raw_code]" :aria-label="'Location for ' + t.raw_code"><option value="">Choose…</option><option v-for="s in t.suggestions" :key="'s' + s.location_id" :value="s.location_id">{{ s.name }} — {{ s.why }}</option><option v-for="l in d.locations" :key="l.id" :value="l.id">{{ l.name }}</option></select>
              <button v-if="can('location.manage')" type="button" class="r-btn r-sm" :disabled="!pick[t.raw_code]" @click="map(t.raw_code)">Map</button></span></li>
        </ul>
      </section>
      <section class="r-card r-flush r-section" aria-labelledby="rs-al">
        <div class="r-card-head"><h2 id="rs-al">Saved mappings ({{ d.aliases.length }})</h2></div>
        <div v-if="!d.aliases.length" class="r-empty">No saved mappings.</div>
        <ul v-else class="r-actions-list"><li v-for="a in d.aliases" :key="a.id"><span><span class="r-mono">{{ a.raw_code }}</span> → <strong>{{ locName(a.location_id) }}</strong><span class="o-sub">{{ a.created_by }} · {{ dateLabel(a.created_at) }}</span></span>
          <button v-if="can('location.manage')" type="button" class="r-btn r-sm r-ghost" :disabled="busy === a.id" @click="unmap(a)">Remove</button></li></ul>
      </section>
    </template>
  </div>
</template>

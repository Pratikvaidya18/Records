<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-REC-03 Records binder download (ZIP): Location/Act/Record with the
// latest evidence of each and an index of all records, missing ones too.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import {api, HP, saveBlob} from '../../ownerH.js';
const data = ref(null), error = ref(null), busy = ref(false), sel = ref([]), done = ref('');
onMounted(async () => { try { data.value = await api('/records'); } catch (e) { error.value = e; } });
const locs = computed(() => [...new Map((data.value?.items || []).map(r => [r.item.location_id, r.item.location_name])).entries()]);
const count = id => (data.value?.items || []).filter(r => r.item.location_id === id);
async function dl() {
  busy.value = true; error.value = null; done.value = '';
  try { const res = await saveBlob('/records/binder.zip' + (sel.value.length ? '?location_ids=' + sel.value.join(',') : ''), 'records-binder.zip'); done.value = 'Binder downloaded · SHA-256 ' + (res.headers.get('X-Content-SHA256') || '').slice(0, 12) + '…'; }
  catch (e) { error.value = e; } finally { busy.value = false; }
}
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Records</p><h1>Records binder</h1><p>One ZIP for inspections: Location / Act / Record with the current evidence version, plus index.csv listing every record — including those still missing evidence.</p></div>
      <RLink :to="HP.records" class="r-btn">Records workspace</RLink></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="!data && !error" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <section v-else-if="data" class="r-card r-stack" aria-label="Binder scope">
      <p v-if="!data.items?.length" class="r-empty">No maintain-only records in scope yet.</p>
      <fieldset v-else class="r-field"><legend>Locations (none selected = all)</legend>
        <label v-for="[id, n] in locs" :key="id" class="r-check"><input v-model="sel" type="checkbox" :value="id" /> {{ n }} <span class="r-xs r-muted">({{ count(id).length }} records, {{ count(id).filter(r => r.latest).length }} with evidence)</span></label>
      </fieldset>
      <div class="r-form-actions"><button type="button" class="r-btn r-primary" :disabled="busy || !data.items?.length" @click="dl">{{ busy ? 'Preparing…' : 'Download records binder (ZIP)' }}</button></div>
      <p v-if="done" class="r-alert r-ok" role="status">{{ done }}</p>
    </section>
  </div>
</template>

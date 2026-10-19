<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-ANOM-01 Anomaly categories: enable, severity (warnings only) and
// threshold per bucket, saved as a new version.
import {ref, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api, fmtTime} from '../../ownerH.js';
import {can} from '../../nav.js';
const data = ref(null), cfg = ref(null), error = ref(null), notice = ref(''), busy = ref(false);
async function load() { try { data.value = await api('/insights/anomalies/config'); cfg.value = JSON.parse(JSON.stringify(data.value.current)); } catch (e) { error.value = e; } }
onMounted(load);
async function save() {
  busy.value = true; error.value = null;
  try { const c = await api('/insights/anomalies/config', {method: 'POST', body: cfg.value}); notice.value = 'Saved as version ' + c.version + '.'; await load(); }
  catch (e) { error.value = e; } finally { busy.value = false; }
}
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Settings · Insights</p><h1>Anomaly categories</h1><p>Variance buckets for the anomaly report. Anomalies are warnings; their severity is high, medium or low, never a failure.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="!cfg && !error" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <form v-if="cfg" class="r-card r-flush" aria-label="Anomaly categories" @submit.prevent="save">
      <p class="r-small r-card-body">Current: version {{ cfg.version }}<template v-if="cfg.created_at"> · {{ fmtTime(cfg.created_at) }} by {{ cfg.created_by }}</template><template v-else> (owner default)</template></p>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Categories"><table class="r-table"><thead><tr><th scope="col">Enabled</th><th scope="col">Category</th><th scope="col">Severity</th><th scope="col">Threshold</th><th scope="col">What it checks</th></tr></thead>
        <tbody><tr v-for="c in cfg.categories" :key="c.key"><td><input v-model="c.enabled" type="checkbox" :aria-label="'Enable ' + c.label" /></td><td><strong>{{ c.label }}</strong></td>
          <td><select v-model="c.severity" :aria-label="'Severity of ' + c.label"><option value="high">High</option><option value="medium">Medium</option><option value="low">Low</option></select></td>
          <td><input v-model.number="c.threshold" type="number" min="0" step="0.5" class="h-num" :aria-label="'Threshold of ' + c.label" /> <span class="r-xs r-muted">{{ c.unit }}</span></td><td class="r-xs">{{ c.help }}</td></tr></tbody></table></div>
      <div class="r-form-actions r-card-body"><button type="submit" class="r-btn r-primary" :disabled="busy || !can('insights.configure')">Save as new version</button></div>
    </form>
  </div>
</template>
<style>.h-num{width:90px}</style>

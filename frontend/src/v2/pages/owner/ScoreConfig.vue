<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-SCORE-01 Score configuration: weights, caps and severity mapping,
// saved as a new version (snapshots record the version they used).
import {ref, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api, fmtTime} from '../../ownerH.js';
import {can} from '../../nav.js';
const data = ref(null), cfg = ref(null), error = ref(null), notice = ref(''), busy = ref(false);
async function load() { try { data.value = await api('/insights/score/config'); cfg.value = JSON.parse(JSON.stringify(data.value.current)); } catch (e) { error.value = e; } }
onMounted(load);
async function save() {
  busy.value = true; error.value = null;
  try { const c = await api('/insights/score/config', {method: 'POST', body: cfg.value}); notice.value = 'Saved as version ' + c.version + '. New scores use it; stored scores keep their version.'; await load(); }
  catch (e) { error.value = e; } finally { busy.value = false; }
}
function reset() { cfg.value = JSON.parse(JSON.stringify(data.value.default)); cfg.value.note = 'Reset to the owner default'; }
const ENGINE = {critical: 'Critical (stop-run)', error: 'Error', warning: 'Warning', info: 'Information'};
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Settings · Insights</p><h1>Score configuration</h1><p>Points deducted per open finding, caps and how engine severities count. Every change is a new version.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="!cfg && !error" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <form v-if="cfg" class="r-card r-stack" aria-label="Score configuration" @submit.prevent="save">
      <p class="r-small">Current: version {{ data.current.version }}<template v-if="data.current.created_at"> · {{ fmtTime(data.current.created_at) }} by {{ data.current.created_by }}</template><template v-else> (owner default)</template></p>
      <div class="r-form-grid">
        <label class="r-field"><span>Start</span><input v-model.number="cfg.start" type="number" min="1" max="1000" /></label>
        <label v-for="s in ['critical', 'high', 'medium', 'low']" :key="s" class="r-field"><span>Deduction per open {{ s }} finding</span><input v-model.number="cfg.deductions[s]" type="number" min="0" max="100" :aria-label="'Deduction per open ' + s + ' finding'" /></label>
        <label class="r-field"><span>Cap while a stop-run finding is unresolved</span><input v-model.number="cfg.stop_run_cap" type="number" min="0" /></label>
        <label class="r-field"><span>Cap while a critical finding is open</span><input v-model.number="cfg.critical_cap" type="number" min="0" /></label>
        <label class="r-field"><span>Points per overdue return</span><input v-model.number="cfg.overdue_return" type="number" min="0" /></label>
        <label class="r-field"><span>Most points for overdue returns</span><input v-model.number="cfg.overdue_cap" type="number" min="0" /></label>
        <label class="r-field"><span>Points per record without evidence</span><input v-model.number="cfg.missing_record" type="number" min="0" /></label>
        <label class="r-field"><span>Most points for missing records</span><input v-model.number="cfg.missing_cap" type="number" min="0" /></label>
      </div>
      <fieldset class="r-field"><legend>Engine severity → score severity</legend>
        <div class="r-form-grid"><label v-for="(l, k) in ENGINE" :key="k" class="r-field"><span>{{ l }}</span><select v-model="cfg.severity_map[k]" :disabled="k === 'critical'" :aria-label="'Score severity for ' + l"><option value="critical">Critical</option><option value="high">High</option><option value="medium">Medium</option><option value="low">Low</option></select></label></div>
        <span class="r-xs r-muted">Critical always stays critical: a score never hides a critical finding.</span></fieldset>
      <label class="r-field"><span>Note</span><input v-model="cfg.note" maxlength="500" /></label>
      <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="busy || !can('insights.configure')">Save as new version</button><button type="button" class="r-btn r-ghost" @click="reset">Reset to owner default</button></div>
    </form>
    <section v-if="data?.versions?.length" class="r-card r-flush r-section" aria-labelledby="sc-v"><div class="r-card-head"><h2 id="sc-v">Versions</h2></div>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Config versions"><table class="r-table"><thead><tr><th scope="col">Version</th><th scope="col">Deductions C/H/M/L</th><th scope="col">Caps</th><th scope="col">Saved</th><th scope="col">Note</th></tr></thead>
        <tbody><tr v-for="v in data.versions" :key="v.id"><td>v{{ v.version }}</td><td>{{ v.deductions.critical }}/{{ v.deductions.high }}/{{ v.deductions.medium }}/{{ v.deductions.low }}</td><td class="r-small">stop-run {{ v.stop_run_cap }}, critical {{ v.critical_cap }}</td><td class="r-small">{{ fmtTime(v.created_at) }} · {{ v.created_by }}</td><td class="r-small">{{ v.note || '—' }}</td></tr></tbody></table></div></section>
  </div>
</template>

<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-INS-02 Anomaly / variance report: warnings from the data, never failures.
import {ref, reactive, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import HDrawer from '../../components/owner/HDrawer.vue';
import HPill from '../../components/owner/HPill.vue';
import WagesRestructure from '../../components/WagesRestructure.vue';
import {api, HP, SEV, fmtTime} from '../../ownerH.js';
import {can, access} from '../../nav.js';
const data = ref(null), error = ref(null), loading = ref(true), busy = ref(false), rows = ref(null), notice = ref('');
const f = reactive({category: '', severity: '', location: '', period: ''});
async function load() { loading.value = true; try { data.value = await api('/insights/anomalies'); } catch (e) { error.value = e; } finally { loading.value = false; } }
onMounted(load);
async function run() { busy.value = true; error.value = null; try { await api('/insights/anomalies', {method: 'POST', body: {}}); await load(); notice.value = 'Variance report computed and stored.'; } catch (e) { error.value = e; } finally { busy.value = false; } }
const rep = computed(() => data.value?.report);
const keep = r => (!f.location || r.location_id === f.location) && (!f.period || r.period === f.period);
const cards = computed(() => (rep.value?.anomalies || []).filter(a => (!f.category || a.key === f.category) && (!f.severity || a.severity === f.severity)).map(a => ({...a, rowsShown: a.rows.filter(keep)})).filter(a => a.rowsShown.length));
const locs = computed(() => [...new Map((rep.value?.anomalies || []).flatMap(a => a.rows.map(r => [r.location_id, r.location_name]))).entries()]);
async function ack(a) { try { data.value = {...data.value, report: await api('/insights/anomalies/' + rep.value.id + '/ack', {method: 'POST', body: {key: a.key, note: 'Reviewed'}})}; } catch (e) { error.value = e; } }
async function tasks(a) {
  try {
    const t = await api('/tasks', {method: 'POST', body: {title: a.label + ': ' + a.rowsShown.length + ' row(s) to review', type: 'data_gap', severity: a.severity === 'high' ? 'high' : 'medium',
      location_id: new Set(a.rowsShown.map(r => r.location_id)).size === 1 ? a.rowsShown[0].location_id : '', link: {type: 'anomaly', id: rep.value.id + '|' + a.key, label: a.label}, summary: a.what_we_found + ' ' + a.recommended_fix}});
    notice.value = 'Task created: ' + t.task.title;
  } catch (e) { error.value = e; }
}
function csv(a) {
  const keys = [...new Set(a.rowsShown.flatMap(r => Object.keys(r.fields)))];
  const lines = [['emp_code', 'employee_name', 'location', 'period', ...keys, 'rule_id'], ...a.rowsShown.map(r => [r.emp_code, r.employee_name, r.location_name, r.period, ...keys.map(k => r.fields[k] || ''), r.rule_id])];
  const esc = v => /^[=+\-@\t\r]/.test(String(v)) ? "'" + v : String(v);
  const blob = new Blob([lines.map(l => l.map(v => '"' + esc(v ?? '').replace(/"/g, '""') + '"').join(',')).join('\n')], {type: 'text/csv'});
  const u = URL.createObjectURL?.(blob); if (!u) return;
  const el = document.createElement('a'); el.href = u; el.download = a.key + '.csv'; document.body.appendChild(el); el.click(); el.remove();
}
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Insights</p><h1>Anomaly and variance report</h1><p>Warnings from your data: weekly off, minimum wage, attendance vs payroll, overtime, leave, PF/ESI base, contractor headcount and pay variance. These are warnings for review, not failures.</p></div>
      <button v-if="can('insights.run') && !access.locationIds.length" type="button" class="r-btn r-primary" :disabled="busy" @click="run">{{ busy ? 'Computing…' : 'Run variance report' }}</button></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <div v-else-if="!rep" class="r-card r-empty"><strong>No report yet</strong>Run the variance report on your latest data.</div>
    <div v-else class="h-anom">
      <aside class="r-card" aria-label="Anomaly categories"><h2 class="r-small">Categories</h2>
        <ul class="h-list"><li><button type="button" class="r-link-btn" :class="{active: !f.category}" @click="f.category = ''">All ({{ rep.anomalies.length }})</button></li>
          <li v-for="a in rep.anomalies" :key="a.key"><button type="button" class="r-link-btn" @click="f.category = a.key">{{ a.label }} ({{ a.rows.length }})</button></li></ul>
        <label class="r-field"><span>Severity</span><select v-model="f.severity" aria-label="Severity"><option value="">Any</option><option value="high">High</option><option value="medium">Medium</option><option value="low">Low</option></select></label>
        <label class="r-field"><span>Location</span><select v-model="f.location" aria-label="Location"><option value="">All</option><option v-for="[id, n] in locs" :key="id" :value="id">{{ n }}</option></select></label>
        <label class="r-field"><span>Period</span><select v-model="f.period" aria-label="Period"><option value="">All</option><option v-for="p in rep.periods" :key="p">{{ p }}</option></select></label>
      </aside>
      <div>
        <p class="r-xs r-muted">Dataset {{ rep.dataset_id }} · categories config v{{ rep.config_version }} · computed {{ fmtTime(rep.computed_at) }} by {{ rep.computed_by }}</p>
        <p v-for="n in rep.not_checked" :key="n" class="r-alert r-warn r-small">Not checked: {{ n }}</p>
        <p v-if="!cards.length" class="r-card r-empty">No anomalies match these filters.</p>
        <section v-for="a in cards" :key="a.key" class="r-card r-section" :aria-label="a.label">
          <div class="r-spread"><h2 class="r-m0">{{ a.label }}</h2><span><HPill :map="SEV" :value="a.severity" /> <span class="r-badge r-outline">warning</span><span v-if="a.acknowledged" class="r-badge r-ok">Acknowledged</span></span></div>
          <p><strong>What we found:</strong> {{ a.what_we_found }}</p>
          <p class="r-small">{{ new Set(a.rowsShown.map(r => r.emp_code).filter(Boolean)).size }} employees · {{ new Set(a.rowsShown.map(r => r.location_id)).size }} locations · rules {{ a.rule_id }} · source {{ a.source }}</p>
          <p class="r-small"><strong>Recommended fix:</strong> {{ a.recommended_fix }}</p>
          <div class="h-row-actions"><button type="button" class="r-btn r-sm" @click="rows = a">View impacted rows</button>
            <button v-if="can('task.write')" type="button" class="r-btn r-sm" @click="tasks(a)">Create tasks</button>
            <button v-if="!a.acknowledged && can('insights.run')" type="button" class="r-btn r-sm r-ghost" @click="ack(a)">Mark as acknowledged</button></div>
          <WagesRestructure v-if="a.key === 'excluded_pay'" compact :dataset-id="rep.dataset_id" :period="a.rowsShown.map(r => r.period).sort().at(-1) || ''" :affected="new Set(a.rowsShown.map(r => r.emp_code).filter(Boolean)).size" />
        </section>
      </div>
    </div>
    <HDrawer v-if="rows" :title="rows.label + ' — impacted rows'" wide @close="rows = null">
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Impacted rows"><table class="r-table"><thead><tr><th scope="col">emp_code</th><th scope="col">Employee</th><th scope="col">Location</th><th scope="col">Period</th><th scope="col">Values</th><th scope="col">Rule</th></tr></thead>
        <tbody><tr v-for="(r, i) in rows.rowsShown" :key="i"><td class="r-mono">{{ r.emp_code || '—' }}</td><td>{{ r.employee_name || '—' }}</td><td>{{ r.location_name }}</td><td>{{ r.period }}</td><td class="r-xs">{{ Object.entries(r.fields).map(([k, v]) => k + ': ' + v).join('; ') }}</td><td class="r-xs">{{ r.rule_id }}</td></tr></tbody></table></div>
      <p class="r-xs r-muted">Use this report to correct payroll/attendance and regenerate registers.</p>
      <template #actions><button type="button" class="r-btn" @click="csv(rows)">Export CSV</button></template>
    </HDrawer>
  </div>
</template>
<style>.h-anom aside .r-link-btn{text-align:left}.h-anom{display:grid;grid-template-columns:260px minmax(0,1fr);gap:16px;align-items:start}@media (max-width:860px){.h-anom{grid-template-columns:1fr}}</style>

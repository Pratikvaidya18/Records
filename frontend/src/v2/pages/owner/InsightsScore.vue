<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-INS-01 Compliance score: company, location, Act and domain scores from
// stored snapshots, always with the components behind each number. Open
// critical findings are shown first: a score never hides them.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import HPill from '../../components/owner/HPill.vue';
import HBars from '../../components/owner/HBars.vue';
import HSpark from '../../components/owner/HSpark.vue';
import {api, HP, SEV, fmtTime} from '../../ownerH.js';
import {can, access} from '../../nav.js';
import {actLabel} from '../../constants.js';
import {store, locationName, refreshLocations} from '../../store.js';

const data = ref(null), error = ref(null), loading = ref(true), busy = ref(false), period = ref(''), drill = ref(null), notice = ref(''), creating = ref('');
async function load() {
  loading.value = true; error.value = null;
  try { data.value = await api('/insights/score' + (period.value ? '?period=' + period.value : '')); if (!period.value) period.value = data.value.snapshot?.period || ''; }
  catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(() => { if (!store.locations) refreshLocations().catch(() => {}); load(); });
async function compute() {
  busy.value = true; error.value = null;
  try { await api('/insights/score', {method: 'POST', body: {}}); period.value = ''; await load(); notice.value = 'Score computed from the latest data and stored.'; }
  catch (e) { error.value = e; } finally { busy.value = false; }
}
const snap = computed(() => data.value?.snapshot);
const co = computed(() => snap.value?.company);
const grade = s => s >= 90 ? 'A' : s >= 75 ? 'B' : s >= 60 ? 'C' : s >= 40 ? 'D' : 'F';
const findings = computed(() => (snap.value?.findings || []).filter(f => !drill.value || (drill.value.type === 'location' ? f.location_id === drill.value.id : drill.value.type === 'act' ? f.act === drill.value.id : f.domain === drill.value.id)));
const bySev = computed(() => ['critical', 'high', 'medium', 'low'].map(k => ({name: SEV[k].label, value: (snap.value?.findings || []).filter(f => f.severity === k).length})));
const byGroup = computed(() => { const m = {}; for (const f of snap.value?.findings || []) m[f.rule_group] = (m[f.rule_group] || 0) + 1; return Object.entries(m).map(([name, value]) => ({name, value})).sort((a, b) => b.value - a.value).slice(0, 10); });
const risk = list => (list || []).map(b => ({name: b.entity_type === 'act' ? actLabel(b.entity_id) : b.entity_name, value: 100 - b.score})).sort((a, b) => b.value - a.value).slice(0, 10);
const drillRows = computed(() => [...(snap.value?.locations || []), ...(snap.value?.acts || []), ...(snap.value?.domains || [])]);
const prev = b => data.value?.snapshot?.previous_scores?.[b.entity_type + ':' + b.entity_id];
async function task(f) {
  creating.value = f.key; error.value = null;
  try {
    const t = await api('/tasks', {method: 'POST', body: {title: `${f.rule_group}: ${f.message}`.slice(0, 190), type: 'audit_fix', severity: f.severity, location_id: f.location_id || '', period: f.period,
      link: {type: 'finding', id: f.key, label: f.check + (f.employee ? ' ' + f.employee : '')}, summary: f.remedy, checklist: [f.remedy || 'Correct the source data', 'Re-compute the score']}});
    notice.value = 'Task created: ' + t.task.title;
  } catch (e) { error.value = e; } finally { creating.value = ''; }
}
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Insights</p><h1>Compliance score</h1><p>A defensible score per month, with every deduction shown. Score is calculated only on uploaded data. Missing data reduces score through integrity rules.</p></div>
      <div class="h-row-actions"><select v-if="data?.periods?.length" v-model="period" aria-label="Period" @change="load"><option v-for="p in data.periods" :key="p" :value="p">{{ p }}</option></select>
        <button v-if="can('insights.run') && !access.locationIds.length" type="button" class="r-btn r-primary" :disabled="busy" @click="compute">{{ busy ? 'Computing…' : 'Compute score' }}</button></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <div v-else-if="!snap" class="r-card r-empty"><strong>No score yet</strong>Compute it from your latest data. Nothing is estimated: a month without a stored snapshot shows no score.</div>
    <template v-else>
      <p v-if="co && co.open_critical" class="r-alert r-err" role="alert" data-test="critical-banner"><strong>{{ co.open_critical }} critical finding(s) open.</strong> The score is capped while they are unresolved; fix them first.</p>
      <section v-if="co" class="r-card r-section h-score" aria-labelledby="sc-h">
        <div><p class="r-eyebrow">Company · {{ snap.period }}</p><h2 id="sc-h" class="h-score-num" data-test="company-score">{{ co.score }}<span>/100</span></h2><p class="r-small">Grade {{ grade(co.score) }}<template v-if="co.capped_by"> · capped ({{ co.capped_by === 'stop_run' ? 'stop-run finding unresolved' : 'critical finding open' }})</template><template v-if="data.snapshot.previous"> · {{ data.snapshot.previous.period }}: {{ data.snapshot.previous.score }}</template></p>
          <HSpark v-if="data.sparkline?.length" :points="data.sparkline" /></div>
        <div class="h-score-comp"><h3 class="r-small">How the score is made</h3>
          <table class="r-table" aria-label="Score components"><tbody>
            <tr><td>Start</td><td class="r-num">{{ data.config.start }}</td></tr>
            <tr v-for="(c, i) in co.components" :key="i"><td>{{ c.label }}<span v-if="c.count" class="r-xs r-muted"> ({{ c.count }} × {{ c.each }}{{ c.note ? ', ' + c.note : '' }})</span></td><td class="r-num">−{{ c.points }}</td></tr>
            <tr><th scope="row">Score</th><th class="r-num">{{ co.score }}</th></tr></tbody></table>
          <p class="r-xs r-muted">Plan tier {{ snap.tier }} · config v{{ snap.config_version }} · {{ snap.checks_run }} checks run, {{ snap.checks_passed }} passed · computed {{ fmtTime(snap.computed_at) }} by {{ snap.computed_by }}<template v-if="Object.values(snap.locked_by_tier || {}).some(Boolean)"> · findings in higher tiers are not counted: {{ Object.entries(snap.locked_by_tier).filter(([, n]) => n).map(([t, n]) => n + ' ' + t).join(', ') }}</template></p>
          <p v-if="snap.unchecked?.length" class="r-xs r-muted">Not checked: {{ snap.unchecked.join('; ') }}</p></div>
      </section>
      <div class="h-tiles">
        <section class="r-card" aria-labelledby="b1"><h3 id="b1" class="r-small">By severity</h3><HBars :rows="bySev" label="Findings by severity" /></section>
        <section class="r-card" aria-labelledby="b2"><h3 id="b2" class="r-small">By rule group (top 10)</h3><HBars :rows="byGroup" label="Findings by rule group" /></section>
        <section class="r-card" aria-labelledby="b3"><h3 id="b3" class="r-small">Location risk (100 − score)</h3><HBars :rows="risk(snap.locations)" label="Location risk" /></section>
        <section v-if="snap.acts" class="r-card" aria-labelledby="b4"><h3 id="b4" class="r-small">Act risk (100 − score)</h3><HBars :rows="risk(snap.acts)" label="Act risk" /></section>
      </div>
      <section class="r-card r-flush r-section" aria-labelledby="dd-h"><div class="r-card-head"><h2 id="dd-h">Drill down</h2></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Scores by location, Act and domain"><table class="r-table"><thead><tr><th scope="col">Entity type</th><th scope="col">Entity</th><th scope="col" class="r-num">Score</th><th scope="col" class="r-num">Open critical</th><th scope="col" class="r-num">Open high</th><th scope="col">Trend vs last month</th><th scope="col">Components</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
          <tbody><tr v-for="b in drillRows" :key="b.entity_type + b.entity_id"><td class="r-small">{{ b.entity_type }}</td><td>{{ b.entity_type === 'act' ? actLabel(b.entity_id) : b.entity_name }}</td><td class="r-num"><strong>{{ b.score }}</strong></td><td class="r-num"><span v-if="b.open_critical" class="r-badge r-err">{{ b.open_critical }}</span><span v-else>0</span></td><td class="r-num">{{ b.open_high }}</td>
            <td class="r-small">{{ prev(b) === undefined ? '—' : (b.score - prev(b) >= 0 ? '+' : '') + (b.score - prev(b)) }}</td>
            <td class="r-xs">{{ b.components.map(c => c.label + ' −' + c.points).join('; ') || 'no deductions' }}</td>
            <td><button type="button" class="r-btn r-sm" :aria-label="'View issues: ' + b.entity_name" @click="drill = {type: b.entity_type, id: b.entity_id, name: b.entity_name}">View issues</button></td></tr></tbody></table></div></section>
      <section class="r-card r-flush r-section" aria-labelledby="fi-h"><div class="r-card-head"><h2 id="fi-h">Findings<template v-if="drill"> — {{ drill.name }}</template></h2><button v-if="drill" type="button" class="r-link-btn r-small" @click="drill = null">Show all</button></div>
        <p v-if="!findings.length" class="r-empty">No open findings{{ drill ? ' here' : '' }}.</p>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Findings"><table class="r-table"><thead><tr><th scope="col">Severity</th><th scope="col">Finding</th><th scope="col">Location</th><th scope="col">Employee</th><th scope="col">Rule</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
          <tbody><tr v-for="f in findings.slice(0, 200)" :key="f.key"><td><HPill :map="SEV" :value="f.severity" /><span v-if="f.blocking" class="r-badge r-err">stop-run</span></td><td>{{ f.message }}<br><span class="r-xs r-muted">{{ f.remedy }}</span></td><td class="r-small">{{ locationName(f.location_id) || '—' }}</td><td class="r-small">{{ f.employee || '—' }}</td><td class="r-xs">{{ f.check }}<br>{{ f.rule }}</td>
            <td><button v-if="can('task.write')" type="button" class="r-btn r-sm" :disabled="creating === f.key" :aria-label="'Create task for ' + f.check + ' ' + (f.employee || '')" @click="task(f)">Create task</button></td></tr></tbody></table></div>
        <p v-if="findings.length > 200" class="r-xs r-muted r-card-body">Showing 200 of {{ findings.length }}.</p></section>
      <p class="r-small"><RLink :to="HP.recommendations">Recommendations</RLink> · <RLink :to="HP.trends">Trends</RLink> · <RLink :to="HP.scoreConfig">Score configuration</RLink></p>
    </template>
  </div>
</template>
<style>
.h-score{display:grid;grid-template-columns:minmax(220px,1fr) 2fr;gap:24px}
.h-score-num{font-size:52px;margin:4px 0}.h-score-num span{font-size:20px;color:var(--r-text-2)}
@media (max-width:760px){.h-score{grid-template-columns:1fr}}
</style>

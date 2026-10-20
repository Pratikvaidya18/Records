<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-CAL-05 Internal alerts (platform and Karma teams): the minimum-wage
// revision watch per state and the quarterly freshness review with progress.
// Cycles and items are closed in the parameter review (with a source); this
// screen shows the alerts, their tasks and the alert settings.
import {ref, reactive, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {dayLabel, daysText} from '../../alerts.js';

const data = ref(null), error = ref(null), notice = ref('');
const form = reactive({lead: '', escalate_after_days: 3, freshness_close_days: 15, assignees: {}, freshness_owner: ''});
const MW_STATUS = {upcoming: 'r-warn', due: 'r-warn', overdue: 'r-err', current: 'r-ok'};
async function load() {
  error.value = null;
  try {
    data.value = await api('/alerts/internal');
    const s = data.value.settings;
    Object.assign(form, {lead: (s.lead_days || []).join(', '), escalate_after_days: s.escalate_after_days, freshness_close_days: s.freshness_close_days,
      assignees: {...(s.state_assignees || {})}, freshness_owner: s.freshness_owner || ''});
  } catch (e) { error.value = e; }
}
onMounted(load);
const states = computed(() => [...new Set((data.value?.min_wage || []).map(m => m.cycle.state))].sort());
async function runNow() {
  notice.value = ''; error.value = null;
  try { const r = await api('/alerts/internal/run', {method: 'POST', body: {}}); notice.value = `Alerts run: ${r.run.counts.in_app || 0} in-app alerts sent.`; await load(); } catch (e) { error.value = e; }
}
async function save() {
  notice.value = ''; error.value = null;
  const s = data.value.settings;
  const body = {...s, lead_days: form.lead.split(/[,\s]+/).filter(Boolean).map(Number), escalate_after_days: Number(form.escalate_after_days),
    freshness_close_days: Number(form.freshness_close_days), state_assignees: Object.fromEntries(Object.entries(form.assignees).filter(([, v]) => v)), freshness_owner: form.freshness_owner};
  try { const r = await api('/alerts/internal/settings', {method: 'PUT', body}); data.value.settings = r.settings; notice.value = `Settings saved (version ${r.settings.version}).`; } catch (e) { error.value = e; }
}
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Platform</p><h1>Internal alerts</h1>
      <p>Minimum-wage revision watch and the quarterly freshness review. {{ data?.note }}</p></div>
      <div class="n-actions"><a v-if="data" :href="data.review_link" class="r-btn">Parameter review</a><button type="button" class="r-btn r-primary" @click="runNow">Run alerts now</button></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status" data-test="int-notice">{{ notice }}</p>
    <p v-if="!data && !error" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-if="data">
      <section class="r-card r-flush r-section" aria-labelledby="n-mw"><div class="r-card-head"><h2 id="n-mw">Minimum-wage revisions</h2></div>
        <p v-if="!data.min_wage.length" class="r-empty">No revision cycle is loaded.</p>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Revision cycles"><table class="r-table">
          <thead><tr><th scope="col">State</th><th scope="col">Expected</th><th scope="col">Status</th><th scope="col">Task</th></tr></thead>
          <tbody><tr v-for="m in data.min_wage" :key="m.cycle.item_id" data-test="mw-row"><td>{{ m.cycle.state }}</td><td>{{ dayLabel(m.cycle.expected) }} <span class="r-xs r-muted">({{ daysText(m.days_until) }})</span></td>
            <td><span class="r-badge" :class="MW_STATUS[m.cycle.status]">{{ m.cycle.status }}</span></td>
            <td class="r-xs">{{ data.tasks[m.cycle.item_id] ? (data.tasks[m.cycle.item_id].closed ? 'Closed' : 'Open') : '—' }}</td></tr></tbody></table></div>
        <p class="r-xs r-muted n-pad">Rates are entered under <RLink :to="data.links.rates">Legal sources and effective-dated rules</RLink> and published under <RLink :to="data.links.release">Review, publication and rollback</RLink>. When a revision is published, client organisations with a location in the state are told to re-validate.</p>
      </section>
      <section class="r-card r-section" aria-labelledby="n-q"><h2 id="n-q">Quarterly freshness review</h2>
        <p v-if="!data.quarters.length" class="r-small r-muted">No quarterly items yet.</p>
        <div v-for="q in data.quarters" :key="q.quarter" class="n-q" data-test="quarter">
          <p class="r-small"><strong>Quarter from {{ dayLabel(q.quarter) }}</strong> · close by {{ dayLabel(q.due_date) }} · {{ q.closed }} of {{ q.total }} closed</p>
          <div class="n-bar" role="progressbar" :aria-valuenow="q.closed" aria-valuemin="0" :aria-valuemax="q.total" :aria-label="'Quarter from ' + q.quarter"><span :style="{width: (q.total ? 100 * q.closed / q.total : 0) + '%'}"></span></div>
          <ul class="n-qi r-xs"><li v-for="i in q.items.slice(0, 12)" :key="i.id"><span class="r-badge" :class="i.closed ? 'r-ok' : ''">{{ i.closed ? 'Closed' : 'Open' }}</span> {{ i.state }} · {{ i.family }}</li>
            <li v-if="q.items.length > 12" class="r-muted">and {{ q.items.length - 12 }} more in the parameter review</li></ul>
        </div>
      </section>
      <form class="r-card r-section" aria-labelledby="n-is" @submit.prevent="save"><h2 id="n-is">Alert settings</h2>
        <fieldset :disabled="!can('alerts.internal.configure')" class="n-grid">
          <label>Lead times before the expected date<input v-model="form.lead" type="text" aria-label="Internal lead times"></label>
          <label>Escalate after (days overdue)<input v-model="form.escalate_after_days" type="number" min="0" max="60" aria-label="Internal escalate after"></label>
          <label>Close the quarterly review within (days)<input v-model="form.freshness_close_days" type="number" min="1" max="90" aria-label="Quarterly close days"></label>
          <label>Quarterly review owner<select v-model="form.freshness_owner" aria-label="Quarterly review owner"><option value="">First compliance author</option><option v-for="p in data.people" :key="p.id" :value="p.id">{{ p.name }} ({{ p.role }})</option></select></label>
          <label v-for="st in states" :key="st">Rate owner: {{ st }}<select v-model="form.assignees[st]" :aria-label="'Rate owner ' + st"><option value="">First compliance author</option><option v-for="p in data.people" :key="p.id" :value="p.id">{{ p.name }}</option></select></label>
        </fieldset>
        <p class="r-xs r-muted">Recipients: {{ data.settings.recipients.join(', ') }} · escalation to {{ data.settings.escalate_roles.join(', ') }}.</p>
        <button v-if="can('alerts.internal.configure')" type="submit" class="r-btn r-primary">Save settings</button>
        <p v-else class="r-xs r-muted">Only the platform administrator changes these settings.</p>
      </form>
    </template>
  </div>
</template>

<style scoped>
.n-actions { display: flex; flex-wrap: wrap; gap: 8px; }
.n-pad { padding: 0 16px 12px; }
.n-q { margin-bottom: 12px; }
.n-bar { height: 8px; background: var(--r-surface-2, #eef0f3); border-radius: 4px; overflow: hidden; }
.n-bar span { display: block; height: 100%; background: var(--r-ok, #12715b); }
.n-qi { list-style: none; padding: 0; margin: 6px 0 0; display: grid; gap: 4px; }
.n-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 12px 16px; border: 0; padding: 0; margin: 0 0 8px; min-width: 0; }
.n-grid label { display: flex; flex-direction: column; gap: 4px; font-size: 0.85rem; }
.n-grid input, .n-grid select { max-width: 100%; }
</style>

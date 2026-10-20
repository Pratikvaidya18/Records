<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// "Due and overdue" widget for the workspace home (HOME02): what is due in
// the next seven days and what is overdue, from GET /alerts/summary, with
// the possible-exposure line on overdue items.
import {ref, onMounted} from 'vue';
import RLink from '../RLink.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {AP, CAL_KIND, getSummary, dayLabel, daysText, VERIFY} from '../../alerts.js';

const data = ref(null), failed = ref(false), notices = ref([]), result = ref({});
onMounted(async () => {
  if (!can('alerts.read')) return;
  try { data.value = await getSummary(7); } catch { failed.value = true; }
  try { notices.value = (await api('/alerts/mw-notices')).items.filter(n => !n.revalidated_at).slice(0, 3); } catch { notices.value = []; }
});
// One click: re-run validation for the notice's period with the revised rates.
async function revalidate(n) {
  result.value = {...result.value, [n.id]: 'Re-validating…'};
  try { const r = await api('/alerts/mw-notices/' + encodeURIComponent(n.id) + '/revalidate', {method: 'POST', body: {}}); result.value = {...result.value, [n.id]: 'Done: ' + r.result}; }
  catch (e) { result.value = {...result.value, [n.id]: e.message}; }
}
</script>

<template>
  <section v-if="can('alerts.read')" class="r-card r-flush n-w" aria-labelledby="n-w-h" data-test="due-overdue-widget">
    <div class="r-card-head"><h2 id="n-w-h">Due and overdue</h2><RLink :to="AP.calendar" class="r-small">Calendar</RLink></div>
    <p v-if="failed" class="r-empty r-small">The compliance calendar could not be loaded.</p>
    <p v-else-if="!data" class="r-empty r-small" role="status">Loading…</p>
    <div v-else class="n-w-body">
      <div v-for="n in notices" :key="n.id" class="n-w-mw" data-test="mw-notice"><p class="r-small n-m0"><strong>Revised minimum wages for {{ n.state }}</strong> effective {{ dayLabel(n.effective_date) }}; re-validate {{ n.period }}.</p>
        <button v-if="can('validation.run') && !result[n.id]" type="button" class="r-btn r-sm" @click="revalidate(n)">Re-validate {{ n.period }}</button>
        <p v-if="result[n.id]" class="r-xs n-m0" role="status">{{ result[n.id] }}</p></div>
      <p class="n-w-counts"><span class="r-badge r-err" data-test="widget-overdue">{{ data.counts.overdue }} overdue</span> <span class="r-badge r-warn" data-test="widget-due">{{ data.counts.due }} due in {{ data.days }} days</span></p>
      <p v-if="!data.overdue.length && !data.due.length" class="r-small r-muted">Nothing due this week and nothing overdue.</p>
      <ul class="n-w-list">
        <li v-for="i in data.overdue.slice(0, 4)" :key="i.id"><RLink :to="i.link">{{ i.title }}</RLink><span class="r-xs r-muted"> · {{ CAL_KIND[i.kind] }}<template v-if="i.location_name"> · {{ i.location_name }}</template> · {{ daysText(i.days_until) }}</span>
          <p v-if="i.exposure" class="r-xs n-w-exp">{{ i.exposure }}</p></li>
        <li v-for="i in data.due.slice(0, 4)" :key="i.id"><RLink :to="i.link">{{ i.title }}</RLink><span class="r-xs r-muted"> · due {{ dayLabel(i.due_date) }}<template v-if="i.location_name"> · {{ i.location_name }}</template></span></li>
      </ul>
      <p v-if="data.overdue.length" class="r-xs r-muted">{{ VERIFY }}</p>
    </div>
  </section>
</template>

<style scoped>
.n-w-body { padding: 0 16px 12px; }
.n-w-counts { display: flex; gap: 6px; flex-wrap: wrap; margin: 0 0 8px; }
.n-w-list { list-style: none; margin: 0; padding: 0; display: grid; gap: 6px; }
.n-w-list li { overflow-wrap: anywhere; }
.n-w-mw { border-left: 3px solid var(--r-warn, #b54708); padding: 4px 8px; margin: 0 0 8px; display: grid; gap: 4px; }
.n-m0 { margin: 0; }
.n-w-exp { margin: 2px 0 0; color: var(--r-err, #b42318); }
</style>

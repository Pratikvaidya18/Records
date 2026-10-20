<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-CAL-01 Compliance calendar: one month or twelve months of returns,
// register cycles, notice reviews, licence renewals, payroll uploads,
// missing-information requests and tasks, with the caller's calendar feed.
// Overdue items show "possible exposure" from the penalty reference.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {AP, CAL_STATUS, CAL_KIND, getCalendar, monthLabel, dayLabel, addMonth, daysText, VERIFY} from '../../alerts.js';

const view = ref('month'), from = ref(''), data = ref(null), error = ref(null), loading = ref(false), notice = ref('');
const loc = ref(''), kind = ref(''), status = ref('');
const feed = ref(null), feedUrl = ref('');
const PRIORITY = {high: 'r-err', medium: 'r-warn', low: ''};

async function load() {
  loading.value = true; error.value = null;
  try {
    data.value = await getCalendar({from: from.value, view: view.value, kind: kind.value, location_id: loc.value});
    if (!from.value) from.value = data.value.from;
  } catch (e) { error.value = e; } finally { loading.value = false; }
}
async function loadFeed() { try { feed.value = await api('/alerts/feed'); } catch { feed.value = null; } }
onMounted(() => { load(); loadFeed(); });
function shift(n) { from.value = addMonth(from.value, view.value === 'year' ? 12 * n : n); load(); }
function setView(v) { view.value = v; load(); }

const items = computed(() => (data.value?.items || []).filter(i => !status.value || i.status === status.value));
const locations = computed(() => { const m = new Map(); for (const i of data.value?.items || []) if (i.location_id) m.set(i.location_id, i.location_name || i.location_id); return [...m]; });
const byDay = computed(() => { const m = new Map(); for (const i of items.value) { if (!m.has(i.due_date)) m.set(i.due_date, []); m.get(i.due_date).push(i); } return [...m]; });
const byMonth = computed(() => { const m = new Map(); for (const i of items.value) { const k = i.due_date.slice(0, 7); const r = m.get(k) || {month: k, total: 0, overdue: 0, done: 0, kinds: {}}; r.total++; if (i.status === 'overdue') r.overdue++; if (i.status === 'done') r.done++; r.kinds[i.kind] = (r.kinds[i.kind] || 0) + 1; m.set(k, r); } return [...m.values()]; });
const title = computed(() => !data.value ? '' : view.value === 'year' ? `${monthLabel(data.value.from)} – ${monthLabel(data.value.to)}` : monthLabel(data.value.from));

async function runNow() {
  notice.value = ''; error.value = null;
  try {
    const r = await api('/reminders/run', {method: 'POST', body: {}});
    const c = r.run.counts || {};
    notice.value = `Reminders run: ${c.in_app || 0} in-app, ${c.email || 0} email and ${c.whatsapp || 0} WhatsApp messages in the outbox (not sent)${r.run.deferred_quiet_hours ? `, ${r.run.deferred_quiet_hours} held for quiet hours` : ''}.`;
  } catch (e) { error.value = e; }
}
async function createFeed() {
  error.value = null;
  try { const r = await api('/alerts/feed', {method: 'POST', body: {}}); feedUrl.value = r.url; await loadFeed(); } catch (e) { error.value = e; }
}
async function revokeFeed() {
  error.value = null;
  try { await api('/alerts/feed', {method: 'DELETE'}); feedUrl.value = ''; await loadFeed(); notice.value = 'Calendar feed revoked: the old link no longer works.'; } catch (e) { error.value = e; }
}
</script>

<template>
  <div class="n-cal">
    <div class="r-page-head">
      <div><p class="r-eyebrow">Work</p><h1>Compliance calendar</h1>
        <p>Returns and remittances, register cycles, notice reviews, licence renewals and data uploads in one place. Register, upload and notice dates are practice defaults you can change in <RLink :to="AP.settings">Reminder settings</RLink>.</p></div>
      <div class="n-actions">
        <RLink :to="AP.penalties" class="r-btn">Penalty reference</RLink>
        <button v-if="can('alerts.run')" type="button" class="r-btn r-primary" @click="runNow">Run reminders now</button>
      </div>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status" data-test="cal-notice">{{ notice }}</p>

    <section class="r-card r-section n-bar" aria-label="Calendar view">
      <div class="n-seg" role="group" aria-label="View">
        <button type="button" class="r-btn r-sm" :class="{'r-primary': view === 'month'}" :aria-pressed="view === 'month'" @click="setView('month')">Month</button>
        <button type="button" class="r-btn r-sm" :class="{'r-primary': view === 'year'}" :aria-pressed="view === 'year'" @click="setView('year')">Year</button>
      </div>
      <div class="n-nav">
        <button type="button" class="r-btn r-sm" :disabled="!from" aria-label="Previous" @click="shift(-1)">‹</button>
        <strong data-test="cal-title">{{ title }}</strong>
        <button type="button" class="r-btn r-sm" :disabled="!from" aria-label="Next" @click="shift(1)">›</button>
      </div>
      <div class="n-filters">
        <label>Location <select v-model="loc" aria-label="Location" @change="load"><option value="">All locations</option><option v-for="[id, name] in locations" :key="id" :value="id">{{ name }}</option></select></label>
        <label>Type <select v-model="kind" aria-label="Type" @change="load"><option value="">All types</option><option v-for="(l, k) in CAL_KIND" :key="k" :value="k">{{ l }}</option></select></label>
        <label>Status <select v-model="status" aria-label="Status"><option value="">Any status</option><option v-for="(s, k) in CAL_STATUS" :key="k" :value="k">{{ s.label }}</option></select></label>
      </div>
    </section>

    <p v-if="loading && !data" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-if="data">
      <p class="n-counts r-small" data-test="cal-counts">
        <span class="r-badge r-err">{{ data.counts.overdue || 0 }} overdue</span>
        <span class="r-badge r-warn">{{ data.counts.due_today || 0 }} due today</span>
        <span class="r-badge">{{ data.counts.upcoming || 0 }} upcoming</span>
        <span class="r-badge r-ok">{{ data.counts.done || 0 }} done</span>
      </p>
      <p v-for="n in data.notes" :key="n" class="r-alert r-warn r-small">{{ n }}</p>
      <p v-if="!items.length" class="r-empty r-card">Nothing in this period for the chosen filters.</p>

      <section v-else-if="view === 'month'" class="r-card r-flush r-section" aria-label="Items by due date">
        <div v-for="[day, list] in byDay" :key="day" class="n-day">
          <h2 class="n-day-h">{{ dayLabel(day) }}</h2>
          <ul class="n-list">
            <li v-for="i in list" :key="i.id" class="n-item" :data-test="'cal-item-' + i.kind">
              <div class="n-item-top">
                <span class="r-badge" :class="CAL_STATUS[i.status]?.cls">{{ CAL_STATUS[i.status]?.label }}</span>
                <RLink :to="i.link" class="n-title">{{ i.title }}</RLink>
                <span v-if="i.priority && !i.done" class="r-badge" :class="PRIORITY[i.priority.band]" :title="'urgency ' + i.priority.components.urgency + ', exposure ' + i.priority.components.exposure + ', readiness ' + i.priority.components.readiness + ', mode ' + i.priority.components.mode" data-test="cal-priority">Priority {{ i.priority.band }} · {{ i.priority.score }} · {{ i.priority.readiness === 'data_pending' ? 'data pending' : i.priority.readiness === 'data_ready' ? 'data ready' : 'data unknown' }} · {{ i.priority.mode }}</span>
              </div>
              <p class="r-xs r-muted n-meta">{{ CAL_KIND[i.kind] }}<template v-if="i.location_name"> · {{ i.location_name }}</template><template v-if="!i.done"> · {{ daysText(i.days_until) }}</template><template v-if="i.state"> · {{ i.state.replace(/_/g, ' ') }}</template></p>
              <p v-if="i.exposure" class="n-exposure r-xs" data-test="cal-exposure">{{ i.exposure }}</p>
              <p v-if="i.note" class="r-xs r-muted n-meta">{{ i.note }}</p>
            </li>
          </ul>
        </div>
      </section>

      <section v-else class="r-card r-flush r-section" aria-label="Year at a glance">
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Months">
          <table class="r-table"><thead><tr><th scope="col">Month</th><th scope="col">Items</th><th scope="col">Overdue</th><th scope="col">Done</th><th scope="col">By type</th></tr></thead>
            <tbody><tr v-for="m in byMonth" :key="m.month"><td><button type="button" class="r-link-btn" @click="from = m.month; setView('month')">{{ monthLabel(m.month) }}</button></td><td>{{ m.total }}</td><td><span v-if="m.overdue" class="r-badge r-err">{{ m.overdue }}</span><span v-else>0</span></td><td>{{ m.done }}</td>
              <td class="r-xs">{{ Object.entries(m.kinds).map(([k, n]) => CAL_KIND[k] + ' ' + n).join(' · ') }}</td></tr></tbody></table>
        </div>
      </section>
      <p class="r-xs r-muted">{{ data.disclaimer }} {{ VERIFY }}</p>
    </template>

    <section class="r-card r-section" aria-labelledby="n-feed">
      <h2 id="n-feed">Calendar feed (.ics)</h2>
      <p class="r-small">Subscribe from Google Calendar, Outlook or Apple Calendar. The link is read-only and personal; revoke it at any time. Titles of requests and tasks are replaced by neutral labels in the feed.</p>
      <p v-if="feed?.active" class="r-small" data-test="feed-status">Active link ending …{{ feed.hint }}<template v-if="feed.last_used"> · last read {{ dayLabel(String(feed.last_used).slice(0, 10)) }}</template></p>
      <p v-else class="r-small r-muted" data-test="feed-status">No feed link yet.</p>
      <p v-if="feedUrl" class="n-url"><label>Your feed link (shown once) <input type="text" readonly :value="feedUrl" aria-label="Feed link" @focus="$event.target.select()"></label></p>
      <div class="n-actions">
        <button v-if="can('alerts.subscribe')" type="button" class="r-btn" @click="createFeed">{{ feed?.active ? 'Replace link' : 'Create feed link' }}</button>
        <button v-if="feed?.active && can('alerts.subscribe')" type="button" class="r-btn" @click="revokeFeed">Revoke link</button>
      </div>
    </section>
  </div>
</template>

<style scoped>
.n-actions { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
.n-bar { display: flex; flex-wrap: wrap; gap: 12px 20px; align-items: center; justify-content: space-between; }
.n-seg, .n-nav { display: flex; gap: 6px; align-items: center; }
.n-nav strong { min-width: 10ch; text-align: center; }
.n-filters { display: flex; flex-wrap: wrap; gap: 10px; }
.n-filters label { display: flex; flex-direction: column; font-size: 0.8rem; gap: 2px; }
.n-filters select { min-width: 9rem; max-width: 100%; }
.n-counts { display: flex; flex-wrap: wrap; gap: 6px; margin: 0 0 12px; }
.n-day { border-top: 1px solid var(--r-border, #e5e7eb); padding: 10px 16px; }
.n-day:first-child { border-top: 0; }
.n-day-h { font-size: 0.9rem; margin: 0 0 6px; }
.n-list { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
.n-item-top { display: flex; gap: 8px; align-items: baseline; flex-wrap: wrap; }
.n-title { font-weight: 600; overflow-wrap: anywhere; }
.n-meta { margin: 2px 0 0; overflow-wrap: anywhere; }
.n-exposure { margin: 4px 0 0; padding: 4px 8px; border-left: 3px solid var(--r-err, #b42318); background: var(--r-err-bg, #fef3f2); overflow-wrap: anywhere; }
.n-url input { width: 100%; font-family: monospace; font-size: 0.8rem; }
</style>

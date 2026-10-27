<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// The prioritised returns queue (GET /returns/queue): overdue first, then by
// due date, with penalty exposure, data readiness and online/offline mode.
// Chasers go out as in-app reminders; a selection becomes one returns pack
// (POST /returns/packs). Records does not file returns.
import {computed, onMounted, reactive, ref} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import RLink from '../components/RLink.vue';
import {api, downloadFile} from '../api.js';
import {can} from '../nav.js';
import {store, refreshLocations} from '../store.js';
import {SVC, day, rdReadiness, rdSortKey, rdFormStatus} from '../managed.js';

const data = ref(null);
const loading = ref(true);
const error = ref(null);
const notice = ref('');
const f = reactive({location_id: '', act: '', authority: '', mode: '', status: 'open', readiness: ''});
const chosen = ref(new Set());
const pack = ref(null);
const building = ref(false);

async function load() {
  loading.value = true; error.value = null;
  try {
    const qs = new URLSearchParams(Object.entries({...f, limit: 200}).filter(([, v]) => v)).toString();
    data.value = await api('/returns/queue?' + qs);
    if (!store.locations) await refreshLocations().catch(() => {});
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
onMounted(load);

const items = computed(() => data.value?.items || []);
const allChosen = computed(() => items.value.length > 0 && items.value.every(x => chosen.value.has(x.id)));
function toggle(id) { const s = new Set(chosen.value); s.has(id) ? s.delete(id) : s.add(id); chosen.value = s; }
function toggleAll() { chosen.value = allChosen.value ? new Set() : new Set(items.value.map(x => x.id)); }
function dueText(x) {
  if (x.filed) return 'filed';
  if (x.days_to_due < 0) return `${-x.days_to_due} days overdue`;
  return x.days_to_due === 0 ? 'due today' : `in ${x.days_to_due} days`;
}
async function chase(x) {
  error.value = null; notice.value = '';
  try { const r = await api(`/returns/queue/${encodeURIComponent(x.id)}/chase`, {method: 'POST', body: {}}); notice.value = `Reminder sent to ${r.sent_to} in Records.`; await load(); }
  catch (e) { error.value = e; }
}
async function buildPack() {
  building.value = true; error.value = null; pack.value = null;
  try {
    const r = await api(`/returns/packs?from=${data.value.from}&to=${data.value.to}`, {method: 'POST', body: {return_ids: [...chosen.value]}});
    pack.value = r;
  } catch (e) { error.value = e; }
  finally { building.value = false; }
}
async function download() {
  try { await downloadFile(pack.value.download_url.replace(/^\/api\/v2/, ''), `returns-pack-${pack.value.pack.id}.zip`); } catch (e) { error.value = e; }
}
const sorted = computed(() => [...items.value].sort((a, b) => rdSortKey(a) - rdSortKey(b)));
</script>

<template>
  <div>
    <p class="r-small"><RLink to="/records/workspace/returns">← Returns overview</RLink> · <RLink :to="SVC.newWorkbench()">Return workbench</RLink> · <RLink :to="SVC.summary">Returns summary</RLink></p>
    <div class="r-page-head" data-tour="returns-desk"><div><p class="r-eyebrow">Returns</p><h1>Returns queue</h1>
      <p>Your returns by urgency: overdue first, then by due date. Penalty exposure is reference only — verify with your adviser. Records does not file returns.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>

    <div v-if="data" class="r-row r-section-sm" aria-label="Queue counts">
      <span class="r-badge r-err">{{ data.counts.overdue }} overdue</span><span class="r-badge r-warn">{{ data.counts.due_30 }} due in 30 days</span>
      <span class="r-badge r-outline">{{ data.counts.online }} online · {{ data.counts.offline }} offline</span><span class="r-badge r-outline">{{ data.counts.no_data }} without data</span>
    </div>
    <form class="r-card r-row" aria-label="Filter the queue" @submit.prevent="load">
      <label class="r-field"><span>Location</span><select v-model="f.location_id"><option value="">All</option><option v-for="l in store.locations || []" :key="l.id" :value="l.id">{{ l.name }}</option></select></label>
      <label class="r-field"><span>Act</span><select v-model="f.act"><option value="">All</option><option v-for="a in data?.acts || []" :key="a" :value="a">{{ a }}</option></select></label>
      <label class="r-field"><span>Authority</span><select v-model="f.authority"><option value="">All</option><option v-for="a in data?.authorities || []" :key="a" :value="a">{{ a.slice(0, 60) }}</option></select></label>
      <label class="r-field"><span>Mode</span><select v-model="f.mode"><option value="">All</option><option value="online">Online</option><option value="offline">Offline</option><option value="hybrid">Hybrid</option></select></label>
      <label class="r-field"><span>Status</span><select v-model="f.status"><option value="">All</option><option value="open">Open</option><option value="overdue">Overdue</option><option value="filed">Filed</option></select></label>
      <button type="submit" class="r-btn r-primary">Apply</button>
    </form>

    <section class="r-card r-flush r-section" aria-label="Returns queue">
      <div class="r-card-head"><h2>{{ data?.matched ?? 0 }} returns</h2>
        <button type="button" class="r-btn r-primary" :disabled="!chosen.size || building" data-testid="build-pack" @click="buildPack">{{ building ? 'Building…' : `Build returns pack (${chosen.size})` }}</button></div>
      <p v-if="loading && !data" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <div v-else-if="data && !items.length" class="r-empty"><strong>No returns match</strong>Change the filters or the period.</div>
      <div v-else-if="data" class="r-table-wrap" tabindex="0" role="region" aria-label="Queue table"><table class="r-table">
        <thead><tr><th><input type="checkbox" :checked="allChosen" aria-label="Select all" @change="toggleAll" /></th><th>Return</th><th>Due</th><th>Status</th><th>Penalty exposure</th><th>Readiness</th><th>Mode</th><th></th></tr></thead>
        <tbody><tr v-for="x in sorted" :key="x.id" :data-testid="'queue-' + x.id">
          <td><input type="checkbox" :checked="chosen.has(x.id)" :aria-label="'Select ' + x.obligation" @change="toggle(x.id)" /></td>
          <td><RLink :to="SVC.workbench(x.id)">{{ x.obligation }}</RLink><div class="r-xs r-muted">{{ x.location_name }} · {{ x.period }} · {{ x.authority || '—' }}</div><span class="r-badge" :class="rdFormStatus(x.form_status).cls" data-testid="form-status">{{ rdFormStatus(x.form_status).label }}</span></td>
          <td class="r-small">{{ day(x.due_date) }}<div class="r-xs" :class="x.days_to_due < 0 && !x.filed ? 'r-err-text' : 'r-muted'">{{ dueText(x) }}</div></td>
          <td class="r-small">{{ x.status }}</td>
          <td class="r-xs">{{ x.penalty || '—' }}</td>
          <td class="r-small"><span class="r-badge" :class="rdReadiness(x.readiness).cls" :title="x.readiness_detail">{{ rdReadiness(x.readiness).label }}</span></td>
          <td class="r-small">{{ x.mode }}<div v-if="x.portal" class="r-xs"><a v-if="x.portal.url" :href="x.portal.url" target="_blank" rel="noopener">{{ x.portal.name }}</a><span v-else>{{ x.portal.name }}</span></div></td>
          <td><button v-if="!x.filed && can('return.write')" type="button" class="r-btn r-sm" @click="chase(x)">Remind</button><div v-if="x.last_chase" class="r-xs r-muted">reminded {{ day(x.last_chase) }}</div></td>
        </tr></tbody></table></div>
    </section>

    <section v-if="pack" class="r-card r-section" aria-label="Returns pack" data-testid="pack-result">
      <h2>Returns pack ready</h2>
      <p class="r-small">{{ pack.pack.entries.length }} returns · {{ pack.pack.files.length }} files{{ pack.pack.printed_pdf ? '' : ' · printable documents as HTML (PDF printing is not configured on this server)' }}. {{ pack.note }}</p>
      <ul class="r-small"><li v-for="e in pack.pack.entries" :key="e.return_id"><strong>{{ e.name }}</strong> — {{ e.location }}, {{ e.mode }}, due {{ e.due_date }}<span v-if="e.letter?.verify?.length" class="r-badge r-warn">{{ e.letter.verify.length }} to verify</span>
        <span v-for="n in e.notes" :key="n" class="r-xs r-muted"> · {{ n }}</span></li></ul>
      <button type="button" class="r-btn r-primary" @click="download">Download ZIP</button>
    </section>
  </div>
</template>

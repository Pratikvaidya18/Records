<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Owner sitemap CL-RET-03 returns evidence vault (GET /returns/evidence) and
// CL-RET-04 returns summary dashboard (GET /returns/summary).
import {computed, onMounted, reactive, ref, watch} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import RLink from '../components/RLink.vue';
import {api, downloadFile} from '../api.js';
import {actLabel} from '../constants.js';
import {SVC, when, day} from '../managed.js';

const props = defineProps({mode: {type: String, default: 'vault'}});
const data = ref(null);
const loading = ref(true);
const error = ref(null);
const f = reactive({q: '', kind: '', from: '', to: ''});

async function load() {
  loading.value = true; error.value = null;
  try {
    if (props.mode === 'vault') {
      const qs = new URLSearchParams(Object.entries({q: f.q, kind: f.kind}).filter(([, v]) => v)).toString();
      data.value = await api('/returns/evidence' + (qs ? '?' + qs : ''));
    } else {
      const qs = new URLSearchParams(Object.entries({from: f.from, to: f.to}).filter(([, v]) => v)).toString();
      data.value = await api('/returns/summary' + (qs ? '?' + qs : ''));
      f.from = data.value.from; f.to = data.value.to;
    }
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
onMounted(load);
watch(() => props.mode, () => { data.value = null; load(); });
const order = ['Overdue', 'Evidence pending', 'Not started', 'In progress', 'Ready to file', 'Filed', 'Evidence verified'];
const cls = {Overdue: 'r-err', 'Evidence pending': 'r-warn', Filed: 'r-ok', 'Evidence verified': 'r-ok'};
const counts = computed(() => order.map(k => [k, data.value?.counts?.[k] ?? 0]));
async function dl(x) { try { await downloadFile(x.download_url.replace(/^\/api\/v2/, ''), x.name); } catch (e) { error.value = e; } }
</script>

<template>
  <div>
    <p class="r-small"><RLink to="/records/workspace/returns">← Returns overview</RLink> · <RLink to="/records/workspace/returns/new">Return workbench</RLink> · <RLink :to="mode === 'vault' ? SVC.summary : SVC.vault">{{ mode === 'vault' ? 'Returns summary' : 'Evidence vault' }}</RLink></p>
    <div class="r-page-head"><div><p class="r-eyebrow">Returns</p>
      <h1>{{ mode === 'vault' ? 'Returns evidence vault' : 'Returns summary' }}</h1>
      <p>{{ mode === 'vault' ? 'Acknowledgements, challans and confirmations uploaded against your returns, searchable by return, location, period or reference.' : 'Overdue, filed and evidence-pending returns for the period, by location and Act. Records does not file returns; statuses are what you recorded.' }}</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <button v-if="error && !data" type="button" class="r-btn" @click="load">Try again</button>

    <template v-if="mode === 'vault'">
      <form class="r-card r-row" aria-label="Search evidence" @submit.prevent="load">
        <label class="r-field"><span>Search</span><input v-model="f.q" type="search" placeholder="Return, location, period, reference or file" /></label>
        <label class="r-field"><span>Type</span><select v-model="f.kind"><option value="">Any</option><option v-for="(l, k) in data?.kinds || {}" :key="k" :value="k">{{ l }}</option></select></label>
        <button type="submit" class="r-btn r-primary">Search</button>
      </form>
      <p v-if="data?.filed_without_acknowledgement" class="r-alert r-warn r-section-sm" role="status">{{ data.filed_without_acknowledgement }} returns are marked filed without an acknowledgement.</p>
      <section class="r-card r-flush r-section" aria-label="Evidence files">
        <p v-if="loading && !data" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
        <div v-else-if="data && !data.items.length" class="r-empty"><strong>No evidence {{ f.q || f.kind ? 'matches' : 'yet' }}</strong>Upload acknowledgements in each return’s workspace (Returns overview → Open workspace).</div>
        <div v-else-if="data" class="r-table-wrap" tabindex="0" role="region" aria-label="Evidence table"><table class="r-table">
          <thead><tr><th>File</th><th>Return</th><th>Reference</th><th>Uploaded</th><th></th></tr></thead>
          <tbody><tr v-for="x in data.items" :key="x.id"><td><strong>{{ x.name }}</strong><br><span class="r-xs r-muted">{{ x.kind_label }}</span></td>
            <td class="r-small"><RLink :to="SVC.workbench(x.return_id)">{{ x.obligation }}</RLink><br>{{ x.location_name }} · {{ x.period }}</td>
            <td class="r-small r-mono">{{ x.reference || '—' }}<br><span class="r-xs">{{ x.filing_date ? 'filed ' + day(x.filing_date) : x.state }}</span></td>
            <td class="r-small">{{ x.uploaded_by }}<br><span class="r-xs r-muted">{{ when(x.uploaded_at) }}</span></td>
            <td><button type="button" class="r-btn r-sm" @click="dl(x)">Download</button></td></tr></tbody></table></div>
      </section>
    </template>

    <template v-else>
      <form class="r-card r-row" aria-label="Summary period" @submit.prevent="load">
        <label class="r-field"><span>From</span><input v-model="f.from" type="month" /></label>
        <label class="r-field"><span>To</span><input v-model="f.to" type="month" /></label>
        <button type="submit" class="r-btn r-primary">Show</button>
      </form>
      <p v-if="loading && !data" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <template v-if="data">
        <div class="r-svc-stats" aria-label="Status counts">
          <div v-for="[k, n] in counts" :key="k" class="r-card r-stat"><strong :class="{'r-err-text': k === 'Overdue' && n}">{{ n }}</strong><span><span class="r-badge" :class="cls[k]">{{ k }}</span></span></div>
        </div>
        <div v-if="!data.total" class="r-card r-empty"><strong>No returns configured for this period.</strong>Check your locations and the period.</div>
        <div class="r-grid-2 r-section">
          <section v-for="[title, list] in [['By location', data.by_location], ['By Act', data.by_act]]" :key="title" class="r-card r-flush" :aria-label="title">
            <div class="r-card-head"><h2>{{ title }}</h2></div>
            <div class="r-table-wrap"><table class="r-table"><thead><tr><th></th><th class="r-num">Returns</th><th class="r-num">Overdue</th><th class="r-num">Filed</th><th class="r-num">Evidence pending</th></tr></thead>
              <tbody><tr v-for="r in list" :key="r.key"><td class="r-small">{{ title === 'By Act' ? actLabel(r.key) : r.key }}</td><td class="r-num">{{ r.total }}</td><td class="r-num">{{ r.overdue }}</td><td class="r-num">{{ r.filed }}</td><td class="r-num">{{ r.evidence_pending }}</td></tr></tbody></table></div>
          </section>
        </div>
        <section v-if="data.overdue.length" class="r-card r-section" aria-labelledby="h-od"><h2 id="h-od">Overdue</h2>
          <ul class="r-small"><li v-for="o in data.overdue" :key="o.id"><RLink :to="SVC.workbench(o.id)">{{ o.obligation }}</RLink> — {{ o.location_name }}, period {{ o.period }}, due {{ day(o.due_date) }}</li></ul></section>
        <p class="r-xs r-muted r-section">{{ data.note }}</p>
      </template>
    </template>
  </div>
</template>

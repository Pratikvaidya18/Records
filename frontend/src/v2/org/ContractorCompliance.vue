<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CTR04 Contractor compliance (workstream Y): every contract at the
// principal employer's sites for one month with its RAG status, missing
// items, expiring licences, six-month trend and the advisory payment
// recommendation, with the PDF and XLSX report. The server computes all of
// it from the configured checklist (settings registry); this page only shows it.
import {ref, watch, onMounted} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import RLink from '../components/RLink.vue';
import {api, downloadFile} from '../api.js';
import {route, setQuery} from '../router.js';
import {periodLabel} from '../constants.js';
import {RAG_LABEL, ACTION_LABEL, lastMonths} from './ccShared.js';

const data = ref(null), error = ref(null), loading = ref(true), busy = ref('');
const period = ref(route.query?.period || '');
const months = lastMonths();
async function load() {
  loading.value = true; error.value = null;
  try {
    data.value = await api('/cc/dashboard' + (period.value ? '?period=' + encodeURIComponent(period.value) : ''));
    if (!period.value) period.value = data.value.period;
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
watch(period, (v, old) => { if (old && v !== old) { setQuery({period: v}); load(); } });
onMounted(load);
async function report(kind) {
  busy.value = kind; error.value = null;
  try { await downloadFile(`/cc/report.${kind}?period=${encodeURIComponent(period.value)}`, `contractor-compliance-${period.value}.${kind}`); }
  catch (e) { error.value = e; }
  finally { busy.value = ''; }
}
const detail = c => `/records/workspace/contractor-compliance/${encodeURIComponent(c.contract_id)}?period=${encodeURIComponent(period.value)}`;
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Contractor sites</p><h1>Contractor compliance</h1>
      <p>Each contract at the principal employer's sites for the month: documents received and valid, licence and worker limit, PF and ESI challans against the wage records, minimum wages and wages paid on time.</p></div>
      <div class="r-row">
        <select v-model="period" aria-label="Month"><option v-for="m in months" :key="m" :value="m">{{ periodLabel(m) }}</option></select>
        <button type="button" class="r-btn r-sm" :disabled="!!busy || !data" data-test="cc-pdf" @click="report('pdf')">{{ busy === 'pdf' ? 'Preparing…' : 'Report (PDF)' }}</button>
        <button type="button" class="r-btn r-sm" :disabled="!!busy || !data" data-test="cc-xlsx" @click="report('xlsx')">{{ busy === 'xlsx' ? 'Preparing…' : 'Report (XLSX)' }}</button>
      </div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-else-if="data">
      <p class="r-small" data-test="cc-counts"><span class="cc-rag cc-red">{{ data.counts.red }} red</span> <span class="cc-rag cc-amber">{{ data.counts.amber }} amber</span> <span class="cc-rag cc-green">{{ data.counts.green }} green</span></p>
      <section v-if="data.expiring.length" class="r-card r-section" aria-labelledby="cc-exp" data-test="cc-expiring">
        <div class="r-card-head"><h2 id="cc-exp">Licences expired or expiring</h2></div>
        <ul class="cc-issues r-card-body"><li v-for="x in data.expiring" :key="x.contract_id">{{ x.location_name }} · {{ x.work_order }}: {{ x.message }}</li></ul>
      </section>
      <section class="r-card r-flush r-section" aria-labelledby="cc-sites">
        <div class="r-card-head"><h2 id="cc-sites">By site</h2></div>
        <div v-if="!data.sites.length" class="r-empty">No contracts at your sites in {{ periodLabel(data.period) }}.</div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Sites"><table class="r-table" data-test="cc-sites">
          <thead><tr><th scope="col">Site</th><th scope="col">Status</th><th scope="col" class="o-num">Contracts</th><th scope="col" class="o-num">Missing items</th><th scope="col">Trend ({{ data.trend_periods[0] }} to {{ data.period }})</th></tr></thead>
          <tbody><tr v-for="s in data.sites" :key="s.location_id"><td>{{ s.location_name }}</td><td><span :class="'cc-rag cc-' + s.rag">{{ RAG_LABEL[s.rag] }}</span></td>
            <td class="o-num">{{ s.contracts }}</td><td class="o-num">{{ s.missing }}</td>
            <td><span v-for="(t, i) in s.trend" :key="i" :class="'cc-dot cc-' + (t || 'none')" :title="data.trend_periods[i] + ': ' + RAG_LABEL[t || '']"></span></td></tr></tbody>
        </table></div>
      </section>
      <section class="r-card r-flush r-section" aria-labelledby="cc-contracts">
        <div class="r-card-head"><h2 id="cc-contracts">By contract</h2></div>
        <div v-if="!data.contracts.length" class="r-empty">Nothing to show.</div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Contracts"><table class="r-table" data-test="cc-contracts">
          <thead><tr><th scope="col">Site and work order</th><th scope="col">Status</th><th scope="col">Licence</th><th scope="col" class="o-num">Deployed / limit</th><th scope="col">Reasons</th><th scope="col">Payment (advisory)</th></tr></thead>
          <tbody><tr v-for="c in data.contracts" :key="c.contract_id" :data-test="'cc-row-' + c.contract_id">
            <td><RLink :to="detail(c)"><strong>{{ c.location_name }}</strong></RLink><span class="o-sub r-mono">{{ c.work_order }}</span></td>
            <td><span :class="'cc-rag cc-' + c.rag">{{ RAG_LABEL[c.rag] }}</span><span v-if="c.missing" class="o-sub">{{ c.missing }} missing</span></td>
            <td class="r-small">{{ c.licence_no || '—' }}<span v-if="c.licence_valid_to" class="o-sub">valid to {{ c.licence_valid_to }}</span></td>
            <td class="o-num">{{ c.deployed }} / {{ c.headcount_cap }}</td>
            <td class="r-small"><ul v-if="c.issues.length" class="cc-issues"><li v-for="(i, n) in c.issues" :key="n">{{ i.message }} <span class="r-muted">({{ i.severity }})</span></li></ul><span v-else>No issues found.</span></td>
            <td class="r-small" data-test="cc-rec">{{ ACTION_LABEL[data.recommendations[c.contract_id]] }}</td>
          </tr></tbody>
        </table></div>
      </section>
      <p class="r-xs r-muted" data-test="cc-note">{{ data.note }} The payment column is advice only; Records never holds or releases a payment.</p>
    </template>
  </div>
</template>

<style scoped>
.cc-rag{display:inline-block;padding:0 6px;border-radius:3px;font-weight:700;border:1px solid;margin-right:4px}
.cc-red{color:#B42318}.cc-amber{color:#8A5A00}.cc-green{color:#067647}
.cc-dot{display:inline-block;width:10px;height:10px;border-radius:50%;margin-right:3px;border:1px solid #9AA6B2}
.cc-dot.cc-red{background:#B42318}.cc-dot.cc-amber{background:#B54708}.cc-dot.cc-green{background:#067647}
.cc-issues{margin:0;padding-left:16px}
</style>

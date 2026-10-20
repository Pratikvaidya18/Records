<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CTR07 Contractors across tenants (workstream Y): a principal employer's
// own company account sees the contracts each contractor has chosen to
// share from its Records tenant. Linking needs a one-time code the
// contractor redeems (its consent); either side can revoke.
import {ref, watch, onMounted} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api, downloadFile} from '../api.js';
import {can} from '../nav.js';
import {periodLabel, dateLabel} from '../constants.js';
import {RAG_LABEL, ACTION_LABEL, lastMonths} from './ccShared.js';

const data = ref(null), links = ref([]), error = ref(null), loading = ref(true), code = ref(null), busy = ref(false);
const months = lastMonths();
const period = ref(months[1]);
async function load() {
  loading.value = true; error.value = null;
  try {
    const [d, l] = await Promise.all([api('/cc/pe/dashboard?period=' + encodeURIComponent(period.value)), api('/cc/pe/links')]);
    data.value = d; links.value = l.items || [];
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
watch(period, load);
onMounted(load);
async function issue() {
  busy.value = true; error.value = null;
  try { code.value = await api('/cc/pe/link-codes', {method: 'POST'}); } catch (e) { error.value = e; } finally { busy.value = false; }
}
async function revoke(l) {
  busy.value = true; error.value = null;
  try { await api('/cc/pe/links/' + encodeURIComponent(l.id), {method: 'DELETE'}); await load(); } catch (e) { error.value = e; } finally { busy.value = false; }
}
async function report() {
  try { await downloadFile('/cc/pe/report.xlsx?period=' + encodeURIComponent(period.value), `contractor-compliance-${period.value}.xlsx`); } catch (e) { error.value = e; }
}
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Principal employer</p><h1>Contractors across tenants</h1>
      <p>Compliance of the contracts your contractors have shared with you from their own Records accounts. Each contractor decides what to share and can stop sharing at any time.</p></div>
      <div class="r-row"><select v-model="period" aria-label="Month"><option v-for="m in months" :key="m" :value="m">{{ periodLabel(m) }}</option></select>
        <button type="button" class="r-btn r-sm" data-test="pe-xlsx" @click="report">Report (XLSX)</button></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-else-if="data">
      <section class="r-card r-flush" aria-labelledby="pe-con">
        <div class="r-card-head"><h2 id="pe-con">Contractors</h2></div>
        <div v-if="!data.contractors.length" class="r-empty">No contractor has shared contracts with you for {{ periodLabel(period) }}.</div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Contractors"><table class="r-table" data-test="pe-contractors">
          <thead><tr><th scope="col">Contractor</th><th scope="col">Status</th><th scope="col" class="o-num">Contracts</th><th scope="col" class="o-num">Missing items</th><th scope="col" class="o-num">Licences expiring</th><th scope="col">Trend</th></tr></thead>
          <tbody><tr v-for="c in data.contractors" :key="c.link_id"><td>{{ c.name }}</td><td><span :class="'cc-rag cc-' + c.rag">{{ RAG_LABEL[c.rag] }}</span></td><td class="o-num">{{ c.contracts }}</td><td class="o-num">{{ c.missing }}</td><td class="o-num">{{ c.expiring }}</td>
            <td><span v-for="(t, i) in c.trend" :key="i" :class="'cc-dot cc-' + (t || 'none')" :title="data.trend_periods[i]"></span></td></tr></tbody>
        </table></div>
      </section>
      <section v-if="data.contracts.length" class="r-card r-flush r-section" aria-labelledby="pe-ct">
        <div class="r-card-head"><h2 id="pe-ct">Contracts</h2></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Contracts"><table class="r-table" data-test="pe-contracts">
          <thead><tr><th scope="col">Contractor</th><th scope="col">Site and work order</th><th scope="col">Status</th><th scope="col">Reasons</th><th scope="col">Payment (advisory)</th></tr></thead>
          <tbody><tr v-for="c in data.contracts" :key="c.contract_id"><td>{{ c.contractor_name }}</td><td><strong>{{ c.location_name }}</strong><span class="o-sub r-mono">{{ c.work_order }}</span></td>
            <td><span :class="'cc-rag cc-' + c.rag">{{ RAG_LABEL[c.rag] }}</span></td>
            <td class="r-small"><ul v-if="c.issues.length" class="cc-issues"><li v-for="(i, n) in c.issues" :key="n">{{ i.message }}</li></ul><span v-else>No issues found.</span></td>
            <td class="r-small">{{ ACTION_LABEL[c.recommendation] }}</td></tr></tbody>
        </table></div>
        <p class="r-xs r-muted r-card-body">{{ data.note }}</p>
      </section>
      <section class="r-card r-flush r-section" aria-labelledby="pe-links">
        <div class="r-card-head"><h2 id="pe-links">Links</h2>
          <button v-if="can('cc.pe.manage')" type="button" class="r-btn r-sm" :disabled="busy" data-test="pe-issue" @click="issue">New link code</button></div>
        <p v-if="code" class="r-card-body" data-test="pe-code">Give this code to the contractor's administrator: <strong class="r-mono">{{ code.code }}</strong> (works once, until {{ dateLabel(code.expires_at) }}).</p>
        <div v-if="!links.length" class="r-empty">No links yet.</div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Links"><table class="r-table" data-test="pe-link-list">
          <thead><tr><th scope="col">Contractor</th><th scope="col" class="o-num">Contracts shared</th><th scope="col">Consent given</th><th scope="col">State</th><th scope="col"><span class="r-sr">Action</span></th></tr></thead>
          <tbody><tr v-for="l in links" :key="l.id"><td>{{ l.contractor_name }}</td><td class="o-num">{{ l.contract_ids.length }}</td><td class="r-small">{{ dateLabel(l.consented_at) }}</td>
            <td class="r-small">{{ l.revoked_at ? 'Revoked ' + dateLabel(l.revoked_at) : 'Active' }}</td>
            <td><button v-if="!l.revoked_at && can('cc.pe.manage')" type="button" class="r-btn r-sm" :disabled="busy" @click="revoke(l)">Revoke</button></td></tr></tbody>
        </table></div>
      </section>
    </template>
  </div>
</template>

<style scoped>
.cc-rag{display:inline-block;padding:0 6px;border-radius:3px;font-weight:700;border:1px solid}
.cc-red{color:#B42318}.cc-amber{color:#8A5A00}.cc-green{color:#067647}
.cc-dot{display:inline-block;width:10px;height:10px;border-radius:50%;margin-right:3px;border:1px solid #9AA6B2}
.cc-dot.cc-red{background:#B42318}.cc-dot.cc-amber{background:#B54708}.cc-dot.cc-green{background:#067647}
.cc-issues{margin:0;padding-left:16px}
</style>

<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CTR05 Contract compliance (workstream Y): one contract and month in
// detail — each checklist item, the reasons behind the status, the
// six-month trend, the advisory payment recommendation and the documents,
// which the principal employer accepts or rejects (cc.review).
import {ref, computed, watch, onMounted} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import RLink from '../components/RLink.vue';
import {api, downloadFile} from '../api.js';
import {can} from '../nav.js';
import {route, setQuery} from '../router.js';
import {periodLabel} from '../constants.js';
import {RAG_LABEL, ITEM_STATE, lastMonths} from './ccShared.js';

const data = ref(null), error = ref(null), loading = ref(true), busy = ref(''), notes = ref({});
const period = ref(route.query?.period || lastMonths()[1]);
const months = lastMonths();
const id = computed(() => route.params.contractId);
async function load() {
  loading.value = true; error.value = null;
  try { data.value = await api(`/cc/contracts/${encodeURIComponent(id.value)}?period=${encodeURIComponent(period.value)}`); }
  catch (e) { error.value = e; data.value = null; }
  finally { loading.value = false; }
}
watch(period, v => { setQuery({period: v}); load(); });
onMounted(load);
async function review(d, decision) {
  busy.value = d.id; error.value = null;
  try { await api(`/cc/documents/${encodeURIComponent(d.id)}/review`, {method: 'POST', body: {decision, note: notes.value[d.id] || ''}}); await load(); }
  catch (e) { error.value = e; }
  finally { busy.value = ''; }
}
async function download(d) {
  try { await downloadFile(`/cc/documents/${encodeURIComponent(d.id)}/download`, d.file_name); } catch (e) { error.value = e; }
}
const label = key => data.value?.status.items.find(i => i.key === key)?.label || key;
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow"><RLink to="/records/workspace/contractor-compliance">Contractor compliance</RLink></p>
      <h1>{{ data ? data.contract.location_name + ' · ' + data.contract.work_order : 'Contract compliance' }}</h1>
      <p v-if="data">{{ data.contract.principal_employer_name }} · {{ data.contract.nature_of_work || 'Contract work' }} · {{ data.contract.start_date }} to {{ data.contract.end_date }}</p></div>
      <select v-model="period" aria-label="Month"><option v-for="m in months" :key="m" :value="m">{{ periodLabel(m) }}</option></select></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-else-if="data">
      <section class="r-card r-section" aria-labelledby="cd-rec" data-test="cd-rec">
        <div class="r-card-head"><h2 id="cd-rec">Status <span :class="'cc-rag cc-' + data.status.rag">{{ RAG_LABEL[data.status.rag] }}</span> · payment advice: {{ data.recommendation.label }}</h2></div>
        <div class="r-card-body">
          <ul class="cc-issues"><li v-for="(r, i) in data.recommendation.reasons" :key="i">{{ r }}</li></ul>
          <p class="r-xs r-muted">{{ data.recommendation.advisory }}</p>
          <p class="r-small" data-test="cd-trend">Trend: <span v-for="t in data.trend" :key="t.period" class="cc-tr"><span :class="'cc-dot cc-' + (t.rag || 'none')"></span>{{ t.period }}</span></p>
          <p class="r-small">Licence {{ data.status.licence_no || '—' }} valid to {{ data.status.licence_valid_to || '—' }} · deployed {{ data.status.deployed }} of {{ data.status.headcount_cap }} ·
            PF expected {{ data.status.pf_expected || '—' }} · ESI expected {{ data.status.esi_expected || '—' }} · minimum-wage findings {{ data.status.minimum_wages_checked ? data.status.minimum_wage_findings : 'not checked' }}</p>
        </div>
      </section>
      <section class="r-card r-flush r-section" aria-labelledby="cd-items">
        <div class="r-card-head"><h2 id="cd-items">Checklist for {{ periodLabel(period) }}</h2></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Checklist"><table class="r-table" data-test="cd-items">
          <thead><tr><th scope="col">Item</th><th scope="col">State</th><th scope="col">Due</th><th scope="col">Detail</th></tr></thead>
          <tbody><tr v-for="it in data.status.items" :key="it.key" :data-test="'cd-item-' + it.key"><td>{{ it.label }}</td><td>{{ ITEM_STATE[it.status] || it.status }}</td><td class="r-small">{{ it.due || '—' }}</td><td class="r-small">{{ it.detail || it.file_name || '' }}</td></tr></tbody>
        </table></div>
      </section>
      <section class="r-card r-flush r-section" aria-labelledby="cd-docs">
        <div class="r-card-head"><h2 id="cd-docs">Documents</h2></div>
        <div v-if="!data.documents.length" class="r-empty">No documents uploaded for this contract yet.</div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Documents"><table class="r-table" data-test="cd-docs">
          <thead><tr><th scope="col">Item</th><th scope="col">Month</th><th scope="col">Stated</th><th scope="col">Review</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
          <tbody><tr v-for="d in data.documents" :key="d.id">
            <td>{{ label(d.item_key) }}<span class="o-sub">{{ d.file_name }} · v{{ d.version }}</span></td><td class="r-small">{{ d.period }}</td>
            <td class="r-small">{{ [d.amount && '₹' + d.amount, d.paid_on && 'paid ' + d.paid_on, d.valid_to && 'valid to ' + d.valid_to, d.headcount && d.headcount + ' workers', d.reference].filter(Boolean).join(' · ') }}</td>
            <td class="r-small">{{ d.review }}<span v-if="d.review_note" class="o-sub">{{ d.review_note }}</span></td>
            <td class="r-row"><button type="button" class="r-btn r-sm" @click="download(d)">Download</button>
              <template v-if="can('cc.review')"><input v-model="notes[d.id]" class="r-input r-sm" :aria-label="'Note for ' + d.file_name" placeholder="Note (needed to reject)">
                <button type="button" class="r-btn r-sm" :disabled="busy === d.id" :data-test="'cd-accept-' + d.id" @click="review(d, 'accept')">Accept</button>
                <button type="button" class="r-btn r-sm" :disabled="busy === d.id" :data-test="'cd-reject-' + d.id" @click="review(d, 'reject')">Reject</button></template></td>
          </tr></tbody>
        </table></div>
      </section>
    </template>
  </div>
</template>

<style scoped>
.cc-rag{display:inline-block;padding:0 6px;border-radius:3px;font-weight:700;border:1px solid}
.cc-red{color:#B42318}.cc-amber{color:#8A5A00}.cc-green{color:#067647}
.cc-dot{display:inline-block;width:10px;height:10px;border-radius:50%;margin:0 3px 0 8px;border:1px solid #9AA6B2;vertical-align:-1px}
.cc-dot.cc-red{background:#B42318}.cc-dot.cc-amber{background:#B54708}.cc-dot.cc-green{background:#067647}
.cc-issues{margin:0 0 6px;padding-left:16px}
</style>

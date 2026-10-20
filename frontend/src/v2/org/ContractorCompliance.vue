<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CTR04 Contractor compliance (workstream Y): RAG status per contract and
// per site for one month, with the reasons, for the principal employer of
// a client site and the contractor's own team. Computed by the server from
// the licence and its validity, workers assigned against the licence limit
// and wage payment dates; the thresholds are the organisation's settings.
import {ref, computed, watch, onMounted} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {periodLabel} from '../constants.js';

const RAG_LABEL = {red: 'Red', amber: 'Amber', green: 'Green'};
const data = ref(null), error = ref(null), loading = ref(true), period = ref('');
const months = computed(() => {
  const out = []; const d = new Date(); d.setDate(1);
  for (let i = 0; i < 12; i++) { out.push(d.toISOString().slice(0, 7)); d.setMonth(d.getMonth() - 1); }
  return out;
});
async function load() {
  loading.value = true; error.value = null;
  try { data.value = await api('/cc/dashboard' + (period.value ? '?period=' + encodeURIComponent(period.value) : '')); if (!period.value) period.value = data.value.period; }
  catch (e) { error.value = e; }
  finally { loading.value = false; }
}
watch(period, (v, old) => { if (old) load(); });
onMounted(load);
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Contractor sites</p><h1>Contractor compliance</h1>
      <p>Status of each contract at the principal employer's sites for the month: licence and validity, workers deployed against the licence limit, and wages paid by the due date.</p></div>
      <select v-model="period" aria-label="Month"><option v-for="m in months" :key="m" :value="m">{{ periodLabel(m) }}</option></select></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-else-if="data">
      <p class="r-small" data-test="cc-counts">{{ data.counts.red }} red · {{ data.counts.amber }} amber · {{ data.counts.green }} green</p>
      <section class="r-card r-flush" aria-labelledby="cc-sites">
        <div class="r-card-head"><h2 id="cc-sites">By site</h2></div>
        <div v-if="!data.sites.length" class="r-empty">No contracts at your sites in {{ periodLabel(data.period) }}.</div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Sites"><table class="r-table" data-test="cc-sites">
          <thead><tr><th scope="col">Site</th><th scope="col">Status</th><th scope="col" class="o-num">Contracts</th><th scope="col" class="o-num">Issues</th></tr></thead>
          <tbody><tr v-for="s in data.sites" :key="s.location_id"><td>{{ s.location_name }}</td><td><span :class="'cc-rag cc-' + s.rag">{{ RAG_LABEL[s.rag] }}</span></td><td class="o-num">{{ s.contracts }}</td><td class="o-num">{{ s.issues }}</td></tr></tbody>
        </table></div>
      </section>
      <section class="r-card r-flush r-section" aria-labelledby="cc-contracts">
        <div class="r-card-head"><h2 id="cc-contracts">By contract</h2></div>
        <div v-if="!data.contracts.length" class="r-empty">Nothing to show.</div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Contracts"><table class="r-table" data-test="cc-contracts">
          <thead><tr><th scope="col">Site and work order</th><th scope="col">Status</th><th scope="col">Licence</th><th scope="col" class="o-num">Deployed / limit</th><th scope="col">Reasons</th></tr></thead>
          <tbody><tr v-for="c in data.contracts" :key="c.contract_id" :data-test="'cc-row-' + c.contract_id">
            <td><strong>{{ c.location_name }}</strong><span class="o-sub r-mono">{{ c.work_order }}</span></td>
            <td><span :class="'cc-rag cc-' + c.rag">{{ RAG_LABEL[c.rag] }}</span></td>
            <td class="r-small">{{ c.licence_no || '—' }}<span v-if="c.licence_valid_to" class="o-sub">valid to {{ c.licence_valid_to }}</span></td>
            <td class="o-num">{{ c.deployed }} / {{ c.headcount_cap }}</td>
            <td class="r-small"><ul v-if="c.issues.length" class="cc-issues"><li v-for="(i, n) in c.issues" :key="n">{{ i.message }} <span class="r-muted">({{ i.severity }})</span></li></ul><span v-else>No issues found.</span></td>
          </tr></tbody>
        </table></div>
      </section>
      <p class="r-xs r-muted" data-test="cc-note">{{ data.note }}</p>
    </template>
  </div>
</template>

<style scoped>
.cc-rag{display:inline-block;padding:0 6px;border-radius:3px;font-weight:700;border:1px solid}
.cc-red{color:#B42318}.cc-amber{color:#8A5A00}.cc-green{color:#067647}
.cc-issues{margin:0;padding-left:16px}
</style>

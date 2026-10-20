<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CTR03 Audience copies (BRD R04.05, journey 4): what the principal employer
// of a client site may see. Masked worker lists per contract and month, and
// audience copies of the registers prepared for its sites, rendered with
// personal data removed and labelled as not the statutory register. A
// principal-employer login sees only this; the contractor uses it to check
// what the client receives.
import {ref, computed, watch, onMounted} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api, downloadFile} from '../api.js';
import {periodLabel, dateLabel} from '../constants.js';

const contracts = ref([]), bundles = ref([]), error = ref(null), loading = ref(true), busy = ref('');
const contractId = ref(''), period = ref(''), aud = ref(null);
const months = computed(() => {
  const out = []; const d = new Date(); d.setDate(1);
  for (let i = 0; i < 12; i++) { out.push(d.toISOString().slice(0, 7)); d.setMonth(d.getMonth() - 1); }
  return out;
});
async function load() {
  loading.value = true; error.value = null;
  try {
    const [c, b] = await Promise.all([api('/contracts'), api('/audience/bundles')]);
    contracts.value = c.items || []; bundles.value = b.items || [];
    if (!contractId.value && contracts.value.length) contractId.value = contracts.value[0].id;
    if (!period.value) period.value = months.value[1];
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
async function loadAudience() {
  aud.value = null;
  if (!contractId.value || !period.value) return;
  try { aud.value = await api(`/contracts/${encodeURIComponent(contractId.value)}/audience?view=principal_employer&period=${period.value}`); }
  catch (e) { error.value = e; }
}
watch([contractId, period], loadAudience);
onMounted(async () => { await load(); loadAudience(); });
async function download(b) {
  busy.value = b.id; error.value = null;
  try { await downloadFile(`/audience/bundles/${encodeURIComponent(b.id)}.zip`, `audience-copy-${b.id}.zip`); }
  catch (e) { error.value = e; }
  finally { busy.value = ''; }
}
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Contractor sites</p><h1>Audience copies for the principal employer</h1>
      <p>What the client's principal employer receives for its own sites: masked worker lists and copies of the registers with personal data removed. These copies are not the statutory registers; the contractor keeps those.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p class="o-label-strip redacted" data-test="audience-notice">Audience copy · not the statutory register · personal data removed before the file is made</p>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-else>
      <section class="r-card r-flush" aria-labelledby="au-reg">
        <div class="r-card-head"><h2 id="au-reg">Register copies</h2></div>
        <div v-if="!bundles.length" class="r-empty">No registers have been prepared for your sites yet.</div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Register copies"><table class="r-table" data-test="audience-bundles">
          <thead><tr><th scope="col">Period</th><th scope="col">Sites</th><th scope="col" class="o-num">Registers</th><th scope="col">Prepared</th><th scope="col"><span class="r-sr">Download</span></th></tr></thead>
          <tbody><tr v-for="b in bundles" :key="b.id">
            <td>{{ b.period }}</td><td class="r-small">{{ b.sites.join(', ') }}</td><td class="o-num">{{ b.items }}</td><td class="r-small">{{ dateLabel(b.created_at) }}</td>
            <td><button type="button" class="r-btn r-sm" :disabled="busy === b.id" data-test="audience-zip" @click="download(b)">{{ busy === b.id ? 'Preparing…' : 'Download audience copy (ZIP)' }}</button></td>
          </tr></tbody>
        </table></div>
      </section>
      <section class="r-card r-flush r-section" aria-labelledby="au-workers">
        <div class="r-card-head"><h2 id="au-workers">Workers at your site</h2>
          <div class="r-row">
            <select v-model="contractId" aria-label="Contract"><option v-for="c in contracts" :key="c.id" :value="c.id">{{ c.location_name }} · {{ c.work_order }}</option></select>
            <select v-model="period" aria-label="Month"><option v-for="m in months" :key="m" :value="m">{{ periodLabel(m) }}</option></select>
          </div></div>
        <div v-if="!contracts.length" class="r-empty">No contracts at your sites.</div>
        <div v-else-if="aud" class="r-card-body">
          <p v-if="aud.redacted_fields?.length" class="r-xs r-muted">Removed or masked: {{ aud.redacted_fields.join(', ') }}.</p>
          <div class="r-table-wrap" tabindex="0" role="region" aria-label="Masked worker list"><table class="r-table" data-test="audience-workers">
            <thead><tr><th scope="col">Worker</th><th scope="col">Designation</th><th scope="col">UAN</th><th scope="col">ESI no.</th><th scope="col" class="o-num">Days worked</th><th scope="col" class="o-num">Net paid</th><th scope="col">Paid on</th></tr></thead>
            <tbody><tr v-for="r in aud.items" :key="r.code"><td><strong>{{ r.name }}</strong><span class="o-sub r-mono">{{ r.code }}</span></td><td class="r-small">{{ r.designation || '—' }}</td>
              <td class="r-mono r-small">{{ r.uan || '—' }}</td><td class="r-mono r-small">{{ r.esi_no || '—' }}</td><td class="o-num">{{ r.days_worked || '—' }}</td><td class="o-num">{{ r.net_paid || '—' }}</td><td class="r-small">{{ r.payment_date || '—' }}</td></tr>
              <tr v-if="!aud.items.length"><td colspan="7" class="r-empty">No workers assigned to this site for {{ periodLabel(period) }}.</td></tr></tbody>
          </table></div>
        </div>
      </section>
    </template>
  </div>
</template>

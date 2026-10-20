<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CTR06 Contractor portal (workstream Y): the contractor's team and invited
// contractor users upload each month's documents for their engagements.
// Files are checked by the server (type, active content, size); this page
// collects what each item must state (amount and payment date, validity or
// headcount). Administrators invite an external user limited to one contract.
import {ref, computed, watch, onMounted} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {can} from '../nav.js';
import {periodLabel} from '../constants.js';
import {RAG_LABEL, ITEM_STATE, lastMonths} from './ccShared.js';

const data = ref(null), error = ref(null), loading = ref(true), busy = ref(false), done = ref('');
const months = lastMonths();
const period = ref(months[1]);
const form = ref({contract: '', item: '', amount: '', paid_on: '', valid_from: '', valid_to: '', headcount: '', reference: '', notes: ''});
const file = ref(null), statFile = ref(null);
const STAT_PART = {pf_challan: ['ecr', 'EPFO ECR 2.0 text file', '.txt'], esi_challan: ['esic_file', 'ESIC monthly contribution file', '.xlsx,.csv']};
const share = ref({code: '', contracts: []}), links = ref([]);
const invite = ref({contract: '', name: '', email: '', initial_password: ''});
async function load() {
  loading.value = true; error.value = null;
  try {
    data.value = await api('/cc/portal/contracts?period=' + encodeURIComponent(period.value));
    if (!form.value.contract && data.value.items.length) form.value.contract = invite.value.contract = data.value.items[0].contract_id;
    if (can('cc.invite')) links.value = (await api('/cc/links')).items || [];
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
watch(period, load);
onMounted(load);
const item = computed(() => data.value?.checklist.find(i => i.key === form.value.item));
const open = computed(() => {
  const c = data.value?.items.find(x => x.contract_id === form.value.contract);
  return c ? c.items.filter(i => !['off', 'not_applicable'].includes(i.status)) : [];
});
async function upload() {
  if (!file.value || !form.value.item) return;
  busy.value = true; error.value = null; done.value = '';
  const f = new FormData();
  f.append('file', file.value); f.append('period', period.value); f.append('item_key', form.value.item);
  const sp = STAT_PART[form.value.item];
  if (sp && statFile.value) f.append(sp[0], statFile.value);
  for (const k of [...(sp ? [] : ['amount']), 'paid_on', 'valid_from', 'valid_to', 'headcount', 'reference', 'notes']) if (form.value[k]) f.append(k, form.value[k]);
  try { await api(`/cc/contracts/${encodeURIComponent(form.value.contract)}/documents`, {method: 'POST', form: f}); done.value = 'Uploaded. The principal employer will review it.'; await load(); }
  catch (e) { error.value = e; }
  finally { busy.value = false; }
}
async function sendShare() {
  busy.value = true; error.value = null; done.value = '';
  try { await api('/cc/links', {method: 'POST', body: {code: share.value.code.trim(), contract_ids: share.value.contracts}}); done.value = 'Shared: the principal employer now sees the contracts you chose.'; share.value = {code: '', contracts: []}; await load(); }
  catch (e) { error.value = e; }
  finally { busy.value = false; }
}
async function stopSharing(l) {
  busy.value = true; error.value = null;
  try { await api('/cc/links/' + encodeURIComponent(l.id), {method: 'DELETE'}); await load(); } catch (e) { error.value = e; } finally { busy.value = false; }
}
async function sendInvite() {
  busy.value = true; error.value = null; done.value = '';
  try { await api(`/cc/contracts/${encodeURIComponent(invite.value.contract)}/invite`, {method: 'POST', body: {name: invite.value.name, email: invite.value.email, initial_password: invite.value.initial_password}}); done.value = 'Invitation saved: the user can sign in and sees only this contract.'; }
  catch (e) { error.value = e; }
  finally { busy.value = false; }
}
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Contractor portal</p><h1>Monthly documents</h1>
      <p>Upload each month's proofs for your engagements: registers, wage payment, PF and ESI challans with acknowledgements, PT and LWF, licences and policies with their validity, and the headcount deployed.</p></div>
      <select v-model="period" aria-label="Month"><option v-for="m in months" :key="m" :value="m">{{ periodLabel(m) }}</option></select></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="done" class="r-small" role="status" data-test="cp-done">{{ done }}</p>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-else-if="data">
      <div v-if="!data.items.length" class="r-empty">No engagements are open to you for {{ periodLabel(period) }}.</div>
      <section v-for="c in data.items" :key="c.contract_id" class="r-card r-flush r-section" :data-test="'cp-contract-' + c.contract_id">
        <div class="r-card-head"><h2>{{ c.location_name }} · {{ c.work_order }} <span :class="'cc-rag cc-' + c.rag">{{ RAG_LABEL[c.rag] }}</span></h2></div>
        <div class="r-table-wrap" tabindex="0" role="region" :aria-label="'Checklist ' + c.work_order"><table class="r-table">
          <thead><tr><th scope="col">Item</th><th scope="col">State</th><th scope="col">Due</th><th scope="col">Detail</th></tr></thead>
          <tbody><tr v-for="it in c.items.filter(i => i.status !== 'off' && i.status !== 'not_applicable')" :key="it.key"><td>{{ it.label }}</td><td>{{ ITEM_STATE[it.status] }}</td><td class="r-small">{{ it.due || '—' }}</td><td class="r-small">{{ it.detail || it.file_name || '' }}</td></tr></tbody>
        </table></div>
      </section>
      <section v-if="data.items.length" class="r-card r-section" aria-labelledby="cp-up">
        <div class="r-card-head"><h2 id="cp-up">Upload a document</h2></div>
        <form class="r-card-body cp-form" data-test="cp-form" @submit.prevent="upload">
          <label>Engagement <select v-model="form.contract"><option v-for="c in data.items" :key="c.contract_id" :value="c.contract_id">{{ c.location_name }} · {{ c.work_order }}</option></select></label>
          <label>Item <select v-model="form.item" aria-label="Item"><option value="" disabled>Choose</option><option v-for="i in open" :key="i.key" :value="i.key">{{ i.label }}</option></select></label>
          <template v-if="item?.fields === 'amount_paid'"><label v-if="!STAT_PART[form.item]">Amount (₹) <input v-model="form.amount" inputmode="decimal" aria-label="Amount"></label><label>Paid on <input v-model="form.paid_on" type="date" aria-label="Paid on"></label></template>
          <label v-if="STAT_PART[form.item]">{{ STAT_PART[form.item][1] }} <input type="file" :accept="STAT_PART[form.item][2]" :aria-label="STAT_PART[form.item][1]" @change="e => statFile = e.target.files[0]"></label>
          <p v-if="STAT_PART[form.item]" class="r-xs r-muted" data-test="cp-stat-note">The amount is read from the {{ STAT_PART[form.item][1] }} and checked worker by worker against the wage records; attach the challan or TRRN receipt as the file.</p>
          <template v-if="item?.fields === 'validity'"><label>Valid from <input v-model="form.valid_from" type="date"></label><label>Valid to <input v-model="form.valid_to" type="date" aria-label="Valid to"></label></template>
          <label v-if="item?.fields === 'headcount' || item?.key === 'clra_licence'">{{ item?.key === 'clra_licence' ? 'Worker limit' : 'Workers deployed' }} <input v-model="form.headcount" inputmode="numeric" aria-label="Headcount"></label>
          <label>Reference <input v-model="form.reference" maxlength="80" placeholder="Challan, TRRN, licence or policy no."></label>
          <label>File <input type="file" accept=".pdf,.png,.jpg,.jpeg,.xlsx,.docx" aria-label="File" @change="e => file = e.target.files[0]"></label>
          <p class="r-xs r-muted">PDF, PNG, JPG, XLSX or DOCX up to {{ Math.round(data.max_bytes / 1048576) }} MB. Files with macros, scripts or embedded objects are refused.</p>
          <button type="submit" class="r-btn" :disabled="busy || !file || !form.item || (!!STAT_PART[form.item] && !statFile)">Upload</button>
        </form>
      </section>
      <section v-if="can('cc.invite') && data.items.length" class="r-card r-section" aria-labelledby="cp-share">
        <div class="r-card-head"><h2 id="cp-share">Share with a principal employer</h2></div>
        <form class="r-card-body cp-form" data-test="cp-share" @submit.prevent="sendShare">
          <label>Link code from the principal employer <input v-model="share.code" class="r-mono" aria-label="Link code"></label>
          <fieldset><legend class="r-small">Contracts to share</legend><label v-for="c in data.items" :key="c.contract_id" class="cp-check"><input v-model="share.contracts" type="checkbox" :value="c.contract_id"> {{ c.location_name }} · {{ c.work_order }}</label></fieldset>
          <button type="submit" class="r-btn" :disabled="busy || !share.code || !share.contracts.length">Give consent and share</button>
        </form>
        <ul v-if="links.length" class="r-card-body r-small" data-test="cp-links"><li v-for="l in links" :key="l.id">{{ l.pe_org_name }} · {{ l.contract_ids.length }} contract(s) · {{ l.revoked_at ? 'stopped' : 'shared' }}
          <button v-if="!l.revoked_at" type="button" class="r-btn r-sm" :disabled="busy" @click="stopSharing(l)">Stop sharing</button></li></ul>
      </section>
      <section v-if="can('cc.invite') && data.items.length" class="r-card r-section" aria-labelledby="cp-inv">
        <div class="r-card-head"><h2 id="cp-inv">Invite an external user for one engagement</h2></div>
        <form class="r-card-body cp-form" data-test="cp-invite" @submit.prevent="sendInvite">
          <label>Engagement <select v-model="invite.contract"><option v-for="c in data.items" :key="c.contract_id" :value="c.contract_id">{{ c.location_name }} · {{ c.work_order }}</option></select></label>
          <label>Name <input v-model="invite.name" maxlength="120"></label><label>Email <input v-model="invite.email" type="email"></label>
          <label>Initial password <input v-model="invite.initial_password" type="password" autocomplete="new-password"></label>
          <button type="submit" class="r-btn" :disabled="busy || !invite.email">Invite</button>
        </form>
      </section>
    </template>
  </div>
</template>

<style scoped>
.cc-rag{display:inline-block;padding:0 6px;border-radius:3px;font-weight:700;border:1px solid;font-size:.8em}
.cc-red{color:#B42318}.cc-amber{color:#8A5A00}.cc-green{color:#067647}
.cp-form{display:flex;flex-wrap:wrap;gap:10px 16px;align-items:flex-end}.cp-form label.cp-check{flex-direction:row}.cp-form label{display:flex;flex-direction:column;gap:4px;font-size:.9em}
</style>

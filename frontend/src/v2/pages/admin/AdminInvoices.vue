<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-INV-01 Invoice configuration (workstream E): seller details, GST rate
// and numbering for TEST-MODE invoices; versioned (/admin/invoices…).
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api} from '../../api.js';
import {fieldErrors, when, useLoader, STATUS_CLASS} from '../../components/admin/adminUi.js';
const st = useLoader(() => api('/admin/invoices'));
const nextNo = useLoader(() => api('/admin/invoices/next-number'));
const cfg = ref(null);
const err = ref(null);
const notice = ref('');
const busy = ref(false);
const fe = computed(() => fieldErrors(err.value));
async function load() { await Promise.all([st.run(), nextNo.run()]); const src = st.data.value?.draft?.data || st.data.value?.published?.data || st.data.value?.builtin; cfg.value = src ? JSON.parse(JSON.stringify(src)) : null; }
onMounted(load);
const FIELDS = [['seller_name', 'Seller name'], ['seller_gstin', 'Seller GSTIN'], ['seller_state_code', 'Seller state code'], ['seller_address', 'Seller address'], ['sac_code', 'SAC code'], ['gst_rate', 'GST rate (%)'], ['number_prefix', 'Invoice number prefix'], ['next_number', 'Next number'], ['footer', 'Footer note']];
async function savePublish() {
  err.value = null; notice.value = ''; busy.value = true;
  try {
    const body = {...cfg.value, next_number: Number(cfg.value.next_number)};
    await api('/admin/invoices/draft', {method: 'PUT', body: {data: body, expected_revision: st.data.value?.draft?.revision ?? 0}});
    const r = await api('/admin/invoices/publish', {method: 'POST'});
    notice.value = `Invoice configuration version ${r.version} published. Numbers already issued are never reused.`;
    await load();
  } catch (e) { err.value = e; }
  finally { busy.value = false; }
}
</script>
<template>
  <div class="r-adm">
    <div class="r-page-head"><div><p class="r-eyebrow">Administration · Commercial</p><h1>Invoice configuration</h1><p>Seller details, GST and numbering for TEST-MODE invoices and receipts. These documents are not tax invoices; no real payment is taken.</p></div></div>
    <ApiAlert :error="err || st.error.value" @dismiss="err = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <div v-if="nextNo.data.value" class="r-card r-adm-status"><span>Next invoice number: <strong class="r-mono">{{ nextNo.data.value.next_number }}</strong></span><span class="r-small r-muted">Last issued sequence {{ nextNo.data.value.last_issued }}. {{ nextNo.data.value.rule }}</span></div>
    <form v-if="cfg" class="r-card" aria-label="Invoice configuration" novalidate @submit.prevent="savePublish">
      <div class="r-form-grid">
        <label v-for="[k, l] in FIELDS" :key="k" class="r-field"><span>{{ l }}</span><input :id="'inv-' + k" v-model="cfg[k]" :type="k === 'next_number' ? 'number' : 'text'" :aria-invalid="fe[k] ? 'true' : null" /><span v-if="fe[k]" class="r-field-error">{{ fe[k] }}</span></label>
      </div>
      <p class="r-xs r-muted">Intra-state sales split GST into CGST and SGST; inter-state sales (buyer GSTIN in another state) use IGST.</p>
      <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="busy">{{ busy ? 'Publishing…' : 'Save and publish' }}</button></div>
    </form>
    <section v-if="st.data.value" class="r-card r-flush r-section"><div class="r-card-head"><h2>Versions</h2></div>
      <ul class="r-actions-list"><li v-for="v in st.data.value.versions" :key="v.version"><span>Version {{ v.version }} · {{ v.published_by || v.updated_by }} · {{ when(v.published_at || v.updated_at) }}</span><span class="r-badge" :class="STATUS_CLASS[v.status]">{{ v.status }}</span></li>
        <li v-if="!st.data.value.versions.length" class="r-muted">Built-in configuration in use.</li></ul></section>
  </div>
</template>

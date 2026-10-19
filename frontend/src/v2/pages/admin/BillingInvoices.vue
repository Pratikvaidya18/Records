<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-BILL-05 Invoices and GST and CL-BILL-06 Payment status and receipts:
// GET /billing/invoices, PDFs from /billing/invoices/{id}/invoice.pdf and
// receipt.pdf (pinned Chromium print path), billing queries.
import {ref, reactive, onMounted, computed} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import BillingHead from './BillingHead.vue';
import {api, downloadFile} from '../../api.js';
import {can} from '../../nav.js';
import {money} from '../../constants.js';
import {when, day, fieldErrors, useLoader, STATUS_CLASS} from '../../components/admin/adminUi.js';
const props = defineProps({view: {type: String, default: 'invoices'}});
const inv = useLoader(() => api('/billing/invoices'));
const queries = useLoader(() => api('/billing/queries'));
const err = ref(null);
const notice = ref('');
const q = reactive({invoice_id: '', subject: '', message: ''});
const asking = ref(false);
onMounted(() => { inv.run(); queries.run(); });
const d = computed(() => inv.data.value);
async function dl(x, doc) {
  err.value = null;
  try { await downloadFile(`/billing/invoices/${encodeURIComponent(x.id)}/${doc}.pdf`, `${doc}-${x.number}.pdf`); } catch (e) { err.value = e; }
}
function ask(x) { asking.value = true; q.invoice_id = x?.id || ''; q.subject = x ? `Question about ${x.number}` : ''; q.message = ''; }
async function sendQuery() {
  err.value = null;
  try { await api('/billing/queries', {method: 'POST', body: q}); notice.value = 'Billing query raised. The billing team sees it in its queue; no email is sent in this build.'; asking.value = false; await queries.run(); }
  catch (e) { err.value = e; }
}
</script>
<template>
  <div>
    <BillingHead :title="view === 'payments' ? 'Payment status and receipts' : 'Invoices and GST'" :lead="d?.label" />
    <ApiAlert :error="err || inv.error.value" @dismiss="err = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="inv.loading.value && !d" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <section v-if="d && view === 'invoices'" class="r-card r-flush" aria-label="Invoices">
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Invoice table">
        <table class="r-table"><thead><tr><th scope="col">Invoice</th><th scope="col">Date</th><th scope="col">For</th><th scope="col" class="r-num">Taxable</th><th scope="col">GST</th><th scope="col" class="r-num">Total</th><th scope="col">Status</th><th scope="col"><span class="r-sr">Documents</span></th></tr></thead>
          <tbody><tr v-for="x in d.invoices" :key="x.id">
            <td class="r-mono r-small">{{ x.number }}</td><td class="r-small r-nowrap">{{ day(x.date) }}</td><td class="r-small">{{ x.lines?.[0]?.description }}<template v-if="x.po_number"><br><span class="r-xs r-muted">PO {{ x.po_number }}</span></template></td>
            <td class="r-num">{{ money(x.subtotal) }}</td>
            <td class="r-small">{{ x.gst.kind === 'inter' ? `IGST ${money(x.gst.igst)}` : `CGST ${money(x.gst.cgst)} + SGST ${money(x.gst.sgst)}` }}</td>
            <td class="r-num"><strong>{{ money(x.total) }}</strong></td><td><span class="r-badge" :class="STATUS_CLASS[x.status]">{{ x.status }}</span> <span class="r-badge r-warn r-xs">TEST</span></td>
            <td class="r-nowrap"><button type="button" class="r-btn r-sm" :aria-label="'Download invoice ' + x.number" @click="dl(x, 'invoice')">Invoice PDF</button> <button type="button" class="r-btn r-sm r-ghost" :aria-label="'Download receipt ' + x.number" @click="dl(x, 'receipt')">Receipt</button>
              <button v-if="can('billing.manage')" type="button" class="r-link-btn r-xs" @click="ask(x)">Raise query</button></td>
          </tr><tr v-if="!d.invoices.length"><td colspan="8" class="r-empty">No invoices yet.</td></tr></tbody></table>
      </div>
    </section>
    <section v-if="d && view === 'payments'" class="r-card r-flush" aria-label="Payments">
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Payment table">
        <table class="r-table"><thead><tr><th scope="col">When</th><th scope="col">Invoice</th><th scope="col">Method</th><th scope="col">Reference</th><th scope="col" class="r-num">Amount</th><th scope="col">Status</th><th scope="col"><span class="r-sr">Receipt</span></th></tr></thead>
          <tbody><tr v-for="x in d.invoices" :key="x.id"><td class="r-small r-nowrap">{{ when(x.payment.at) }}</td><td class="r-mono r-small">{{ x.number }}</td><td class="r-small">{{ ({test_card: 'Test card', test_upi: 'Test UPI', test_netbanking: 'Test net banking'})[x.payment.method] || x.payment.method }}</td><td class="r-mono r-xs">{{ x.payment.provider_reference }}</td>
            <td class="r-num">{{ money(x.payment.amount) }}</td><td><span class="r-badge" :class="STATUS_CLASS[x.payment.status]">{{ x.payment.status }}</span> <span class="r-badge r-warn r-xs">TEST</span></td>
            <td><button type="button" class="r-btn r-sm" :aria-label="'Download receipt ' + x.payment.receipt_number" @click="dl(x, 'receipt')">Receipt {{ x.payment.receipt_number }}</button></td></tr>
            <tr v-if="!d.invoices.length"><td colspan="7" class="r-empty">No payments yet.</td></tr></tbody></table>
      </div>
      <p class="r-xs r-muted r-card-body">TEST MODE payments succeed immediately without a provider. A real provider's pending, declined or unknown outcomes are not possible in this build.</p>
    </section>
    <form v-if="asking" class="r-card r-raised r-section" aria-label="Raise a billing query" novalidate @submit.prevent="sendQuery">
      <h2 class="r-h3">Raise a billing query</h2>
      <label class="r-field"><span>Subject</span><input id="bq-subject" v-model="q.subject" /><span v-if="fieldErrors(err).subject" class="r-field-error">{{ fieldErrors(err).subject }}</span></label>
      <label class="r-field"><span>Message</span><textarea id="bq-message" v-model="q.message" rows="3"></textarea><span v-if="fieldErrors(err).message" class="r-field-error">{{ fieldErrors(err).message }}</span></label>
      <div class="r-form-actions"><button type="submit" class="r-btn r-primary">Send query</button><button type="button" class="r-btn r-ghost" @click="asking = false">Cancel</button></div>
    </form>
    <section v-if="queries.data.value?.items?.length" class="r-card r-flush r-section"><div class="r-card-head"><h2>Billing queries</h2></div>
      <ul class="r-actions-list"><li v-for="x in queries.data.value.items" :key="x.id"><span>{{ x.subject }}<br><span class="r-xs r-muted">{{ when(x.created_at) }} · {{ x.created_by }}</span></span><span class="r-badge">{{ x.status }}</span></li></ul></section>
  </div>
</template>
<style>.r-h3{font-size:18px;margin:0 0 8px}</style>

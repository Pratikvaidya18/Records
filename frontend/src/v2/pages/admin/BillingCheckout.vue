<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-BILL-04 Checkout (buy credits or a credits plan): POST
// /billing/credits/quote (proforma) and /billing/credits/checkout with an
// Idempotency-Key. TEST MODE: no real payment is taken.
import {ref, reactive, computed, onMounted, watch} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import BillingHead from './BillingHead.vue';
import {api, newIdempotencyKey} from '../../api.js';
import {route} from '../../router.js';
import {money} from '../../constants.js';
import {fieldErrors, credits, useLoader} from '../../components/admin/adminUi.js';

const w = useLoader(() => api('/billing/wallet'));
const settings = useLoader(() => api('/billing/settings'));
const f = reactive({kind: route.query.kind === 'plan' ? 'plan' : 'sku', sku_id: '', quantity: 1, plan_id: typeof route.query.plan === 'string' ? route.query.plan : '', months: 1,
  gstin: '', billing_address: '', payment_method: 'test_card', po_number: '', cost_centre: ''});
const quote = ref(null);
const qErr = ref(null);
const err = ref(null);
const result = ref(null);
const busy = ref(false);
const key = ref(newIdempotencyKey());
const fe = computed(() => fieldErrors(err.value || qErr.value));
onMounted(async () => {
  await Promise.all([w.run(), settings.run()]);
  const s = settings.data.value?.settings || {};
  Object.assign(f, {gstin: s.gstin || '', billing_address: s.billing_address || '', po_number: s.default_po || '', cost_centre: s.default_cost_centre || ''});
  if (!f.sku_id) f.sku_id = w.data.value?.skus?.[0]?.id || '';
  if (!f.plan_id) f.plan_id = w.data.value?.credit_plans?.[0]?.id || '';
  refresh();
});
let t = null;
watch(f, () => { key.value = newIdempotencyKey(); result.value = null; clearTimeout(t); t = setTimeout(refresh, 250); });
async function refresh() {
  qErr.value = null;
  try { quote.value = (await api('/billing/credits/quote', {method: 'POST', body: {...f, quantity: Number(f.quantity), months: Number(f.months)}})).quote; }
  catch (e) { quote.value = null; qErr.value = e; }
}
async function pay() {
  if (busy.value) return;
  busy.value = true; err.value = null; result.value = null;
  try {
    result.value = await api('/billing/credits/checkout', {method: 'POST', headers: {'Idempotency-Key': key.value}, body: {...f, quantity: Number(f.quantity), months: Number(f.months)}});
    key.value = newIdempotencyKey();
    window.dispatchEvent(new Event('records:notifications'));
  } catch (e) { err.value = e; if (e.status && e.status < 500) key.value = newIdempotencyKey(); }
  finally { busy.value = false; }
}
const printProforma = () => window.print();
</script>
<template>
  <div class="r-adm-checkout">
    <BillingHead title="Checkout" lead="Buy a credit pack or a credits plan. The proforma updates as you choose; payment runs in TEST MODE." />
    <ApiAlert :error="err || w.error.value" @dismiss="err = null" />
    <div v-if="result" class="r-alert r-ok" role="status" data-test="checkout-result"><div><strong>Payment succeeded (TEST MODE).</strong> Invoice {{ result.invoice.number }} · {{ money(result.invoice.total) }}. {{ result.invoice.kind === 'credit_plan' ? 'Your credits plan is active.' : credits(result.invoice.credits) + ' credits added.' }} Available now: {{ credits(result.wallet.available) }}.
      <RLink to="/records/workspace/billing/invoices">Invoices</RLink> · <RLink to="/records/workspace/billing/wallet">Wallet</RLink></div></div>
    <div class="r-grid-2">
      <form class="r-card r-raised" aria-label="Checkout" novalidate @submit.prevent="pay">
        <fieldset><legend class="r-label">What to buy</legend>
          <div class="r-checks"><label class="r-check"><input v-model="f.kind" type="radio" value="sku" /> Credit pack</label><label class="r-check"><input v-model="f.kind" type="radio" value="plan" /> Credits plan</label></div></fieldset>
        <div class="r-form-grid r-section-sm">
          <template v-if="f.kind === 'sku'">
            <label class="r-field"><span>Credit pack (SKU)</span><select id="co-sku" v-model="f.sku_id"><option v-for="s in w.data.value?.skus || []" :key="s.id" :value="s.id">{{ s.name }} — {{ money(s.price) }}</option></select><span v-if="fe.sku_id" class="r-field-error">{{ fe.sku_id }}</span></label>
            <label class="r-field"><span>Quantity</span><input id="co-qty" v-model="f.quantity" type="number" min="1" max="20" /><span v-if="fe.quantity" class="r-field-error">{{ fe.quantity }}</span></label>
          </template>
          <template v-else>
            <label class="r-field"><span>Credits plan</span><select id="co-plan" v-model="f.plan_id"><option v-for="p in w.data.value?.credit_plans || []" :key="p.id" :value="p.id">{{ p.name }} — {{ money(p.monthly_price) }}/month, {{ credits(p.included_credits) }} credits</option></select><span v-if="fe.plan_id" class="r-field-error">{{ fe.plan_id }}</span></label>
            <label class="r-field"><span>Months (paid now, no auto-renewal)</span><input id="co-months" v-model="f.months" type="number" min="1" max="12" /><span v-if="fe.months" class="r-field-error">{{ fe.months }}</span></label>
          </template>
          <label class="r-field"><span>GSTIN (optional)</span><input id="co-gstin" v-model="f.gstin" maxlength="15" autocomplete="off" :aria-invalid="fe.gstin ? 'true' : null" /><span v-if="fe.gstin" class="r-field-error">{{ fe.gstin }}</span></label>
          <label class="r-field"><span>PO number (optional)</span><input id="co-po" v-model="f.po_number" :aria-invalid="fe.po_number ? 'true' : null" /><span v-if="fe.po_number" class="r-field-error">{{ fe.po_number }}</span></label>
          <label class="r-field r-adm-wide"><span>Billing address</span><textarea id="co-addr" v-model="f.billing_address" rows="2"></textarea></label>
          <label class="r-field"><span>Payment method</span><select id="co-pay" v-model="f.payment_method"><option value="test_card">Test card</option><option value="test_upi">Test UPI</option><option value="test_netbanking">Test net banking</option></select></label>
        </div>
        <div class="r-form-actions"><button type="submit" class="r-btn r-primary r-lg" :disabled="busy || !quote">{{ busy ? 'Processing…' : quote ? `Pay ${money(quote.total)} now (TEST MODE)` : 'Pay now' }}</button></div>
      </form>
      <section class="r-card r-adm-proforma" aria-labelledby="pf-h" data-test="proforma">
        <div class="r-spread"><h2 id="pf-h" class="r-m0">Proforma</h2><button type="button" class="r-btn r-sm" :disabled="!quote" @click="printProforma">Download proforma</button></div>
        <ApiAlert :error="qErr && qErr.status !== 422 ? qErr : null" @dismiss="qErr = null" />
        <template v-if="quote">
          <p class="r-xs r-muted">{{ quote.label }}</p>
          <p class="r-small">Billed to <strong>{{ quote.buyer_name }}</strong><template v-if="quote.buyer_gstin"> · GSTIN {{ quote.buyer_gstin }}</template></p>
          <table class="r-table"><tbody>
            <tr v-for="(l, i) in quote.lines" :key="i"><td>{{ l.description }}<br><span class="r-xs r-muted">SAC {{ l.sac }} · {{ l.quantity }} × {{ money(l.unit_price) }}</span></td><td class="r-num">{{ money(l.amount) }}</td></tr>
            <tr><td>Subtotal</td><td class="r-num">{{ money(quote.subtotal) }}</td></tr>
            <template v-if="quote.gst.kind === 'inter'"><tr><td>IGST {{ quote.gst.rate_percent }}%</td><td class="r-num">{{ money(quote.gst.igst) }}</td></tr></template>
            <template v-else><tr><td>CGST</td><td class="r-num">{{ money(quote.gst.cgst) }}</td></tr><tr><td>SGST</td><td class="r-num">{{ money(quote.gst.sgst) }}</td></tr></template>
            <tr class="r-adm-total"><td><strong>Total</strong></td><td class="r-num"><strong>{{ money(quote.total) }}</strong></td></tr>
          </tbody></table>
          <p v-if="quote.credits" class="r-small">{{ quote.kind === 'credit_plan' ? `${credits(quote.credits)} credits included each month` : `${credits(quote.credits)} credits added to your wallet` }}.</p>
        </template>
        <p v-else-if="qErr" class="r-small r-err-text">Fix the highlighted fields to see the proforma.</p>
      </section>
    </div>
  </div>
</template>
<style>
.r-adm-wide{grid-column:1/-1}
.r-adm-total td{border-top:2px solid var(--r-rule-strong)}
.r-section-sm{margin-top:14px}
@media print{.r-app-frame .r-side,.r-topbar,.r-adm-checkout form,.r-atabs,.r-testmode~*:not(.r-grid-2){display:none!important}}
</style>

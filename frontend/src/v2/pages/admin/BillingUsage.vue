<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-BILL-03 Usage and consumption: GET /billing/usage.
import {ref, onMounted, computed} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import BillingHead from './BillingHead.vue';
import {api} from '../../api.js';
import {when, credits, useLoader} from '../../components/admin/adminUi.js';
const f = ref({type: '', from: '', to: ''});
const u = useLoader(() => api('/billing/usage?' + new URLSearchParams(Object.entries(f.value).filter(([, v]) => v))));
onMounted(() => u.run());
const d = computed(() => u.data.value);
const TYPE = {grant: 'Included credits', purchase: 'Purchase', reserve: 'Reserved', deduct: 'Deducted', release: 'Released', refund: 'Refunded', expire: 'Expired'};
</script>
<template>
  <div>
    <BillingHead title="Usage and consumption" :lead="d?.microcopy || 'Reserved credits release automatically if a job fails.'" />
    <form class="r-row r-adm-actfilter" aria-label="Usage filters" @submit.prevent="u.run()">
      <label class="r-field"><span>Transaction type</span><select v-model="f.type"><option value="">All</option><option v-for="(l, k) in TYPE" :key="k" :value="k">{{ l }}</option></select></label>
      <label class="r-field"><span>From period</span><input v-model="f.from" type="month" /></label>
      <label class="r-field"><span>To period</span><input v-model="f.to" type="month" /></label>
      <button type="submit" class="r-btn">Apply</button>
    </form>
    <ApiAlert :error="u.error.value" @dismiss="u.error.value = null" />
    <p v-if="u.loading.value && !d" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-if="d">
      <section class="r-card r-flush r-section" aria-labelledby="pk-h"><div class="r-card-head"><h2 id="pk-h">Register packs</h2></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Packs">
          <table class="r-table"><thead><tr><th scope="col">Date</th><th scope="col">Pack</th><th scope="col">Period</th><th scope="col" class="r-num">Attempted</th><th scope="col" class="r-num">Generated</th><th scope="col" class="r-num">Skipped / failed</th><th scope="col" class="r-num">Reserved</th><th scope="col" class="r-num">Deducted</th><th scope="col" class="r-num">Released</th><th scope="col" class="r-num">Refunded</th></tr></thead>
            <tbody><tr v-for="p in d.packs" :key="p.bundle_id"><td class="r-small r-nowrap">{{ when(p.at) }}</td><td><RLink :to="'/records/workspace/runs/' + p.bundle_id + '/preview'" class="r-mono r-xs">{{ p.bundle_id }}</RLink></td><td>{{ p.period }}</td>
              <td class="r-num">{{ p.registers_attempted }}</td><td class="r-num">{{ p.registers_generated }}</td><td class="r-num">{{ p.registers_skipped }}</td><td class="r-num">{{ credits(p.credits_reserved) }}</td><td class="r-num">{{ credits(p.credits_deducted) }}</td><td class="r-num">{{ credits(p.credits_released) }}</td><td class="r-num">{{ credits(p.credits_refunded) }}</td></tr>
              <tr v-if="!d.packs.length"><td colspan="10" class="r-empty">No credit-charged packs yet.</td></tr></tbody></table>
        </div></section>
      <section class="r-card r-flush r-section" aria-labelledby="tx-h"><div class="r-card-head"><h2 id="tx-h">Transactions</h2></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Credit transactions">
          <table class="r-table"><thead><tr><th scope="col">Date</th><th scope="col">Type</th><th scope="col" class="r-num">Credits</th><th scope="col">Details</th><th scope="col">Invoice</th><th scope="col" class="r-num">Available after</th></tr></thead>
            <tbody><tr v-for="t in d.transactions" :key="t.id"><td class="r-small r-nowrap">{{ when(t.at) }}</td><td>{{ TYPE[t.type] || t.type }}</td><td class="r-num">{{ t.type === 'reserve' ? '(' + credits(t.credits) + ')' : (t.credits > 0 ? '+' : '') + credits(t.credits) }}</td>
              <td class="r-small">{{ t.note }}<template v-if="t.items"> · {{ t.items }} item(s)</template><template v-if="t.bundle_id"> · <span class="r-mono r-xs">{{ t.bundle_id }}</span></template></td>
              <td class="r-small"><RLink v-if="t.invoice_id" to="/records/workspace/billing/invoices">{{ d.invoice_numbers[t.invoice_id] || 'invoice' }}</RLink></td><td class="r-num">{{ credits(t.available_after) }}</td></tr>
              <tr v-if="!d.transactions.length"><td colspan="6" class="r-empty">No transactions match.</td></tr></tbody></table>
        </div></section>
    </template>
  </div>
</template>
<style>.r-adm-actfilter{align-items:flex-end;flex-wrap:wrap;gap:10px;margin-bottom:14px}</style>

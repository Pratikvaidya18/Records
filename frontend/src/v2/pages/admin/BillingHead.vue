<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Shared head of the billing screens (CL-BILL-01..07): title, TEST MODE note, tabs.
import AdminTabs from '../../components/admin/AdminTabs.vue';
import {BILLING_TABS} from '../../admin-nav.js';
defineProps({title: {type: String, required: true}, lead: {type: String, default: ''}});
</script>
<template>
  <div class="r-page-head"><div><p class="r-eyebrow">Account · Billing</p><h1>{{ title }}</h1><p v-if="lead">{{ lead }}</p></div><slot /></div>
  <div class="r-testmode" role="note"><strong>Test mode – no real payment.</strong> Checkout creates test invoices, payments and credits only. Prices are illustrative.</div>
  <AdminTabs :tabs="BILLING_TABS" label="Billing areas" />
</template>

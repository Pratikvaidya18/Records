<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Frame for a company document screen: heading, company tabs, the
// load / validation / conflict / saved states, then the form (slot).
import ApiAlert from '../components/ApiAlert.vue';
import CompanyTabs from './CompanyTabs.vue';
defineProps({st: {type: Object, required: true}, eyebrow: {type: String, default: 'Organization'}, title: {type: String, required: true}, intro: {type: String, default: ''}});
defineEmits(['retry']);
</script>
<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">{{ eyebrow }}<template v-if="st.entity"> · {{ st.entity.name }}</template></p><h1>{{ title }}</h1><p v-if="intro">{{ intro }}</p></div>
      <slot name="actions" />
    </div>
    <CompanyTabs v-if="st.entity" :entity-id="st.entity.id" :name="st.entity.name" />
    <div v-if="st.fallback" class="r-alert r-warn" role="note"><span class="r-alert-icon" aria-hidden="true">!</span><div>That company was not found or is not yours to see. Showing {{ st.entity?.name }}.</div></div>
    <ApiAlert :error="st.error" @dismiss="st.error = null" />
    <div v-if="st.error && !st.entity" class="r-row"><button type="button" class="r-btn" @click="$emit('retry')">Try again</button></div>
    <div v-if="st.errs.length" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div><strong>Not saved. Your entries are kept.</strong><ul class="o-errlist"><li v-for="m in st.errs" :key="m">{{ m }}</li></ul></div></div>
    <p v-if="st.saved" class="r-alert r-ok" role="status">{{ st.saved }}</p>
    <p v-if="st.loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <slot v-else-if="st.entity" />
  </div>
</template>

<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Freshness of the statutory parameters a validation run used (workstream V):
// one badge per family and state, and a warning when the period validated
// starts after the data held.
import {computed} from 'vue';
import {FRESH_STATUS} from '../freshness.js';
const props = defineProps({items: {type: Array, default: () => []}});
const warnings = computed(() => props.items.filter(i => i.stale_for_period));
</script>

<template>
  <section v-if="items.length" class="r-card r-section" aria-labelledby="v-fresh-h" data-test="freshness-badges">
    <h2 id="v-fresh-h" class="r-h3">Data freshness of the parameters used</h2>
    <div v-if="warnings.length" class="r-alert r-warn r-small" role="alert" data-test="freshness-stale">
      <span class="r-alert-icon" aria-hidden="true">!</span>
      <div><strong>Some values may be out of date for this period.</strong>
        <ul class="r-m0"><li v-for="w in warnings" :key="w.id">{{ w.warning }}</li></ul></div>
    </div>
    <ul class="v-fb">
      <li v-for="i in items" :key="i.id" :data-test="'fresh-badge-' + i.id">
        <span class="r-badge" :class="FRESH_STATUS[i.status]?.cls">{{ FRESH_STATUS[i.status]?.label || i.status }}</span>
        <span class="r-small">{{ i.label }}</span>
        <span v-if="i.conflicts?.length" class="r-badge r-err" :title="i.conflicts.join(', ')">owner conflict</span>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.v-fb { list-style: none; padding: 0; margin: 8px 0 0; display: grid; gap: 6px; }
.v-fb li { display: flex; gap: 8px; align-items: baseline; flex-wrap: wrap; }
</style>

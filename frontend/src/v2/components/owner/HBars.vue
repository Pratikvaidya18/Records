<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// A horizontal bar list: one hue, value text beside every bar, hover title.
defineProps({rows: {type: Array, required: true}, label: {type: String, required: true}, unit: {type: String, default: ''}});
</script>
<template>
  <ul class="h-bars" :aria-label="label">
    <li v-for="r in rows" :key="r.name" :title="r.name + ': ' + r.value + (unit ? ' ' + unit : '')">
      <span class="h-bars-name">{{ r.name }}</span>
      <span class="h-bars-track" aria-hidden="true"><span class="h-bars-fill" :style="{width: Math.max(2, Math.round(100 * r.value / Math.max(1, ...rows.map(x => x.value)))) + '%'}"></span></span>
      <span class="h-bars-val">{{ r.value }}<template v-if="unit"> {{ unit }}</template></span>
    </li>
    <li v-if="!rows.length" class="r-small r-muted">Nothing to show.</li>
  </ul>
</template>
<style>
.h-bars{list-style:none;margin:0;padding:0;display:grid;gap:8px}
.h-bars li{display:grid;grid-template-columns:minmax(90px,40%) 1fr auto;gap:10px;align-items:center;font-size:14px}
.h-bars-name{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.h-bars-track{height:10px;background:var(--r-surface-2,#F1F2F4);border-radius:4px;overflow:hidden}
.h-bars-fill{display:block;height:100%;background:var(--r-orange,#D95616);border-radius:0 4px 4px 0}
.h-bars-val{font-variant-numeric:tabular-nums;color:var(--r-head)}
</style>

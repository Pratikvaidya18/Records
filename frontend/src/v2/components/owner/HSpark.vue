<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Single-series sparkline of stored scores (0–100). Hover shows the value of
// each point; the same numbers are listed beneath for screen readers.
import {computed} from 'vue';
const props = defineProps({points: {type: Array, required: true}}); // [{period, score}]
const W = 220, H = 56, pad = 6;
const xy = computed(() => props.points.map((p, i) => ({...p, x: pad + (props.points.length < 2 ? (W - 2 * pad) / 2 : i * (W - 2 * pad) / (props.points.length - 1)), y: H - pad - (p.score / 100) * (H - 2 * pad)})));
</script>
<template>
  <figure class="h-spark">
    <svg :viewBox="`0 0 ${W} ${H}`" :width="W" :height="H" role="img" :aria-label="'Score trend: ' + points.map(p => p.period + ' ' + p.score).join(', ')">
      <line :x1="pad" :x2="W - pad" :y1="H - pad" :y2="H - pad" stroke="#E1E4E8" stroke-width="1" />
      <polyline v-if="xy.length > 1" :points="xy.map(p => p.x + ',' + p.y).join(' ')" fill="none" stroke="#D95616" stroke-width="2" stroke-linejoin="round" />
      <g v-for="p in xy" :key="p.period"><circle :cx="p.x" :cy="p.y" r="4" fill="#D95616" stroke="#fff" stroke-width="2"><title>{{ p.period }}: {{ p.score }}</title></circle><circle :cx="p.x" :cy="p.y" r="12" fill="transparent"><title>{{ p.period }}: {{ p.score }}</title></circle></g>
    </svg>
    <figcaption class="r-xs r-muted">{{ points.map(p => p.period + ': ' + p.score).join(' · ') }}</figcaption>
  </figure>
</template>
<style>.h-spark{margin:0}.h-spark svg{display:block;max-width:100%}</style>

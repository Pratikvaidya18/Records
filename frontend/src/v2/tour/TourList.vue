<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Every enabled tour with a Start button (Help).
import {computed, onMounted} from 'vue';
import {startTour} from './engine.js';
import {loadTours, availableTours, tourConfig} from './tours.js';

onMounted(() => { loadTours(); });
const tours = computed(() => { void tourConfig.published; return availableTours(); });
</script>

<template>
  <ul class="r-tour-list" data-test="tour-list">
    <li v-for="t in tours" :key="t.id" class="r-tour-item">
      <div><strong>{{ t.title }}</strong><span v-if="t.area" class="r-badge">{{ t.area }}</span><p class="r-small r-muted">{{ t.summary }} <span class="r-nowrap">{{ t.steps.length }} steps.</span></p></div>
      <button type="button" class="r-btn r-sm" :class="{'r-primary': t.id === 'end-to-end'}" :data-test="'tour-start-' + t.id" @click="startTour(t.id)">{{ t.id === 'end-to-end' ? 'Take the tour' : 'Start' }}</button>
    </li>
  </ul>
</template>

<style>
.r-tour-list{list-style:none;margin:0;padding:0;display:flex;flex-direction:column;gap:10px}
.r-tour-item{display:flex;align-items:center;justify-content:space-between;gap:10px 16px;flex-wrap:wrap;padding:12px 14px;border:1px solid var(--r-rule);border-radius:12px;background:#fff}
.r-tour-item>div{flex:1 1 260px;min-width:0}
.r-tour-item strong{margin-right:8px}
.r-tour-item p{margin:4px 0 0}
</style>

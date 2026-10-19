<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Standalone pages for the owner-sitemap screens B builds inside the run
// (CL-RUN-05 upload intake, CL-RUN-08..12 fact views): the same components
// as the run steps, with a dataset picker.
import {computed, onMounted} from 'vue';
import MappingStep from '../../components/review/MappingStep.vue';
import FactsStep from '../../components/review/FactsStep.vue';
import RLink from '../../components/RLink.vue';
import {SCREENS, P} from '../../nav.js';
import {route} from '../../router.js';
import {store, run, setRunDataset, refreshDatasets, refreshLocations} from '../../store.js';

const props = defineProps({kind: {type: String, required: true}, tab: {type: String, default: ''}});
const s = computed(() => SCREENS[route.name] || {});
onMounted(() => { Promise.allSettled([refreshDatasets(), refreshLocations()]); });
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">{{ kind === 'intake' ? 'Prepare' : 'Facts' }}</p><h1>{{ s.title }}</h1><p>{{ s.goal }}</p></div>
      <RLink :to="P.run(kind === 'intake' ? 'mapping' : 'facts')" class="r-btn">Open in the run</RLink>
    </div>
    <label v-if="kind === 'facts'" class="r-field" style="max-width:420px"><span class="r-label">Dataset</span>
      <select :value="run.datasetId" @change="setRunDataset($event.target.value)"><option v-for="d in store.datasets || []" :key="d.id" :value="d.id">{{ d.name }}</option></select></label>
    <MappingStep v-if="kind === 'intake'" />
    <FactsStep v-else :key="tab" :initial-tab="tab" />
  </div>
</template>

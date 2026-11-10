<script setup>
// Download centre: bulk registers by period, act and location. The ZIP is the
// same pack the inspection builder produces.
import {onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import BundleBuilder from '../components/BundleBuilder.vue';
import {seedRun, refreshDatasets, refreshLocations} from '../store.js';
import {route} from '../router.js';
import {P} from '../nav.js';

seedRun(route.query);
onMounted(() => { Promise.allSettled([refreshDatasets(), refreshLocations()]); });
</script>

<template>
  <div>
    <div class="r-page-head">
      <div>
        <p class="r-eyebrow">Records</p>
        <h1>Download centre</h1>
        <p>Choose the period, the acts and the locations. The pack is a ZIP of the registers filled from your data, with an index. Missing facts are listed, never invented.</p>
      </div>
      <RLink :to="P.repository" class="r-btn">Earlier packs</RLink>
    </div>
    <p class="r-alert r-info r-small" role="note">Filter by period, act and location. One register is still available from the register itself. A bulk pack goes here.</p>
    <BundleBuilder />
  </div>
</template>

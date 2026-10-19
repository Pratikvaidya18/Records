<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-INS-04 Trends and hotspots: month-over-month scores from stored
// snapshots only, and the locations with most open critical/high findings.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import HSpark from '../../components/owner/HSpark.vue';
import {api, HP} from '../../ownerH.js';
const data = ref(null), error = ref(null), loading = ref(true);
onMounted(async () => { try { data.value = await api('/insights/trends'); } catch (e) { error.value = e; } finally { loading.value = false; } });
const series = computed(() => data.value?.series || []);
const locNames = computed(() => [...new Set(series.value.flatMap(s => Object.keys(s.locations || {})))].sort());
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Insights</p><h1>Trends and hotspots</h1><p>Month-over-month scores and risk hotspots from stored score snapshots only.</p></div><RLink :to="HP.score" class="r-btn">Compliance score</RLink></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <div v-else-if="!series.length" class="r-card r-empty"><strong>No stored scores yet</strong>Compute the <RLink :to="HP.score">compliance score</RLink>; each month appears here once it is stored.</div>
    <template v-else>
      <p class="r-xs r-muted">{{ data.note }}</p>
      <section v-if="series[0].company !== undefined" class="r-card r-section" aria-labelledby="tr-c"><h2 id="tr-c">Company score by month</h2><HSpark :points="series.map(s => ({period: s.period, score: s.company}))" /></section>
      <section class="r-card r-flush r-section" aria-labelledby="tr-t"><div class="r-card-head"><h2 id="tr-t">Month over month</h2></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Scores by month"><table class="r-table"><thead><tr><th scope="col">Period</th><th v-if="series[0].company !== undefined" scope="col" class="r-num">Company</th><th v-if="series[0].company !== undefined" scope="col" class="r-num">Change</th><th v-if="series[0].company !== undefined" scope="col" class="r-num">Critical / high open</th><th v-for="l in locNames" :key="l" scope="col" class="r-num">{{ l }}</th></tr></thead>
          <tbody><tr v-for="s in series" :key="s.period"><td>{{ s.period }}</td><td v-if="s.company !== undefined" class="r-num"><strong>{{ s.company }}</strong></td><td v-if="s.company !== undefined" class="r-num">{{ s.delta === undefined ? '—' : (s.delta >= 0 ? '+' : '') + s.delta }}</td><td v-if="s.company !== undefined" class="r-num">{{ s.critical }} / {{ s.high }}</td><td v-for="l in locNames" :key="l" class="r-num">{{ s.locations?.[l] ?? '—' }}</td></tr></tbody></table></div></section>
      <section class="r-card r-flush r-section" aria-labelledby="tr-h"><div class="r-card-head"><h2 id="tr-h">Risk hotspots</h2></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Risk hotspots"><table class="r-table"><thead><tr><th scope="col">Location</th><th scope="col" class="r-num">Latest score</th><th scope="col" class="r-num">Months below 75</th><th scope="col" class="r-num">Critical (all months)</th><th scope="col" class="r-num">High (all months)</th></tr></thead>
          <tbody><tr v-for="h in data.hotspots" :key="h.location_id"><td>{{ h.location_name }}</td><td class="r-num">{{ h.latest }}</td><td class="r-num">{{ h.periods_below_75 }}</td><td class="r-num">{{ h.open_critical }}</td><td class="r-num">{{ h.open_high }}</td></tr></tbody></table></div></section>
    </template>
  </div>
</template>

<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Coverage page: how current the minimum-wage tables are per state (public
// freshness registry, no tenant data).
import {ref, computed, onMounted} from 'vue';
import {FRESH_STATUS, getPublicFreshness} from '../freshness.js';
const props = defineProps({filter: {type: String, default: ''}});
const data = ref(null), error = ref('');
onMounted(async () => { try { data.value = await getPublicFreshness({family: 'min_wage'}); } catch (e) { error.value = e.message; } });
const items = computed(() => (data.value?.items || []).filter(i => !props.filter || i.jurisdiction.toLowerCase().includes(props.filter.toLowerCase())));
</script>

<template>
  <section class="r-card r-flush r-section" aria-labelledby="r-cov-fresh" data-test="coverage-freshness">
    <div class="r-card-head"><h2 id="r-cov-fresh">Minimum wages: data freshness</h2><span v-if="data" class="r-badge">{{ items.length }}</span></div>
    <p v-if="error" class="r-small r-muted v-pad">{{ error }}</p>
    <p v-else-if="!data" class="r-small v-pad" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <div v-else class="r-table-wrap">
      <table class="r-table">
        <thead><tr><th scope="col">State / UT</th><th scope="col">Freshness</th><th scope="col">Status</th></tr></thead>
        <tbody>
          <tr v-for="i in items" :key="i.id"><td>{{ i.jurisdiction }}</td><td class="r-small">{{ i.label.replace(/^Minimum wages [^:]+: /, '') }}</td>
            <td><span class="r-badge" :class="FRESH_STATUS[i.status]?.cls">{{ FRESH_STATUS[i.status]?.label }}</span></td></tr>
        </tbody>
      </table>
    </div>
    <p v-if="data" class="r-xs r-muted v-pad">{{ data.note }} Stale means a revision was expected and Records holds no newer rates yet.</p>
  </section>
</template>

<style scoped>
.v-pad { padding: 0 16px 12px; }
</style>

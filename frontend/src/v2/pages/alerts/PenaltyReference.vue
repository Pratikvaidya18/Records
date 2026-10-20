<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-CAL-04 Penalty reference: provisions and penalties per obligation
// family, old law and Labour Code, each with its public sources. Reference
// material only; Records never computes a liability.
import {ref, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {getPenalties, VERIFY} from '../../alerts.js';

const data = ref(null), error = ref(null), family = ref(''), q = ref('');
async function load() { error.value = null; try { data.value = await getPenalties({family: family.value, q: q.value}); } catch (e) { error.value = e; } }
onMounted(() => { const f = new URLSearchParams(window.location.search).get('family'); if (f) family.value = f; load(); });
const famLabel = id => data.value?.families.find(f => f.id === id)?.label || id;
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Work</p><h1>Penalty reference</h1>
      <p>What the law provides when a register is not kept, a return is late, a notice is not displayed or a licence lapses. {{ VERIFY }}</p></div></div>
    <p class="r-alert r-warn r-small" role="note" data-test="penalty-disclaimer">{{ data?.disclaimer || 'Reference material, not legal advice.' }} Provenance: {{ data?.provenance || 'records_research_unverified' }}.</p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <form class="r-card r-section n-f" role="search" @submit.prevent="load">
      <label>Obligation family <select v-model="family" aria-label="Obligation family" @change="load"><option value="">All families</option><option v-for="f in data?.families || []" :key="f.id" :value="f.id">{{ f.label }}</option></select></label>
      <label>Search <input v-model="q" type="search" aria-label="Search penalties" placeholder="e.g. PF, CLRA, register"></label>
      <button type="submit" class="r-btn">Search</button>
    </form>
    <p v-if="!data && !error" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-if="data">
      <p v-if="!data.items.length" class="r-empty r-card">No entry matches.</p>
      <ul class="n-pen">
        <li v-for="e in data.items" :key="e.id" class="r-card n-entry" :data-test="'penalty-' + e.id">
          <p class="r-xs r-muted n-m0">{{ famLabel(e.family) }}</p>
          <h2 class="n-h">{{ e.obligation }}</h2>
          <dl class="n-kv">
            <template v-if="e.act_old"><dt>Old law</dt><dd>{{ e.act_old }}<template v-if="e.provision_old"> — {{ e.provision_old }}</template></dd></template>
            <template v-if="e.act_code"><dt>Labour Code</dt><dd>{{ e.act_code }}<template v-if="e.provision_code"> — {{ e.provision_code }}</template><template v-else> — section not confirmed</template></dd></template>
            <dt>Penalty</dt><dd><template v-if="e.penalty_summary">{{ e.penalty_summary }}</template><em v-else data-test="penalty-unsourced">No figure shown: {{ e.unsourced_reason }}</em></dd>
          </dl>
          <p class="r-small n-m0">{{ e.penalty_detail }}</p>
          <p class="r-xs n-src"><span class="r-muted">Sources:</span>
            <template v-if="e.sources.length"><a v-for="s in e.sources" :key="s.url" :href="s.url" target="_blank" rel="noopener noreferrer">{{ s.title }}</a></template>
            <span v-else>unsourced</span></p>
          <p class="r-xs r-muted n-m0"><span class="r-badge">{{ e.provenance }}</span> {{ e.verify }}</p>
        </li>
      </ul>
      <section class="r-card r-section" aria-labelledby="n-own"><h2 id="n-own">Owner's penalty matrix</h2>
        <p v-if="!data.owner_matrix.available" class="r-small r-muted">{{ data.owner_matrix.note }}</p>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Owner penalty matrix"><table class="r-table"><tbody>
          <tr v-for="(r, i) in data.owner_matrix.rows" :key="i"><td v-for="(v, k) in r" :key="k" class="r-xs"><span class="r-muted">{{ k }}:</span> {{ v }}</td></tr></tbody></table>
          <p class="r-xs r-muted">{{ data.owner_matrix.source }} · {{ data.owner_matrix.provenance }} · {{ data.owner_matrix.verify }}</p></div>
      </section>
      <p class="r-xs r-muted">Researched {{ data.researched_on }}. Next to overdue items the calendar shows only “possible exposure” with the provision; it never computes an amount for your organisation.</p>
    </template>
  </div>
</template>

<style scoped>
.n-f { display: flex; flex-wrap: wrap; gap: 12px; align-items: flex-end; }
.n-f label { display: flex; flex-direction: column; font-size: 0.85rem; gap: 4px; min-width: 0; }
.n-f select, .n-f input { max-width: 100%; }
.n-pen { list-style: none; padding: 0; margin: 0; display: grid; gap: 10px; }
.n-entry { padding: 12px 16px; }
.n-h { font-size: 1rem; margin: 2px 0 6px; overflow-wrap: anywhere; }
.n-kv { display: grid; grid-template-columns: max-content 1fr; gap: 4px 12px; margin: 0 0 6px; font-size: 0.85rem; }
.n-kv dt { font-weight: 600; }
.n-kv dd { margin: 0; overflow-wrap: anywhere; }
.n-src { display: flex; flex-wrap: wrap; gap: 4px 10px; margin: 6px 0; }
.n-src a { overflow-wrap: anywhere; }
.n-m0 { margin: 0; }
@media (max-width: 480px) { .n-kv { grid-template-columns: 1fr; } }
</style>

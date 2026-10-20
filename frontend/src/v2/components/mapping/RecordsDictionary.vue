<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Read-only view of the Records header dictionary (research, unverified):
// search with filters by kind, language and ambiguity, a match count and
// paging. Filtering is done server-side (GET /mapping/records-dictionary).
import {ref, watch, onMounted} from 'vue';
import {api} from '../../api.js';

const PAGE = 50;
const KINDS = [['', 'All kinds'], ['earning', 'Earnings'], ['deduction', 'Deductions'], ['attendance', 'Attendance and leave'], ['identity', 'Identity'], ['other', 'Totals, rates and payment']];
const q = ref('');
const kind = ref('');
const lang = ref('');
const amb = ref('');
const offset = ref(0);
const data = ref(null);
const failed = ref('');
let timer = null;

async function load() {
  const p = new URLSearchParams({limit: String(PAGE), offset: String(offset.value)});
  for (const [k, v] of [['q', q.value.trim()], ['kind', kind.value], ['lang', lang.value], ['ambiguous', amb.value]]) if (v) p.set(k, v);
  try { data.value = await api('/mapping/records-dictionary?' + p.toString()); failed.value = ''; } catch (e) { failed.value = e?.message || 'The dictionary could not be loaded.'; }
}
watch([kind, lang, amb], () => { offset.value = 0; load(); });
watch(q, () => { clearTimeout(timer); timer = setTimeout(() => { offset.value = 0; load(); }, 250); });
function page(d) { offset.value = Math.max(0, offset.value + d * PAGE); load(); }
onMounted(load);
</script>

<template>
  <section class="r-card r-flush" aria-labelledby="rd-h" data-test="records-dictionary">
    <div class="r-card-head"><h2 id="rd-h">Records header dictionary ({{ data?.total ?? 0 }})</h2><span class="r-badge r-warn">research, unverified</span></div>
    <div class="r-card-body r-stack">
      <p class="r-small r-muted">Column headers used by Indian payrolls, HRMS exports, muster rolls and statutory registers, with the field each one proposes. A match only proposes a field; it never decides statutory treatment. Ambiguous labels ask you to choose. Treatment hints are hints: verify them.</p>
      <div class="rv-form-row" role="search">
        <label class="r-field"><span class="r-label">Search</span><input type="search" v-model="q" maxlength="120" placeholder="e.g. Mahangai Bhatta, PT, hajri" aria-label="Search the Records dictionary" /></label>
        <label class="r-field"><span class="r-label">Kind</span><select v-model="kind" aria-label="Kind"><option v-for="k in KINDS" :key="k[0]" :value="k[0]">{{ k[1] }}</option></select></label>
        <label class="r-field"><span class="r-label">Language</span><select v-model="lang" aria-label="Language"><option value="">All languages</option><option v-for="(name, code) in data?.languages || {}" :key="code" :value="code">{{ name }} ({{ data?.counts?.by_language?.[code] ?? 0 }})</option></select></label>
        <label class="r-field"><span class="r-label">Ambiguity</span><select v-model="amb" aria-label="Ambiguity"><option value="">All entries</option><option value="1">Ambiguous only</option><option value="0">Unambiguous only</option></select></label>
      </div>
      <p v-if="failed" class="r-small r-err" role="alert">{{ failed }}</p>
      <p v-else-if="data" class="r-small" data-test="rd-count" aria-live="polite">{{ data.matched }} of {{ data.total }} entries match<span v-if="data.matched > PAGE">; showing {{ offset + 1 }}–{{ Math.min(offset + PAGE, data.matched) }}</span>.</p>
    </div>
    <div class="r-table-wrap rv-scroll" tabindex="0" role="region" aria-label="Records header dictionary entries">
      <table class="r-table">
        <thead><tr><th scope="col">Header</th><th scope="col">Records field</th><th scope="col">Concept</th><th scope="col">Kind</th><th scope="col">Language</th><th scope="col">Confidence</th><th scope="col">Hint and basis</th></tr></thead>
        <tbody>
          <tr v-if="data && !data.entries.length"><td colspan="7" class="r-muted r-small">No entries match.</td></tr>
          <tr v-for="e in data?.entries || []" :key="e.label" data-test="rd-row">
            <td>{{ e.display }}</td>
            <td class="r-mono r-xs"><span v-if="e.ambiguous" class="r-badge r-warn">ambiguous — choose</span> {{ e.ambiguous ? e.candidates.join(', ') : e.target }}</td>
            <td class="r-mono r-xs">{{ e.concept }}</td>
            <td>{{ e.kind }}</td>
            <td>{{ data.languages?.[e.lang] || e.lang }} · {{ e.script }}</td>
            <td>{{ e.confidence }}</td>
            <td class="r-xs">{{ e.note || '' }} {{ e.hint || '' }} <span class="r-muted">Basis: {{ e.basis }}</span></td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="data && data.matched > PAGE" class="r-card-body r-row">
      <button type="button" class="r-btn r-sm" :disabled="offset === 0" @click="page(-1)">Previous</button>
      <button type="button" class="r-btn r-sm" :disabled="offset + PAGE >= data.matched" @click="page(1)">Next</button>
    </div>
    <p v-if="data" class="r-xs r-muted r-card-body">{{ data.version }} · {{ data.provenance }} · source sha256 {{ data.source_sha256?.slice(0, 12) }}…</p>
  </section>
</template>

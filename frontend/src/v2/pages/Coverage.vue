<script setup>
import {ref, computed, onMounted, watch} from 'vue';
import RLink from '../components/RLink.vue';
import {fetchLibrary, summarise, REGIME_LABEL} from '../library.js';
import {actLabel, num} from '../constants.js';
import {session} from '../api.js';
import FreshnessPanel from '../components/FreshnessPanel.vue'; // workstream V

const data = ref(null);
const allActs = ref([]);
const error = ref('');
const loading = ref(false);
const actCode = ref('');
const regime = ref('');
const text = ref('');

async function load() {
  loading.value = true; error.value = '';
  try {
    data.value = summarise(await fetchLibrary({act_code: actCode.value, regime: regime.value}));
    if (!actCode.value && !regime.value) allActs.value = data.value.byAct.map(([a]) => a);
  } catch (e) {
    error.value = e.status === 401 ? 'The library needs a signed-in session on this server. Create a free account or sign in to browse it.' : e.message;
  } finally { loading.value = false; }
}
onMounted(load);
watch([actCode, regime], load);

const match = s => !text.value || s.toLowerCase().includes(text.value.toLowerCase());
const acts = computed(() => (data.value?.byAct || []).filter(([a]) => match(a + ' ' + actLabel(a))));
const states = computed(() => (data.value?.byState || []).filter(([s]) => match(s)));
const maxAct = computed(() => Math.max(1, ...acts.value.map(([, n]) => n)));
const maxState = computed(() => Math.max(1, ...states.value.map(([, n]) => n)));
</script>

<template>
  <div class="r-pub-inner r-cov">
    <div class="r-page-head r-cov-head">
      <div>
        <p class="r-eyebrow">Coverage</p>
        <h1>Formats in the library</h1>
        <p>Counts of source register, return and notice formats the library can render, by Act and by state. A format being in the library does not mean it applies to your establishment — Records checks applicability per location and period.</p>
      </div>
      <RLink :to="session.user ? '/records/workspace/repository?tab=library' : '/records/sign-up'" class="r-btn r-primary">{{ session.user ? 'Open the library' : 'Sign up to preview formats' }}</RLink>
    </div>

    <form class="r-card r-filters" role="search" @submit.prevent>
      <label class="r-field"><span>Filter by name</span><input v-model="text" type="search" placeholder="e.g. Karnataka or CLRA" aria-describedby="r-cov-count" /></label>
      <label class="r-field"><span>Act</span>
        <select v-model="actCode"><option value="">All Acts</option><option v-for="a in allActs" :key="a" :value="a">{{ actLabel(a) }}</option></select>
      </label>
      <label class="r-field"><span>Regime</span>
        <select v-model="regime"><option value="">Both regimes</option><option value="pre_code">{{ REGIME_LABEL.pre_code }}</option><option value="labour_code">{{ REGIME_LABEL.labour_code }}</option></select>
      </label>
      <p id="r-cov-count" class="r-small r-muted" role="status" aria-live="polite">
        <template v-if="loading"><span class="r-spinner" aria-hidden="true"></span> Loading…</template>
        <template v-else-if="data"><strong>{{ num(data.total) }}</strong> formats in library for this filter</template>
      </p>
    </form>

    <div v-if="error" class="r-alert r-warn" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div>{{ error }} <RLink to="/records/sign-up">Create free account</RLink> · <RLink to="/records/sign-in">Sign in</RLink></div></div>

    <div v-if="data" class="r-grid-2 r-section">
      <section class="r-card r-flush" aria-labelledby="r-by-act">
        <div class="r-card-head"><h2 id="r-by-act">By Act or Code</h2><span class="r-badge">{{ acts.length }}</span></div>
        <div class="r-table-wrap">
          <table class="r-table">
            <thead><tr><th scope="col">Act / Code</th><th scope="col" class="r-num">Formats</th><th scope="col" class="r-bar-col"><span class="r-sr">Share</span></th></tr></thead>
            <tbody>
              <tr v-for="[a, n] in acts" :key="a"><td>{{ actLabel(a) }} <span class="r-xs r-muted r-mono">{{ a }}</span></td><td class="r-num">{{ num(n) }}</td><td class="r-bar-col"><span class="r-bar" :style="{width: (n / maxAct * 100) + '%'}"></span></td></tr>
              <tr v-if="!acts.length"><td colspan="3" class="r-empty">No Act matches this filter.</td></tr>
            </tbody>
          </table>
        </div>
      </section>
      <section class="r-card r-flush" aria-labelledby="r-by-state">
        <div class="r-card-head"><h2 id="r-by-state">By state or UT</h2><span class="r-badge">{{ states.length }}</span></div>
        <div class="r-table-wrap">
          <table class="r-table">
            <thead><tr><th scope="col">State / UT</th><th scope="col" class="r-num">Formats</th><th scope="col" class="r-bar-col"><span class="r-sr">Share</span></th></tr></thead>
            <tbody>
              <tr v-for="[s, n] in states" :key="s"><td>{{ s }}</td><td class="r-num">{{ num(n) }}</td><td class="r-bar-col"><span class="r-bar" :style="{width: (n / maxState * 100) + '%'}"></span></td></tr>
              <tr v-if="!states.length"><td colspan="3" class="r-empty">No state matches this filter.</td></tr>
            </tbody>
          </table>
        </div>
      </section>
    </div>
    <FreshnessPanel :filter="text" />
    <p class="r-small r-muted r-section">States not listed have no state-specific format in the library yet; central forms are listed as “Central”. Sign up to preview any blank format rendered in its printed register layout.</p>
  </div>
</template>

<style>
.r-cov{padding-top:44px}
.r-cov-head p{max-width:720px}
.r-filters{display:grid;grid-template-columns:2fr 1.4fr 1fr 1.4fr;gap:16px;align-items:end;margin-bottom:16px}
.r-filters p{margin:0 0 10px}
@media (max-width:900px){.r-filters{grid-template-columns:repeat(2,minmax(0,1fr))}}
@media (max-width:560px){.r-filters{grid-template-columns:minmax(0,1fr)}}
.r-bar-col{width:32%}
.r-bar{display:block;height:8px;border-radius:999px;background:linear-gradient(90deg,#E9B5A6,var(--r-orange));min-width:4px;margin-top:7px}
</style>

<script setup>
import {ref, reactive, computed, onMounted, watch, onUnmounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {fetchLibrary, summarise, REGIME_LABEL, FORMAT_STATUS} from '../library.js';
import {actLabel, num, STATES, UNION_TERRITORIES} from '../constants.js';
import {route, setQuery} from '../router.js';

defineProps({embedded: {type: Boolean, default: false}});
const f = reactive({act_code: route.query.act_code || '', state: route.query.state || '', regime: route.query.regime || '', q: route.query.q || ''});
const result = ref(null);
const actOptions = ref([]);
const stateOptions = ref([]);
const error = ref(null);
const loading = ref(false);
const PAGE = 100;
const shown = ref(PAGE);
let seq = 0;

async function load() {
  const my = ++seq;
  loading.value = true; error.value = null;
  try {
    const body = await fetchLibrary({...f, q: f.q.trim()});
    if (my !== seq) return;            // a newer filter superseded this response
    result.value = summarise(body);
    shown.value = PAGE;
    if (!actOptions.value.length && !f.act_code) actOptions.value = result.value.byAct.map(([a]) => a).sort();
    if (!stateOptions.value.length && !f.state) stateOptions.value = result.value.byState.map(([s]) => s).sort();
  } catch (e) { if (my === seq) error.value = e; }
  finally { if (my === seq) loading.value = false; }
}
onMounted(load);
watch(() => [f.act_code, f.state, f.regime], () => { setQuery({...f}); load(); });
let t = null;
watch(() => f.q, () => { clearTimeout(t); t = setTimeout(() => { setQuery({...f}); load(); }, 300); });
onUnmounted(() => clearTimeout(t));
function clear() { f.act_code = ''; f.state = ''; f.regime = ''; f.q = ''; }
const active = computed(() => Object.values(f).some(Boolean));
const states = computed(() => stateOptions.value.length ? stateOptions.value : ['Central', ...STATES, ...UNION_TERRITORIES.map(u => u.value)]);
const rows = computed(() => (result.value?.formats || []).slice(0, shown.value));
</script>

<template>
  <div>
    <div v-if="!embedded" class="r-page-head">
      <div><h1>Format library</h1><p>Every register, return and notice format Records can render. Open one to see its columns, which of your data fills each, and a blank preview.</p></div>
    </div>
    <form class="r-card r-lib-filters" role="search" aria-label="Filter formats" @submit.prevent="load">
      <label class="r-field r-lib-q"><span>Search</span><input v-model="f.q" type="search" placeholder="Form code, title or rule, e.g. Form XIII" /></label>
      <label class="r-field"><span>Act</span><select v-model="f.act_code" aria-label="Act"><option value="">All Acts</option><option v-for="a in actOptions" :key="a" :value="a">{{ actLabel(a) }}</option></select></label>
      <label class="r-field"><span>State</span><select v-model="f.state" aria-label="State"><option value="">All states</option><option v-for="s in states" :key="s" :value="s">{{ s === 'New Delhi' ? 'Delhi (New Delhi)' : s }}</option></select></label>
      <label class="r-field"><span>Regime</span><select v-model="f.regime" aria-label="Regime"><option value="">Both</option><option value="pre_code">{{ REGIME_LABEL.pre_code }}</option><option value="labour_code">{{ REGIME_LABEL.labour_code }}</option></select></label>
      <button type="button" class="r-btn r-ghost" :disabled="!active" @click="clear">Clear filters</button>
    </form>
    <ApiAlert :error="error" @dismiss="error = null" />
    <section class="r-card r-flush r-section" aria-labelledby="r-lib-h">
      <div class="r-card-head">
        <h2 id="r-lib-h">Formats</h2>
        <p class="r-small r-muted r-m0" role="status" aria-live="polite"><span v-if="loading" class="r-spinner" aria-hidden="true"></span> <strong data-test="lib-count">{{ num(result?.formats.length ?? 0) }}</strong> formats in library{{ active ? ' for this filter' : '' }}</p>
      </div>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Formats table">
        <table class="r-table">
          <thead><tr><th scope="col">Form</th><th scope="col">Title</th><th scope="col">Act</th><th scope="col">State</th><th scope="col">Regime</th><th scope="col">Kind</th><th scope="col">Frequency</th><th scope="col">Status</th></tr></thead>
          <tbody>
            <tr v-for="e in rows" :key="e.id">
              <td class="r-nowrap"><RLink :to="'/records/workspace/library/' + encodeURIComponent(e.id)"><strong>{{ e.form_code || e.id }}</strong></RLink></td>
              <td>{{ e.title }}<br><span v-if="e.rule_ref" class="r-xs r-muted">{{ e.rule_ref }}</span></td>
              <td>{{ actLabel(e.act_code) }}</td>
              <td>{{ e.state }}</td>
              <td><span class="r-badge r-outline">{{ REGIME_LABEL[e.regime] || e.regime }}</span></td>
              <td>{{ e.kind }}</td><td>{{ e.frequency }}</td>
              <td><span class="r-badge" :class="FORMAT_STATUS[e.status]?.cls">{{ FORMAT_STATUS[e.status]?.label || e.status }}</span></td>
            </tr>
            <tr v-if="result && !rows.length"><td colspan="8" class="r-empty"><strong>No formats match</strong>Try clearing a filter.</td></tr>
          </tbody>
        </table>
      </div>
      <div v-if="result && result.formats.length > shown" class="r-pager">
        <span class="r-small">Showing {{ shown }} of {{ result.formats.length }}</span>
        <button type="button" class="r-btn r-sm" @click="shown += PAGE">Show {{ Math.min(PAGE, result.formats.length - shown) }} more</button>
      </div>
    </section>
  </div>
</template>

<style>
.r-lib-filters{display:grid;grid-template-columns:2fr 1.3fr 1.3fr 1fr auto;gap:14px;align-items:end}
@media (max-width:1024px){.r-lib-filters{grid-template-columns:repeat(2,minmax(0,1fr))}.r-lib-q{grid-column:1/-1}}
@media (max-width:520px){.r-lib-filters{grid-template-columns:minmax(0,1fr)}}
.r-m0{margin:0}
</style>

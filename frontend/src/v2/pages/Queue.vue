<script setup>
// HOME03 Work queue and history: every bundle (generation job) in this
// organisation with its server-reported status, filterable, with a way to
// resume the right step; plus the latest validation in this session.
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {route, setQuery} from '../router.js';
import {store, refreshBundles, byNewest} from '../store.js';
import {P, can} from '../nav.js';
import {BUNDLE_STATUS, INSPECTIONS, periodLabel, dateLabel, actLabel} from '../constants.js';

const error = ref(null);
const loading = ref(true);
const status = ref(typeof route.query.status === 'string' ? route.query.status : '');
const q = ref(typeof route.query.q === 'string' ? route.query.q : '');
onMounted(async () => { try { await refreshBundles(); } catch (e) { error.value = e; } finally { loading.value = false; } });

const ACTION = {
  failed: 'Generation failed: fix the data and generate again',
  partial: 'Some registers failed: review the failed items',
  running: 'Generating', queued: 'Queued',
  done: 'Ready to preview and download',
};
const all = computed(() => byNewest(store.bundles));
const shown = computed(() => all.value.filter(b => (!status.value || b.status === status.value || (status.value === 'running' && b.status === 'queued'))
  && (!q.value || b.id.toLowerCase().includes(q.value.toLowerCase()))));
const needs = computed(() => all.value.filter(b => b.status === 'failed' || b.status === 'partial').length);
const counts = computed(() => all.value.reduce((m, b) => (m[b.status] = (m[b.status] || 0) + 1, m), {}));
const v = computed(() => store.lastValidation);
function apply() { setQuery({status: status.value, q: q.value}); }
const periodText = b => !b.request?.period_from ? '—' : b.request.period_from === b.request.period_to ? periodLabel(b.request.period_from) : periodLabel(b.request.period_from) + ' → ' + periodLabel(b.request.period_to);
const stepFor = b => TERMINAL.has(b.status) ? P.bundle(b.id) : P.processing(b.id);
const TERMINAL = new Set(['done', 'partial', 'failed']);
const presetLabel = v => INSPECTIONS.find(i => i.value === v)?.label || v;
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Work</p><h1>Work queue and history</h1><p>Every register run (bundle) in this organisation, with its status as reported by the server.</p></div>
      <RLink v-if="can('output.create')" :to="P.run('context')" class="r-btn r-primary">New register run</RLink>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <form class="r-card r-queue-filters" role="search" aria-label="Filter the work queue" @submit.prevent="apply" @change="apply">
      <label class="r-field"><span>Search</span><input v-model="q" type="search" placeholder="Bundle id" @input="apply" /></label>
      <label class="r-field"><span>Status</span><select v-model="status" aria-label="Status"><option value="">Any status ({{ all.length }})</option><option v-for="(s, k) in BUNDLE_STATUS" :key="k" :value="k">{{ s.label }} ({{ counts[k] || 0 }})</option></select></label>
      <label class="r-check r-q-assigned" title="Work items are not assigned to people in this build."><input type="checkbox" disabled /> Assigned to me <span class="r-xs r-muted">(not available: no per-person assignment yet)</span></label>
    </form>
    <p class="r-small r-muted r-section-sm" data-test="queue-count">{{ shown.length }} of {{ all.length }} runs<template v-if="needs"> · <span class="r-badge r-err">{{ needs }} need action</span></template></p>

    <section class="r-card r-flush" aria-labelledby="r-q-h">
      <div class="r-card-head"><h2 id="r-q-h">Runs</h2></div>
      <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <div v-else-if="!all.length" class="r-empty"><strong>No runs yet</strong><RLink v-if="can('output.create')" :to="P.run('context')">Start a register run</RLink></div>
      <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Work queue">
        <table class="r-table">
          <thead><tr><th scope="col">Run</th><th scope="col">Period</th><th scope="col">Scope</th><th scope="col">Status</th><th scope="col" class="r-num">Done / total</th><th scope="col">Next</th><th scope="col">Created</th></tr></thead>
          <tbody>
            <tr v-for="b in shown" :key="b.id">
              <td><RLink :to="stepFor(b)" class="r-mono">{{ b.id }}</RLink></td>
              <td>{{ periodText(b) }}</td>
              <td class="r-small">{{ b.request?.inspection ? presetLabel(b.request.inspection) : 'All formats' }}<template v-if="b.request?.act_codes?.length"> · {{ b.request.act_codes.map(actLabel).join(', ') }}</template><template v-if="b.request?.zones?.length"> · zones {{ b.request.zones.join(', ') }}</template></td>
              <td><span class="r-badge" :class="BUNDLE_STATUS[b.status]?.cls">{{ BUNDLE_STATUS[b.status]?.label || b.status }}</span></td>
              <td class="r-num">{{ b.done ?? '—' }} / {{ b.total ?? '—' }}</td>
              <td class="r-small">{{ ACTION[b.status] || '' }}</td>
              <td class="r-small">{{ dateLabel(b.created_at) }}</td>
            </tr>
            <tr v-if="!shown.length"><td colspan="7" class="r-empty">No runs match these filters.</td></tr>
          </tbody>
        </table>
      </div>
    </section>

    <section class="r-card r-section" aria-labelledby="r-q-v">
      <h2 id="r-q-v">Validation</h2>
      <p class="r-xs r-muted">Validation runs are not stored on the server in this build, so only the latest run in this browser session is shown.</p>
      <p v-if="!v" class="r-small"><strong>No validation run in this session.</strong> <RLink :to="P.run('validation')">Run mandatory checks</RLink></p>
      <p v-else class="r-small"><span class="r-badge" :class="v.blocking ? 'r-err' : 'r-ok'">{{ v.blocking ? v.blocking + ' blocking' : 'No blocking findings' }}</span> {{ v.findings }} findings · {{ v.periods.map(periodLabel).join(', ') }} · <RLink :to="P.run('validation')">Open mandatory checks</RLink></p>
    </section>
  </div>
</template>

<style>
.r-queue-filters{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,220px) minmax(0,auto);gap:12px;align-items:end}
@media (max-width:1440px){.r-queue-filters{grid-template-columns:minmax(0,1fr) minmax(0,220px)}.r-queue-filters .r-q-assigned{grid-column:1/-1}}
@media (max-width:760px){.r-queue-filters{grid-template-columns:minmax(0,1fr)}}
.r-q-assigned{align-self:center}
.r-section-sm{margin:12px 0}
</style>

<script setup>
// Rule & form builder (read-only in this build): format library bindings,
// effective-dated parameters with provenance and the regime for a period.
// Publishing is disabled with the reason stated.
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import ProvBadge from '../components/ProvBadge.vue';
import {api} from '../api.js';
import {fetchLibrary, summarise, REGIME_LABEL, FORMAT_STATUS} from '../library.js';
import {actLabel, num, monthOf, todayISO, periodLabel, dateLabel} from '../constants.js';

defineProps({embedded: {type: Boolean, default: false}});
const PUBLISH_REASON = 'requires an independent platform reviewer — not available in this build';
const date = ref(todayISO());
const period = ref(monthOf());
const params = ref(null);
const regime = ref(null);
const lib = ref(null);
const libStatus = ref({});
const errors = ref({});
const busy = ref({});

async function loadParams() {
  busy.value.params = true; errors.value.params = null;
  try { params.value = await api('/parameters?date=' + encodeURIComponent(date.value)); } catch (e) { errors.value.params = e; }
  finally { busy.value.params = false; }
}
async function loadRegime() {
  busy.value.regime = true; errors.value.regime = null;
  try { regime.value = await api('/regime?period=' + encodeURIComponent(period.value)); } catch (e) { errors.value.regime = e; }
  finally { busy.value.regime = false; }
}
async function loadLibrary() {
  try {
    const body = await fetchLibrary();
    lib.value = summarise(body);
    libStatus.value = lib.value.formats.reduce((m, f) => (m[f.status] = (m[f.status] || 0) + 1, m), {});
  } catch (e) { errors.value.lib = e; }
}
onMounted(() => { loadParams(); loadRegime(); loadLibrary(); });
const paramRows = computed(() => Array.isArray(params.value?.parameters) ? params.value.parameters : []);
</script>

<template>
  <div>
    <div v-if="!embedded" class="r-page-head">
      <div><p class="r-eyebrow">Rule &amp; form builder</p><h1>Rules with a review trail</h1><p>What the engine uses today: format bindings, effective-dated parameters and the regime per wage period — each with where it comes from.</p></div>
      <div class="r-dl-box">
        <button type="button" class="r-btn r-primary" disabled aria-describedby="r-pub-why">Publish a rule version</button>
        <span id="r-pub-why" class="r-xs r-muted">Publishing {{ PUBLISH_REASON }}.</span>
      </div>
    </div>
    <p v-if="!embedded" class="r-alert r-warn" role="note"><span class="r-alert-icon" aria-hidden="true">!</span><span><strong>Read-only.</strong> Authoring and publishing {{ PUBLISH_REASON }}. Nothing on this page changes a rule or a format.</span></p>

    <div class="r-rules-grid">
      <section class="r-card" aria-labelledby="r-reg-h">
        <h2 id="r-reg-h">Regime for a wage period</h2>
        <form class="r-row" @submit.prevent="loadRegime" aria-label="Regime period">
          <label class="r-field"><span>Period</span><input v-model="period" type="month" required /></label>
          <button type="submit" class="r-btn" :disabled="busy.regime">Check</button>
        </form>
        <ApiAlert :error="errors.regime" @dismiss="errors.regime = null" />
        <template v-if="regime">
          <p class="r-plan-now" data-test="regime"><span class="r-badge r-accent">{{ REGIME_LABEL[regime.regime] || regime.regime }}</span> for {{ periodLabel(regime.period) }}</p>
          <dl v-if="regime.commencement" class="r-facts">
            <div><dt>Labour Codes in force from</dt><dd>{{ dateLabel(regime.commencement.date) }}</dd></div>
            <div><dt>Source</dt><dd class="r-small"><ProvBadge :rule="regime.commencement.provenance" /> {{ regime.commencement.provenance?.source }}</dd></div>
          </dl>
          <p v-if="regime.commencement?.provenance?.note" class="r-xs r-muted">{{ regime.commencement.provenance.note }}</p>
        </template>
      </section>

      <section class="r-card" aria-labelledby="r-fmt-h">
        <h2 id="r-fmt-h">Format bindings</h2>
        <ApiAlert :error="errors.lib" @dismiss="errors.lib = null" />
        <template v-if="lib">
          <p class="r-small"><strong>{{ num(lib.total) }}</strong> formats in library across <strong>{{ lib.acts }}</strong> Acts.</p>
          <ul class="r-small r-bind-list">
            <li v-for="(s, k) in FORMAT_STATUS" :key="k"><span class="r-badge" :class="s.cls">{{ s.label }}</span> {{ num(libStatus[k] || 0) }}</li>
          </ul>
          <p class="r-xs r-muted">Each format lists its printed columns and the data field bound to each; unbound columns render blank and are reported as missing facts.</p>
          <ul class="r-small r-bind-acts"><li v-for="[a, n] in lib.byAct.slice(0, 8)" :key="a">{{ actLabel(a) }} · {{ num(n) }}</li></ul>
        </template>
        <p v-else-if="!errors.lib" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
        <RLink to="/records/workspace/repository?tab=library" class="r-btn r-sm">Open the format library</RLink>
      </section>
    </div>

    <section class="r-card r-flush r-section" aria-labelledby="r-par-h">
      <div class="r-card-head">
        <h2 id="r-par-h">Parameters in effect</h2>
        <form class="r-row" @submit.prevent="loadParams" aria-label="Parameters date">
          <label class="r-field r-inline"><span>On</span><input v-model="date" type="date" required /></label>
          <button type="submit" class="r-btn r-sm" :disabled="busy.params">Show</button>
        </form>
      </div>
      <ApiAlert :error="errors.params" @dismiss="errors.params = null" />
      <p v-if="params?.note" class="r-xs r-muted r-card-body">{{ params.note }}</p>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Parameters">
        <table class="r-table">
          <thead><tr><th scope="col">Parameter</th><th scope="col" class="r-num">Value</th><th scope="col">Effective from</th><th scope="col">Provenance</th></tr></thead>
          <tbody>
            <tr v-for="p in paramRows" :key="p.key + p.effective_from"><td><code>{{ p.key }}</code></td><td class="r-num">{{ p.value }}</td><td>{{ p.effective_from || '—' }}</td><td><ProvBadge :rule="p.provenance" /> <span class="r-xs r-muted">{{ p.provenance?.source }}</span></td></tr>
            <tr v-if="params && !paramRows.length"><td colspan="4" class="r-empty">No parameters reported for this date.</td></tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

<style>
.r-rules-grid{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:16px;margin-top:16px}
@media (max-width:900px){.r-rules-grid{grid-template-columns:minmax(0,1fr)}}
.r-bind-list,.r-bind-acts{list-style:none;padding:0;display:flex;flex-wrap:wrap;gap:8px 16px}
.r-inline{flex-direction:row;align-items:center;gap:8px}
.r-plan-now{font-size:18px;font-weight:700;display:flex;gap:10px;align-items:center;flex-wrap:wrap}
.r-dl-box{display:flex;flex-direction:column;align-items:flex-end;gap:4px;max-width:300px;text-align:right}
@media (max-width:640px){.r-dl-box{align-items:flex-start;text-align:left}}
.r-facts{display:grid;grid-template-columns:1fr 1fr;gap:10px 16px;margin-bottom:12px}
.r-facts dt{font-size:var(--r-fs-xs);color:var(--r-text-2);font-weight:600}
</style>

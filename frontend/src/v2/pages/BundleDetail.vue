<script setup>
import {ref, computed, onMounted, onUnmounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api, downloadFile} from '../api.js';
import {route} from '../router.js';
import {refreshLocations, locationName, store} from '../store.js';
import {BUNDLE_STATUS, TERMINAL_BUNDLE, actLabel, periodLabel} from '../constants.js';

const POLL_MS = 1500;
const id = route.params.id;
const bundle = ref(null);
const error = ref(null);
const dlError = ref(null);
const downloading = ref(false);
const polling = ref(false);
let timer = null;
let alive = true;
let failures = 0;

async function poll() {
  timer = null;
  try {
    bundle.value = await api(`/bundles/${encodeURIComponent(id)}`);
    error.value = null; failures = 0;
  } catch (e) {
    error.value = e; failures++;
    if (e.status === 404 || e.status === 401 || failures >= 5) { polling.value = false; return; }
  }
  if (alive && !TERMINAL_BUNDLE.has(bundle.value?.status)) { polling.value = true; timer = setTimeout(poll, POLL_MS * (failures ? 2 : 1)); }
  else polling.value = false;
}
onMounted(() => { if (!store.locations) refreshLocations().catch(() => {}); poll(); });
onUnmounted(() => { alive = false; clearTimeout(timer); });
function retry() { error.value = null; failures = 0; clearTimeout(timer); poll(); }

const pct = computed(() => bundle.value?.total ? Math.round((bundle.value.done || 0) / bundle.value.total * 100) : 0);
const terminal = computed(() => TERMINAL_BUNDLE.has(bundle.value?.status));
const canDownload = computed(() => bundle.value && (bundle.value.status === 'done' || bundle.value.status === 'partial'));
const missingTotal = computed(() => (bundle.value?.items || []).reduce((s, i) => s + (Number(i.missing_count) || 0), 0));
// Items are numbered from 1 by the API (items/{n}.pdf, n = 1..len(items)).
const itemUrl = (i, n) => `/api/v2/bundles/${encodeURIComponent(id)}/items/${i.n ?? n + 1}.pdf`;

async function download() {
  downloading.value = true; dlError.value = null;
  try { await downloadFile(`/bundles/${encodeURIComponent(id)}/download.zip`, `records-bundle-${id}.zip`); }
  catch (e) { dlError.value = e; }
  finally { downloading.value = false; }
}
</script>

<template>
  <div>
    <p class="r-small"><RLink to="/app/bundles">← Bundles</RLink></p>
    <div class="r-page-head">
      <div>
        <h1>Bundle <span class="r-mono">{{ id }}</span></h1>
        <p v-if="bundle?.request">
          {{ bundle.request.period_from === bundle.request.period_to ? periodLabel(bundle.request.period_from) : periodLabel(bundle.request.period_from) + ' → ' + periodLabel(bundle.request.period_to) }}
          <template v-if="bundle.request.inspection"> · {{ bundle.request.inspection }} inspection</template>
          <template v-if="bundle.request.act_codes?.length"> · {{ bundle.request.act_codes.map(actLabel).join(', ') }}</template>
        </p>
      </div>
      <div v-if="bundle" class="r-dl-box">
        <button type="button" class="r-btn r-primary r-lg" :disabled="!canDownload || downloading" @click="download" aria-describedby="r-dl-why">{{ downloading ? 'Preparing download…' : 'Download ZIP' }}</button>
        <span id="r-dl-why" class="r-xs r-muted">{{ !bundle ? '' : canDownload ? 'PDF + XLSX per register, README and index.csv' : bundle.status === 'failed' ? 'Nothing to download: generation failed.' : 'Available when generation finishes.' }}</span>
      </div>
    </div>
    <ApiAlert :error="dlError" title="Download not available." @dismiss="dlError = null" />
    <div v-if="error && error.status === 404 && !bundle" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div><strong>Bundle not found.</strong> It does not exist, or it belongs to another organisation. Bundles are only visible to the organisation that created them.</div><a class="r-btn r-sm" href="/app/bundles">Your bundles</a></div>
    <div v-else-if="error" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div>{{ error.message }} <template v-if="!polling">Status updates have stopped.</template></div><button type="button" class="r-btn r-sm" @click="retry">Retry</button></div>

    <section v-if="bundle" class="r-card" aria-labelledby="r-bs-h">
      <div class="r-spread">
        <h2 id="r-bs-h" class="r-m0">Status <span class="r-badge" :class="BUNDLE_STATUS[bundle.status]?.cls">{{ BUNDLE_STATUS[bundle.status]?.label || bundle.status }}</span></h2>
        <span class="r-small r-muted" aria-live="polite"><template v-if="polling && !terminal"><span class="r-spinner" aria-hidden="true"></span> Updating from the server…</template><template v-else-if="terminal">Final status</template></span>
      </div>
      <div class="r-progress r-bprog" role="progressbar" :aria-valuenow="bundle.done || 0" aria-valuemin="0" :aria-valuemax="bundle.total || 0" :aria-label="'Formats generated: ' + (bundle.done || 0) + ' of ' + (bundle.total || 0)"><span :style="{width: pct + '%'}"></span></div>
      <p class="r-small" data-test="bundle-progress"><strong>{{ bundle.done || 0 }}</strong> of <strong>{{ bundle.total || 0 }}</strong> registers generated<template v-if="missingTotal"> · {{ missingTotal }} missing facts reported</template></p>
      <p v-if="bundle.status === 'partial'" class="r-alert r-warn">Some registers could not be generated. The ZIP contains the ones that were; failed items are listed below with the reason.</p>
      <p v-if="bundle.status === 'failed'" class="r-alert r-err">Generation failed. See item errors below, fix the data and generate again.</p>
    </section>
    <p v-else-if="!error" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading bundle…</p>

    <section v-if="bundle?.items?.length" class="r-card r-flush r-section" aria-labelledby="r-bi-h">
      <div class="r-card-head"><h2 id="r-bi-h">Registers</h2><span class="r-badge">{{ bundle.items.length }}</span></div>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Bundle items">
        <table class="r-table">
          <thead><tr><th scope="col">#</th><th scope="col">Format</th><th scope="col">Location</th><th scope="col">Period</th><th scope="col">Status</th><th scope="col" class="r-num">Pages</th><th scope="col" class="r-num">Missing facts</th><th scope="col">Preview</th></tr></thead>
          <tbody>
            <tr v-for="(it, n) in bundle.items" :key="n">
              <td class="r-num">{{ n + 1 }}</td>
              <td><RLink :to="'/app/library/' + encodeURIComponent(it.format_id)">{{ it.format_id }}</RLink></td>
              <td>{{ locationName(it.location_id) }}</td>
              <td>{{ it.period }}</td>
              <td><span class="r-badge" :class="BUNDLE_STATUS[it.status]?.cls">{{ BUNDLE_STATUS[it.status]?.label || it.status }}</span><br><span v-if="it.error" class="r-xs r-err-text">{{ it.error }}</span></td>
              <td class="r-num">{{ it.pages ?? '—' }}</td>
              <td class="r-num"><span v-if="it.missing_count" class="r-badge r-warn">{{ it.missing_count }}</span><span v-else-if="it.status === 'done'">0</span><span v-else>—</span></td>
              <td><a v-if="it.status === 'done'" :href="itemUrl(it, n)" target="_blank" rel="noopener">Open PDF</a><span v-else class="r-xs r-muted">{{ it.status === 'failed' ? 'Not generated' : 'Not ready' }}</span></td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="r-xs r-muted r-card-body">Outputs are prepared from your data; legal certification remains with your compliance reviewer. Missing facts are left blank in the register and listed in index.csv.</p>
    </section>
  </div>
</template>

<style>
.r-dl-box{display:flex;flex-direction:column;align-items:flex-end;gap:4px;max-width:280px;text-align:right}
@media (max-width:640px){.r-dl-box{align-items:flex-start;text-align:left}}
.r-bprog{margin:14px 0 8px}
</style>

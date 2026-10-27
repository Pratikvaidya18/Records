<script setup>
// Records run · Processing (RUN13), Preview (RUN14) and Delivery (RUN15) for one bundle. Polls GET /bundles/:id
// until a terminal status, links each register PDF, and downloads the ZIP
// through the API so 402/404 stay visible.
import {ref, computed, onMounted, onUnmounted} from 'vue';
import RLink from './RLink.vue';
import ApiAlert from './ApiAlert.vue';
import PdfViewer from './PdfViewer.vue'; // phase 2 Q: inline register viewer
import BundleSign from './BundleSign.vue'; // workstream O1: sign the registers
import {api, downloadFile, openPdf} from '../api.js';
import {refreshLocations, locationName, store, noteBundle} from '../store.js';
import {BUNDLE_STATUS, TERMINAL_BUNDLE, APPLICABILITY, actLabel, periodLabel, dateLabel} from '../constants.js';

const props = defineProps({id: {type: String, required: true}, view: {type: String, default: 'preview'}});
const emit = defineEmits(['next']);
const POLL_MS = 1500;
const bundle = ref(null);
const error = ref(null);
const dlError = ref(null);
const downloading = ref(false);
const polling = ref(false);
let timer = null;
let alive = true;
let failures = 0;

// phase 2 Q: progress by long poll (answers as soon as an item changes);
// the plain bundle read remains the fallback when the long poll is refused.
let since = '';
let longPoll = true;
async function readBundle() {
  if (longPoll) {
    try { const b = await api(`/bundles/${encodeURIComponent(props.id)}/progress?since=${encodeURIComponent(since)}`); since = b.fingerprint || ''; return b; }
    catch { longPoll = false; }
  }
  return api(`/bundles/${encodeURIComponent(props.id)}`);
}
async function poll() {
  timer = null;
  try {
    bundle.value = await readBundle();
    noteBundle(bundle.value);
    error.value = null; failures = 0;
  } catch (e) {
    error.value = e; failures++;
    if (e.status === 404 || e.status === 401 || failures >= 5) { polling.value = false; return; }
  }
  if (alive && !TERMINAL_BUNDLE.has(bundle.value?.status)) { polling.value = true; timer = setTimeout(poll, longPoll && !failures ? 0 : POLL_MS * (failures ? 2 : 1)); }
  else polling.value = false;
}
onMounted(() => { if (!store.locations) refreshLocations().catch(() => {}); poll(); });
onUnmounted(() => { alive = false; clearTimeout(timer); });
function retry() { error.value = null; failures = 0; clearTimeout(timer); poll(); }

const pct = computed(() => bundle.value?.total ? Math.round((bundle.value.done || 0) / bundle.value.total * 100) : 0);
const terminal = computed(() => TERMINAL_BUNDLE.has(bundle.value?.status));
const canDownload = computed(() => bundle.value && (bundle.value.status === 'done' || bundle.value.status === 'partial'));
const itemCounts = computed(() => (bundle.value?.items || []).reduce((m, i) => (m[i.status] = (m[i.status] || 0) + 1, m), {}));
const missingTotal = computed(() => (bundle.value?.items || []).reduce((s, i) => s + (Number(i.missing_count) || 0), 0));
const req = computed(() => bundle.value?.request || {});
const periodText = computed(() => !req.value.period_from ? '—' : req.value.period_from === req.value.period_to ? periodLabel(req.value.period_from) : periodLabel(req.value.period_from) + ' → ' + periodLabel(req.value.period_to));
const scopeText = computed(() => req.value.zones?.length ? 'Zones: ' + req.value.zones.join(', ')
  : req.value.location_ids?.length ? req.value.location_ids.map(locationName).join(', ') : 'All locations');
// Items are numbered from 1 by the API (items/{n}.pdf, n = 1..len(items)).
const itemUrl = (i, n) => `/api/v2/bundles/${encodeURIComponent(props.id)}/items/${i.n ?? n + 1}.pdf`;

// phase 2 Q: blocked items, reuse, the inline viewer and per-location ZIPs
const viewing = ref(null);
const blockedCount = computed(() => (bundle.value?.items || []).filter(i => i.blocked).length);
const reusedCount = computed(() => bundle.value?.origin?.reused || 0);
const doneLocations = computed(() => { const m = new Map(); for (const i of bundle.value?.items || []) if (i.status === 'done' && !m.has(i.location_id)) m.set(i.location_id, i.location_name || locationName(i.location_id)); return [...m]; });
const locZip = ref('');
async function downloadLocation() {
  if (!locZip.value) return;
  dlError.value = null;
  const name = (doneLocations.value.find(([id]) => id === locZip.value) || [])[1] || locZip.value;
  try { await downloadFile(`/bundles/${encodeURIComponent(props.id)}/locations/${encodeURIComponent(locZip.value)}/download.zip`, `records-bundle-${props.id} - ${name}.zip`); }
  catch (e) { dlError.value = e; }
}
async function pdf(e, href) { dlError.value = null; try { await openPdf(e, href); } catch (err) { dlError.value = err; } }
async function download() {
  downloading.value = true; dlError.value = null;
  try { await downloadFile(`/bundles/${encodeURIComponent(props.id)}/download.zip`, `records-bundle-${props.id}.zip`); }
  catch (e) { dlError.value = e; }
  finally { downloading.value = false; }
}
</script>

<template>
  <div class="r-bview">
    <div class="r-spread r-bview-head">
      <div>
        <h2 class="r-m0">{{ view === 'package' ? 'Delivery' : view === 'processing' ? 'Processing' : 'Preview' }} · bundle <span class="r-mono">{{ id }}</span></h2>
        <p v-if="bundle?.request" class="r-small r-muted r-m0">
          {{ periodText }}
          <template v-if="req.inspection"> · {{ req.inspection }} inspection</template>
          <template v-if="req.act_codes?.length"> · {{ req.act_codes.map(actLabel).join(', ') }}</template>
        </p>
      </div>
      <div v-if="bundle" class="r-dl-box">
        <button type="button" class="r-btn r-primary r-lg" :disabled="!canDownload || downloading" @click="download" aria-describedby="r-dl-why" data-test="bv-download">{{ downloading ? 'Preparing download…' : bundle.signed_pack ? 'Download ZIP (unsigned working copy)' : 'Download ZIP' }}</button>
        <span v-if="canDownload && doneLocations.length > 1" class="r-bv-loczip"><label class="r-sr" for="r-bv-loc">One location</label>
          <select id="r-bv-loc" v-model="locZip"><option value="">One location…</option><option v-for="[lid, lname] in doneLocations" :key="lid" :value="lid">{{ lname }}</option></select>
          <button type="button" class="r-btn r-sm" :disabled="!locZip" @click="downloadLocation">{{ bundle.signed_pack ? 'Download location ZIP (unsigned working copy)' : 'Download location ZIP' }}</button></span>
        <span id="r-dl-why" class="r-xs r-muted">{{ !bundle ? '' : canDownload && bundle.signed_pack ? 'Unsigned working copy: PDF + XLSX per register, README and index.csv. Registers are signed, so delivery links and e-mailed pack links carry the signed pack.' : canDownload ? 'PDF + XLSX per register, README and index.csv' : bundle.status === 'failed' ? 'Nothing to download: generation failed.' : 'Available when generation finishes.' }}</span>
      </div>
    </div>
    <ApiAlert :error="dlError" title="Not available." @dismiss="dlError = null" />
    <div v-if="error && error.status === 404 && !bundle" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div><strong>Bundle not found.</strong> It does not exist, or it belongs to another organisation. Bundles are only visible to the organisation that created them.</div><a class="r-btn r-sm" href="/records/workspace/repository">Your bundles</a></div>
    <div v-else-if="error" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div>{{ error.message }} <template v-if="!polling">Status updates have stopped.</template></div><button type="button" class="r-btn r-sm" @click="retry">Retry</button></div>

    <section v-if="bundle" class="r-card" aria-labelledby="r-bs-h">
      <div class="r-spread">
        <h3 id="r-bs-h" class="r-m0">Status <span class="r-badge" :class="BUNDLE_STATUS[bundle.status]?.cls">{{ BUNDLE_STATUS[bundle.status]?.label || bundle.status }}</span></h3>
        <span class="r-small r-muted" aria-live="polite"><template v-if="polling && !terminal"><span class="r-spinner" aria-hidden="true"></span> Updating from the server…</template><template v-else-if="terminal">Final status</template></span>
      </div>
      <div class="r-progress r-bprog" role="progressbar" :aria-valuenow="bundle.done || 0" aria-valuemin="0" :aria-valuemax="bundle.total || 0" :aria-label="'Formats generated: ' + (bundle.done || 0) + ' of ' + (bundle.total || 0)"><span :style="{width: pct + '%'}"></span></div>
      <p class="r-small" data-test="bundle-progress"><strong>{{ bundle.done || 0 }}</strong> of <strong>{{ bundle.total || 0 }}</strong> registers generated<template v-if="missingTotal"> · {{ missingTotal }} missing facts reported</template><template v-if="blockedCount"> · {{ blockedCount }} blocked</template><template v-if="reusedCount"> · {{ reusedCount }} reused unchanged from the previous version</template></p>
      <p v-if="bundle.origin?.saved_name || bundle.origin?.preset_title" class="r-xs r-muted r-m0">{{ bundle.origin.saved_name ? (bundle.origin.scheduled ? 'Scheduled run of “' : 'Saved preset “') + bundle.origin.saved_name + '”' : 'Quick bundle: ' + bundle.origin.preset_title }}<template v-if="bundle.origin.contractor"> · {{ bundle.origin.contractor }}</template></p>
      <p v-if="bundle.status === 'partial'" class="r-alert r-warn">Some registers could not be generated. The ZIP contains the ones that were; failed items are listed below with the reason.</p>
      <p v-if="bundle.status === 'failed'" class="r-alert r-err">Generation failed. See item errors below, fix the data and generate again.</p>
    </section>
    <p v-else-if="!error" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading bundle…</p>

    <section v-if="bundle && view === 'package'" class="r-card r-section" aria-labelledby="r-scope-h">
      <h3 id="r-scope-h">What the ZIP contains</h3>
      <p class="r-small">Review state: <span class="r-badge">{{ bundle.review_state || 'preview' }}</span>. Share the approved version below by a time-limited link; every download is recorded as a receipt.</p>
      <p class="r-small r-muted">The same scope is written to README.txt inside the ZIP, with index.csv listing every register and its missing facts.</p>
      <dl class="r-facts">
        <div><dt>Dataset</dt><dd class="r-mono r-small">{{ req.dataset_id || '—' }}</dd></div>
        <div><dt>Period</dt><dd>{{ periodText }}</dd></div>
        <div><dt>Scope</dt><dd>{{ scopeText }}</dd></div>
        <div><dt>Acts · inspection</dt><dd>{{ req.act_codes?.length ? req.act_codes.map(actLabel).join(', ') : 'Every Act' }} · {{ req.inspection || 'all formats' }}</dd></div>
        <div><dt>Items</dt><dd>{{ bundle.total || 0 }} total, {{ bundle.done || 0 }} prepared, {{ bundle.failed || 0 }} failed</dd></div>
        <div><dt>Missing facts</dt><dd>{{ missingTotal }} (left blank in the registers)</dd></div>
        <div v-if="bundle.finished_at"><dt>Finished</dt><dd>{{ dateLabel(bundle.finished_at) }}</dd></div>
        <div v-if="bundle.zip_sha256"><dt>ZIP SHA-256</dt><dd class="r-mono r-xs" :title="bundle.zip_sha256">{{ bundle.zip_sha256.slice(0, 16) }}…</dd></div>
      </dl>
      <template v-if="bundle.not_rendered?.length">
        <h4>Not rendered ({{ bundle.not_rendered.length }})</h4>
        <ul class="r-small"><li v-for="(s, i) in bundle.not_rendered" :key="i"><span class="r-badge" :class="APPLICABILITY[s.state]?.cls">{{ APPLICABILITY[s.state]?.label || s.state }}</span> {{ s.format_id || '—' }} · {{ locationName(s.location_id) }} · {{ s.period }} — {{ s.reason }}</li></ul>
      </template>
      <p class="r-alert r-warn r-small"><span class="r-alert-icon" aria-hidden="true">!</span><span>A generated or downloaded file is not a filed return or a certified register. Review it, sign where required and file it yourself; then record it under Obligations, reminders and filing evidence.</span></p>
      <BundleSign v-if="canDownload" :bundle-id="id" />
      <div class="r-row">
        <RLink :to="'/records/workspace/repository?bundle=' + encodeURIComponent(id)" class="r-btn">Open in Repository</RLink>
        <RLink to="/records/workspace/returns/reminders" class="r-btn r-ghost">Obligations, reminders and filing evidence</RLink>
      </div>
    </section>

    <section v-if="bundle && view === 'processing' && bundle.items?.length" class="r-card r-flush r-section" aria-labelledby="r-stage-h">
      <div class="r-card-head"><h3 id="r-stage-h">Items by status</h3><span class="r-xs r-muted">As reported by the server</span></div>
      <ul class="r-actions-list"><li v-for="(n, st) in itemCounts" :key="st"><span><span class="r-badge" :class="BUNDLE_STATUS[st]?.cls">{{ BUNDLE_STATUS[st]?.label || st }}</span></span><strong>{{ n }}</strong></li></ul>
    </section>
    <section v-if="bundle?.items?.length && view === 'preview'" class="r-card r-flush r-section" aria-labelledby="r-bi-h">
      <div class="r-card-head"><h3 id="r-bi-h">Registers</h3><span class="r-badge">{{ bundle.items.length }}</span></div>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Bundle items">
        <table class="r-table">
          <thead><tr><th scope="col">#</th><th scope="col">Format</th><th scope="col">Location</th><th scope="col">Period</th><th scope="col">Status</th><th scope="col" class="r-num">Pages</th><th scope="col" class="r-num">Missing facts</th><th scope="col">Preview</th></tr></thead>
          <tbody>
            <tr v-for="(it, n) in bundle.items" :key="n">
              <td class="r-num">{{ n + 1 }}</td>
              <td><RLink :to="'/records/workspace/library/' + encodeURIComponent(it.format_id)">{{ it.form_code ? it.form_code + ' · ' : '' }}{{ it.format_id }}</RLink><br v-if="it.pdf_path"><span v-if="it.pdf_path" class="r-xs r-muted r-mono">{{ it.pdf_path }}</span></td>
              <td>{{ it.location_name || locationName(it.location_id) }}</td>
              <td>{{ it.period }}</td>
              <td><span v-if="it.blocked" class="r-badge r-warn">Blocked</span><span v-else class="r-badge" :class="BUNDLE_STATUS[it.status]?.cls">{{ BUNDLE_STATUS[it.status]?.label || it.status }}</span><span v-if="it.reused_from" class="r-badge r-outline">Reused</span><br><span v-if="it.blocked" class="r-xs" data-test="item-blocked">{{ it.blocked }}</span><span v-else-if="it.error" class="r-xs r-err-text">{{ it.error }}</span><ul v-if="it.blockers?.length" class="r-xs r-err-text r-blockers" :aria-label="'Blockers of item ' + (n + 1)"><li v-for="(b, k) in it.blockers" :key="k"><span class="r-mono">{{ b.code }}</span><template v-if="b.field"> · {{ b.field }}</template> — {{ b.message }}</li></ul></td>
              <td class="r-num">{{ it.pages ?? '—' }}</td>
              <td class="r-num"><span v-if="it.missing_count" class="r-badge r-warn">{{ it.missing_count }}</span><span v-else-if="it.status === 'done'">0</span><span v-else>—</span></td>
              <td><template v-if="it.status === 'done'"><button type="button" class="r-link-btn" :aria-label="'View ' + (it.form_code || it.format_id) + ' inline'" @click="viewing = it">View</button> · <a :href="itemUrl(it, n)" target="_blank" rel="noopener" @click="pdf($event, itemUrl(it, n))">Open PDF</a></template><span v-else class="r-xs r-muted">{{ it.blocked ? 'Blocked' : it.status === 'failed' ? 'Not generated' : 'Not ready' }}</span></td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="r-xs r-muted r-card-body">Outputs are prepared from your data; legal certification remains with your compliance reviewer. Missing facts are left blank in the register and listed in index.csv.</p>
    </section>
    <PdfViewer v-if="viewing" :bundle-id="id" :item="viewing" @close="viewing = null" />
    <div v-if="bundle && view !== 'package'" class="r-form-actions">
      <button type="button" class="r-btn r-primary" :disabled="!terminal" @click="emit('next')">{{ view === 'processing' ? 'Continue to Preview' : 'Continue to Delivery' }}</button>
      <span v-if="!terminal" class="r-small r-muted">Available when generation finishes.</span>
    </div>
  </div>
</template>

<style>
.r-bview-head{margin-bottom:14px;align-items:flex-start}
.r-bprog{margin:14px 0 8px}
.r-err-text{color:var(--r-err)}
.r-m0{margin:0}
.r-bv-loczip{display:flex;gap:6px;align-items:center;flex-wrap:wrap;margin-top:6px}
.r-bv-loczip select{min-height:32px;max-width:100%}
</style>

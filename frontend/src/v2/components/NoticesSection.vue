<script setup>
// Notices and abstracts (REP02 Inspection pack builder): statutory display
// notices for chosen locations from the Records Abstracts & Notices pack
// (POST /notices/packs), with server progress, per-file downloads and the
// ZIP. Included with the subscription: never charged.
import {ref, computed, onMounted, onUnmounted} from 'vue';
import RLink from './RLink.vue';
import ApiAlert from './ApiAlert.vue';
import {api, downloadFile} from '../api.js';
import {can} from '../nav.js';
import {store, refreshLocations} from '../store.js';

const LANGS = [['en', 'English'], ['hi', 'Hindi'], ['mr', 'Marathi'], ['kn', 'Kannada'], ['ta', 'Tamil'], ['te', 'Telugu'], ['gu', 'Gujarati'], ['bn', 'Bengali'], ['ml', 'Malayalam'], ['pa', 'Punjabi'], ['or', 'Odia']];
const LANG_NAME = Object.fromEntries(LANGS);
const TERMINAL = new Set(['done', 'partial', 'failed']);
const POLL_MS = 1500;

const locationIds = ref([]);
const restrict = ref(false);
const languages = ref(['en']);
const oldLaw = ref(false);
const draft = ref(false);
const creating = ref(false);
const error = ref(null);
const pack = ref(null);
const downloading = ref(false);
let timer = null;
let alive = true;

const invalid = computed(() => !locationIds.value.length ? 'Choose at least one location.' : restrict.value && !languages.value.length ? 'Choose at least one language.' : '');
const terminal = computed(() => TERMINAL.has(pack.value?.status));
const canDownload = computed(() => pack.value && (pack.value.status === 'done' || pack.value.status === 'partial') && pack.value.zip_sha256);
const statusLabel = s => ({queued: 'Queued', running: 'Running', done: 'Done', partial: 'Partial', failed: 'Failed'}[s] || s || '—');
const filesFor = locId => (pack.value?.files || []).filter(f => f.location_id === locId && f.kind !== 'report');
const reportFile = locId => (pack.value?.files || []).find(f => f.location_id === locId && f.kind === 'report');
const fileLabel = f => `${String(f.display_order || '').padStart(2, '0')} ${f.item_id} ${LANG_NAME[f.lang] || f.lang} ${f.kind === 'poster_pdf' ? 'A3 poster PDF' : f.kind === 'pdf' ? 'PDF' : f.kind === 'docx' ? 'Word' : f.kind}`;
const generated = loc => (loc.report || []).filter(r => r.status === 'generated' || r.status === 'docx_only');
const skipped = loc => (loc.report || []).filter(r => r.status === 'skipped');

async function poll() {
  if (!pack.value) return;
  try { pack.value = await api(`/notices/packs/${encodeURIComponent(pack.value.id)}`); }
  catch (e) { error.value = e; return; }
  if (alive && !terminal.value) timer = setTimeout(poll, POLL_MS);
}

async function generate() {
  if (invalid.value || creating.value) return;
  creating.value = true; error.value = null;
  const body = {location_ids: [...locationIds.value]};
  if (restrict.value) body.languages = [...languages.value];
  if (oldLaw.value) body.include_old_law = true;
  if (draft.value) body.include_draft = true;
  try {
    const r = await api('/notices/packs', {method: 'POST', body});
    pack.value = {id: r.id, status: r.status, total: r.total, done: 0, failed: 0, locations: [], files: []};
    clearTimeout(timer);
    poll();
  } catch (e) { error.value = e; }
  finally { creating.value = false; }
}

async function download() {
  downloading.value = true; error.value = null;
  try { await downloadFile(`/notices/packs/${encodeURIComponent(pack.value.id)}/download.zip`, `records-notices-${pack.value.id}.zip`); }
  catch (e) { error.value = e; }
  finally { downloading.value = false; }
}
async function downloadOne(f) {
  error.value = null;
  try { await downloadFile(`/notices/packs/${encodeURIComponent(pack.value.id)}/files/${f.n}`, f.path.split('/').pop()); }
  catch (e) { error.value = e; }
}

onMounted(async () => {
  if (!store.locations) refreshLocations().catch(() => {});
  try {
    const r = await api('/notices/packs');
    const last = (r?.packs || [])[0];
    if (last && alive && !pack.value) { pack.value = last; poll(); }
  } catch { /* the list is optional here */ }
});
onUnmounted(() => { alive = false; clearTimeout(timer); });
</script>

<template>
  <section class="r-card r-raised r-section" aria-labelledby="r-ntc-h">
    <h2 id="r-ntc-h">Notices and abstracts</h2>
    <p class="r-small r-muted">Statutory display notices and abstracts for each location — Code on Wages s.50(2), holiday list, POSH, state Shops &amp; Establishments and OSH forms — chosen by the rules of the Records Abstracts &amp; Notices pack and filled from your notice data. Included with your subscription; never charged. Unofficial translations and draft-rule notices are labelled in each footer: verify before display.</p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <form aria-label="Notices pack settings" @submit.prevent="generate">
      <fieldset class="r-section-sm">
        <legend class="r-label">Locations</legend>
        <div class="r-checks">
          <label v-for="l in store.locations || []" :key="l.id" class="r-check">
            <input type="checkbox" :value="l.id" v-model="locationIds" :aria-label="`Notices for ${l.name}`" /> {{ l.name }} <span class="r-xs r-muted">{{ l.state }}</span>
          </label>
        </div>
        <p class="r-xs r-muted r-mt-sm">Each location's notices use its notice data (authorities, hours, wage rates, holidays, Internal Committee). <RLink to="/records/workspace/locations">Edit notice data on Locations</RLink></p>
      </fieldset>
      <fieldset class="r-section-sm">
        <legend class="r-label">Languages</legend>
        <div class="r-checks">
          <label class="r-check"><input type="radio" name="ntc-lang" :value="false" v-model="restrict" /> As the rules require (English, Hindi and the state language)</label>
          <label class="r-check"><input type="radio" name="ntc-lang" :value="true" v-model="restrict" /> Only selected languages</label>
        </div>
        <div v-if="restrict" class="r-checks" role="group" aria-label="Notice languages">
          <label v-for="[code, name] in LANGS" :key="code" class="r-check"><input type="checkbox" :value="code" v-model="languages" /> {{ name }}</label>
        </div>
      </fieldset>
      <fieldset class="r-section-sm">
        <legend class="r-label">Options</legend>
        <div class="r-checks">
          <label class="r-check"><input type="checkbox" v-model="oldLaw" /> Include old-law notices (periods up to 20-11-2025)</label>
          <label class="r-check"><input type="checkbox" v-model="draft" /> Include notices under draft state rules (not in force)</label>
        </div>
      </fieldset>
      <div class="r-form-actions">
        <button type="submit" class="r-btn r-primary" :disabled="!!invalid || creating || !can('output.create')">{{ creating ? 'Starting…' : 'Generate notices pack' }}</button>
        <span v-if="invalid" class="r-small r-muted">{{ invalid }}</span>
        <span v-else-if="!can('output.create')" class="r-small r-muted">Your role can view and download notices packs but not generate them.</span>
      </div>
    </form>

    <div v-if="pack" class="r-ntc-result" data-test="notices-pack">
      <div class="r-card-head">
        <h3 class="r-ntc-status">Notices pack status <span class="r-badge" :class="pack.status === 'done' ? 'r-ok' : pack.status === 'failed' ? 'r-err' : 'r-outline'" data-test="notices-status">{{ statusLabel(pack.status) }}</span></h3>
        <span class="r-small r-muted" aria-live="polite"><template v-if="!terminal"><span class="r-spinner" aria-hidden="true"></span> {{ pack.done || 0 }} of {{ pack.total || 0 }} location(s) generated…</template><template v-else>{{ pack.done || 0 }} of {{ pack.total || 0 }} location(s) generated</template></span>
        <button type="button" class="r-btn" :disabled="!canDownload || downloading" @click="download">{{ downloading ? 'Preparing download…' : 'Download notices ZIP' }}</button>
      </div>
      <p v-if="pack.error" class="r-alert r-err r-small" role="alert">{{ pack.error }}</p>
      <article v-for="loc in pack.locations || []" :key="loc.location_id" class="r-ntc-loc" :aria-label="'Notices for location ' + loc.location_name">
        <h4>{{ loc.location_name }} <span class="r-xs r-muted">{{ loc.state }} · {{ statusLabel(loc.status) }}<template v-if="loc.status === 'done'"> · {{ loc.notices }} notice file(s)</template></span></h4>
        <p v-if="loc.error" class="r-small r-err-text">{{ loc.error }}</p>
        <p v-if="loc.pdf_note" class="r-alert r-warn r-small"><span class="r-alert-icon" aria-hidden="true">!</span><span>{{ loc.pdf_note }}</span></p>
        <div v-if="generated(loc).length" class="r-table-wrap" tabindex="0" role="region" :aria-label="'Notices generated for ' + loc.location_name">
          <table class="r-table">
            <thead><tr><th scope="col">No.</th><th scope="col">Notice</th><th scope="col">Language</th><th scope="col">Text status</th><th scope="col">Why it applies</th><th scope="col">Blank fields</th></tr></thead>
            <tbody><tr v-for="r in generated(loc)" :key="r.n + r.lang">
              <td>{{ r.n }}</td><td><strong>{{ r.item_id }}</strong><br><span class="r-xs">{{ r.title }}</span></td><td>{{ LANG_NAME[r.lang] || r.lang }}</td>
              <td class="r-small">{{ r.text_status }}</td><td class="r-small">{{ r.reason }}</td><td class="r-xs r-muted">{{ r.blank_fields || '—' }}</td></tr></tbody>
          </table>
        </div>
        <ul v-if="skipped(loc).length" class="r-small r-ntc-list" :aria-label="'Not generated for ' + loc.location_name">
          <li v-for="r in skipped(loc)" :key="'s' + r.item_id + r.lang">{{ r.item_id }} {{ LANG_NAME[r.lang] || r.lang }}: {{ r.note }}</li>
        </ul>
        <ul v-if="loc.gaps?.length" class="r-small r-ntc-list" :aria-label="'Gaps for ' + loc.location_name">
          <li v-for="g in loc.gaps" :key="g">Gap: {{ g }}</li>
        </ul>
        <div v-if="filesFor(loc.location_id).length" class="r-checks" role="group" :aria-label="'Files for ' + loc.location_name">
          <button v-for="f in filesFor(loc.location_id)" :key="f.n" type="button" class="r-chip" @click="downloadOne(f)">{{ fileLabel(f) }}</button>
          <button v-if="reportFile(loc.location_id)" type="button" class="r-chip" @click="downloadOne(reportFile(loc.location_id))">GENERATION_REPORT.csv</button>
        </div>
      </article>
    </div>
  </section>
</template>

<style>
.r-ntc-result{margin-top:20px;border-top:1px solid var(--r-border, #e5e5e5);padding-top:12px}
.r-ntc-status{display:flex;gap:8px;align-items:center;margin:0;font-size:var(--r-fs-base)}
.r-ntc-loc{margin-top:16px}
.r-ntc-loc h4{margin:0 0 8px}
.r-ntc-list{margin:8px 0;padding-left:18px}
.r-err-text{color:var(--r-err, #b42318)}
</style>

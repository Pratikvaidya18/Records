<script setup>
import {can} from '../nav.js';
// Repository: every bundle this organisation generated and the registers in
// it (GET /bundles, then GET /bundles/:id for items), with filters, PDF links
// and ZIP download; plus the Format library tab.
import {ref, reactive, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import Library from './Library.vue';
import PackLock from '../components/owner/PackLock.vue'; // phase 2 H: lock as final
import PackAmend from '../components/owner/PackAmend.vue'; // phase 2 O2: amendments after lock
import {refreshPacks} from '../components/owner/packs.js';
import {downloadFile, openPdf} from '../api.js';
import {route, setQuery} from '../router.js';
import {store, refreshBundles, refreshLocations, bundleDetail, locationName, byNewest} from '../store.js';
import {BUNDLE_STATUS, INSPECTIONS, actLabel, periodLabel, dateLabel} from '../constants.js';

const MAX_DETAIL = 40;
const tab = computed(() => route.query.tab === 'library' ? 'library' : 'bundles');
const details = ref({});
const loading = ref(true);
const error = ref(null);
const dlError = ref(null);
const downloading = ref('');
const f = reactive({
  q: typeof route.query.q === 'string' ? route.query.q : '',
  location: typeof route.query.location === 'string' ? route.query.location : '',
  act: typeof route.query.act === 'string' ? route.query.act : '',
  period: typeof route.query.period === 'string' ? route.query.period : '',
  inspection: typeof route.query.inspection === 'string' ? route.query.inspection : '',
  status: typeof route.query.status === 'string' ? route.query.status : '',
  bundle: typeof route.query.bundle === 'string' ? route.query.bundle : '',
});

async function load() {
  loading.value = true; error.value = null;
  try {
    await Promise.all([refreshBundles(), store.locations ? null : refreshLocations().catch(() => {}), refreshPacks()]);
    const list = byNewest(store.bundles).slice(0, MAX_DETAIL);
    const got = await Promise.allSettled(list.map(b => bundleDetail(b.id)));
    const d = {};
    got.forEach((r, i) => { if (r.status === 'fulfilled') d[list[i].id] = r.value; });
    details.value = d;
    const bad = got.find(r => r.status === 'rejected'); if (bad) error.value = bad.reason;
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
onMounted(() => { if (tab.value === 'bundles') load(); });
function setTab(t) { setQuery({tab: t === 'library' ? 'library' : ''}); if (t === 'bundles' && loading.value) load(); }

const bundles = computed(() => byNewest(store.bundles));
const rows = computed(() => bundles.value.flatMap(b => (details.value[b.id]?.items || []).map((it, n) => ({b, it, n}))));
const opts = computed(() => ({
  location: [...new Set(rows.value.map(r => r.it.location_id).filter(Boolean))],
  act: [...new Set(rows.value.map(r => r.it.act_code).filter(Boolean))].sort(),
  period: [...new Set(rows.value.map(r => r.it.period).filter(Boolean))].sort().reverse(),
  status: [...new Set([...bundles.value.map(b => b.status), ...rows.value.map(r => r.it.status)].filter(Boolean))],
}));
const text = r => [r.b.id, r.it.format_id, r.it.form_code, r.it.title, r.it.location_name, locationName(r.it.location_id)].join(' ').toLowerCase();
const shownRows = computed(() => rows.value.filter(r =>
  (!f.bundle || r.b.id === f.bundle) && (!f.location || r.it.location_id === f.location) && (!f.act || r.it.act_code === f.act)
  && (!f.period || r.it.period === f.period) && (!f.inspection || r.b.request?.inspection === f.inspection)
  && (!f.status || r.it.status === f.status || r.b.status === f.status) && (!f.q || text(r).includes(f.q.toLowerCase()))));
const anyFilter = computed(() => Object.values(f).some(Boolean));
const shownBundles = computed(() => !anyFilter.value ? bundles.value : bundles.value.filter(b =>
  shownRows.value.some(r => r.b.id === b.id) || (!details.value[b.id]?.items?.length && (!f.bundle || b.id === f.bundle) && (!f.status || b.status === f.status)
    && (!f.inspection || b.request?.inspection === f.inspection) && !f.location && !f.act && !f.period && (!f.q || b.id.toLowerCase().includes(f.q.toLowerCase())))));
function applyFilters() { setQuery({...f}); }
function clear() { for (const k of Object.keys(f)) f[k] = ''; applyFilters(); }
const periodText = b => !b.request?.period_from ? '—' : b.request.period_from === b.request.period_to ? periodLabel(b.request.period_from) : periodLabel(b.request.period_from) + ' → ' + periodLabel(b.request.period_to);
const pdfUrl = (b, it, n) => `/api/v2/bundles/${encodeURIComponent(b.id)}/items/${it.n ?? n + 1}.pdf`;
const canDownload = b => b.status === 'done' || b.status === 'partial';
async function pdf(e, href) { dlError.value = null; try { await openPdf(e, href); } catch (err) { dlError.value = err; } }
async function download(b) {
  downloading.value = b.id; dlError.value = null;
  try { await downloadFile(`/bundles/${encodeURIComponent(b.id)}/download.zip`, `records-bundle-${b.id}.zip`); }
  catch (e) { dlError.value = e; }
  finally { downloading.value = ''; }
}
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Records</p><h1>Documents and evidence repository</h1><p>Every bundle generated for this organisation and the registers inside it, plus the format library the engine fills from.</p></div>
      <RLink v-if="can('output.create')" to="/records/workspace/runs/new/context" class="r-btn r-primary">New register run</RLink>
    </div>

    <div class="r-tabs" role="tablist" aria-label="Repository views">
      <button type="button" role="tab" :aria-selected="tab === 'bundles'" :class="{active: tab === 'bundles'}" @click="setTab('bundles')">Bundles &amp; registers</button>
      <button type="button" role="tab" :aria-selected="tab === 'library'" :class="{active: tab === 'library'}" @click="setTab('library')">Format library</button>
    </div>

    <Library v-if="tab === 'library'" embedded />

    <template v-else>
      <ApiAlert :error="error" @dismiss="error = null" />
      <ApiAlert :error="dlError" title="Download not available." @dismiss="dlError = null" />
      <form class="r-card r-repo-filters" role="search" aria-label="Filter records" @submit.prevent="applyFilters" @change="applyFilters">
        <label class="r-field r-repo-q"><span>Search</span><input v-model="f.q" type="search" placeholder="Bundle, form code, title or location" @input="applyFilters" /></label>
        <label class="r-field"><span>Location</span><select v-model="f.location" aria-label="Location"><option value="">All locations</option><option v-for="l in opts.location" :key="l" :value="l">{{ locationName(l) }}</option></select></label>
        <label class="r-field"><span>Act</span><select v-model="f.act" aria-label="Act"><option value="">All Acts</option><option v-for="a in opts.act" :key="a" :value="a">{{ actLabel(a) }}</option></select></label>
        <label class="r-field"><span>Period</span><select v-model="f.period" aria-label="Period"><option value="">All periods</option><option v-for="p in opts.period" :key="p" :value="p">{{ periodLabel(p) }}</option></select></label>
        <label class="r-field"><span>Inspection</span><select v-model="f.inspection" aria-label="Inspection"><option value="">Any</option><option v-for="i in INSPECTIONS" :key="i.value" :value="i.value">{{ i.label }}</option></select></label>
        <label class="r-field"><span>Status</span><select v-model="f.status" aria-label="Status"><option value="">Any status</option><option v-for="s in opts.status" :key="s" :value="s">{{ BUNDLE_STATUS[s]?.label || s }}</option></select></label>
        <button type="button" class="r-btn r-ghost" :disabled="!anyFilter" @click="clear">Clear filters</button>
      </form>
      <p v-if="f.bundle" class="r-small">Showing bundle <span class="r-mono">{{ f.bundle }}</span> only. <button type="button" class="r-link-btn" @click="f.bundle = ''; applyFilters()">Show all bundles</button></p>

      <section class="r-card r-flush r-section" aria-labelledby="r-rb-h">
        <div class="r-card-head"><h2 id="r-rb-h">Bundles</h2><span class="r-small r-muted" data-test="repo-bundle-count">{{ shownBundles.length }} of {{ bundles.length }}</span></div>
        <p v-if="loading && store.bundles === null" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
        <div v-else-if="!bundles.length" class="r-empty"><strong>No bundles yet</strong>Generated bundles appear here.<template v-if="can('output.create')"> <RLink to="/records/workspace/runs/new/context">Start a register run</RLink>.</template></div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Bundles list">
          <table class="r-table">
            <thead><tr><th scope="col">Bundle</th><th scope="col">Periods</th><th scope="col">Scope</th><th scope="col">Status</th><th scope="col" class="r-num">Done / total</th><th scope="col">Created</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
            <tbody>
              <tr v-for="b in shownBundles" :key="b.id">
                <td><RLink :to="'/records/workspace/runs/' + encodeURIComponent(b.id) + '/preview'"><strong>{{ b.id }}</strong></RLink></td>
                <td>{{ periodText(b) }}</td>
                <td class="r-small">{{ b.request?.inspection ? 'Inspection: ' + b.request.inspection : 'All formats' }}<template v-if="b.request?.act_codes?.length"> · {{ b.request.act_codes.map(actLabel).join(', ') }}</template><template v-if="b.request?.zones?.length"> · zones {{ b.request.zones.join(', ') }}</template></td>
                <td><span class="r-badge" :class="BUNDLE_STATUS[b.status]?.cls">{{ BUNDLE_STATUS[b.status]?.label || b.status }}</span></td>
                <td class="r-num">{{ b.done ?? '—' }} / {{ b.total ?? '—' }}</td>
                <td class="r-small">{{ dateLabel(b.created_at) }}</td>
                <td class="r-nowrap">
                  <button type="button" class="r-btn r-sm" :disabled="!canDownload(b) || downloading === b.id" :aria-label="(b.signed_pack ? 'Download the unsigned working copy ZIP of ' : 'Download ZIP of ') + b.id" @click="download(b)">{{ downloading === b.id ? 'Preparing…' : b.signed_pack ? 'Download ZIP (unsigned working copy)' : 'Download ZIP' }}</button>
                  <PackLock :bundle="b" />
                  <PackAmend :bundle="b" />
                </td>
              </tr>
              <tr v-if="!shownBundles.length"><td colspan="7" class="r-empty">No bundles match these filters.</td></tr>
            </tbody>
          </table>
        </div>
      </section>

      <section v-if="bundles.length" class="r-card r-flush r-section" aria-labelledby="r-rr-h">
        <div class="r-card-head"><h2 id="r-rr-h">Registers</h2><span class="r-small r-muted" data-test="repo-register-count">{{ shownRows.length }} of {{ rows.length }} registers</span></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Registers list">
          <table class="r-table">
            <thead><tr><th scope="col">Register</th><th scope="col">Act</th><th scope="col">Location</th><th scope="col">Period</th><th scope="col">Bundle</th><th scope="col">Status</th><th scope="col" class="r-num">Missing facts</th><th scope="col">PDF</th></tr></thead>
            <tbody>
              <tr v-for="r in shownRows" :key="r.b.id + ':' + r.n">
                <td><strong>{{ r.it.form_code || r.it.format_id }}</strong><br><span class="r-xs r-muted">{{ r.it.title || r.it.format_id }}</span></td>
                <td class="r-small">{{ r.it.act_code ? actLabel(r.it.act_code) : '—' }}</td>
                <td>{{ r.it.location_name || locationName(r.it.location_id) }}</td>
                <td>{{ periodLabel(r.it.period) }}</td>
                <td class="r-small"><RLink :to="'/records/workspace/runs/' + encodeURIComponent(r.b.id) + '/preview'" class="r-mono">{{ r.b.id }}</RLink><template v-if="r.b.request?.inspection"><br>{{ r.b.request.inspection }} inspection</template></td>
                <td><span class="r-badge" :class="BUNDLE_STATUS[r.it.status]?.cls">{{ BUNDLE_STATUS[r.it.status]?.label || r.it.status }}</span></td>
                <td class="r-num"><span v-if="r.it.missing_count" class="r-badge r-warn">{{ r.it.missing_count }}</span><span v-else-if="r.it.status === 'done'">0</span><span v-else>—</span></td>
                <td><a v-if="r.it.status === 'done'" :href="pdfUrl(r.b, r.it, r.n)" target="_blank" rel="noopener" @click="pdf($event, pdfUrl(r.b, r.it, r.n))">Open PDF</a><span v-else class="r-xs r-muted">Not available</span></td>
              </tr>
              <tr v-if="!loading && !shownRows.length"><td colspan="8" class="r-empty">{{ rows.length ? 'No registers match these filters.' : 'No registers have been generated yet.' }}</td></tr>
            </tbody>
          </table>
        </div>
        <p v-if="bundles.length > MAX_DETAIL" class="r-xs r-muted r-card-body">Registers are listed for the {{ MAX_DETAIL }} most recent bundles; open an older bundle to see its registers.</p>
      </section>
    </template>
  </div>
</template>

<style>
.r-tabs{display:flex;gap:24px;border-bottom:1px solid var(--r-rule);margin-bottom:20px;flex-wrap:wrap}
.r-tabs button{background:none;border:0;border-bottom:2px solid transparent;border-radius:0;padding:10px 2px;font-weight:600;font-size:15px;color:var(--r-text-2);min-height:44px;margin-bottom:-1px;transition:color var(--r-dur) var(--r-ease),border-color var(--r-dur) var(--r-ease)}
.r-tabs button:hover{color:var(--r-head)}
.r-tabs button.active{color:var(--r-head);border-bottom-color:var(--r-orange)}
.r-repo-filters{display:grid;grid-template-columns:2fr repeat(5,minmax(0,1fr)) auto;gap:12px;align-items:end}
@media (max-width:1280px){.r-repo-filters{grid-template-columns:repeat(3,minmax(0,1fr))}.r-repo-q{grid-column:1/-1}}
@media (max-width:560px){.r-repo-filters{grid-template-columns:minmax(0,1fr)}}
</style>

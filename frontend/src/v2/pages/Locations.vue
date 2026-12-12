<script setup>
import {ref, computed, watch, onMounted, onUnmounted, nextTick} from 'vue';
import LocationForm from '../components/LocationForm.vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import JourneyNext from '../components/JourneyNext.vue';
import {api, asList} from '../api.js';
import {store, refreshLocations, refreshDatasets, rememberLocations} from '../store.js';
import {EST_TYPES} from '../constants.js';
import {P, can} from '../nav.js';
import {wctx} from '../workContext.js';
import {clientListAllowed} from '../clientScope.js'; // O-7
import {loadFilters, saveFilters} from '../journey.js';

const editing = ref(null);     // null | 'new' | location
const confirmId = ref('');
const busyId = ref('');
const error = ref(null);
const notice = ref('');
const loading = ref(true);
const blocked = ref(false); // O-7: no client chosen or assigned yet, or no location.read
const estLabel = v => EST_TYPES.find(t => t.value === v)?.label || v;

// The list pages through GET /locations (phase 2 A): an organisation may
// hold 10,000 locations, so it searches and filters on the server and shows
// 100 at a time.
const rows = ref([]), next = ref(''), total = ref(0), inScope = ref(0), facets = ref({states: [], types: []});
const filterScope = () => wctx.context.entity_id || 'org';
const savedFilters = loadFilters('locations', filterScope());
const q = ref(savedFilters?.q || ''), fState = ref(savedFilters?.state || ''), fType = ref(savedFilters?.type || ''), more = ref(false);
watch([q, fState, fType], () => saveFilters('locations', filterScope(), {q: q.value, state: fState.value, type: fType.value}));
let seq = 0, timer = null;
const filtered = computed(() => Boolean(q.value.trim() || fState.value || fType.value));
async function list(append = false) {
  const my = ++seq;
  const p = new URLSearchParams({limit: '100'});
  if (q.value.trim()) p.set('q', q.value.trim());
  if (fState.value) p.set('state', fState.value);
  if (fType.value) p.set('type', fType.value);
  if (append && next.value) p.set('after', next.value);
  more.value = append;
  try {
    // O-7: no call a role or an unchosen client would refuse (same gate as the store)
    if (!await clientListAllowed('location.read')) {
      if (my === seq) { rows.value = []; next.value = ''; total.value = 0; inScope.value = 0; blocked.value = true; }
      return;
    }
    if (my !== seq) return;
    blocked.value = false;
    const v = await api('/locations?' + p.toString());
    if (my !== seq) return;
    const page = asList(v, 'locations');
    rememberLocations(page);
    rows.value = append ? [...rows.value, ...page] : page;
    next.value = v?.next || ''; total.value = Number(v?.total ?? page.length); inScope.value = Number(v?.total_in_scope ?? total.value);
    if (v?.facets) facets.value = v.facets;
  } catch (e) { if (my === seq) error.value = e; }
  finally { if (my === seq) { loading.value = false; more.value = false; } }
}
function searchSoon() { clearTimeout(timer); timer = setTimeout(() => list(false), 250); }
watch([fState, fType], () => list(false));
onMounted(() => { list(false); refreshDatasets().catch(() => {}); });
onUnmounted(() => clearTimeout(timer));
async function reload() { await Promise.allSettled([list(false), refreshLocations()]); }

async function startAdd() { editing.value = 'new'; notice.value = ''; await nextTick(); document.getElementById('lf-name')?.focus(); }
async function startEdit(l) { editing.value = l; notice.value = ''; await nextTick(); document.getElementById('lf-name')?.focus(); }
async function saved(l) {
  notice.value = editing.value === 'new' ? `Added ${l?.name || 'location'}.` : `Saved ${l?.name || 'location'}.`;
  editing.value = null;
  await reload();
}
async function remove(l) {
  if (confirmId.value !== l.id) { confirmId.value = l.id; return; }
  busyId.value = l.id; error.value = null;
  try {
    await api(`/locations/${encodeURIComponent(l.id)}`, {method: 'DELETE'});
    notice.value = `Deleted ${l.name}.`; confirmId.value = '';
    await reload();
  } catch (e) { error.value = e; }
  finally { busyId.value = ''; }
}
const picked = ref([]);
const intoId = ref('');
const merging = ref(false);
const nameOf = id => rows.value.find(l => l.id === id)?.name || id;
const establishments = computed(() => rows.value.filter(l => !l.merged_into && !picked.value.includes(l.id)));
function togglePick(id, on) {
  picked.value = on ? [...picked.value, id] : picked.value.filter(x => x !== id);
}
async function mergePlaces() {
  if (!intoId.value || !picked.value.length) return;
  merging.value = true; error.value = null;
  try {
    const r = await api('/locations/merge', {method: 'POST', body: {into: intoId.value, location_ids: picked.value}});
    notice.value = r.note || `Merged into ${nameOf(intoId.value)}.`;
    picked.value = []; intoId.value = '';
    await reload();
  } catch (e) { error.value = e; }
  finally { merging.value = false; }
}
async function separate(l) {
  busyId.value = l.id; error.value = null;
  try {
    await api('/locations/unmerge', {method: 'POST', body: {location_ids: [l.id]}});
    notice.value = `${l.name} is its own place again.`;
    await reload();
  } catch (e) { error.value = e; }
  finally { busyId.value = ''; }
}
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><h1>Locations</h1><p>Each establishment or site. State and establishment type decide which registers can apply. Add one site, or upload the workbook for many.</p></div>
      <div class="r-row">
        <RLink :to="P.mwRates" class="r-btn r-ghost" data-test="locations-mw-rates">Minimum-wage rates</RLink>
        <RLink v-if="can('holiday_calendar.read')" :to="P.holidayCalendar" class="r-btn r-ghost" data-test="locations-holiday-calendar">Holiday calendar</RLink>
        <template v-if="can('location.manage')">
        <RLink to="/records/workspace/organizations/current/locations/upload" class="r-btn" data-test="locations-bulk">Bulk upload</RLink>
        <button type="button" class="r-btn r-primary" :disabled="editing === 'new'" @click="startAdd">Add location</button>
        </template>
      </div>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <JourneyNext v-if="!loading" screen="locations" :overlay="{locationCount: inScope}" />

    <section v-if="can('location.manage') && inScope > 1" class="r-card r-section" aria-labelledby="r-merge-h">
      <h2 id="r-merge-h">Merge places that are not an establishment</h2>
      <p class="r-small">A client site or a remote group often has no address and no Shops & Establishments licence. Tick those places and choose the establishment whose registers should carry their people. You do this yourself. Nothing is merged until you confirm. The places stay on the list, and you can separate them later.</p>
      <div class="r-row">
        <label class="r-field"><span>Registers kept at</span>
          <select v-model="intoId" aria-label="Establishment that keeps the registers">
            <option value="">Choose the establishment</option>
            <option v-for="l in establishments" :key="l.id" :value="l.id">{{ l.name }}<template v-if="l.city"> · {{ l.city }}</template></option>
          </select>
        </label>
        <button type="button" class="r-btn r-primary" :disabled="merging || !intoId || !picked.length" @click="mergePlaces">{{ merging ? 'Merging…' : `Merge ${picked.length || ''}`.trim() }}</button>
      </div>
    </section>

    <section v-if="editing" class="r-card r-raised r-locedit" aria-labelledby="r-locedit-h">
      <h2 id="r-locedit-h">{{ editing === 'new' ? 'Add a location' : 'Edit ' + editing.name }}</h2>
      <LocationForm :key="editing === 'new' ? 'new' : editing.id" :location="editing === 'new' ? null : editing" id-prefix="lf" @saved="saved" @cancel="editing = null" />
    </section>

    <section class="r-card r-flush" aria-label="Locations list">
      <div v-if="!loading && inScope > 0" class="r-loc-filters" role="search" aria-label="Find locations">
        <input v-model="q" type="search" aria-label="Search locations" placeholder="Search name, code, city or pincode" data-test="locations-search" @input="searchSoon" />
        <select v-if="(facets.states || []).length > 1" v-model="fState" aria-label="State"><option value="">All states</option><option v-for="f in facets.states" :key="f.value" :value="f.value">{{ f.value }} ({{ f.count }})</option></select>
        <select v-if="(facets.types || []).length > 1" v-model="fType" aria-label="Establishment type"><option value="">All types</option><option v-for="f in facets.types" :key="f.value" :value="f.value">{{ estLabel(f.value) }} ({{ f.count }})</option></select>
        <span class="r-xs r-muted" data-test="locations-count">{{ filtered ? `${total.toLocaleString('en-IN')} of ${inScope.toLocaleString('en-IN')}` : inScope.toLocaleString('en-IN') }} location{{ inScope === 1 ? '' : 's' }}</span>
      </div>
      <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading locations…</p>
      <div v-else-if="blocked" class="r-empty" data-test="locations-blocked"><strong>No locations to show.</strong> Choose a client you are assigned to, or ask an administrator for access.</div>
      <div v-else-if="!inScope" class="r-empty" data-test="locations-empty"><strong>No locations yet.</strong> Add one establishment on this page. That is the next step. <template v-if="can('location.manage')">Or <RLink to="/records/workspace/organizations/current/locations/upload">upload a workbook</RLink>.</template><template v-else>Ask an administrator to add them.</template></div>
      <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Locations table">
        <table class="r-table">
          <thead><tr><th v-if="can('location.manage')" scope="col"><span class="r-sr">Merge</span></th><th scope="col">Location</th><th scope="col">State / city</th><th scope="col">Zone</th><th scope="col">Establishment types</th><th scope="col">Contractor details</th><th scope="col">Registrations</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
          <tbody>
            <tr v-for="l in rows" :key="l.id">
              <td v-if="can('location.manage')"><input type="checkbox" :checked="picked.includes(l.id)" :disabled="!!l.merged_into" :aria-label="'Merge ' + l.name" @change="togglePick(l.id, $event.target.checked)" /></td>
              <td><strong>{{ l.name }}</strong><br><span class="r-xs r-muted">{{ l.address || 'No address' }}<template v-if="l.pin"> · {{ l.pin }}</template></span>
                <p v-if="l.merged_into" class="r-xs">Merged into {{ nameOf(l.merged_into) }}. Not its own establishment. <button type="button" class="r-link-btn" :disabled="busyId === l.id" @click="separate(l)">Separate</button></p></td>
              <td>{{ l.state }}<br><span class="r-xs r-muted">{{ l.city }}</span></td>
              <td>{{ l.zone || '—' }}</td>
              <td><span v-for="t in l.establishment_types || []" :key="t" class="r-badge r-outline r-mr">{{ estLabel(t) }}</span></td>
              <td class="r-small"><template v-if="l.principal_employer || l.contractor">PE: {{ l.principal_employer || '—' }}<br>Contractor: {{ l.contractor || '—' }}</template><span v-else class="r-muted">—</span></td>
              <td class="r-small">{{ Object.keys(l.registrations || {}).length || '—' }}</td>
              <td class="r-nowrap">
                <button v-if="can('location.manage')" type="button" class="r-btn r-sm" @click="startEdit(l)" :aria-label="'Edit ' + l.name">Edit</button>
                <RLink :to="P.noticeData(l.id)" class="r-btn r-sm r-nd-link" :aria-label="'Notice data for ' + l.name">Notice data</RLink>
                <button v-if="can('location.manage')" type="button" class="r-btn r-sm r-danger" :disabled="busyId === l.id" @click="remove(l)" :aria-label="(confirmId === l.id ? 'Confirm delete ' : 'Delete ') + l.name">{{ busyId === l.id ? 'Deleting…' : confirmId === l.id ? 'Confirm delete' : 'Delete' }}</button>
                <button v-if="confirmId === l.id" type="button" class="r-btn r-sm r-ghost" @click="confirmId = ''">Keep</button>
              </td>
            </tr>
          </tbody>
        </table>
        <p v-if="!rows.length" class="r-empty">No location matches. <button type="button" class="r-link-btn" @click="q = ''; fState = ''; fType = ''; list(false)">Clear the filters</button></p>
        <div v-if="next" class="r-card-body"><button type="button" class="r-btn r-sm" :disabled="more" data-test="locations-more" @click="list(true)">{{ more ? 'Loading…' : `Show more (${(total - rows.length).toLocaleString('en-IN')} left)` }}</button></div>
      </div>
    </section>
  </div>
</template>

<style>
.r-locedit{margin-bottom:20px}
.r-mr{margin:0 4px 4px 0}
.r-nowrap .r-btn+.r-btn{margin-left:6px}
.r-nd-link{text-decoration:none}
.r-loc-filters{display:grid;grid-template-columns:minmax(0,2fr) minmax(0,1fr) minmax(0,1fr) auto;gap:8px;align-items:center;padding:12px 16px;border-bottom:1px solid var(--r-rule)}
.r-loc-filters input,.r-loc-filters select{min-width:0;width:100%}
@media (max-width:640px){.r-loc-filters{grid-template-columns:1fr}}
</style>

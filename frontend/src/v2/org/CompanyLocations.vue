<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-LOC-01 Locations list for one company: codes, activity and
// establishment type, scenario tags, headcount band, jurisdiction mapping
// and start date. Export writes the visible rows as CSV in the browser.
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {route} from '../router.js';
import {can} from '../nav.js';
import {dateLabel} from '../constants.js';
import {companyPath, resolveEntityId, label} from './ui.js';
import CompanyTabs from './CompanyTabs.vue';

const loading = ref(true), error = ref(null), d = ref(null), q = ref('');
async function load() {
  loading.value = true; error.value = null;
  try { const r = await resolveEntityId(route.params.organizationId || ''); d.value = await api(`/entities/${encodeURIComponent(r.id)}/locations`); }
  catch (e) { error.value = e; } finally { loading.value = false; }
}
// Large companies are paged by the server; more rows load on request.
async function more() {
  try { const m = await api(`/entities/${encodeURIComponent(d.value.entity.id)}/locations?after=${encodeURIComponent(d.value.next)}`); d.value = {...m, items: [...d.value.items, ...m.items]}; }
  catch (e) { error.value = e; }
}
onMounted(load);
const ent = computed(() => d.value?.entity || {});
const J = {accepted: ['Mapped', 'r-ok'], overridden: ['Mapped (override)', 'r-ok'], deferred: ['Deferred', 'r-warn'], unmapped: ['Unmapped', 'r-outline']};
const rows = computed(() => (d.value?.items || []).filter(l => !q.value || [l.name, l.profile.code, l.city, l.state].some(v => String(v || '').toLowerCase().includes(q.value.toLowerCase()))));
function exportCsv() {
  // Same column names as the onboarding template, so an export can be edited and uploaded again.
  const head = ['Location Code', 'Location Name', 'Company Code', 'Address', 'Pincode', 'State', 'City', 'District', 'MW Zone', 'Establishment Types', 'Appropriate Government', 'Activity Type', 'Headcount band', 'Start Date', 'Jurisdiction'];
  const esc = v => { let x = String(v ?? ''); if (/^[=+\-@]/.test(x)) x = "'" + x; return /[",\n]/.test(x) ? '"' + x.replace(/"/g, '""') + '"' : x; };
  const lines = [head, ...rows.value.map(l => [l.profile.code, l.name, ent.value.code || '', l.address, l.pin, l.state, l.city, l.profile.district, l.profile.mw_zone, (l.establishment_types || []).join(';'),
    l.appropriate_government || 'state', l.profile.activity_type, l.profile.headcount_band, l.profile.start_date, l.profile.jurisdiction.status])].map(r => r.map(esc).join(','));
  const url = URL.createObjectURL(new Blob([lines.join('\n') + '\n'], {type: 'text/csv'}));
  const a = document.createElement('a'); a.href = url; a.download = `${ent.value.code || 'company'}-locations.csv`; document.body.appendChild(a); a.click(); a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10000);
}
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Locations<template v-if="ent.name"> · {{ ent.name }}</template></p><h1>Company locations</h1><p>Each establishment of this company. Codes match the location values in your payroll files; jurisdiction improves due dates and authorities.</p></div>
      <div class="r-row" v-if="d">
        <button type="button" class="r-btn" :disabled="!rows.length" @click="exportCsv">Export locations</button>
        <RLink v-if="can('location.manage')" :to="companyPath(ent.id, '/locations/upload')" class="r-btn">Bulk upload</RLink>
        <RLink v-if="can('location.manage')" :to="companyPath(ent.id, '/locations/new')" class="r-btn r-primary">Add location</RLink>
      </div>
    </div>
    <CompanyTabs v-if="ent.id" :entity-id="ent.id" :name="ent.name" />
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading locations…</p>
    <div v-else-if="d && !d.items.length" class="r-card r-empty"><strong>No locations yet.</strong> Add a location before any wage file. <RLink v-if="can('location.manage')" :to="companyPath(ent.id, '/locations/new')" class="r-btn r-primary">Add a location</RLink>
      <RLink v-if="can('location.manage')" :to="companyPath(ent.id, '/locations/upload')" class="r-btn">Upload a workbook</RLink></div>
    <template v-else-if="d">
      <div class="r-row r-section-b" style="justify-content:space-between;flex-wrap:wrap;gap:12px">
        <label class="r-field" style="min-width:260px"><span class="r-sr">Search locations</span><input v-model="q" type="search" placeholder="Search by code, name or city" /></label>
        <span class="r-small"><RLink to="/records/workspace/jurisdictions">Jurisdiction mapping</RLink> · <RLink to="/records/workspace/location-resolver">Location mapping resolver</RLink></span>
      </div>
      <section class="r-card r-flush" aria-label="Locations">
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Company locations table"><table class="r-table" data-test="company-locations">
          <thead><tr><th scope="col">Code</th><th scope="col">Location</th><th scope="col">State / city</th><th scope="col">Activity</th><th scope="col">Establishment types</th><th scope="col">Government</th><th scope="col">Headcount</th><th scope="col">Jurisdiction</th><th scope="col">Start date</th></tr></thead>
          <tbody>
            <tr v-for="l in rows" :key="l.id">
              <td class="r-mono">{{ l.profile.code || '—' }}</td>
              <td><RLink :to="companyPath(ent.id, '/locations/' + encodeURIComponent(l.id))"><strong>{{ l.name }}</strong></RLink><span class="o-sub">{{ l.address }}<template v-if="l.pin"> · {{ l.pin }}</template></span></td>
              <td>{{ l.state }}<span class="o-sub">{{ l.city }}<template v-if="l.profile.district"> · {{ l.profile.district }}</template></span></td>
              <td>{{ l.profile.activity_type ? label(l.profile.activity_type) : '—' }}</td>
              <td><span v-for="t in l.establishment_types" :key="t" class="r-badge r-outline r-mr">{{ label(t) }}</span><span v-if="l.profile.contractors.length" class="o-sub">{{ l.profile.contractors.length }} contractor{{ l.profile.contractors.length === 1 ? '' : 's' }}</span></td>
              <td>{{ l.appropriate_government === 'central' ? 'Central' : 'State' }}</td>
              <td>{{ l.profile.headcount_band || '—' }}</td>
              <td><span class="r-badge" :class="J[l.profile.jurisdiction.status]?.[1]">{{ J[l.profile.jurisdiction.status]?.[0] || l.profile.jurisdiction.status }}</span></td>
              <td class="r-small">{{ l.profile.start_date ? dateLabel(l.profile.start_date) : '—' }}</td>
            </tr>
            <tr v-if="!rows.length"><td colspan="9" class="r-empty">No locations match.</td></tr>
          </tbody>
        </table></div>
        <div v-if="d.next" class="r-card-body"><button type="button" class="r-btn r-sm" data-test="more-locations" @click="more">Show more ({{ d.items.length }} of {{ d.total }})</button></div>
      </section>
    </template>
  </div>
</template>

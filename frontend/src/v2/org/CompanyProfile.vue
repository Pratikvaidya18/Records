<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ORG02 Company profile and history: legal identity, registrations,
// locations, the append-only change history (with the effective date and
// the runs whose periods a backdated change may affect) and the datasets and
// bundles that belong to this company.
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {route} from '../router.js';
import {can, P} from '../nav.js';
import {wctx, saveContext} from '../workContext.js';
import {num, dateLabel, periodLabel, BUNDLE_STATUS} from '../constants.js';
import {LEGAL_FORM_LABEL, KIND_LABEL, regLabel, companyPath, resolveEntityId, label} from './ui.js';
import CompanyTabs from './CompanyTabs.vue';

const loading = ref(true);
const error = ref(null);
const notice = ref('');
const d = ref(null);
const fallback = ref(false);
const busy = ref(false);
const showAll = ref(false);

async function load() {
  loading.value = true; error.value = null;
  try {
    const r = await resolveEntityId(route.params.organizationId || '');
    fallback.value = Boolean(r.fallback);
    if (!r.id) { d.value = null; return; }
    d.value = await api(`/entities/${encodeURIComponent(r.id)}`);
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
onMounted(load);
const e = computed(() => d.value?.entity || {});
const regs = computed(() => Object.entries(e.value.registrations || {}));
const fullHistory = ref(null);
const history = computed(() => showAll.value ? (fullHistory.value || d.value?.history || []) : (d.value?.history || []).slice(0, 8));
// The profile carries the newest 50 changes; the rest is paged from /history.
async function toggleAll() {
  showAll.value = !showAll.value;
  if (showAll.value && d.value?.history_next && !fullHistory.value) {
    try { fullHistory.value = (await api(`/entities/${encodeURIComponent(e.value.id)}/history?limit=500`)).items; } catch (err) { error.value = err; }
  }
}
const ACTION = {created: 'Created', updated: 'Changed', migrated: 'Created by migration', engagement_updated: 'Engagement changed', deleted: 'Deleted',
  settings_updated: 'Settings changed', profile_updated: 'Compliance profile changed', policies_updated: 'Policies changed', wage_structure_updated: 'Wage structure notes changed',
  locations_uploaded: 'Locations uploaded'};
// Runs whose periods end on or after a backdated change's month.
function affected(h) {
  if (!h.effective_from) return [];
  const m = h.effective_from.slice(0, 7);
  return (d.value?.bundles || []).filter(b => b.period_to && b.period_to >= m && new Date(b.created_at) < new Date(h.at));
}
const fieldName = f => f.startsWith('registrations.') ? regLabel(f.slice(14)) : label(f.replace(/^engagement\./, 'engagement: ').replace(/\[(\d+)\]/g, ' $1'));
async function makeActive() {
  busy.value = true; error.value = null;
  try { await saveContext({entity_id: e.value.id, location_ids: [], period: wctx.context.period}); notice.value = `${e.value.name} is now your active company.`; await load(); }
  catch (err) { error.value = err; }
  finally { busy.value = false; }
}
</script>

<template>
  <div>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading company…</p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <template v-if="!loading && d">
      <div class="r-page-head">
        <div><p class="r-eyebrow">{{ KIND_LABEL[e.kind] }}<template v-if="e.code"> · {{ e.code }}</template></p><h1>{{ e.name }}</h1>
          <div class="o-meta"><span v-if="e.common_name">{{ e.common_name }}</span><span v-if="e.legal_form">{{ LEGAL_FORM_LABEL[e.legal_form] }}</span>
            <span class="r-badge" :class="e.status === 'inactive' ? 'r-warn' : 'r-ok'">{{ e.status === 'inactive' ? 'Disabled' : 'Active' }}</span>
            <span v-if="d.active" class="r-badge r-accent">Your active company</span><span v-if="e.is_default" class="r-badge r-outline">Organisation's own entity</span>
            <span>Version {{ e.version }} · updated {{ dateLabel(e.updated_at) }}</span></div></div>
        <div class="r-row">
          <button v-if="!d.active && e.status !== 'inactive'" type="button" class="r-btn" :disabled="busy" @click="makeActive">Set as active</button>
          <RLink v-if="can('organization.manage')" :to="companyPath(e.id, '/edit')" class="r-btn r-primary">Edit company</RLink>
        </div>
      </div>
      <div v-if="fallback" class="r-alert r-warn" role="note"><span class="r-alert-icon" aria-hidden="true">!</span><div>That company was not found or is not yours to see. Showing {{ e.name }}.</div></div>
      <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
      <CompanyTabs :entity-id="e.id" :name="e.name" />

      <div class="o-two">
        <div class="r-stack">
          <section class="r-card" aria-labelledby="cp-id">
            <h2 id="cp-id">Legal identity</h2>
            <dl class="o-kv">
              <div><dt>Legal name</dt><dd>{{ e.name }}</dd></div>
              <div><dt>Company code</dt><dd class="r-mono">{{ e.code || '—' }}</dd></div>
              <div><dt>PAN</dt><dd class="r-mono">{{ e.pan_masked || '—' }}</dd></div>
              <div><dt>GSTIN</dt><dd class="r-mono">{{ e.gstin || '—' }}</dd></div>
              <div><dt>CIN</dt><dd class="r-mono">{{ e.cin || '—' }}</dd></div>
              <div><dt>Industry / activity</dt><dd>{{ e.industry || '—' }}</dd></div>
              <div><dt>Registered address</dt><dd>{{ e.address || '—' }}<template v-if="e.state">, {{ e.state }}</template></dd></div>
              <div><dt>Signatory</dt><dd>{{ e.signatory_name || '—' }}<template v-if="e.signatory_designation"> · {{ e.signatory_designation }}</template></dd></div>
              <div><dt>Group</dt><dd>{{ e.group_name || '—' }}<template v-if="d.parent"> · part of <RLink :to="companyPath(d.parent.id)">{{ d.parent.name }}</RLink></template></dd></div>
              <div v-if="d.children?.length"><dt>Group companies</dt><dd><template v-for="(c, i) in d.children" :key="c.id"><template v-if="i">, </template><RLink :to="companyPath(c.id)">{{ c.name }}</RLink></template></dd></div>
            </dl>
          </section>
          <section class="r-card" aria-labelledby="cp-reg">
            <h2 id="cp-reg">Registrations</h2>
            <p v-if="!regs.length" class="r-small r-muted">No company-level registrations recorded. <RLink v-if="can('organization.manage')" :to="companyPath(e.id, '/edit')">Add PF, ESIC, S&amp;E, CLRA or factory licence numbers</RLink></p>
            <dl v-else class="o-kv"><div v-for="[k, v] in regs" :key="k"><dt>{{ regLabel(k) }}</dt><dd class="r-mono">{{ v }}</dd></div></dl>
          </section>
          <section class="r-card r-flush" aria-labelledby="cp-loc">
            <div class="r-card-head"><h2 id="cp-loc">Locations ({{ d.locations.length }})</h2><RLink :to="companyPath(e.id, '/locations')" class="r-small">All locations</RLink></div>
            <div v-if="!d.locations.length" class="r-empty">No locations added. <RLink :to="companyPath(e.id, '/locations/upload')">Upload your location universe</RLink> to map state-wise registers.</div>
            <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Locations of this company"><table class="r-table">
              <thead><tr><th scope="col">Location</th><th scope="col">State / city</th><th scope="col">Registrations</th></tr></thead>
              <tbody><tr v-for="l in d.locations" :key="l.id"><td><RLink :to="companyPath(e.id, '/locations/' + encodeURIComponent(l.id))">{{ l.name }}</RLink></td><td>{{ l.state }}<span class="o-sub">{{ l.city }}</span></td>
                <td class="r-small">{{ Object.entries(l.registrations || {}).map(([k, v]) => regLabel(k) + ': ' + v).join(' · ') || '—' }}</td></tr></tbody>
            </table></div>
          </section>
          <section class="r-card r-flush" aria-labelledby="cp-ds">
            <div class="r-card-head"><h2 id="cp-ds">Datasets and bundles</h2><span class="r-xs r-muted">Only rows for this company's locations count</span></div>
            <div class="r-card-body">
              <h3 class="r-small">Datasets</h3>
              <p v-if="!d.datasets.length" class="r-small r-muted">No payroll data for this company yet.</p>
              <ul v-else class="r-actions-list"><li v-for="x in d.datasets" :key="x.id"><span><RLink :to="P.dataset(x.id)">{{ x.name }}</RLink><span class="o-sub">{{ num(x.employees) }} employees here · {{ (x.periods || []).map(periodLabel).join(', ') }} · {{ dateLabel(x.created_at) }}</span></span><span v-if="x.origin === 'sample'" class="r-demo-chip">Synthetic</span></li></ul>
              <h3 class="r-small r-section-sm">Bundles</h3>
              <p v-if="!d.bundles.length" class="r-small r-muted">No register bundles generated for this company.</p>
              <ul v-else class="r-actions-list"><li v-for="b in d.bundles.slice(0, 8)" :key="b.id"><span><RLink :to="P.bundle(b.id)" class="r-mono">{{ b.id }}</RLink><span class="o-sub">{{ b.period_from ? periodLabel(b.period_from) + (b.period_to !== b.period_from ? ' – ' + periodLabel(b.period_to) : '') : '' }} · {{ dateLabel(b.created_at) }} · {{ b.done }}/{{ b.total }}</span></span><span class="r-badge" :class="BUNDLE_STATUS[b.status]?.cls">{{ BUNDLE_STATUS[b.status]?.label || b.status }}</span></li></ul>
            </div>
          </section>
        </div>
        <section class="r-card" aria-labelledby="cp-hist">
          <h2 id="cp-hist">Change history</h2>
          <p class="r-xs r-muted">Append-only. Each change keeps the earlier values; approved outputs from before a change are not altered.</p>
          <ol class="o-timeline" data-test="history">
            <li v-for="h in history" :key="h.id">
              <strong>{{ ACTION[h.action] || label(h.action) }}</strong> <span class="o-when">· v{{ h.version }} · {{ dateLabel(h.at) }}<template v-if="h.actor_name"> · {{ h.actor_name }}</template></span>
              <div v-if="h.effective_from" class="r-xs"><span class="r-badge r-info">Effective {{ dateLabel(h.effective_from) }}</span></div>
              <ul v-if="h.changes?.length" class="o-change">
                <li v-for="c in h.changes.slice(0, 8)" :key="c.field"><span class="r-muted">{{ fieldName(c.field) }}:</span> <del v-if="c.from">{{ c.from }}</del><template v-if="c.from && c.to"> → </template><ins v-if="c.to">{{ c.to }}</ins><span v-if="!c.to && c.from" class="r-xs r-muted"> (cleared)</span></li>
                <li v-if="h.changes.length > 8" class="r-xs r-muted">and {{ h.changes.length - 8 }} more</li>
              </ul>
              <p v-if="h.note" class="r-xs r-muted r-m0">“{{ h.note }}”</p>
              <p v-if="affected(h).length" class="r-xs r-m0"><span class="r-badge r-warn">{{ affected(h).length }} earlier run{{ affected(h).length === 1 ? '' : 's' }} cover this date</span> <RLink v-for="b in affected(h).slice(0, 3)" :key="b.id" :to="P.bundle(b.id)" class="r-mono"> {{ b.id }}</RLink> — regenerate if the change matters; the earlier outputs stay as approved.</p>
            </li>
          </ol>
          <button v-if="(d.history || []).length > 8" type="button" class="r-link-btn r-small" @click="toggleAll">{{ showAll ? 'Show fewer' : d.history_next ? 'Show all changes' : 'Show all ' + d.history.length + ' changes' }}</button>
        </section>
      </div>
    </template>
    <div v-else-if="!loading && !error" class="r-card r-empty"><strong>No companies yet.</strong> <RLink to="/records/workspace/organizations/new">Add a company</RLink></div>
  </div>
</template>

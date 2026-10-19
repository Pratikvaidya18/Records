<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-SCOPE-02 Scope matrix: Location → Act → registers, returns and records
// with status; row actions Why applicable, Data required, Hold/Exclude.
import {ref, reactive, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import HPill from '../../components/owner/HPill.vue';
import ScopeWhy from './ScopeWhy.vue';
import ScopeDataReq from './ScopeDataReq.vue';
import OverrideModal from './OverrideModal.vue';
import RequestModal from './RequestModal.vue';
import {api, HP, SCOPE_STATUS, ITEM_TYPE, fmtTime} from '../../ownerH.js';
import {can} from '../../nav.js';
import {actLabel} from '../../constants.js';

const data = ref(null), error = ref(null), loading = ref(true), notice = ref('');
const f = reactive({location: '', act: '', type: '', frequency: '', template: '', auto: '', status: 'in_scope', q: ''});
const drawer = ref(null); // {kind, item, action}
const full = ref(false); // every tracker column, or the compact set
async function load() {
  loading.value = true; error.value = null;
  try { data.value = await api('/scope/matrix'); } catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(load);
const rows = computed(() => data.value?.items || []);
const opt = k => [...new Set(rows.value.map(r => r.item[k]).filter(Boolean))].sort();
const inScope = s => !['not_applicable', 'superseded'].includes(s);
const shown = computed(() => rows.value.filter(r => {
  const it = r.item;
  return (!f.location || it.location_id === f.location) && (!f.act || it.act_code === f.act) && (!f.type || it.item_type === f.type)
    && (!f.frequency || it.frequency === f.frequency) && (!f.template || it.template_status === f.template) && (!f.auto || it.auto_generation === f.auto)
    && (f.status === 'all' || (f.status === 'in_scope' ? inScope(r.effective_status) : r.effective_status === f.status))
    && (!f.q || (it.name + ' ' + it.form_id + ' ' + it.act).toLowerCase().includes(f.q.toLowerCase()));
}));
const tree = computed(() => {
  const locs = new Map();
  for (const r of shown.value) {
    const it = r.item;
    if (!locs.has(it.location_id)) locs.set(it.location_id, {id: it.location_id, name: it.location_name, state: it.state, acts: new Map(), n: 0});
    const l = locs.get(it.location_id); l.n++;
    const key = it.act || actLabel(it.act_code);
    if (!l.acts.has(key)) l.acts.set(key, []);
    l.acts.get(key).push(r);
  }
  return [...locs.values()];
});
const locNames = computed(() => [...new Map(rows.value.map(r => [r.item.location_id, r.item.location_name])).entries()]);
function clear() { Object.assign(f, {location: '', act: '', type: '', frequency: '', template: '', auto: '', status: 'in_scope', q: ''}); }
function saved(msg) { drawer.value = null; notice.value = msg; load(); }
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Prepare · Scope</p><h1>Scope matrix</h1><p>Every obligation per location and Act, with its status and why it applies.</p></div>
      <div class="h-row-actions"><RLink :to="HP.build" class="r-btn">Scope builder</RLink><RLink :to="HP.overrides" class="r-btn r-ghost">Overrides</RLink></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading the scope…</p>
    <div v-else-if="!data?.version" class="r-card r-empty"><strong>No scope generated yet</strong>Generate it in the <RLink :to="HP.build">Scope builder</RLink>.</div>
    <template v-else>
      <div class="h-tiles" aria-label="Scope summary">
        <div class="h-tile"><strong>{{ data.counts.applicable || 0 }}</strong><span>Applicable</span></div>
        <div class="h-tile"><strong>{{ data.counts.insufficient_evidence || 0 }}</strong><span>Need facts</span></div>
        <div class="h-tile"><strong>{{ (data.counts.held || 0) + (data.counts.excluded || 0) }}</strong><span>Held or excluded</span></div>
        <div class="h-tile"><strong>{{ data.counts['type:record'] || 0 }}</strong><span>Maintain-only records</span></div>
      </div>
      <p class="r-xs r-muted">Scope v{{ data.version.version }} · period {{ data.version.period }} · {{ data.version.library_release }} · generated {{ fmtTime(data.version.generated_at) }} by {{ data.version.generated_by }}</p>
      <form class="r-card h-toolbar" role="search" aria-label="Filter the scope matrix" @submit.prevent>
        <label class="r-field"><span>Search</span><input v-model="f.q" type="search" placeholder="Register name, form or Act" /></label>
        <label class="r-field"><span>Location</span><select v-model="f.location" aria-label="Location"><option value="">All locations</option><option v-for="[id, n] in locNames" :key="id" :value="id">{{ n }}</option></select></label>
        <label class="r-field"><span>Act</span><select v-model="f.act" aria-label="Act"><option value="">All Acts</option><option v-for="a in opt('act_code')" :key="a" :value="a">{{ actLabel(a) }}</option></select></label>
        <label class="r-field"><span>Type</span><select v-model="f.type" aria-label="Obligation type"><option value="">Registers, returns, records</option><option v-for="(l, k) in ITEM_TYPE" :key="k" :value="k">{{ l }}</option></select></label>
        <label class="r-field"><span>Frequency</span><select v-model="f.frequency" aria-label="Frequency"><option value="">Any</option><option v-for="x in opt('frequency')" :key="x" :value="x">{{ x }}</option></select></label>
        <label class="r-field"><span>Template</span><select v-model="f.template" aria-label="Template status"><option value="">Any</option><option value="mapped">Mapped</option><option value="not_found">Not found</option></select></label>
        <label class="r-field"><span>Auto-generation</span><select v-model="f.auto" aria-label="Auto-generation"><option value="">Any</option><option value="Y">Yes</option><option value="N">No</option></select></label>
        <label class="r-field"><span>Status</span><select v-model="f.status" aria-label="Status"><option value="in_scope">In scope</option><option value="all">All, including not applicable</option><option v-for="(s, k) in SCOPE_STATUS" :key="k" :value="k">{{ s.label }}</option></select></label>
        <button type="button" class="r-btn r-ghost" @click="clear">Reset filters</button>
      </form>
      <div class="r-spread"><p class="r-small" data-test="matrix-count">{{ shown.length }} of {{ rows.length }} obligations</p>
        <label class="r-check r-small"><input v-model="full" type="checkbox" /> Show all columns (government, SLA, retention, Labour Code ready, auto-generation)</label></div>
      <p v-if="!shown.length" class="r-card r-empty">No obligations match these filters.</p>
      <details v-for="l in tree" :key="l.id" class="r-card r-section h-loc" open>
        <summary><strong>{{ l.name }}</strong> <span class="r-small r-muted">{{ l.state }} · {{ l.n }} obligations</span></summary>
        <details v-for="[act, list] in l.acts" :key="act" class="h-act" open>
          <summary>{{ act }} <span class="r-xs r-muted">({{ list.length }})</span></summary>
          <div class="r-table-wrap" tabindex="0" role="region" :aria-label="act + ' at ' + l.name">
            <table class="r-table"><thead><tr><th scope="col">Register / return / record</th><th scope="col">Type</th><th scope="col">Frequency</th><th v-if="full" scope="col">Government</th><th scope="col">Maintained by</th><th v-if="full" scope="col" class="r-num">SLA days</th><th v-if="full" scope="col">Retention</th><th v-if="full" scope="col">Labour Code ready</th><th v-if="full" scope="col">Auto-gen</th><th scope="col">Template</th><th scope="col">Status</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
              <tbody><tr v-for="r in list" :key="r.item.id">
                <td><RLink :to="HP.obligation(r.item.id)"><strong>{{ r.item.name }}</strong></RLink><br><span class="r-xs r-muted">{{ r.item.form_id || '—' }}<template v-if="r.item.remarks"> · {{ r.item.remarks }}</template></span></td>
                <td>{{ ITEM_TYPE[r.item.item_type] }}</td><td class="r-small">{{ r.item.frequency || '—' }}</td><td v-if="full" class="r-small">{{ r.item.appropriate_government || '—' }}</td>
                <td class="r-small">{{ r.item.maintained_by || '—' }}</td><td v-if="full" class="r-num">{{ r.item.sla_days || '—' }}</td><td v-if="full" class="r-small">{{ r.item.retention || '—' }}</td>
                <td v-if="full">{{ r.item.labour_code_ready || '—' }}</td><td v-if="full">{{ r.item.auto_generation }}</td><td class="r-small">{{ r.item.template_status === 'mapped' ? 'Mapped' : 'Not found' }}</td>
                <td><HPill :map="SCOPE_STATUS" :value="r.effective_status" /><span v-if="r.open_requests" class="r-badge r-outline">{{ r.open_requests }} request</span></td>
                <td class="h-actions-cell"><div class="h-row-actions">
                  <button type="button" class="r-btn r-sm" :aria-label="'Why applicable: ' + r.item.name + ' at ' + l.name" @click="drawer = {kind: 'why', item: r.item}">Why</button>
                  <button type="button" class="r-btn r-sm" :aria-label="'Data required: ' + r.item.name + ' at ' + l.name" @click="drawer = {kind: 'req', item: r.item}">Data</button>
                  <button v-if="can('scope.manage') && !r.override" type="button" class="r-btn r-sm r-ghost" :aria-label="'Hold or exclude: ' + r.item.name + ' at ' + l.name" @click="drawer = {kind: 'override', item: r.item}">Hold/Exclude</button>
                  <button v-if="can('scope.request')" type="button" class="r-btn r-sm r-ghost" :aria-label="'Dispute: ' + r.item.name + ' at ' + l.name" @click="drawer = {kind: 'request', item: r.item}">Dispute</button>
                </div></td></tr></tbody></table>
          </div>
        </details>
      </details>
    </template>
    <ScopeWhy v-if="drawer?.kind === 'why'" :item-id="drawer.item.id" @close="drawer = null" />
    <ScopeDataReq v-if="drawer?.kind === 'req'" :item-id="drawer.item.id" @close="drawer = null" />
    <OverrideModal v-if="drawer?.kind === 'override'" :item="drawer.item" @close="drawer = null" @saved="o => saved((o.action === 'hold' ? 'Held: ' : 'Excluded: ') + o.name)" />
    <RequestModal v-if="drawer?.kind === 'request'" :item="drawer.item" @close="drawer = null" @saved="c => saved('Request sent for review: ' + c.name)" />
  </div>
</template>

<style>
.h-loc>summary,.h-act>summary{cursor:pointer;min-height:44px;display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.h-act{margin:6px 0 10px;padding-left:6px;border-left:3px solid var(--r-rule)}
.h-act>summary{font-weight:600}
.h-actions-cell{min-width:300px}
.h-actions-cell .h-row-actions{flex-wrap:nowrap}
@media (max-width:760px){.h-actions-cell{min-width:0}.h-actions-cell .h-row-actions{flex-wrap:wrap}}
</style>

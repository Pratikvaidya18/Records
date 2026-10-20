<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-APP-01 Applicability by level (workstream P): the registers that apply
// to one company in one wage month, grouped as Company-level, Location:
// <name> (state) and Contractor: <name>, each with why it applies or not
// (establishment type, industry, headcount threshold with the headcount
// used, appropriate government per Act, regime by date) and the effective
// settings each location used.
import {ref, reactive, computed, onMounted} from 'vue';
import {api} from '../api.js';
import {route} from '../router.js';
import ApiAlert from '../components/ApiAlert.vue';
import CompanyTabs from './CompanyTabs.vue';
import {resolveEntityId} from './ui.js';
import {SOURCE_LABEL, STATUS_LABEL, STATUS_CLASS, OUTCOME_LABEL, FACTOR_LABEL} from './layers.js';

const st = reactive({loading: true, error: null, entity: null});
const now = new Date();
const period = ref(`${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`);
const showAll = ref(false);
const res = ref(null);
const open = reactive({});
const shownGroups = computed(() => (res.value?.groups || []).map(g => ({...g, shown: g.registers.filter(r => showAll.value || ['applicable', 'to_confirm', 'format_not_supplied'].includes(r.status))})));
const locView = id => (res.value?.locations || []).find(l => l.location_id === id);

async function load() {
  st.loading = true; st.error = null;
  try {
    if (!st.entity) {
      const r = await resolveEntityId(route.params.organizationId || '');
      st.entity = r.items.find(x => x.id === r.id) || {id: r.id, name: ''};
    }
    res.value = await api(`/entities/${encodeURIComponent(st.entity.id)}/applicability-layers?period=${encodeURIComponent(period.value)}`);
  } catch (e) { st.error = e; } finally { st.loading = false; }
}
onMounted(load);
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Organization<template v-if="st.entity"> · {{ st.entity.name }}</template></p><h1>Applicability by level</h1>
      <p>Company-level registers once per company, then each location's State registers, then each contractor's.</p></div></div>
    <CompanyTabs v-if="st.entity" :entity-id="st.entity.id" :name="st.entity.name" />
    <form class="r-row" aria-label="Wage month" @submit.prevent="load">
      <label class="r-field"><span>Wage month</span><input v-model="period" type="month" data-test="layers-period" /></label>
      <button type="submit" class="r-btn" :disabled="st.loading">Show</button>
      <label class="r-check"><input type="checkbox" v-model="showAll" data-test="layers-show-all" /> Also show registers that do not apply</label>
    </form>
    <ApiAlert :error="st.error" @dismiss="st.error = null" />
    <p v-if="st.loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-else-if="res">
      <p class="r-alert r-info" role="note" data-test="layers-regime"><span>{{ res.regime_note }}</span></p>
      <p class="r-xs r-muted">{{ (res.notes || []).join(' ') }} Sphere table: {{ res.sphere_provenance }}; obligation library: {{ res.library_provenance }}.</p>
      <p v-if="!res.locations?.length" class="r-empty">This company has no locations yet. Add locations to see location and contractor registers.</p>
      <section v-for="g in shownGroups" :key="g.key" class="r-card r-section-sm" :data-test="'group-' + g.level" :aria-label="g.title">
        <h2 class="r-m0">{{ g.title }}</h2>
        <p class="r-xs r-muted">{{ g.counts.applicable || 0 }} apply · {{ g.counts.to_confirm || 0 }} to confirm · {{ g.counts.not_applicable || 0 }} do not apply · {{ g.counts.superseded || 0 }} superseded</p>
        <details v-if="g.level === 'location' && locView(g.location_id)" class="r-small">
          <summary>Settings used</summary>
          <ul class="r-xs"><li>Industry: {{ locView(g.location_id).effective.industry.value || 'not set' }} ({{ SOURCE_LABEL[locView(g.location_id).effective.industry.source] }})</li>
            <li>Establishment types: {{ locView(g.location_id).effective.establishment_types.value.join(', ') || 'not set' }} ({{ SOURCE_LABEL[locView(g.location_id).effective.establishment_types.source] }})</li>
            <li>Central for: {{ locView(g.location_id).governments.filter(x => x.government === 'central').map(x => x.act_code).join(', ') || 'no Act' }}</li>
            <li v-if="locView(g.location_id).employees.length">Minimum wages by employee: {{ locView(g.location_id).employees.map(e => e.employee_code + ' ' + e.government + ' (' + (SOURCE_LABEL[e.government_source] || e.government_source) + ')').join('; ') }}</li></ul>
        </details>
        <p v-if="!g.shown.length" class="r-empty">No register applies here for this month.</p>
        <div v-else class="r-table-wrap" tabindex="0" role="region" :aria-label="'Registers: ' + g.title"><table class="r-table">
          <thead><tr><th scope="col">Register</th><th scope="col">Form</th><th scope="col">Rules</th><th scope="col">Status</th><th scope="col">Why</th></tr></thead>
          <tbody><template v-for="r in g.shown" :key="g.key + r.key"><tr :data-test="'reg-' + r.status">
            <td>{{ r.name }}<br /><span class="r-xs r-muted">{{ r.act }}</span><span v-if="r.locations && r.locations.length" class="r-xs r-muted"><br />Locations: {{ r.locations.join(', ') }}</span></td>
            <td>{{ r.form_id || '—' }}</td>
            <td>{{ r.jurisdiction }}<span v-if="r.government" class="r-xs r-muted"><br />{{ r.government.government === 'central' ? 'Central' : 'State' }} government</span></td>
            <td><span class="r-badge" :class="STATUS_CLASS[r.status]">{{ STATUS_LABEL[r.status] || r.status }}</span></td>
            <td><button type="button" class="r-btn r-sm r-ghost" :aria-expanded="Boolean(open[g.key + r.key])" @click="open[g.key + r.key] = !open[g.key + r.key]">{{ open[g.key + r.key] ? 'Hide' : 'Why' }}</button></td>
          </tr>
          <tr v-if="open[g.key + r.key]"><td colspan="5"><ul class="r-xs o-errlist"><li v-for="(f, i) in r.why" :key="i"><strong>{{ FACTOR_LABEL[f.factor] || f.factor }}</strong> · {{ OUTCOME_LABEL[f.outcome] || f.outcome }}: {{ f.text }}<span v-if="f.source" class="r-muted"> [{{ f.source }}]</span></li></ul></td></tr>
          </template></tbody>
        </table></div>
      </section>
    </template>
  </div>
</template>

<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Location applicability (workstream P): the effective value of every
// company default at this location, marked "Inherited from company" or
// "Overridden here"; the location's overrides; its contractor engagements
// (a contractor engaged here, or this company as the contractor of another
// principal employer, each with its own appropriate government); and the
// appropriate government decided per Act with its legal basis.
import {ref, reactive, computed, onMounted, watch} from 'vue';
import {api} from '../api.js';
import {can} from '../nav.js';
import {errorList} from './ui.js';
import {SOURCE_LABEL, isInherited, EST_TYPES, HC_KEYS, AG_LABEL} from './layers.js';

const props = defineProps({locationId: {type: String, required: true}});
const st = reactive({loading: true, saving: false, error: null, errs: [], saved: '', version: 0});
const m = ref(null);
const blank = () => ({establishment_types: [], industry: '', appropriate_government: '', central_sphere: null, central_sphere_basis: '',
  headcount: {direct: '', contract: '', migrant: '', women: ''}, mw_scheduled_employment: '', engagements: []});
const form = reactive(blank());
const manage = computed(() => can('location.manage'));
const view = computed(() => m.value?.view || null);
const industries = computed(() => m.value?.lists?.industries || []);
const indLabel = k => industries.value.find(i => i.key === k)?.label || k || '—';
const sphere = computed({get: () => form.central_sphere === null || form.central_sphere === undefined ? '' : String(form.central_sphere),
  set: v => { form.central_sphere = v === '' ? null : v === 'true'; }});
const rows = computed(() => {
  const e = view.value?.effective;
  if (!e) return [];
  const out = [
    ['Establishment types', (e.establishment_types.value || []).map(t => EST_TYPES[t] || t).join(', ') || '—', e.establishment_types.source],
    ['Industry', indLabel(e.industry.value), e.industry.source],
    ['Appropriate government default', AG_LABEL[e.appropriate_government.value] || e.appropriate_government.value, e.appropriate_government.source],
    ['Central sphere', e.central_sphere.value ? 'Yes' + (e.central_sphere_basis ? ' (' + e.central_sphere_basis + ')' : '') : 'No', e.central_sphere.source],
    ['Branches in more than one State', e.multi_state_branches.value ? 'Yes' : 'No', e.multi_state_branches.source],
  ];
  for (const [k, t] of HC_KEYS) out.push([t, e.headcount[k]?.value || '—', e.headcount[k]?.source || 'not_set']);
  return out;
});

async function load() {
  st.loading = true; st.error = null;
  try {
    const r = await api(`/locations/${encodeURIComponent(props.locationId)}/applicability-settings`);
    m.value = r; st.version = r.version || 0;
    const d = r.data || {};
    Object.assign(form, blank(), d, {headcount: {...blank().headcount, ...(d.headcount || {})}, engagements: (d.engagements || []).map(x => ({...x}))});
  } catch (e) { st.error = e; } finally { st.loading = false; }
}
async function save() {
  st.saving = true; st.errs = []; st.saved = '';
  try {
    const r = await api(`/locations/${encodeURIComponent(props.locationId)}/applicability-settings`, {method: 'PUT', body: {data: {...form}, version: st.version}});
    st.saved = `Saved (version ${r.version}).`;
    await load();
  } catch (e) { st.errs = errorList(e); } finally { st.saving = false; }
}
function toggleType(t, on) {
  const s = new Set(form.establishment_types); on ? s.add(t) : s.delete(t); form.establishment_types = Object.keys(EST_TYPES).filter(k => s.has(k));
}
const addEngagement = () => form.engagements.push({name: '', self_as_contractor: false, principal_employer: '', appropriate_government: '', basis: '', contract_headcount: '', migrant_headcount: ''});
onMounted(load);
watch(() => props.locationId, load);
</script>

<template>
  <section class="r-card" aria-labelledby="la-h" data-test="location-applicability">
    <h2 id="la-h">Applicability at this location</h2>
    <p class="r-small r-muted">Values come from the company defaults unless this location overrides them. The appropriate government is decided Act by Act.</p>
    <p v-if="st.loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <div v-else-if="st.error" class="r-alert r-err" role="alert"><div>Could not load: {{ st.error.message }} <button type="button" class="r-btn r-sm" @click="load">Try again</button></div></div>
    <template v-else>
      <dl class="o-kv" data-test="effective-table" aria-label="Effective settings">
        <div v-for="[k, v, s] in rows" :key="k"><dt>{{ k }}</dt><dd>{{ v }}
          <span class="r-badge" :class="isInherited(s) ? 'r-outline' : s.startsWith('location') ? 'r-ok' : ''" :data-test="'src-' + k">{{ SOURCE_LABEL[s] || s }}</span></dd></div>
      </dl>

      <details class="r-section-sm" data-test="act-governments">
        <summary>Appropriate government per Act ({{ (view?.governments || []).filter(g => g.government === 'central').length }} Central)</summary>
        <ul class="r-small o-errlist">
          <li v-for="g in view?.governments || []" :key="g.act_code"><strong>{{ g.act }}: {{ g.government === 'central' ? 'Central' : 'State' }}</strong> — {{ g.reason }}
            <br /><span class="r-xs r-muted">{{ g.section }}: {{ g.basis }} <a :href="g.source_url" target="_blank" rel="noopener noreferrer">Source</a> ({{ g.checked }})</span></li>
        </ul>
        <p class="r-xs r-muted">Research reading, provenance records_research_unverified. Not legal advice; pending legal review.</p>
      </details>
      <p v-if="view?.mw_default" class="r-small r-section-sm">Minimum wages default here: <strong>{{ view.mw_default.government === 'central' ? 'Central' : 'State' }}</strong>
        <template v-if="view.mw_default.scheduled_employment">, scheduled employment “{{ view.mw_default.scheduled_employment }}” ({{ SOURCE_LABEL[view.mw_default.scheduled_source] || view.mw_default.scheduled_source }})</template>. An employee's own value in the employee master wins.</p>

      <form class="r-stack r-section-sm" novalidate aria-label="Location overrides" @submit.prevent="save">
        <h3 class="r-m0">Overrides</h3>
        <div v-if="st.errs.length" class="r-alert r-err" role="alert"><div><strong>Not saved.</strong><ul class="o-errlist"><li v-for="x in st.errs" :key="x">{{ x }}</li></ul></div></div>
        <p v-if="st.saved" class="r-alert r-ok" role="status">{{ st.saved }}</p>
        <fieldset :disabled="!manage"><legend class="r-label">Establishment types (empty: the location record's types, else the company's)</legend>
          <div class="o-chips"><label v-for="(t, k) in EST_TYPES" :key="k" class="o-chip" :class="{on: form.establishment_types.includes(k)}"><input type="checkbox" :checked="form.establishment_types.includes(k)" @change="toggleType(k, $event.target.checked)" /> {{ t }}</label></div>
        </fieldset>
        <div class="o-two">
          <label class="r-field"><span>Industry</span><select v-model="form.industry" :disabled="!manage" data-test="la-industry"><option value="">Inherit from company</option>
            <option v-for="i in industries" :key="i.key" :value="i.key">{{ i.label }}{{ i.central_sphere ? ' (central sphere)' : '' }}</option></select></label>
          <label class="r-field"><span>Appropriate government default</span><select v-model="form.appropriate_government" :disabled="!manage"><option value="">Inherit</option>
            <option v-for="(t, k) in AG_LABEL" :key="k" :value="k">{{ t }}</option></select></label>
          <label class="r-field"><span>Central sphere</span><select v-model="sphere" :disabled="!manage"><option value="">Inherit</option><option value="true">Yes</option><option value="false">No</option></select></label>
          <label v-if="form.central_sphere" class="r-field"><span>Basis *</span><input v-model="form.central_sphere_basis" maxlength="300" :disabled="!manage" /></label>
          <label v-for="[k, t] in HC_KEYS" :key="k" class="r-field"><span>{{ t }} here</span><input v-model="form.headcount[k]" placeholder="number or band" :disabled="!manage" /></label>
          <label class="r-field"><span>Minimum wages: scheduled employment</span><input v-model="form.mw_scheduled_employment" maxlength="160" placeholder="From the industry when empty" :disabled="!manage" /></label>
        </div>
        <fieldset :disabled="!manage" data-test="engagements"><legend class="r-label">Contractor engagements at this site</legend>
          <p v-if="!form.engagements.length" class="r-small r-muted">None recorded here. Contractors on the location record are used, with the location's appropriate government.</p>
          <div v-for="(e, i) in form.engagements" :key="i" class="r-soft-card r-section-sm o-two">
            <label class="r-field"><span>Contractor name</span><input v-model="e.name" :aria-label="'Contractor ' + (i + 1)" /></label>
            <label class="r-check"><input type="checkbox" v-model="e.self_as_contractor" /> This company is the contractor here</label>
            <label v-if="e.self_as_contractor" class="r-field"><span>Principal employer</span><input v-model="e.principal_employer" /></label>
            <label class="r-field"><span>Appropriate government</span><select v-model="e.appropriate_government"><option value="">As the location</option><option value="state">State</option><option value="central">Central</option></select></label>
            <label class="r-field"><span>Basis</span><input v-model="e.basis" maxlength="300" /></label>
            <label class="r-field"><span>Contract labour</span><input v-model="e.contract_headcount" /></label>
            <label class="r-field"><span>Migrant workmen</span><input v-model="e.migrant_headcount" /></label>
            <button v-if="manage" type="button" class="r-btn r-sm r-ghost" @click="form.engagements.splice(i, 1)">Remove</button>
          </div>
          <button v-if="manage" type="button" class="r-btn r-sm r-section-sm" data-test="add-engagement" @click="addEngagement">Add engagement</button>
        </fieldset>
        <div v-if="manage"><button type="submit" class="r-btn r-primary" :disabled="st.saving" data-test="save-location-applicability">{{ st.saving ? 'Saving…' : 'Save overrides' }}</button></div>
      </form>
    </template>
  </section>
</template>

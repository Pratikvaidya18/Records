<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-LOC-03 Location detail (activity, establishment type, scenario tags,
// start date) with the jurisdiction block of CL-LOC-04: the suggested labour
// office / circle with its confidence, and Accept | Override | Defer.
// "new" creates a location in the company.
import {ref, reactive, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {route, navigate} from '../router.js';
import {can} from '../nav.js';
import {useUnsaved} from '../workContext.js';
import {dateLabel} from '../constants.js';
import {companyPath, resolveEntityId, errorList, label, ALL_STATES} from './ui.js';
import CompanyTabs from './CompanyTabs.vue';

const creating = computed(() => route.params.locationId === 'new');
const loading = ref(true), error = ref(null), errs = ref([]), saved = ref(''), busy = ref('');
const ent = ref(null), meta = ref(null), loc = ref(null);
const f = reactive({code: '', name: '', address: '', pin: '', state: '', city: '', district: '', activity_type: '', establishment: '', scenario_tags: [], headcount_band: '', start_date: '', notes: ''});
const ov = reactive({open: false, state: '', district: '', office: '', circle: '', reason: ''});
let initial = '';
useUnsaved('location-detail', 'Location details', () => !loading.value && JSON.stringify(f) !== initial, () => {});
const manage = computed(() => can('location.manage'));
const TYPES = {se: ['shop', 'commercial'], factory: ['factory'], construction: ['bocw_site'], other: ['commercial']};
const EST = {se: 'Shops & Establishments', factory: 'Factory', construction: 'Construction (BOCW)', other: 'Other'};
const TAG = {pe: 'Principal employer site', contractor: 'Contractor', bocw: 'BOCW'};

async function load() {
  loading.value = true; error.value = null;
  try {
    const r = await resolveEntityId(route.params.organizationId || '');
    ent.value = r.items.find(x => x.id === r.id);
    if (creating.value) {
      meta.value = await api(`/entities/${encodeURIComponent(r.id)}/locations`);
      meta.value.states = ALL_STATES;
    } else {
      const d = await api(`/locations/${encodeURIComponent(route.params.locationId)}/profile`);
      meta.value = d; loc.value = d.location; fill(d.location);
    }
  } catch (e) { error.value = e; }
  finally { loading.value = false; initial = JSON.stringify(f); }
}
function fill(l) {
  Object.assign(f, {code: l.profile.code, name: l.name, address: l.address, pin: l.pin || '', state: l.state, city: l.city, district: l.profile.district || '', activity_type: l.profile.activity_type || '',
    establishment: l.profile.establishment || '', scenario_tags: [...l.profile.scenario_tags], headcount_band: l.profile.headcount_band || '', start_date: l.profile.start_date || '', notes: l.profile.notes || ''});
  Object.assign(ov, {state: l.profile.jurisdiction.state || l.state, district: l.profile.jurisdiction.district || l.profile.district || '', office: l.profile.jurisdiction.office || '', circle: l.profile.jurisdiction.circle || '', reason: ''});
}
onMounted(load);
const toggleTag = (t, on) => { const s = new Set(f.scenario_tags); on ? s.add(t) : s.delete(t); f.scenario_tags = [...s]; };

async function save() {
  errs.value = []; saved.value = ''; busy.value = 'save';
  try {
    let id = loc.value?.id;
    if (creating.value) {
      const types = [...(TYPES[f.establishment] || ['commercial']), ...(f.scenario_tags.some(t => t === 'pe' || t === 'contractor') ? ['contractor_site'] : [])];
      const l = await api('/locations', {method: 'POST', body: {name: f.name, address: f.address, pin: f.pin, state: f.state, city: f.city, establishment_types: types, entity_id: ent.value.id}});
      id = l.id;
    }
    const r = await api(`/locations/${encodeURIComponent(id)}/profile`, {method: 'PUT', body: {...f}});
    initial = JSON.stringify(f);
    if (creating.value) { navigate(companyPath(ent.value.id, '/locations/' + encodeURIComponent(id)), {replace: true}); await load(); saved.value = 'Location added. Confirm its jurisdiction below.'; return; }
    loc.value = r; fill(r); initial = JSON.stringify(f); saved.value = 'Saved.';
  } catch (e) { errs.value = errorList(e); }
  finally { busy.value = ''; }
}
async function decide(action) {
  errs.value = []; saved.value = ''; busy.value = action;
  try {
    const body = action === 'override' ? {action, state: ov.state, district: ov.district, office: ov.office, circle: ov.circle, reason: ov.reason} : {action, reason: ov.reason};
    const r = await api(`/locations/${encodeURIComponent(loc.value.id)}/jurisdiction`, {method: 'POST', body});
    loc.value = r; ov.open = false; saved.value = action === 'accept' ? 'Suggested jurisdiction accepted.' : action === 'override' ? 'Jurisdiction overridden.' : action === 'defer' ? 'Jurisdiction mapping deferred.' : 'Jurisdiction reset.';
  } catch (e) { errs.value = errorList(e); }
  finally { busy.value = ''; }
}
const j = computed(() => loc.value?.profile?.jurisdiction || {});
const sug = computed(() => loc.value?.jurisdiction_suggestion || {});
const conf = c => c >= 70 ? ['High', 'r-ok'] : c >= 40 ? ['Medium', 'r-warn'] : ['Low', 'r-err'];
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Locations<template v-if="ent"> · {{ ent.name }}</template></p><h1>{{ creating ? 'Add location' : (loc?.name || 'Location') }}</h1>
        <p v-if="!creating && loc" class="o-meta"><span class="r-mono">{{ loc.profile.code || 'No code' }}</span><span>{{ loc.city }}, {{ loc.state }}</span><span v-for="t in loc.establishment_types" :key="t" class="r-badge r-outline">{{ label(t) }}</span></p></div>
      <RLink v-if="ent" :to="companyPath(ent.id, '/locations')" class="r-btn">Back to locations</RLink>
    </div>
    <CompanyTabs v-if="ent" :entity-id="ent.id" :name="ent.name" />
    <ApiAlert :error="error" @dismiss="error = null" />
    <div v-if="errs.length" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div><strong>Not saved. Your entries are kept.</strong><ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div></div>
    <p v-if="saved" class="r-alert r-ok" role="status">{{ saved }}</p>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <div v-else-if="meta" class="o-two">
      <form class="r-card" novalidate aria-label="Location details" @submit.prevent="save">
        <h2>Details</h2>
        <div class="r-form-grid">
          <label class="r-field"><span>Location code *</span><input id="ld-code" v-model="f.code" :readonly="!creating && Boolean(loc?.profile.code)" placeholder="PNQ01" /><small v-if="!creating && loc?.profile.code">Read-only: files and policies refer to it.</small></label>
          <label class="r-field"><span>Location name *</span><input id="ld-name" v-model="f.name" :disabled="!manage" /></label>
          <label class="r-field"><span>Pincode</span><input id="ld-pin" v-model="f.pin" inputmode="numeric" maxlength="6" :disabled="!manage" /><small v-if="loc?.pin_states?.length">Pincode region: {{ loc.pin_states.join(' or ') }}</small></label>
          <label class="r-field"><span>State *</span><select id="ld-state" v-model="f.state" :disabled="!manage"><option value="">Choose…</option><option v-for="s in meta.states" :key="s" :value="s">{{ s }}</option></select></label>
          <label class="r-field"><span>City *</span><input id="ld-city" v-model="f.city" :disabled="!manage" /></label>
          <label class="r-field"><span>District</span><input id="ld-district" v-model="f.district" :disabled="!manage" /></label>
        </div>
        <label class="r-field r-section-sm"><span>Address</span><textarea id="ld-address" v-model="f.address" rows="2" :disabled="!manage"></textarea></label>
        <div class="r-form-grid r-section-sm">
          <label class="r-field"><span>Activity type *</span><select id="ld-act" v-model="f.activity_type" :disabled="!manage"><option value="">Choose…</option><option v-for="a in meta.activity_types" :key="a" :value="a">{{ label(a) }}</option></select></label>
          <label class="r-field"><span>Establishment type *</span><select id="ld-est" v-model="f.establishment" :disabled="!manage"><option value="">Choose…</option><option v-for="e in meta.establishment_categories" :key="e" :value="e">{{ EST[e] }}</option></select></label>
          <label class="r-field"><span>Headcount band</span><select id="ld-band" v-model="f.headcount_band" :disabled="!manage"><option value="">Not stated</option><option v-for="b in meta.headcount_bands" :key="b" :value="b">{{ b }}</option></select></label>
          <label class="r-field"><span>Start date</span><input id="ld-start" v-model="f.start_date" type="date" :disabled="!manage" /></label>
        </div>
        <fieldset class="r-section-sm" :disabled="!manage"><legend class="r-label">Scenario tags</legend>
          <div class="o-chips"><label v-for="t in meta.scenario_tags" :key="t" class="o-chip" :class="{on: f.scenario_tags.includes(t)}"><input type="checkbox" :checked="f.scenario_tags.includes(t)" @change="toggleTag(t, $event.target.checked)" /> {{ TAG[t] }}</label></div>
        </fieldset>
        <label class="r-field r-section-sm"><span>Notes</span><textarea v-model="f.notes" rows="2" maxlength="600" :disabled="!manage"></textarea></label>
        <div v-if="manage" class="o-sticky"><button type="submit" class="r-btn r-primary" :disabled="Boolean(busy)" data-test="save-location">{{ busy === 'save' ? 'Saving…' : creating ? 'Add location' : 'Save location' }}</button></div>
      </form>
      <section v-if="!creating && loc" class="r-card" aria-labelledby="ld-j">
        <h2 id="ld-j">Jurisdiction</h2>
        <p class="r-small r-muted">Jurisdiction improves due date accuracy and correct authority mapping.</p>
        <p><span class="r-badge" :class="j.status === 'accepted' || j.status === 'overridden' ? 'r-ok' : j.status === 'deferred' ? 'r-warn' : 'r-outline'" data-test="jur-status">{{ {accepted: 'Mapped (accepted)', overridden: 'Mapped (override)', deferred: 'Deferred', unmapped: 'Unmapped'}[j.status] || j.status }}</span>
          <span v-if="j.decided_at" class="r-xs r-muted"> {{ j.decided_by }} · {{ dateLabel(j.decided_at) }}</span></p>
        <dl v-if="j.office" class="o-kv r-section-sm"><div><dt>Office</dt><dd>{{ j.office }}</dd></div><div><dt>Circle</dt><dd>{{ j.circle || '—' }}</dd></div><div><dt>District</dt><dd>{{ j.district || '—' }}</dd></div><div v-if="j.reason"><dt>Reason</dt><dd>{{ j.reason }}</dd></div></dl>
        <div class="r-soft-card r-section-sm">
          <p class="r-label r-m0">Suggested</p>
          <p class="r-m0"><strong>{{ sug.suggested_office || 'No suggestion' }}</strong><template v-if="sug.suggested_circle"> · circle {{ sug.suggested_circle }}</template></p>
          <p v-if="sug.suggested_office" class="r-xs r-m0">Confidence <span class="r-badge" :class="conf(sug.confidence)[1]">{{ conf(sug.confidence)[0] }} · {{ sug.confidence }}%</span></p>
          <p class="r-xs r-muted r-m0">{{ sug.basis }}</p>
        </div>
        <div v-if="manage" class="r-row r-section-sm">
          <button type="button" class="r-btn r-primary r-sm" :disabled="!sug.suggested_office || Boolean(busy)" :title="sug.suggested_office ? '' : 'Add the state and district first'" data-test="jur-accept" @click="decide('accept')">Accept</button>
          <button type="button" class="r-btn r-sm" :aria-expanded="ov.open" @click="ov.open = !ov.open">Override</button>
          <button type="button" class="r-btn r-sm r-ghost" :disabled="Boolean(busy)" @click="decide('defer')">Defer</button>
        </div>
        <form v-if="ov.open" class="r-section-sm r-stack" novalidate aria-label="Override jurisdiction" @submit.prevent="decide('override')">
          <label class="r-field"><span>State</span><select v-model="ov.state"><option value="">Choose…</option><option v-for="s in meta.states" :key="s" :value="s">{{ s }}</option></select></label>
          <label class="r-field"><span>District</span><input id="ov-district" v-model="ov.district" /></label>
          <label class="r-field"><span>Office</span><input id="ov-office" v-model="ov.office" placeholder="As named on your registration certificate" /></label>
          <label class="r-field"><span>Circle / ward</span><input id="ov-circle" v-model="ov.circle" /></label>
          <label class="r-field"><span>Reason</span><input v-model="ov.reason" maxlength="300" /></label>
          <div class="r-row"><button type="submit" class="r-btn r-primary r-sm" :disabled="Boolean(busy)">Save override</button><button type="button" class="r-btn r-sm r-ghost" @click="ov.open = false">Cancel</button></div>
        </form>
      </section>
    </div>
  </div>
</template>

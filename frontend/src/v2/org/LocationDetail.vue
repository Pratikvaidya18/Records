<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-LOC-03 Location detail with the CL-LOC-04 jurisdiction block. A location
// carries several establishment types; each brings its own details
// (contractors at a contractor_site, the BOCW project, inter-state migrant
// workmen) and expected registrations. The appropriate government decides
// whether the Central or the state CLRA, BOCW and ISMW rules apply.
// "new" creates a location in the company.
import {ref, reactive, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {route, navigate} from '../router.js';
import {can} from '../nav.js';
import {useUnsaved} from '../workContext.js';
import {dateLabel} from '../constants.js';
import {companyPath, resolveEntityId, errorList, label, regLabel, ALL_STATES} from './ui.js';
import CompanyTabs from './CompanyTabs.vue';
import LocationApplicability from './LocationApplicability.vue';

const creating = computed(() => route.params.locationId === 'new');
const loading = ref(true), error = ref(null), errs = ref([]), saved = ref(''), busy = ref('');
const ent = ref(null), meta = ref(null), loc = ref(null);
const blank = () => ({code: '', name: '', address: '', pin: '', state: '', city: '', district: '', mw_zone: '', establishment_types: [], appropriate_government: 'state',
  activity_type: '', industry_tags: [], headcount_band: '', start_date: '', notes: '', principal_employer: '', establishment_id: '',
  registrations: {}, registration_valid_to: {}, contractors: [], bocw: {project_name: '', estimated_cost: '', start_date: '', end_date: '', cess_registration: ''},
  ismw: {licence_no: '', home_states: []}});
const f = reactive(blank());
const ov = reactive({open: false, state: '', district: '', office: '', circle: '', reason: ''});
let initial = '';
useUnsaved('location-detail', 'Location details', () => !loading.value && JSON.stringify(f) !== initial, () => {});
const manage = computed(() => can('location.manage'));
const TYPE = {shop: 'Shop', commercial: 'Commercial establishment', factory: 'Factory', contractor_site: 'Contract labour site (CLRA)', bocw_site: 'Building / construction (BOCW)',
  ismw: 'Inter-state migrant workmen', plantation: 'Plantation', mine: 'Mine', motor_transport: 'Motor transport', beedi_cigar: 'Beedi and cigar', other: 'Other'};
const has = t => f.establishment_types.includes(t);

async function load() {
  loading.value = true; error.value = null;
  try {
    const r = await resolveEntityId(route.params.organizationId || '');
    ent.value = r.items.find(x => x.id === r.id);
    if (creating.value) {
      const m = await api(`/entities/${encodeURIComponent(r.id)}/locations?limit=1`);
      meta.value = {...m, states: ALL_STATES, establishment_types: Object.keys(TYPE), registration_keys: Object.keys(REG_FALLBACK), type_registrations: {}, industry_tags: [], establishments: []};
    } else {
      const d = await api(`/locations/${encodeURIComponent(route.params.locationId)}/profile`);
      meta.value = d; loc.value = d.location; fill(d.location);
      loadHistory();
    }
  } catch (e) { error.value = e; }
  finally { loading.value = false; initial = JSON.stringify(f); }
}
const REG_FALLBACK = {se: 1, factory_licence: 1, clra_licence: 1, clra_rc: 1, bocw_registration: 1, bocw_cess: 1, ismw_licence: 1, pf_code: 1, pf_subcode: 1, esi_code: 1, esi_subcode: 1, pt_registration: 1, lwf_registration: 1};
function fill(l) {
  const p = l.profile;
  Object.assign(f, blank(), {code: p.code, name: l.name, address: l.address, pin: l.pin || '', state: l.state, city: l.city, district: p.district || '', mw_zone: p.mw_zone || '',
    establishment_types: [...(l.establishment_types || [])], appropriate_government: l.appropriate_government || 'state', activity_type: p.activity_type || '',
    industry_tags: [...(p.industry_tags || [])], headcount_band: p.headcount_band || '', start_date: p.start_date || '', notes: p.notes || '',
    principal_employer: l.principal_employer || '', establishment_id: p.establishment_id || '', registrations: {...(l.registrations || {})},
    registration_valid_to: {...(p.registration_valid_to || {})}, contractors: (p.contractors || []).map(c => ({...c}))});
  if (p.bocw) f.bocw = {...p.bocw};
  if (p.ismw) f.ismw = {licence_no: p.ismw.licence_no || '', home_states: [...(p.ismw.home_states || [])]};
  Object.assign(ov, {state: p.jurisdiction.state || l.state, district: p.jurisdiction.district || p.district || '', office: p.jurisdiction.office || '', circle: p.jurisdiction.circle || '', reason: ''});
}
onMounted(load);
const toggle = (list, v, on) => { const s = new Set(f[list]); on ? s.add(v) : s.delete(v); f[list] = [...s]; };
const expectedRegs = computed(() => [...new Set(f.establishment_types.flatMap(t => meta.value?.type_registrations?.[t] || []))]);
const regKeys = computed(() => [...new Set([...expectedRegs.value, ...Object.keys(f.registrations), 'pf_code', 'esi_code'])]);
const otherRegKeys = computed(() => (meta.value?.registration_keys || []).filter(k => !regKeys.value.includes(k)));
const newReg = ref('');

// R03.06: a change is kept as dated history; the date decides which
// registers (periods) show the old or the new values.
const effectiveFrom = ref('');
const hist = ref({items: [], next: '', total: 0}), histErr = ref(null);
async function loadHistory(more = false) {
  if (creating.value || !loc.value) return;
  try {
    const q = more && hist.value.next ? `?after=${encodeURIComponent(hist.value.next)}` : '';
    const h = await api(`/locations/${encodeURIComponent(loc.value.id)}/history${q}`);
    hist.value = {items: more ? [...hist.value.items, ...(h.items || [])] : (h.items || []), next: h.next || '', total: h.total || 0};
  } catch (e) { histErr.value = e; }
}
const FIELD_LABEL = {name: 'Name', address: 'Address', pin: 'Pincode', city: 'City', state: 'State', district: 'District', zone: 'Zone', mw_zone: 'Minimum wage zone',
  establishment_types: 'Establishment types', appropriate_government: 'Appropriate government', principal_employer: 'Principal employer', contractor: 'Contractor',
  manager_name: 'Manager', code: 'Location code', entity_id: 'Company', registrations: 'Registrations', contractors: 'Contractors'};
function body() {
  const b = {...f, effective_from: creating.value ? '' : effectiveFrom.value, contractors: has('contractor_site') ? f.contractors.map(c => ({...c, max_workers: Number(c.max_workers) || 0})) : [],
    bocw: has('bocw_site') ? {...f.bocw} : null, ismw: has('ismw') ? {...f.ismw} : null};
  return b;
}
function check() {
  const out = [];
  if (!f.establishment_types.length) out.push('Choose at least one establishment type.');
  if (has('contractor_site') && !f.principal_employer.trim() && !f.contractors.length) out.push('A contract labour site needs the principal employer or at least one contractor.');
  if (has('ismw') && !f.ismw.home_states.length) out.push('Choose the home state(s) of the migrant workmen.');
  if (has('bocw_site') && !f.bocw.project_name.trim()) out.push('Name the building or construction project.');
  return out;
}
async function save() {
  errs.value = check(); saved.value = '';
  if (errs.value.length) return;
  busy.value = 'save';
  try {
    let id = loc.value?.id;
    if (creating.value) {
      const l = await api('/locations', {method: 'POST', body: {name: f.name, address: f.address, pin: f.pin, state: f.state, city: f.city, establishment_types: f.establishment_types, entity_id: ent.value.id}});
      id = l.id;
    }
    const r = await api(`/locations/${encodeURIComponent(id)}/profile`, {method: 'PUT', body: body()});
    initial = JSON.stringify(f);
    if (creating.value) { navigate(companyPath(ent.value.id, '/locations/' + encodeURIComponent(id)), {replace: true}); await load(); saved.value = 'Location added. Confirm its jurisdiction below.'; return; }
    loc.value = r; fill(r); initial = JSON.stringify(f); saved.value = effectiveFrom.value ? `Saved, effective from ${dateLabel(effectiveFrom.value)}.` : 'Saved.';
    effectiveFrom.value = ''; loadHistory();
  } catch (e) { errs.value = errorList(e); }
  finally { busy.value = ''; }
}
async function decide(action) {
  errs.value = []; saved.value = ''; busy.value = action;
  try {
    const b = action === 'override' ? {action, state: ov.state, district: ov.district, office: ov.office, circle: ov.circle, reason: ov.reason} : {action, reason: ov.reason};
    const r = await api(`/locations/${encodeURIComponent(loc.value.id)}/jurisdiction`, {method: 'POST', body: b});
    loc.value = r; ov.open = false; saved.value = {accept: 'Suggested jurisdiction accepted.', override: 'Jurisdiction overridden.', defer: 'Jurisdiction mapping deferred.'}[action] || 'Jurisdiction reset.';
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
        <p v-if="!creating && loc" class="o-meta"><span class="r-mono">{{ loc.profile.code || 'No code' }}</span><span>India · {{ loc.state }} · {{ loc.city }}</span>
          <span class="r-badge" :class="loc.appropriate_government === 'central' ? 'r-info' : 'r-outline'">{{ loc.appropriate_government === 'central' ? 'Central sphere' : 'State sphere' }}</span>
          <span v-for="t in loc.establishment_types" :key="t" class="r-badge r-outline">{{ TYPE[t] || label(t) }}</span></p></div>
      <RLink v-if="ent" :to="companyPath(ent.id, '/locations')" class="r-btn">Back to locations</RLink>
    </div>
    <CompanyTabs v-if="ent" :entity-id="ent.id" :name="ent.name" />
    <ApiAlert :error="error" @dismiss="error = null" />
    <div v-if="errs.length" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div><strong>Not saved. Your entries are kept.</strong><ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div></div>
    <p v-if="saved" class="r-alert r-ok" role="status">{{ saved }}</p>
    <div v-if="loc?.missing_registrations?.length" class="r-alert r-warn" role="note"><span class="r-alert-icon" aria-hidden="true">!</span><div data-test="missing-registrations"><strong>Registrations not recorded</strong> for this location's establishment types:<ul class="o-errlist"><li v-for="k in loc.missing_registrations" :key="k">{{ regLabel(k) }}</li></ul></div></div>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <div v-else-if="meta" class="o-two">
      <form class="r-stack" novalidate aria-label="Location details" @submit.prevent="save">
        <section class="r-card">
          <h2>Where</h2>
          <div class="r-form-grid">
            <label class="r-field"><span>Location code *</span><input id="ld-code" v-model="f.code" :readonly="!creating && Boolean(loc?.profile.code)" placeholder="PNQ01" /><small v-if="!creating && loc?.profile.code">Read-only: files and policies refer to it.</small></label>
            <label class="r-field"><span>Location name *</span><input id="ld-name" v-model="f.name" :disabled="!manage" /></label>
            <label class="r-field"><span>Pincode</span><input id="ld-pin" v-model="f.pin" inputmode="numeric" maxlength="6" :disabled="!manage" /><small v-if="loc?.pin_states?.length">Pincode region: {{ loc.pin_states.join(' or ') }}</small></label>
            <label class="r-field"><span>State *</span><select id="ld-state" v-model="f.state" :disabled="!manage"><option value="">Choose…</option><option v-for="s in meta.states" :key="s" :value="s">{{ s }}</option></select></label>
            <label class="r-field"><span>District</span><input id="ld-district" v-model="f.district" :disabled="!manage" /></label>
            <label class="r-field"><span>City *</span><input id="ld-city" v-model="f.city" :disabled="!manage" /></label>
            <label class="r-field"><span>Minimum-wage zone</span><input id="ld-mwz" v-model="f.mw_zone" placeholder="As notified, e.g. Zone I" :disabled="!manage" /></label>
            <label v-if="meta.establishments?.length" class="r-field"><span>Establishment</span><select id="ld-est-id" v-model="f.establishment_id" :disabled="!manage"><option value="">None</option><option v-for="e in meta.establishments" :key="e.id" :value="e.id">{{ e.code }} · {{ e.name }}</option></select></label>
          </div>
          <label class="r-field r-section-sm"><span>Address</span><textarea id="ld-address" v-model="f.address" rows="2" :disabled="!manage"></textarea></label>
        </section>
        <section class="r-card" aria-labelledby="ld-types">
          <h2 id="ld-types">What it is</h2>
          <fieldset :disabled="!manage"><legend class="r-label">Establishment types * <span class="r-xs r-muted">(choose every one that applies)</span></legend>
            <div class="o-chips" data-test="est-types"><label v-for="t in meta.establishment_types" :key="t" class="o-chip" :class="{on: has(t)}"><input type="checkbox" :checked="has(t)" @change="toggle('establishment_types', t, $event.target.checked)" /> {{ TYPE[t] || label(t) }}</label></div>
          </fieldset>
          <fieldset class="r-section-sm" :disabled="!manage"><legend class="r-label">Appropriate government</legend>
            <div class="o-chips" role="radiogroup"><label class="o-chip" :class="{on: f.appropriate_government === 'state'}"><input type="radio" value="state" v-model="f.appropriate_government" name="ld-ag" /> State</label>
              <label class="o-chip" :class="{on: f.appropriate_government === 'central'}"><input type="radio" value="central" v-model="f.appropriate_government" name="ld-ag" data-test="ag-central" /> Central</label></div>
            <small class="r-hint">Central for, e.g., a central public sector undertaking, railways, ports, mines or banks. It decides whether the Central or the state CLRA, BOCW and ISMW rules and formats apply.</small>
          </fieldset>
          <div class="r-form-grid r-section-sm">
            <label class="r-field"><span>Activity</span><select id="ld-act" v-model="f.activity_type" :disabled="!manage"><option value="">Not stated</option><option v-for="a in meta.activity_types" :key="a" :value="a">{{ label(a) }}</option></select></label>
            <label class="r-field"><span>Headcount band</span><select id="ld-band" v-model="f.headcount_band" :disabled="!manage"><option value="">Not stated</option><option v-for="b in meta.headcount_bands" :key="b" :value="b">{{ b }}</option></select></label>
            <label class="r-field"><span>Start date</span><input id="ld-start" v-model="f.start_date" type="date" :disabled="!manage" /></label>
          </div>
          <fieldset v-if="meta.industry_tags?.length" class="r-section-sm" :disabled="!manage"><legend class="r-label">Industry</legend>
            <div class="o-chips"><label v-for="t in meta.industry_tags" :key="t" class="o-chip" :class="{on: f.industry_tags.includes(t)}"><input type="checkbox" :checked="f.industry_tags.includes(t)" @change="toggle('industry_tags', t, $event.target.checked)" /> {{ label(t) }}</label></div>
          </fieldset>
        </section>
        <section v-if="has('contractor_site')" class="r-card" aria-labelledby="ld-clra" data-test="clra-block">
          <h2 id="ld-clra">Contract labour (CLRA)</h2>
          <label class="r-field"><span>Principal employer (name and address)</span><input id="ld-pe" v-model="f.principal_employer" :disabled="!manage" /></label>
          <div class="r-table-wrap r-section-sm" tabindex="0" role="region" aria-label="Contractors"><table class="r-table o-grid-input">
            <thead><tr><th scope="col">Contractor *</th><th scope="col">Licence no.</th><th scope="col">Valid to</th><th scope="col">Work</th><th scope="col">Max workers</th><th scope="col"><span class="r-sr">Remove</span></th></tr></thead>
            <tbody><tr v-for="(c, i) in f.contractors" :key="i">
              <td><input v-model="c.name" :aria-label="'Contractor ' + (i + 1)" :disabled="!manage" /></td><td><input v-model="c.licence_no" :aria-label="'Licence ' + (i + 1)" :disabled="!manage" /></td>
              <td><input v-model="c.licence_valid_to" type="date" :aria-label="'Licence valid to ' + (i + 1)" :disabled="!manage" /></td><td><input v-model="c.nature_of_work" :aria-label="'Work ' + (i + 1)" :disabled="!manage" /></td>
              <td><input v-model="c.max_workers" inputmode="numeric" :aria-label="'Max workers ' + (i + 1)" :disabled="!manage" /></td>
              <td><button v-if="manage" type="button" class="r-btn r-sm r-ghost" @click="f.contractors.splice(i, 1)">Remove</button></td></tr>
              <tr v-if="!f.contractors.length"><td colspan="6" class="r-empty">No contractors recorded. Each contractor keeps its own CLRA registers.</td></tr></tbody>
          </table></div>
          <button v-if="manage" type="button" class="r-btn r-sm r-section-sm" data-test="add-contractor" @click="f.contractors.push({name: '', address: '', licence_no: '', licence_valid_to: '', nature_of_work: '', max_workers: ''})">Add contractor</button>
        </section>
        <section v-if="has('bocw_site')" class="r-card" aria-labelledby="ld-bocw">
          <h2 id="ld-bocw">Building or construction work (BOCW)</h2>
          <div class="r-form-grid">
            <label class="r-field"><span>Project *</span><input id="ld-bocw-name" v-model="f.bocw.project_name" :disabled="!manage" /></label>
            <label class="r-field"><span>Estimated cost (₹)</span><input id="ld-bocw-cost" v-model="f.bocw.estimated_cost" inputmode="decimal" :disabled="!manage" /></label>
            <label class="r-field"><span>Start</span><input v-model="f.bocw.start_date" type="date" :disabled="!manage" /></label>
            <label class="r-field"><span>End</span><input v-model="f.bocw.end_date" type="date" :disabled="!manage" /></label>
            <label class="r-field"><span>Cess registration</span><input v-model="f.bocw.cess_registration" :disabled="!manage" /></label>
          </div>
        </section>
        <section v-if="has('ismw')" class="r-card" aria-labelledby="ld-ismw">
          <h2 id="ld-ismw">Inter-state migrant workmen (ISMW)</h2>
          <label class="r-field"><span>Licence no.</span><input id="ld-ismw-lic" v-model="f.ismw.licence_no" :disabled="!manage" /></label>
          <fieldset class="r-section-sm" :disabled="!manage"><legend class="r-label">Home states *</legend>
            <select multiple size="5" :aria-label="'Home states'" :value="f.ismw.home_states" @change="f.ismw.home_states = [...$event.target.selectedOptions].map(o => o.value)"><option v-for="s in meta.states" :key="s" :value="s">{{ s }}</option></select>
            <small class="r-hint">{{ f.ismw.home_states.join(', ') || 'None chosen' }}</small>
          </fieldset>
        </section>
        <section class="r-card" aria-labelledby="ld-reg">
          <h2 id="ld-reg">Registrations</h2>
          <div class="r-table-wrap" tabindex="0" role="region" aria-label="Registrations"><table class="r-table o-grid-input">
            <thead><tr><th scope="col">Registration</th><th scope="col">Number</th><th scope="col">Valid to</th></tr></thead>
            <tbody><tr v-for="k in regKeys" :key="k"><td>{{ regLabel(k) }}<span v-if="expectedRegs.includes(k)" class="o-sub">Expected for this type</span></td>
              <td><input v-model="f.registrations[k]" :aria-label="regLabel(k)" :disabled="!manage" /></td><td><input v-model="f.registration_valid_to[k]" type="date" :aria-label="regLabel(k) + ' valid to'" :disabled="!manage" /></td></tr></tbody>
          </table></div>
          <div v-if="manage && otherRegKeys.length" class="r-row r-section-sm"><select v-model="newReg" aria-label="Add a registration"><option value="">Add another registration…</option><option v-for="k in otherRegKeys" :key="k" :value="k">{{ regLabel(k) }}</option></select>
            <button type="button" class="r-btn r-sm" :disabled="!newReg" @click="f.registrations[newReg] = ''; newReg = ''">Add</button></div>
        </section>
        <section class="r-card"><label class="r-field"><span>Notes</span><textarea v-model="f.notes" rows="2" maxlength="600" :disabled="!manage"></textarea></label></section>
        <div v-if="manage" class="o-sticky">
          <label v-if="!creating" class="r-field o-eff"><span>Change takes effect from <small>optional, default today</small></span><input v-model="effectiveFrom" type="date" data-test="effective-from" /></label>
          <button type="submit" class="r-btn r-primary" :disabled="Boolean(busy)" data-test="save-location">{{ busy === 'save' ? 'Saving…' : creating ? 'Add location' : 'Save location' }}</button></div>
      </form>
      <div v-if="!creating && loc" class="r-stack">
      <section class="r-card" aria-labelledby="ld-j">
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
      <LocationApplicability :location-id="loc.id" />
      <section class="r-card" aria-labelledby="ld-hist" data-test="location-history">
        <h2 id="ld-hist">History</h2>
        <p class="r-small r-muted">Every change is kept with the date it took effect. Registers for earlier periods use the values then in force.</p>
        <ApiAlert :error="histErr" @dismiss="histErr = null" />
        <p v-if="!hist.items.length" class="r-small r-muted">No changes recorded yet.</p>
        <ol v-else class="o-hist">
          <li v-for="h in hist.items" :key="h.id">
            <p class="r-m0"><strong>{{ {created: 'Created', updated: 'Changed', deleted: 'Deleted'}[h.action] || h.action }}</strong> · effective {{ dateLabel(h.effective_from) }}
              <span class="r-xs r-muted">v{{ h.version }} · {{ h.actor_name || 'system' }} · {{ {form: 'form', profile: 'location detail', upload: 'bulk upload', import: 'workbook import', contract: 'contract'}[h.source] || h.source }}</span></p>
            <ul class="r-xs o-hist-changes"><li v-for="c in h.changes" :key="c.field"><span class="r-muted">{{ FIELD_LABEL[c.field] || label(c.field) }}:</span> <template v-if="h.action === 'updated'"><s>{{ c.from || '—' }}</s> → </template>{{ h.action === 'deleted' ? c.from : c.to || '—' }}</li></ul>
          </li>
        </ol>
        <button v-if="hist.next" type="button" class="r-btn r-sm" @click="loadHistory(true)">Show older changes</button>
      </section>
      </div>
    </div>
  </div>
</template>

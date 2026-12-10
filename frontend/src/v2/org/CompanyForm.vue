<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-COMP-02 Add/Edit Company (KYC + statutory IDs). PAN is sent in full
// only when typed and is stored masked. Edits append to the change history
// with an optional effective date; a stale version is refused (409).
import {ref, reactive, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api, session, setTabClient} from '../api.js';
import {route, navigate} from '../router.js';
import {can} from '../nav.js';
import {loadContext, saveContext, wctx, useUnsaved} from '../workContext.js';
import {LEGAL_FORM_LABEL, COMPANY_REG_KEYS, regLabel, companyPath, errorList, resolveEntityId, ALL_STATES, SIGNATORY_HINT} from './ui.js';
import CompanyTabs from './CompanyTabs.vue';

const creating = computed(() => !route.params.organizationId);
const loading = ref(true);
const error = ref(null);
const errs = ref([]);
const busy = ref('');
const ent = ref(null);
const parents = ref([]);
const f = reactive({code: '', name: '', common_name: '', pan: '', pan_masked: '', gstin: '', address: '', state: '', signatory_name: '', signatory_designation: '',
  legal_form: '', cin: '', group_name: '', parent_entity_id: '', industry: '', registrations: {}, effective_from: '', note: ''});
const fe = reactive({});
let initial = '';
const snapshot = () => JSON.stringify(f);
useUnsaved('company-form', 'Company details form', () => !loading.value && snapshot() !== initial, () => {});
const consultant = computed(() => session.org?.kind === 'consultant');
const noun = computed(() => consultant.value ? 'client' : 'company');
const allStates = ALL_STATES;

onMounted(async () => {
  try {
    const {id, items} = await resolveEntityId(route.params.organizationId || '');
    parents.value = items;
    if (!creating.value) {
      const d = await api(`/entities/${encodeURIComponent(id)}`);
      ent.value = d.entity;
      for (const k of Object.keys(f)) if (k in d.entity && k !== 'registrations') f[k] = d.entity[k] ?? '';
      f.registrations = {...(d.entity.registrations || {})};
      f.pan = '';
    }
  } catch (e) { error.value = e; }
  finally { loading.value = false; initial = snapshot(); }
});

function validate() {
  for (const k of Object.keys(fe)) delete fe[k];
  if (!/^[A-Za-z0-9][A-Za-z0-9_-]{1,19}$/.test(f.code.trim()) && !(ent.value?.is_default && !f.code.trim())) fe.code = f.code.trim() ? 'Use 2 to 20 letters, digits, - or _.' : 'Company code is required.';
  if (!f.name.trim()) fe.name = 'Legal name is required.';
  if (f.pan.trim() && !/^[A-Za-z]{5}[0-9]{4}[A-Za-z]$/.test(f.pan.trim())) fe.pan = 'PAN format invalid.';
  if (f.gstin.trim() && !/^[0-9]{2}[A-Za-z]{5}[0-9]{4}[A-Za-z][1-9A-Za-z][Zz][0-9A-Za-z]$/.test(f.gstin.trim())) fe.gstin = 'GSTIN format invalid.';
  if (!f.address.trim()) fe.address = 'Registered address required.';
  return !Object.keys(fe).length;
}

async function save(next) {
  errs.value = []; error.value = null;
  if (!validate()) return;
  busy.value = next;
  const body = {...f, registrations: Object.fromEntries(Object.entries(f.registrations).filter(([, v]) => String(v || '').trim()))};
  if (!body.pan) delete body.pan;
  try {
    let saved;
    if (creating.value) saved = await api('/entities', {method: 'POST', body});
    else saved = await api(`/entities/${encodeURIComponent(ent.value.id)}`, {method: 'PUT', body: {...body, version: ent.value.version}});
    initial = snapshot();
    const id = saved.id;
    // The company just saved is the one locations and uploads should use.
    // Without this, Save & add locations kept the previous active client.
    try {
      await saveContext({entity_id: id, location_ids: [], period: wctx.context.period || ''});
    } catch {
      setTabClient(id);
      await loadContext({force: true}).catch(() => {});
    }
    navigate(next === 'locations' ? companyPath(id, '/locations/upload') : next === 'scope' ? companyPath(id, '/compliance-profile') : companyPath(id));
  } catch (e) {
    if (e.code === 'duplicate_code') fe.code = 'Company code already exists.';
    errs.value = errorList(e);
    if (e.status === 409 && e.code === 'version_conflict') error.value = e;
  } finally { busy.value = ''; }
}
const title = computed(() => creating.value ? `Add ${noun.value}` : `Edit ${ent.value?.name || noun.value}`);
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">{{ consultant ? 'Client setup' : 'Organization' }} · Companies and group</p><h1>{{ title }}</h1>
        <p>Legal identity and statutory IDs. PAN is stored masked; the other IDs are printed on the registers that need them.</p></div>
      <RLink :to="creating ? '/records/workspace/organizations' : companyPath(ent?.id || '')" class="r-btn">Cancel</RLink>
    </div>
    <CompanyTabs v-if="!creating && ent" :entity-id="ent.id" :name="ent.name" />
    <ApiAlert :error="error" @dismiss="error = null" />
    <div v-if="errs.length" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div><strong>Not saved.</strong><ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div></div>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <p v-else-if="!can('organization.manage')" class="r-alert r-warn" role="note">Your role can view companies but not change them.</p>
    <form v-else class="r-card" novalidate :aria-label="title" @submit.prevent="save('done')">
      <div class="r-form-grid">
        <label class="r-field"><span>Company code *</span><input id="cf-code" v-model="f.code" placeholder="ABC001" autocomplete="off" :aria-invalid="fe.code ? 'true' : null" /><small>Unique in the group.</small><span v-if="fe.code" class="r-field-error">{{ fe.code }}</span></label>
        <label class="r-field"><span>Company legal name *</span><input id="cf-name" v-model="f.name" placeholder="ABC Private Limited" :aria-invalid="fe.name ? 'true' : null" /><span v-if="fe.name" class="r-field-error">{{ fe.name }}</span></label>
        <label class="r-field"><span>Company common name</span><input id="cf-common" v-model="f.common_name" placeholder="ABC" /></label>
        <label class="r-field"><span>Legal form</span><select id="cf-form" v-model="f.legal_form"><option value="">Not stated</option><option v-for="(l, k) in LEGAL_FORM_LABEL" :key="k" :value="k">{{ l }}</option></select></label>
        <label class="r-field"><span>PAN</span><input id="cf-pan" v-model="f.pan" placeholder="ABCDE1234F" autocomplete="off" :aria-invalid="fe.pan ? 'true' : null" /><small v-if="f.pan_masked">Stored: {{ f.pan_masked }}. Type a new PAN to replace it.</small><span v-if="fe.pan" class="r-field-error">{{ fe.pan }}</span></label>
        <label class="r-field"><span>GSTIN</span><input id="cf-gstin" v-model="f.gstin" placeholder="27ABCDE1234F1Z5" autocomplete="off" :aria-invalid="fe.gstin ? 'true' : null" /><span v-if="fe.gstin" class="r-field-error">{{ fe.gstin }}</span></label>
        <label class="r-field"><span>CIN</span><input id="cf-cin" v-model="f.cin" placeholder="U17110TN2015PTC000001" autocomplete="off" /></label>
        <label class="r-field"><span>State (registered office)</span><select id="cf-state" v-model="f.state"><option value="">Not stated</option><option v-for="s in allStates" :key="s" :value="s">{{ s }}</option></select></label>
      </div>
      <label class="r-field r-section-sm"><span>Registered address *</span><textarea id="cf-address" v-model="f.address" rows="2" placeholder="Full address" :aria-invalid="fe.address ? 'true' : null"></textarea><span v-if="fe.address" class="r-field-error">{{ fe.address }}</span></label>
      <div class="r-form-grid r-section-sm">
        <label class="r-field"><span>Signatory name</span><input id="cf-sig" v-model="f.signatory_name" /><small class="r-hint" data-test="signatory-hint">{{ SIGNATORY_HINT }}</small></label>
        <label class="r-field"><span>Signatory designation</span><input id="cf-sigd" v-model="f.signatory_designation" /><small class="r-hint">{{ SIGNATORY_HINT }}</small></label>
        <label class="r-field"><span>Industry / activity</span><input id="cf-ind" v-model="f.industry" placeholder="e.g. Knitted garments" /></label>
      </div>
      <section class="o-form-section" aria-labelledby="cf-grp">
        <h3 id="cf-grp">Group</h3><p class="r-small r-muted">Group relationships never merge identities: each company keeps its own outputs.</p>
        <div class="r-form-grid">
          <label class="r-field"><span>Group name</span><input id="cf-group" v-model="f.group_name" placeholder="ABC Group" /></label>
          <label class="r-field"><span>Parent company</span><select id="cf-parent" v-model="f.parent_entity_id"><option value="">None (top of the group)</option><option v-for="p in parents.filter(x => x.id !== ent?.id)" :key="p.id" :value="p.id">{{ p.name }}</option></select></label>
        </div>
      </section>
      <section class="o-form-section" aria-labelledby="cf-ids">
        <h3 id="cf-ids">Compliance IDs <span class="r-xs r-muted">(optional)</span></h3><p class="r-small r-muted">Leave blank what does not apply. Use synthetic numbers when trying Records.</p>
        <div class="r-form-grid">
          <label v-for="k in COMPANY_REG_KEYS" :key="k" class="r-field"><span>{{ regLabel(k) }}</span><input :id="'cf-reg-' + k" v-model="f.registrations[k]" autocomplete="off" /></label>
        </div>
      </section>
      <section v-if="!creating" class="o-form-section" aria-labelledby="cf-eff">
        <h3 id="cf-eff">This change</h3><p class="r-small r-muted">Recorded in the company history. Earlier approved outputs are not changed.</p>
        <div class="r-form-grid">
          <label class="r-field"><span>Effective from</span><input id="cf-eff-date" v-model="f.effective_from" type="date" /><small>A backdated date marks the periods this affects.</small></label>
          <label class="r-field"><span>Reason or evidence reference</span><input id="cf-note" v-model="f.note" maxlength="300" placeholder="e.g. PF code re-issued, letter dated…" /></label>
        </div>
      </section>
      <div class="o-sticky">
        <button type="button" class="r-btn" :disabled="Boolean(busy)" data-test="save-scope" @click="save('scope')">Save &amp; build scope</button>
        <button type="button" class="r-btn" :disabled="Boolean(busy)" data-test="save-locations" @click="save('locations')">Save &amp; add locations</button>
        <button type="submit" class="r-btn r-primary" :disabled="Boolean(busy)" data-test="save-company">{{ busy ? 'Saving…' : 'Save company' }}</button>
      </div>
    </form>
  </div>
</template>

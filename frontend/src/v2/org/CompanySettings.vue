<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-COMP-03 Company settings: appropriate-government override policy and
// overrides (per Act, optionally per location, each with a reason),
// evidence requirements and approval settings.
import {onMounted, computed} from 'vue';
import {can} from '../nav.js';
import {useDoc} from './useDoc.js';
import {label} from './ui.js';
import DocPage from './DocPage.vue';
import ApplicabilityDefaults from './ApplicabilityDefaults.vue';

const EVIDENCE = {return_filing_ack: 'Return filing acknowledgement', challan_receipt: 'Challan / payment receipt', register_signed_copy: 'Signed copy of locked registers',
  notice_display_photo: 'Photo of displayed notices', inspection_visit_note: 'Inspection visit note'};
const POLICY = {not_allowed: 'Not allowed: always use the derived appropriate government', admin_with_reason: 'Administrators may override, with a reason', any_with_reason: 'Any preparer may override, with a reason'};
const empty = () => ({ag_override_policy: 'admin_with_reason', ag_overrides: [], evidence_requirements: [], approvals: {maker_checker: true, pack_lock_needs_reviewer: true, return_filed_needs_evidence: false, reviewer_ids: []}});
const {st, form, load, save} = useDoc('settings', {empty, label: 'Company settings'});
onMounted(load);
const manage = computed(() => can('organization.manage'));
const ev = item => form.value.evidence_requirements.find(x => x.item === item)?.required || false;
function setEv(item, v) {
  const list = form.value.evidence_requirements.filter(x => x.item !== item);
  list.push({item, required: v});
  form.value.evidence_requirements = Object.keys(EVIDENCE).map(k => list.find(x => x.item === k)).filter(Boolean);
}
function addOverride() { form.value.ag_overrides.push({act_code: '', location_id: '', government: 'state', reason: ''}); }
const reviewers = computed(() => (st.meta?.members || []).filter(m => ['reviewer', 'client_approver', 'company_admin', 'group_admin', 'consultant_admin', 'contractor_admin'].includes(m.role)));
function toggleReviewer(id, on) {
  const s = new Set(form.value.approvals.reviewer_ids); on ? s.add(id) : s.delete(id); form.value.approvals.reviewer_ids = [...s];
}
</script>

<template>
  <DocPage :st="st" title="Company settings" intro="How this company handles appropriate-government overrides, which evidence is required, and who approves." @retry="load">
    <form class="r-stack" novalidate aria-label="Company settings" @submit.prevent="save()">
      <section class="r-card" aria-labelledby="cs-ag">
        <h2 id="cs-ag">Appropriate government</h2>
        <p class="r-small r-muted">Records derives the appropriate government per Act and location. An override records who decided and why; it does not change the law.</p>
        <fieldset class="r-stack" :disabled="!manage"><legend class="r-label">Override policy</legend>
          <label v-for="(t, k) in POLICY" :key="k" class="r-check"><input type="radio" :value="k" v-model="form.ag_override_policy" name="ag-policy" /> {{ t }}</label>
        </fieldset>
        <div v-if="form.ag_override_policy !== 'not_allowed'" class="r-section-sm">
          <div class="r-table-wrap" tabindex="0" role="region" aria-label="Overrides"><table class="r-table o-grid-input">
            <thead><tr><th scope="col">Act code</th><th scope="col">Location</th><th scope="col">Government</th><th scope="col">Reason *</th><th scope="col"><span class="r-sr">Remove</span></th></tr></thead>
            <tbody>
              <tr v-for="(o, i) in form.ag_overrides" :key="i">
                <td><input v-model="o.act_code" :aria-label="'Act code ' + (i + 1)" placeholder="clra" :disabled="!manage" /></td>
                <td><select v-model="o.location_id" :aria-label="'Location ' + (i + 1)" :disabled="!manage"><option value="">All locations</option><option v-for="l in st.meta.locations" :key="l.id" :value="l.id">{{ l.name }}</option></select></td>
                <td><select v-model="o.government" :aria-label="'Government ' + (i + 1)" :disabled="!manage"><option value="state">State</option><option value="central">Central</option></select></td>
                <td><input v-model="o.reason" :aria-label="'Reason ' + (i + 1)" placeholder="Why this override applies" :disabled="!manage" /></td>
                <td><button v-if="manage" type="button" class="r-btn r-sm r-ghost" @click="form.ag_overrides.splice(i, 1)" :aria-label="'Remove override ' + (i + 1)">Remove</button></td>
              </tr>
              <tr v-if="!form.ag_overrides.length"><td colspan="5" class="r-empty">No overrides: the derived appropriate government is used everywhere.</td></tr>
            </tbody>
          </table></div>
          <button v-if="manage" type="button" class="r-btn r-sm r-section-sm" @click="addOverride">Add override</button>
        </div>
      </section>
      <section class="r-card" aria-labelledby="cs-ev">
        <h2 id="cs-ev">Evidence requirements</h2>
        <p class="r-small r-muted">Evidence this company must keep before work counts as complete.</p>
        <div class="o-chips"><label v-for="(t, k) in EVIDENCE" :key="k" class="o-chip" :class="{on: ev(k)}"><input type="checkbox" :checked="ev(k)" :disabled="!manage" @change="setEv(k, $event.target.checked)" /> {{ t }}</label></div>
      </section>
      <section class="r-card" aria-labelledby="cs-ap">
        <h2 id="cs-ap">Approvals</h2>
        <div class="r-stack">
          <label class="r-check"><input type="checkbox" v-model="form.approvals.maker_checker" :disabled="!manage" /> Maker-checker: the person who prepares cannot approve</label>
          <label class="r-check"><input type="checkbox" v-model="form.approvals.pack_lock_needs_reviewer" :disabled="!manage" /> Locking a pack as final needs a reviewer</label>
          <label class="r-check"><input type="checkbox" v-model="form.approvals.return_filed_needs_evidence" :disabled="!manage" /> Marking a return filed needs evidence attached</label>
        </div>
        <fieldset class="r-section-sm" :disabled="!manage"><legend class="r-label">Reviewers for this company</legend>
          <p v-if="!reviewers.length" class="r-small r-muted">No reviewers or administrators in this organisation yet.</p>
          <div class="o-chips"><label v-for="m in reviewers" :key="m.id" class="o-chip" :class="{on: form.approvals.reviewer_ids.includes(m.id)}"><input type="checkbox" :checked="form.approvals.reviewer_ids.includes(m.id)" @change="toggleReviewer(m.id, $event.target.checked)" /> {{ m.name }} <span class="r-xs r-muted">{{ m.role_label }}</span></label></div>
        </fieldset>
      </section>
      <div v-if="manage" class="o-sticky"><button type="submit" class="r-btn r-primary" :disabled="st.saving" data-test="save-settings">{{ st.saving ? 'Saving…' : 'Save settings' }}</button></div>
      <p v-else class="r-small r-muted">Your role can view these settings; an administrator changes them.</p>
    </form>
    <ApplicabilityDefaults v-if="st.entity" :entity-id="st.entity.id" class="r-section-sm" />
  </DocPage>
</template>

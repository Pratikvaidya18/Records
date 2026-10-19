<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-POL-01 Policies: the company default (weekly off, wage payment due
// day, OT multiplier, leave defaults and encashment) and per-location
// overrides, stored with the Company_Policy_Master column names the
// validation rules read.
import {onMounted, computed} from 'vue';
import RLink from '../components/RLink.vue';
import {can} from '../nav.js';
import {useDoc} from './useDoc.js';
import {companyPath} from './ui.js';
import DocPage from './DocPage.vue';

const row = () => ({establishment_code: '', wage_payment_due_day: null, weekly_off_pattern: '', holiday_calendar_id: '', ot_rate_multiplier: null, leave_encashment_mode: '',
  annual_encashment_month: '', rounding_policy: '', notes: '', leave_cl_days: null, leave_sl_days: null, leave_el_days: null});
const empty = () => ({default: row(), location_overrides: []});
const {st, form, load, save} = useDoc('policies', {empty, label: 'Policies'});
onMounted(load);
const canWrite = computed(() => can('policy.write') || can('organization.manage'));
const codes = computed(() => (st.meta?.locations || []).filter(l => l.code));
const uncoded = computed(() => (st.meta?.locations || []).filter(l => !l.code).length);
const n = v => v === '' || v === null || v === undefined ? null : Number(v);
const clean = r => ({...r, wage_payment_due_day: n(r.wage_payment_due_day), ot_rate_multiplier: n(r.ot_rate_multiplier), leave_cl_days: n(r.leave_cl_days), leave_sl_days: n(r.leave_sl_days), leave_el_days: n(r.leave_el_days)});
function submit() { save({default: clean(form.value.default), location_overrides: form.value.location_overrides.map(clean)}); }
function addOverride() { const used = new Set(form.value.location_overrides.map(o => o.establishment_code)); form.value.location_overrides.push({...row(), establishment_code: codes.value.find(c => !used.has(c.code))?.code || ''}); }
const locName = code => codes.value.find(c => c.code === code)?.name || '';
</script>

<template>
  <DocPage :st="st" title="Policies" intro="Used for weekly off and leave anomaly checks, wage payment timeliness and overtime rate checks." @retry="load">
    <p v-if="!st.entity.code" class="r-alert r-warn" role="note">Give this company a code first (<RLink :to="companyPath(st.entity.id, '/edit')">Edit company</RLink>): the code is the policy master's key.</p>
    <form novalidate aria-label="Policies" @submit.prevent="submit">
      <section class="r-card" aria-labelledby="po-def">
        <h2 id="po-def">Company default <span class="r-xs r-muted r-mono">company_code {{ st.entity.code || '—' }}</span></h2>
        <div class="r-form-grid">
          <label class="r-field"><span>Wage payment due day *</span><input id="po-due" v-model="form.default.wage_payment_due_day" inputmode="numeric" placeholder="7" :disabled="!canWrite" /><small>Day of the following month wages must be paid by.</small></label>
          <label class="r-field"><span>Weekly off pattern</span><select id="po-wo" v-model="form.default.weekly_off_pattern" :disabled="!canWrite"><option value="">Not set</option><option v-for="w in st.meta.weekly_off_patterns" :key="w" :value="w">{{ w }}</option></select></label>
          <label class="r-field"><span>OT rate multiplier</span><input id="po-ot" v-model="form.default.ot_rate_multiplier" inputmode="decimal" placeholder="2.0" :disabled="!canWrite" /></label>
          <label class="r-field"><span>Holiday calendar</span><input id="po-hol" v-model="form.default.holiday_calendar_id" placeholder="e.g. TN-2026" :disabled="!canWrite" /></label>
        </div>
        <h3 class="r-section-sm">Leave policy defaults (days per year)</h3>
        <div class="r-form-grid">
          <label class="r-field"><span>Casual leave (CL)</span><input id="po-cl" v-model="form.default.leave_cl_days" inputmode="decimal" :disabled="!canWrite" /></label>
          <label class="r-field"><span>Sick leave (SL)</span><input id="po-sl" v-model="form.default.leave_sl_days" inputmode="decimal" :disabled="!canWrite" /></label>
          <label class="r-field"><span>Earned / privilege leave (EL/PL)</span><input id="po-el" v-model="form.default.leave_el_days" inputmode="decimal" :disabled="!canWrite" /></label>
          <label class="r-field"><span>Leave encashment</span><select id="po-enc" v-model="form.default.leave_encashment_mode" :disabled="!canWrite"><option value="">Not set</option><option value="SeparationOnly">On separation only</option><option value="AnnualWindow">Annual window</option><option value="NotAllowed">Not allowed</option></select></label>
          <label v-if="form.default.leave_encashment_mode === 'AnnualWindow'" class="r-field"><span>Encashment month(s) *</span><input id="po-encm" v-model="form.default.annual_encashment_month" placeholder="Mar or Mar,Sep" :disabled="!canWrite" /></label>
          <label class="r-field"><span>Rounding policy</span><input id="po-round" v-model="form.default.rounding_policy" placeholder="Nearest rupee" :disabled="!canWrite" /></label>
        </div>
        <label class="r-field r-section-sm"><span>Notes / policy reference</span><input v-model="form.default.notes" maxlength="300" :disabled="!canWrite" /></label>
      </section>
      <section class="r-card r-flush r-section" aria-labelledby="po-ov">
        <div class="r-card-head"><h2 id="po-ov">Location overrides</h2><span class="r-xs r-muted">Only what differs from the default; blank cells use the default.</span></div>
        <p v-if="uncoded" class="r-small r-card-body r-m0">{{ uncoded }} location{{ uncoded === 1 ? ' has' : 's have' }} no code yet and cannot be overridden. <RLink :to="companyPath(st.entity.id, '/locations')">Add codes in Locations</RLink>.</p>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Location overrides grid"><table class="r-table o-grid-input">
          <thead><tr><th scope="col">Location</th><th scope="col">Due day</th><th scope="col">Weekly off</th><th scope="col">OT ×</th><th scope="col">CL</th><th scope="col">SL</th><th scope="col">EL/PL</th><th scope="col">Notes</th><th scope="col"><span class="r-sr">Remove</span></th></tr></thead>
          <tbody>
            <tr v-for="(o, i) in form.location_overrides" :key="i">
              <td><select v-model="o.establishment_code" :aria-label="'Location of override ' + (i + 1)" :disabled="!canWrite"><option value="">Choose…</option><option v-for="c in codes" :key="c.code" :value="c.code">{{ c.code }} · {{ c.name }}</option></select><span class="o-sub">{{ locName(o.establishment_code) }}</span></td>
              <td><input v-model="o.wage_payment_due_day" inputmode="numeric" :aria-label="'Due day ' + (i + 1)" :disabled="!canWrite" /></td>
              <td><select v-model="o.weekly_off_pattern" :aria-label="'Weekly off ' + (i + 1)" :disabled="!canWrite"><option value="">Default</option><option v-for="w in st.meta.weekly_off_patterns" :key="w" :value="w">{{ w }}</option></select></td>
              <td><input v-model="o.ot_rate_multiplier" inputmode="decimal" :aria-label="'OT multiplier ' + (i + 1)" :disabled="!canWrite" /></td>
              <td><input v-model="o.leave_cl_days" inputmode="decimal" :aria-label="'CL ' + (i + 1)" :disabled="!canWrite" /></td>
              <td><input v-model="o.leave_sl_days" inputmode="decimal" :aria-label="'SL ' + (i + 1)" :disabled="!canWrite" /></td>
              <td><input v-model="o.leave_el_days" inputmode="decimal" :aria-label="'EL ' + (i + 1)" :disabled="!canWrite" /></td>
              <td><input v-model="o.notes" :aria-label="'Notes ' + (i + 1)" :disabled="!canWrite" /></td>
              <td><button v-if="canWrite" type="button" class="r-btn r-sm r-ghost" @click="form.location_overrides.splice(i, 1)">Remove</button></td>
            </tr>
            <tr v-if="!form.location_overrides.length"><td colspan="9" class="r-empty">No overrides: every location uses the company default.</td></tr>
          </tbody>
        </table></div>
        <div class="r-card-body"><button v-if="canWrite" type="button" class="r-btn r-sm" :disabled="!codes.length" @click="addOverride">Add location override</button></div>
      </section>
      <div v-if="canWrite" class="o-sticky"><button type="submit" class="r-btn r-primary" :disabled="st.saving || !st.entity.code" data-test="save-policies">{{ st.saving ? 'Saving…' : 'Save policies' }}</button></div>
    </form>
  </DocPage>
</template>

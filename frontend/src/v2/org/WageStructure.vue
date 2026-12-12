<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-POL-02 Wage structure notes (optional, helps audits): basic %, salary
// heads with the Component_Mapping_Master columns (PF / ESI / minimum-wage
// includibility), special wage heads and notes. A mapped head name does not
// by itself decide statutory inclusion: each head says Include, Exclude,
// Conditional or Review.
import {onMounted, computed} from 'vue';
import {can} from '../nav.js';
import {useDoc} from './useDoc.js';
import DocPage from './DocPage.vue';

const head = () => ({salary_head: '', head_type: 'Earning', is_regular: '', pf_includible: 'Review', esi_includible: 'Review', mw_includible: 'Review', bonus_related: '', leave_encashment: '', ot_related: '', notes: ''});
const empty = () => ({basic_percent: null, heads: [], special_wage_heads: '', notes: '', wage_input: 'monthly', daily_lands_in: 'basic'});
const {st, form, load, save} = useDoc('wage_structure', {empty, label: 'Wage structure notes'});
onMounted(load);
const canWrite = computed(() => can('policy.write') || can('organization.manage'));
const INC = ['Include', 'Exclude', 'Conditional', 'Review'];
function submit() { const b = {...form.value, basic_percent: form.value.basic_percent === '' || form.value.basic_percent == null ? null : Number(form.value.basic_percent)}; save(b); }
</script>

<template>
  <DocPage :st="st" title="Wage structure notes" intro="Optional, but it helps audits: how pay is built up and which heads count for PF, ESI and minimum wage." @retry="load">
    <form novalidate aria-label="Wage structure notes" @submit.prevent="submit">
      <section class="r-card">
        <div class="r-form-grid"><label class="r-field"><span>Basic as % of gross</span><input id="ws-basic" v-model="form.basic_percent" inputmode="decimal" placeholder="50" :disabled="!canWrite" /><small>Under the Code on Wages, excluded allowances above 50% are added back to wages.</small></label></div>
        <div class="r-form-grid r-section-sm">
          <label class="r-field"><span>How this client sends wages</span>
            <select id="ws-grain" v-model="form.wage_input" :disabled="!canWrite">
              <option value="monthly">Monthly wages. Do not multiply.</option>
              <option value="daily_rate">A daily rate. Multiply by the payable days.</option>
              <option value="daily_paid">The amount paid each day. Add those days.</option>
            </select>
            <small>The daily rate stays on the register. The month is written beside it. A monthly figure they already sent is not replaced.</small>
          </label>
          <label class="r-field"><span>Where the month is written</span>
            <select id="ws-lands" v-model="form.daily_lands_in" :disabled="!canWrite || form.wage_input === 'monthly'">
              <option value="basic">Basic</option>
              <option value="gross">Gross, when the whole wage is one amount</option>
            </select>
          </label>
        </div>
      </section>
      <section class="r-card r-flush r-section" aria-labelledby="ws-h">
        <div class="r-card-head"><h2 id="ws-h">Salary heads</h2><span class="r-xs r-muted">Columns follow the Component Mapping Master</span></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Salary heads grid"><table class="r-table o-grid-input">
          <thead><tr><th scope="col">Salary head</th><th scope="col">Type</th><th scope="col">Regular</th><th scope="col">PF</th><th scope="col">ESI</th><th scope="col">Min. wage</th><th scope="col">Bonus</th><th scope="col">Leave enc.</th><th scope="col">OT</th><th scope="col">Notes</th><th scope="col"><span class="r-sr">Remove</span></th></tr></thead>
          <tbody>
            <tr v-for="(h, i) in form.heads" :key="i">
              <td><input v-model="h.salary_head" :aria-label="'Salary head ' + (i + 1)" placeholder="HRA" :disabled="!canWrite" /></td>
              <td><select v-model="h.head_type" :aria-label="'Type ' + (i + 1)" :disabled="!canWrite"><option>Earning</option><option>Deduction</option><option>Statutory</option></select></td>
              <td v-for="k in ['is_regular']" :key="k"><select v-model="h[k]" :aria-label="'Regular ' + (i + 1)" :disabled="!canWrite"><option value="">—</option><option>Y</option><option>N</option></select></td>
              <td v-for="k in ['pf_includible', 'esi_includible', 'mw_includible']" :key="k"><select v-model="h[k]" :aria-label="k.split('_')[0].toUpperCase() + ' ' + (i + 1)" :disabled="!canWrite"><option v-for="x in INC" :key="x">{{ x }}</option></select></td>
              <td v-for="k in ['bonus_related', 'leave_encashment', 'ot_related']" :key="k"><select v-model="h[k]" :aria-label="k + ' ' + (i + 1)" :disabled="!canWrite"><option value="">—</option><option>Y</option><option>N</option></select></td>
              <td><input v-model="h.notes" :aria-label="'Notes ' + (i + 1)" :disabled="!canWrite" /></td>
              <td><button v-if="canWrite" type="button" class="r-btn r-sm r-ghost" @click="form.heads.splice(i, 1)">Remove</button></td>
            </tr>
            <tr v-if="!form.heads.length"><td colspan="11" class="r-empty">No salary heads noted.</td></tr>
          </tbody>
        </table></div>
        <div class="r-card-body"><button v-if="canWrite" type="button" class="r-btn r-sm" @click="form.heads.push(head())">Add salary head</button></div>
      </section>
      <section class="r-card r-section">
        <label class="r-field"><span>Special wage heads</span><textarea v-model="form.special_wage_heads" rows="2" maxlength="600" placeholder="e.g. site allowance paid only at the Chennai site" :disabled="!canWrite"></textarea></label>
        <label class="r-field r-section-sm"><span>Notes</span><textarea v-model="form.notes" rows="2" maxlength="600" :disabled="!canWrite"></textarea></label>
      </section>
      <div v-if="canWrite" class="o-sticky"><button type="submit" class="r-btn r-primary" :disabled="st.saving" data-test="save-wage">{{ st.saving ? 'Saving…' : 'Save wage structure notes' }}</button></div>
    </form>
  </DocPage>
</template>

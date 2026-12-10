<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CTR01 Contractor employers and client sites: the contractor employer (the
// organisation's own entity) and its contracts at principal employers'
// sites. Saving a contract prints its principal employer, contractor and
// CLRA licence on the site's registers (loc.principal_employer).
import {ref, reactive, computed, onMounted, nextTick} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {can} from '../nav.js';
import {wctx, useUnsaved} from '../workContext.js';
import {dateLabel, periodLabel, num} from '../constants.js';
import {errorList, companyPath, regLabel} from './ui.js';

const d = ref(null), loading = ref(true), error = ref(null), errs = ref([]), notice = ref(''), busy = ref(''), editing = ref(null), confirmId = ref('');
const blank = () => ({principal_employer_name: '', principal_employer_address: '', location_id: '', work_order: '', nature_of_work: '', start_date: '', end_date: '', headcount_cap: '', licences: {clra_licence: '', pe_registration: ''}, version: 0});
const f = reactive(blank());
let initial = '';
useUnsaved('contract', 'Contract form', () => Boolean(editing.value) && JSON.stringify(f) !== initial, () => { editing.value = null; });
async function load() { loading.value = !d.value; error.value = null; try { d.value = await api('/contracts'); } catch (e) { error.value = e; } finally { loading.value = false; } }
onMounted(load);
const STATUS = {active: ['Active', 'r-ok'], upcoming: ['Upcoming', 'r-info'], expired: ['Expired', 'r-err']};
const LIC = {clra_licence: 'CLRA contractor licence', pe_registration: 'Principal employer CLRA registration', bocw_registration: 'BOCW registration', ismw_licence: 'Inter-State Migrant Workmen licence'};
function start(c) {
  errs.value = []; notice.value = '';
  Object.assign(f, blank(), c ? {...c, licences: {clra_licence: '', pe_registration: '', ...c.licences}} : {});
  editing.value = c ? c.id : 'new'; initial = JSON.stringify(f);
}
async function addLicence(c) {
  start(c);
  await nextTick();
  document.getElementById('ct-lic-clra_licence')?.focus();
}
const missingClra = c => (c.issues || []).some(i => String(i).includes('CLRA licence'));
async function save() {
  errs.value = [];
  const miss = [['principal_employer_name', 'Principal employer name'], ['principal_employer_address', 'Principal employer address'], ['location_id', 'Site'], ['work_order', 'Work order'], ['start_date', 'Start'], ['end_date', 'End']].filter(([k]) => !String(f[k] || '').trim()).map(([, t]) => t);
  if (miss.length) { errs.value = [miss.join(', ') + (miss.length === 1 ? ' is' : ' are') + ' required.']; return; }
  if (!(Number(f.headcount_cap) >= 1)) { errs.value = ['Headcount cap must be a number of 1 or more.']; return; }
  busy.value = 'save';
  const body = {...f, headcount_cap: Number(f.headcount_cap), licences: Object.fromEntries(Object.entries(f.licences).filter(([, v]) => v))};
  try {
    const c = editing.value === 'new' ? await api('/contracts', {method: 'POST', body}) : await api(`/contracts/${encodeURIComponent(editing.value)}`, {method: 'PUT', body});
    notice.value = `Saved ${c.work_order}. ${c.location_name} now prints ${c.principal_employer_name} as principal employer.`;
    editing.value = null; await load();
  } catch (e) { errs.value = errorList(e); } finally { busy.value = ''; }
}
async function remove(c) {
  if (confirmId.value !== c.id) { confirmId.value = c.id; return; }
  busy.value = c.id; error.value = null;
  try { await api(`/contracts/${encodeURIComponent(c.id)}`, {method: 'DELETE'}); notice.value = `Deleted ${c.work_order}.`; confirmId.value = ''; await load(); }
  catch (e) { error.value = e; } finally { busy.value = ''; }
}
const siteName = id => d.value?.sites.find(s => s.id === id)?.name || id;
const emp = computed(() => d.value?.employer || {});
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Contractor sites</p><h1>Contractor employers and client sites</h1><p>The contractor employer, each contract and the principal employer's site are kept as separate relationships. Assignments decide which workers belong to which site.</p></div>
      <button v-if="can('contract.write')" type="button" class="r-btn r-primary" :disabled="editing === 'new'" data-test="add-contract" @click="start(null)">Add contract</button>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading contracts…</p>
    <template v-else-if="d">
      <section class="r-card r-section-b" aria-labelledby="ct-emp">
        <div class="r-row" style="justify-content:space-between"><h2 id="ct-emp">Contractor employer</h2><RLink :to="companyPath(emp.id || 'current')" class="r-small">Employer profile and history</RLink></div>
        <dl class="o-kv"><div><dt>Legal name</dt><dd>{{ emp.name }}</dd></div><div><dt>Code</dt><dd class="r-mono">{{ emp.code || '—' }}</dd></div>
          <div v-for="(v, k) in emp.registrations" :key="k"><dt>{{ regLabel(k) }}</dt><dd class="r-mono">{{ v }}</dd></div></dl>
      </section>

      <form v-if="editing" class="r-card r-section-b" novalidate :aria-label="editing === 'new' ? 'Add contract' : 'Edit contract'" @submit.prevent="save">
        <h2>{{ editing === 'new' ? 'Add contract' : 'Edit contract' }}</h2>
        <div v-if="errs.length" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div>
        <div class="r-form-grid">
          <label class="r-field"><span>Principal employer name *</span><input id="ct-pe" v-model="f.principal_employer_name" /></label>
          <label class="r-field"><span>Site *</span><select id="ct-site" v-model="f.location_id"><option value="">Choose a location…</option><option v-for="s in d.sites" :key="s.id" :value="s.id">{{ s.name }} · {{ s.city }}</option></select><small>Add sites under <RLink to="/records/workspace/locations">Establishments and locations</RLink>.</small></label>
        </div>
        <label class="r-field r-section-sm"><span>Principal employer address *</span><textarea id="ct-pea" v-model="f.principal_employer_address" rows="2"></textarea></label>
        <div class="r-form-grid r-section-sm">
          <label class="r-field"><span>Work order *</span><input id="ct-wo" v-model="f.work_order" placeholder="WO/2026/014" /></label>
          <label class="r-field"><span>Nature of work</span><input id="ct-now" v-model="f.nature_of_work" /></label>
          <label class="r-field"><span>Start *</span><input id="ct-start" v-model="f.start_date" type="date" /></label>
          <label class="r-field"><span>End *</span><input id="ct-end" v-model="f.end_date" type="date" /></label>
          <label class="r-field"><span>Headcount cap *</span><input id="ct-cap" v-model="f.headcount_cap" inputmode="numeric" /></label>
          <label v-for="(t, k) in LIC" :key="k" class="r-field"><span>{{ t }}</span><input :id="'ct-lic-' + k" v-model="f.licences[k]" /></label>
        </div>
        <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="busy === 'save'" data-test="save-contract">{{ busy === 'save' ? 'Saving…' : 'Save contract' }}</button><button type="button" class="r-btn r-ghost" @click="editing = null">Cancel</button></div>
      </form>

      <section class="r-card r-flush" aria-labelledby="ct-list">
        <div class="r-card-head"><h2 id="ct-list">Contracts</h2><span class="r-xs r-muted">Assigned counts for {{ periodLabel(d.period) }}</span></div>
        <div v-if="!d.items.length" class="r-empty"><strong>No contracts yet.</strong> Add the first contract at a principal employer's site.</div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Contracts table"><table class="r-table" data-test="contracts">
          <thead><tr><th scope="col">Principal employer</th><th scope="col">Site</th><th scope="col">Work order</th><th scope="col">Interval</th><th scope="col">Licences</th><th scope="col" class="o-num">Assigned / cap</th><th scope="col">Status</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
          <tbody>
            <tr v-for="c in d.items" :key="c.id">
              <td><strong><RLink :to="'/records/workspace/contracts/' + encodeURIComponent(c.id)" :data-test="'contract-' + c.work_order">{{ c.principal_employer_name }}</RLink></strong><span class="o-sub">{{ c.principal_employer_address }}</span></td>
              <td>{{ c.location_name }}<span class="o-sub">{{ c.location_city }}</span></td>
              <td class="r-mono r-small">{{ c.work_order }}<span class="o-sub">{{ c.nature_of_work }}</span></td>
              <td class="r-small">{{ dateLabel(c.start_date) }} – {{ dateLabel(c.end_date) }}</td>
              <td class="r-small">{{ Object.entries(c.licences || {}).map(([k, v]) => (LIC[k] || k) + ': ' + v).join(' · ') || '—' }}</td>
              <td class="o-num">{{ num(c.assigned) }} / {{ num(c.headcount_cap) }}</td>
              <td><span class="r-badge" :class="STATUS[c.status]?.[1]">{{ STATUS[c.status]?.[0] }}</span>
                <span v-if="c.overlaps.length" class="o-sub"><span class="r-badge r-warn">Overlaps {{ c.overlaps.length }} contract{{ c.overlaps.length === 1 ? '' : 's' }} at this site</span></span>
                <span v-for="i in c.issues" :key="i" class="o-sub r-xs">⚠ {{ i }}</span>
                <button v-if="missingClra(c) && can('contract.write')" type="button" class="r-btn r-sm r-section-sm" :data-test="'add-clra-' + c.work_order" @click="addLicence(c)">Add CLRA licence</button></td>
              <td class="o-actions">
                <RLink :to="'/records/workspace/contracts/' + encodeURIComponent(c.id)" class="r-btn r-sm" :data-test="'open-' + c.work_order">Open</RLink>
                <RLink :to="'/records/workspace/contracts/' + encodeURIComponent(c.id) + '/assignments'" class="r-btn r-sm r-primary" :data-test="'assign-' + c.work_order">Assignments</RLink>
                <button v-if="can('contract.write')" type="button" class="r-btn r-sm" @click="start(c)">Edit</button>
                <button v-if="can('contract.write')" type="button" class="r-btn r-sm r-danger" :disabled="busy === c.id" @click="remove(c)">{{ confirmId === c.id ? 'Confirm delete' : 'Delete' }}</button>
              </td>
            </tr>
          </tbody>
        </table></div>
      </section>
      <p class="r-xs r-muted r-section">{{ d.note }}</p>
    </template>
  </div>
</template>

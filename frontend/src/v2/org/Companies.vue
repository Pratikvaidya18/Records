<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ORG01 Companies and group (owner CL-COMP-01 Companies list): every legal
// entity of the group as a tree (parent → group company), with codes,
// identifiers, locations, employees (latest dataset), open returns,
// subscription and credits mode. Each company keeps its own identity: the
// list never merges their facts or outputs.
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import Icon from '../components/Icon.vue';
import {api, asList, session} from '../api.js';
import {can} from '../nav.js';
import {wctx, saveContext, loadContext} from '../workContext.js';
import {num, dateLabel} from '../constants.js';
import {companyPath, LEGAL_FORM_LABEL, KIND_LABEL} from './ui.js';

const loading = ref(true);
const error = ref(null);
const notice = ref('');
const data = ref({items: []});
const billing = ref('');
const busy = ref('');
const confirmId = ref('');
const q = ref(''), fState = ref(''), fScope = ref(''), fSub = ref('');
const manage = computed(() => can('organization.manage'));
const consultant = computed(() => session.org?.kind === 'consultant');
const noun = computed(() => consultant.value ? 'client' : 'company');

async function load() {
  loading.value = true; error.value = null;
  try {
    const [d, t] = await Promise.all([api('/entities'), api('/tenants').catch(() => null)]);
    data.value = d;
    billing.value = asList(t, 'items').find(x => x.current)?.billing_mode || '';
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
onMounted(() => { load(); loadContext().catch(() => {}); });

// Tree order: roots by name, each followed by its group companies.
const ordered = computed(() => {
  const items = data.value.items || [];
  const ids = new Set(items.map(e => e.id));
  const kids = {};
  for (const e of items) { const p = e.parent_entity_id && ids.has(e.parent_entity_id) ? e.parent_entity_id : ''; (kids[p] ||= []).push(e); }
  const out = [];
  const walk = (p, depth) => { for (const e of kids[p] || []) { out.push({...e, depth}); walk(e.id, depth + 1); } };
  walk('', 0);
  return out;
});
const subStatus = computed(() => { const s = session.subscription?.status; return !s ? 'Inactive' : ['active', 'trial', 'trialing', 'paid_test'].includes(s) ? 'Active' : 'Inactive'; });
const creditsMode = computed(() => billing.value === 'company' ? 'Company wallet' : 'Tenant wallet');
const states = computed(() => [...new Set((data.value.items || []).map(e => e.state).filter(Boolean))].sort());
const shown = computed(() => ordered.value.filter(e => {
  const t = q.value.trim().toLowerCase();
  if (t && ![e.name, e.code, e.common_name, e.gstin].some(v => String(v || '').toLowerCase().includes(t))) return false;
  if (fState.value && e.state !== fState.value) return false;
  if (fScope.value && fScope.value !== 'not_generated') return false;
  if (fSub.value && fSub.value !== subStatus.value) return false;
  return true;
}));
const totals = computed(() => (data.value.items || []).reduce((t, e) => ({locations: t.locations + (e.stats?.locations || 0), employees: t.employees + (e.stats?.employees || 0),
  open: t.open + (e.stats?.open_returns || 0)}), {locations: 0, employees: 0, open: 0}));

async function setActive(e) {
  busy.value = e.id; error.value = null;
  try {
    if (e.status === 'inactive') {
      const body = {...e, registrations: e.registrations || {}, status: 'active', version: e.version, note: 'Enabled and set active'};
      delete body.stats; delete body.depth;
      await api(`/entities/${encodeURIComponent(e.id)}`, {method: 'PUT', body});
    }
    await saveContext({entity_id: e.id, location_ids: [], period: wctx.context.period});
    notice.value = `${e.name} is now the active ${noun.value}. Lists and runs show only its work.`;
    await load(); await loadContext({force: true});
  } catch (err) { error.value = err; }
  finally { busy.value = ''; }
}
async function toggleStatus(e) {
  if (e.status !== 'inactive' && confirmId.value !== e.id) { confirmId.value = e.id; return; }
  busy.value = e.id; error.value = null;
  try {
    const body = {...e, registrations: e.registrations || {}, status: e.status === 'inactive' ? 'active' : 'inactive', version: e.version, note: e.status === 'inactive' ? 'Enabled from the companies list' : 'Disabled from the companies list'};
    delete body.stats; delete body.depth;
    await api(`/entities/${encodeURIComponent(e.id)}`, {method: 'PUT', body});
    notice.value = `${e.name} ${body.status === 'inactive' ? 'disabled' : 'enabled'}.`; confirmId.value = '';
    await load(); await loadContext({force: true});
  } catch (err) { error.value = err; }
  finally { busy.value = ''; }
}
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">{{ consultant ? 'Client setup' : 'Organization' }}</p><h1>Companies and group</h1>
        <p>Legal entities of {{ session.org?.name || 'this group' }}. Each keeps its own identifiers, scope, runs and outputs; a group view lists them side by side and never merges them.</p></div>
      <div class="r-row">
        <RLink to="/records/workspace/groups" class="r-btn">Groups</RLink>
        <RLink v-if="manage" to="/records/workspace/organizations/new" class="r-btn r-primary" data-test="add-company">Add {{ noun }}</RLink>
      </div>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>

    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading companies…</p>
    <template v-else-if="data.items?.length">
      <div class="r-dash-cards o-statline" style="display:grid">
        <section class="r-card r-sum-card"><h2 class="r-card-title">{{ consultant ? 'Clients' : 'Companies' }}</h2><Icon name="buildings" class="r-sum-ico" /><div class="r-stat"><strong>{{ num(data.items.length) }}</strong><span>legal entities you can see</span></div></section>
        <section class="r-card r-sum-card"><h2 class="r-card-title">Locations</h2><Icon name="pin" class="r-sum-ico" /><div class="r-stat"><strong>{{ num(totals.locations) }}</strong><span>establishments across them</span></div></section>
        <section class="r-card r-sum-card"><h2 class="r-card-title">Employees</h2><Icon name="users" class="r-sum-ico" /><div class="r-stat"><strong>{{ num(totals.employees) }}</strong><span>in each company's latest dataset</span></div></section>
        <section class="r-card r-sum-card"><h2 class="r-card-title">Open returns</h2><Icon name="calendar" class="r-sum-ico" /><div class="r-stat"><strong>{{ data.returns_available ? num(totals.open) : '—' }}</strong><span>{{ data.returns_available ? 'due or overdue, last 3 to next 2 months' : 'Returns calendar not available' }}</span></div></section>
      </div>

      <form class="r-card o-filters" role="search" aria-label="Filter companies" @submit.prevent>
        <label class="r-field"><span>Search</span><input v-model="q" type="search" placeholder="Name, code or GSTIN" data-test="company-search" /></label>
        <label class="r-field"><span>State</span><select v-model="fState"><option value="">Any state</option><option v-for="s in states" :key="s" :value="s">{{ s }}</option></select></label>
        <label class="r-field"><span>Scope status</span><select v-model="fScope"><option value="">Any</option><option value="not_generated">Not generated</option><option value="generated">Generated</option><option value="needs_review">Needs review</option></select></label>
        <label class="r-field"><span>Subscription</span><select v-model="fSub"><option value="">Any</option><option>Active</option><option>Inactive</option></select></label>
      </form>

      <section class="r-card r-flush" aria-labelledby="co-h">
        <div class="r-card-head"><h2 id="co-h">{{ shown.length }} of {{ data.items.length }} {{ consultant ? 'clients' : 'companies' }}</h2><span class="r-xs r-muted">{{ data.note }}</span></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Companies table">
          <table class="r-table" data-test="companies-table">
            <thead><tr><th scope="col">Code</th><th scope="col">Legal name</th><th scope="col">Common name</th><th scope="col">GSTIN</th><th scope="col" class="o-num">Locations</th><th scope="col" class="o-num">Employees</th><th scope="col" class="o-num">Open returns</th><th scope="col">Scope status</th><th scope="col">Status</th><th scope="col">Credits mode</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
            <tbody>
              <tr v-for="e in shown" :key="e.id" :data-entity="e.id">
                <td class="r-mono">{{ e.code || '—' }}</td>
                <td><span v-for="n in e.depth" :key="n" class="o-indent" aria-hidden="true">└</span><RLink :to="companyPath(e.id)"><strong>{{ e.name }}</strong></RLink>
                  <span v-if="wctx.context.entity_id === e.id" class="r-badge r-accent">Active</span> <span v-if="e.is_default" class="r-badge r-outline">Own entity</span> <span v-if="e.status === 'inactive'" class="r-badge r-warn">Disabled</span>
                  <span class="o-sub">{{ KIND_LABEL[e.kind] }}<template v-if="e.legal_form"> · {{ LEGAL_FORM_LABEL[e.legal_form] }}</template><template v-if="e.state"> · {{ e.state }}</template><template v-if="e.stats?.children"> · {{ e.stats.children }} group compan{{ e.stats.children === 1 ? 'y' : 'ies' }}</template></span></td>
                <td>{{ e.common_name || '—' }}</td>
                <td class="r-mono r-small">{{ e.gstin || '—' }}</td>
                <td class="o-num"><RLink :to="companyPath(e.id, '/locations')">{{ num(e.stats?.locations) }}</RLink></td>
                <td class="o-num">{{ e.stats?.employees ? num(e.stats.employees) : '—' }}</td>
                <td class="o-num">{{ e.stats?.open_returns == null ? '—' : num(e.stats.open_returns) }}<span v-if="e.stats?.overdue_returns" class="o-sub"><span class="r-badge r-err">{{ e.stats.overdue_returns }} overdue</span></span></td>
                <td><span class="r-badge r-outline" title="No scope version has been generated for this company in this build">Not generated</span></td>
                <td><span class="r-badge" :class="e.status === 'inactive' ? 'r-warn' : 'r-ok'">{{ e.status === 'inactive' ? 'Inactive' : 'Active' }}</span></td>
                <td class="r-small">{{ creditsMode }}</td>
                <td class="o-actions">
                  <RLink :to="companyPath(e.id)" class="r-btn r-sm" :aria-label="'Open ' + e.name">Open</RLink>
                  <RLink v-if="manage" :to="companyPath(e.id, '/edit')" class="r-btn r-sm" :aria-label="'Edit ' + e.name">Edit</RLink>
                  <button v-if="wctx.context.entity_id !== e.id && (!consultant || e.kind === 'client')" type="button" class="r-btn r-sm r-primary" :disabled="busy === e.id" @click="setActive(e)" :aria-label="'Make ' + e.name + ' active'">{{ busy === e.id ? 'Setting…' : 'Set active' }}</button>
                  <button v-if="manage && !e.is_default" type="button" class="r-btn r-sm" :class="e.status === 'inactive' ? '' : 'r-danger'" :disabled="busy === e.id" @click="toggleStatus(e)">{{ e.status === 'inactive' ? 'Enable' : confirmId === e.id ? 'Confirm disable' : 'Disable' }}</button>
                  <button v-if="confirmId === e.id" type="button" class="r-btn r-sm r-ghost" @click="confirmId = ''">Keep</button>
                </td>
              </tr>
              <tr v-if="!shown.length"><td colspan="11" class="r-empty">No companies match these filters.</td></tr>
            </tbody>
          </table>
        </div>
      </section>
      <p class="r-xs r-muted r-section-sm">Employees count from each company's latest dataset. Subscription and credits mode apply to the group ({{ creditsMode.toLowerCase() }}).</p>
    </template>
    <div v-else class="r-card r-empty"><strong>No companies added.</strong> Add a legal entity to start scope and runs.
      <RLink v-if="manage" to="/records/workspace/organizations/new" class="r-btn r-primary">Add {{ noun }}</RLink></div>
  </div>
</template>

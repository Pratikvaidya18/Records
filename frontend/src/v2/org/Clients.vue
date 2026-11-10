<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CON01 Consultant client portfolio: one card per client the caller may
// see (a preparer sees only the clients their engagement names), with the
// engagement status, open and overdue returns, next due return, open
// missing facts and last bundle.
// Totals cover only the listed clients. Choosing a client switches the work
// context (with the unsaved-work warning) and opens its workspace. The
// Month status view lists every client × site × period with what is
// missing or overdue (PortfolioStatus.vue).
import {ref, reactive, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import Icon from '../components/Icon.vue';
import PortfolioStatus from './PortfolioStatus.vue';
import {api} from '../api.js';
import {navigate, route} from '../router.js';
import {can, P} from '../nav.js';
import {wctx, saveContext, loadContext, hasUnsaved, unsaved} from '../workContext.js';
import {num, dateLabel, periodLabel, BUNDLE_STATUS} from '../constants.js';
import {errorList, label} from './ui.js';

const d = ref(null), loading = ref(true), error = ref(null), busy = ref(''), confirm = ref(''), view = ref(route.query?.view === 'status' ? 'status' : 'cards'), q = ref('');
const adding = ref(false), errs = ref([]);
const f = reactive({name: '', code: '', legal_form: 'private_limited', state: '', start_date: '', end_date: '', services: ['registers'], scope: ''});
const scopeFile = ref(null);
async function load() { loading.value = !d.value; error.value = null; try { d.value = await api('/clients'); } catch (e) { error.value = e; } finally { loading.value = false; } }
onMounted(() => { load(); loadContext().catch(() => {}); });
const STATUS = {active: ['Active engagement', 'r-ok'], upcoming: ['Starts soon', 'r-info'], expired: ['Engagement expired', 'r-err'], no_engagement: ['No engagement', 'r-warn'], inactive: ['Inactive', 'r-outline']};
const rows = computed(() => (d.value?.items || []).filter(r => !q.value || [r.client.name, r.client.code].some(v => String(v || '').toLowerCase().includes(q.value.toLowerCase()))));
const active = computed(() => (d.value?.items || []).find(r => r.client.id === wctx.context.entity_id));
// Missing facts are known only for clients with a bundle; with none, the total is unknown, not 0.
const missingKnown = computed(() => (d.value?.items || []).some(r => r.stats?.missing_facts != null));
const missingTotal = computed(() => d.value?.totals?.missing_facts ?? (d.value?.items || []).reduce((n, r) => n + (r.stats?.missing_facts || 0), 0));
const unsavedLabels = () => Object.values(unsaved).map(u => u.label).join(', ');

async function work(r) {
  if (hasUnsaved.value && confirm.value !== r.client.id) { confirm.value = r.client.id; return; }
  busy.value = r.client.id; error.value = null;
  try {
    if (r.status === 'inactive' || r.client.status === 'inactive') {
      await api('/entities/' + encodeURIComponent(r.client.id), {method: 'PUT', body: {...r.client, status: 'active', note: 'Enabled and set active'}});
    }
    await saveContext({entity_id: r.client.id, location_ids: [], period: wctx.context.period});
    navigate(P.overview);
  } catch (e) { error.value = e; } finally { busy.value = ''; confirm.value = ''; }
}
async function create() {
  errs.value = [];
  if (!f.name.trim() || !f.code.trim() || !f.start_date) { errs.value = ['Client name, code and engagement start date are required.']; return; }
  busy.value = 'create';
  try {
    const r = await api('/clients', {method: 'POST', body: {name: f.name.trim(), code: f.code.trim(), legal_form: f.legal_form, state: f.state,
      engagement: {start_date: f.start_date, end_date: f.end_date, services: f.services, scope: f.scope}}});
    if (scopeFile.value) {
      const form = new FormData();
      form.append('file', scopeFile.value);
      await api('/clients/' + encodeURIComponent(r.client.id) + '/scope-file', {method: 'POST', form});
    }
    adding.value = false; scopeFile.value = null; Object.assign(f, {name: '', code: '', start_date: '', end_date: '', scope: ''});
    await load(); await loadContext({force: true});
    navigate('/records/workspace/clients/' + encodeURIComponent(r.client.id));
  } catch (e) { errs.value = errorList(e); } finally { busy.value = ''; }
}
const toggleService = (s, on) => { const x = new Set(f.services); on ? x.add(s) : x.delete(s); f.services = [...x]; };
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Portfolio</p><h1>Consultant client portfolio</h1><p>Every client you are authorised for. Work always happens inside one client: their data, runs and outputs never mix. To open a client's own company account, that company grants this consultant access. You then open it from Support access.</p></div>
      <button v-if="can('client.manage')" type="button" class="r-btn r-primary" :disabled="adding" data-test="add-client" @click="adding = true">New client engagement</button>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <div v-if="active" class="o-banner" role="status" data-test="active-client"><span><Icon name="briefcase" :size="16" /> Working on <strong>{{ active.client.name }}</strong>. Lists, runs and returns show only this client.</span><RLink :to="P.overview" class="r-btn r-sm">Open workspace</RLink></div>
    <div v-else-if="wctx.clientRequired" class="o-banner" role="note"><span><strong>Choose a client</strong> before preparing registers or returns.</span></div>

    <form v-if="adding" class="r-card r-section-b" novalidate aria-label="New client engagement" @submit.prevent="create">
      <h2>New client engagement</h2>
      <div v-if="errs.length" class="r-alert r-err" role="alert"><ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div>
      <div class="r-form-grid">
        <label class="r-field"><span>Client legal name *</span><input id="nc-name" v-model="f.name" /></label>
        <label class="r-field"><span>Client code *</span><input id="nc-code" v-model="f.code" placeholder="ABC001" /></label>
        <label class="r-field"><span>Engagement start *</span><input id="nc-start" v-model="f.start_date" type="date" /></label>
        <label class="r-field"><span>Engagement end</span><input id="nc-end" v-model="f.end_date" type="date" /></label>
      </div>
      <fieldset class="r-section-sm"><legend class="r-label">Services</legend><div class="o-chips"><label v-for="s in d?.services || []" :key="s" class="o-chip" :class="{on: f.services.includes(s)}"><input type="checkbox" :checked="f.services.includes(s)" @change="toggleService(s, $event.target.checked)" /> {{ label(s) }}</label></div></fieldset>
      <label class="r-field r-section-sm"><span>Scope of work</span><textarea v-model="f.scope" rows="6" maxlength="1500"></textarea><small>{{ f.scope.length }} / 1500. Line breaks are kept.</small></label>
      <label class="r-field r-section-sm"><span>Agreement page</span><input type="file" accept="application/pdf,image/png,image/jpeg,image/webp" @change="scopeFile = $event.target.files && $event.target.files[0]" /><small>Optional. Mask the fees first. Upload only the section that states the scope. A PDF or a picture, up to 8 MB. It is saved with the client.</small></label>
      <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="busy === 'create'">{{ busy === 'create' ? 'Creating…' : 'Create client' }}</button><button type="button" class="r-btn r-ghost" @click="adding = false">Cancel</button></div>
    </form>

    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading clients…</p>
    <template v-else-if="d">
      <div class="r-dash-cards o-statline" style="display:grid">
        <section class="r-card r-sum-card"><h2 class="r-card-title">Clients</h2><Icon name="briefcase" class="r-sum-ico" /><div class="r-stat"><strong>{{ num(d.totals.clients) }}</strong><span>{{ num(d.totals.active_engagements || 0) }} with an active engagement</span></div></section>
        <section class="r-card r-sum-card"><h2 class="r-card-title">Open returns</h2><Icon name="calendar" class="r-sum-ico" /><div class="r-stat"><strong>{{ d.returns_available ? num(d.totals.open_returns || 0) : '—' }}</strong><span><template v-if="d.totals.overdue_returns"><span class="r-badge r-err">{{ d.totals.overdue_returns }} overdue</span> </template>across these clients</span></div></section>
        <section class="r-card r-sum-card"><h2 class="r-card-title">Missing facts</h2><Icon name="alert" class="r-sum-ico" /><div class="r-stat"><strong data-test="missing-total">{{ missingKnown ? num(missingTotal) : '—' }}</strong><span>{{ missingKnown ? "in each client's latest bundle" : 'No client has a bundle yet' }}</span></div></section>
        <section class="r-card r-sum-card"><h2 class="r-card-title">Handoffs to you</h2><Icon name="shuffle" class="r-sum-ico" /><div class="r-stat"><strong>{{ num(d.inbox.length) }}</strong><span>open, waiting for you</span></div></section>
      </div>
      <section v-if="d.inbox.length" class="r-card r-flush r-section-b" aria-labelledby="cl-in">
        <div class="r-card-head"><h2 id="cl-in">Handed to you</h2></div>
        <ul class="r-actions-list" data-test="inbox"><li v-for="h in d.inbox" :key="h.id"><span><strong>{{ label(h.subject) }}</strong> from {{ h.from_name }}<span class="o-sub">{{ (d.items.find(r => r.client.id === h.entity_id) || {}).client?.name }} · {{ dateLabel(h.created_at) }}<template v-if="h.note"> · “{{ h.note }}”</template></span></span>
          <RLink :to="'/records/workspace/clients/' + encodeURIComponent(h.entity_id)" class="r-btn r-sm">Open</RLink></li></ul>
      </section>
      <div class="r-row r-section-b" style="justify-content:space-between;gap:12px;flex-wrap:wrap">
        <label v-if="view !== 'status'" class="r-field" style="min-width:260px"><span class="r-sr">Search clients</span><input v-model="q" type="search" placeholder="Search clients" /></label>
        <div class="o-chips" role="radiogroup" aria-label="View"><label class="o-chip" :class="{on: view === 'cards'}"><input type="radio" value="cards" v-model="view" name="cv" /> Cards</label><label class="o-chip" :class="{on: view === 'table'}"><input type="radio" value="table" v-model="view" name="cv" /> Table</label><label class="o-chip" :class="{on: view === 'status'}"><input type="radio" value="status" v-model="view" name="cv" data-test="view-status" /> Month status</label></div>
      </div>
      <PortfolioStatus v-if="view === 'status' && d.items.length" />
      <div v-else-if="!d.items.length" class="r-card r-empty"><strong>No clients yet.</strong> {{ can('client.manage') ? 'Create a client engagement to start.' : 'Ask your administrator to assign you to a client engagement.' }}</div>
      <div v-else-if="view === 'cards'" class="o-card-grid" data-test="client-cards">
        <section v-for="r in rows" :key="r.client.id" class="r-card o-card" :class="{active: r.active}" :data-client="r.client.id">
          <div class="r-row" style="justify-content:space-between;align-items:flex-start;gap:8px"><h2>{{ r.client.name }}</h2><span class="r-row" style="gap:6px"><span class="r-badge" :class="r.client.status === 'inactive' ? 'r-warn' : 'r-ok'">{{ r.client.status === 'inactive' ? 'Client inactive' : 'Client active' }}</span><span class="r-badge" :class="STATUS[r.status]?.[1]">{{ STATUS[r.status]?.[0] || r.status }}</span></span></div>
          <p class="r-xs r-muted r-m0"><span class="r-mono">{{ r.client.code || '—' }}</span> · {{ r.stats.locations }} location{{ r.stats.locations === 1 ? '' : 's' }} · {{ r.stats.employees ? num(r.stats.employees) + ' employees' : 'no data yet' }}</p>
          <div class="o-row" data-test="client-returns"><span>Open returns</span><span v-if="d.returns_available && r.stats.open_returns != null">{{ num(r.stats.open_returns) }} <span v-if="r.stats.overdue_returns" class="r-badge r-err">{{ num(r.stats.overdue_returns) }} overdue</span></span><span v-else class="r-muted">—</span></div>
          <div class="o-row"><span>Next due return</span><span v-if="r.stats.next_due"><strong>{{ r.stats.next_due.obligation }}</strong> · {{ dateLabel(r.stats.next_due.due_date) }} <span v-if="r.stats.next_due.status === 'overdue'" class="r-badge r-err">Overdue</span></span><span v-else class="r-muted">{{ d.returns_available ? 'Nothing open' : '—' }}</span></div>
          <div class="o-row"><span>Open missing facts</span><span>{{ r.stats.missing_facts == null ? 'No bundle yet' : num(r.stats.missing_facts) }}</span></div>
          <div class="o-row"><span>Last bundle</span><span v-if="r.stats.last_bundle"><RLink :to="P.bundle(r.stats.last_bundle.id)" class="r-mono">{{ r.stats.last_bundle.id.slice(0, 12) }}…</RLink> <span class="r-badge" :class="BUNDLE_STATUS[r.stats.last_bundle.status]?.cls">{{ BUNDLE_STATUS[r.stats.last_bundle.status]?.label }}</span></span><span v-else class="r-muted">None</span></div>
          <div class="o-row"><span>Preparer / reviewer</span><span>{{ r.engagement?.preparer?.name || 'Unassigned' }} / {{ r.engagement?.reviewer?.name || 'Unassigned' }}</span></div>
          <div v-if="r.open_handoffs" class="o-row"><span>Open handoffs</span><span>{{ r.open_handoffs }}</span></div>
          <p v-if="confirm === r.client.id" class="r-alert r-warn r-m0" role="alert">Unsaved changes ({{ unsavedLabels() }}) will be discarded.</p>
          <div class="o-foot">
            <button v-if="!r.active" type="button" class="r-btn r-primary r-sm" :disabled="Boolean(busy)" :data-test="'work-' + r.client.code" @click="work(r)">{{ busy === r.client.id ? 'Setting…' : confirm === r.client.id ? 'Discard and switch' : (r.status === 'inactive' ? 'Set active' : 'Work on this client') }}</button>
            <RLink v-else :to="P.overview" class="r-btn r-primary r-sm">Resume work</RLink>
            <RLink :to="'/records/workspace/clients/' + encodeURIComponent(r.client.id)" class="r-btn r-sm">Engagement</RLink>
          </div>
        </section>
      </div>
      <section v-else class="r-card r-flush"><div class="r-table-wrap" tabindex="0" role="region" aria-label="Clients table"><table class="r-table">
        <thead><tr><th scope="col">Client</th><th scope="col">Client status</th><th scope="col">Engagement</th><th scope="col" class="o-num">Open returns</th><th scope="col">Next due return</th><th scope="col" class="o-num">Missing facts</th><th scope="col">Last bundle</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
        <tbody><tr v-for="r in rows" :key="r.client.id"><td><strong>{{ r.client.name }}</strong><span class="o-sub r-mono">{{ r.client.code }}</span></td><td><span class="r-badge" :class="r.client.status === 'inactive' ? 'r-warn' : 'r-ok'">{{ r.client.status === 'inactive' ? 'Inactive' : 'Active' }}</span></td><td><span class="r-badge" :class="STATUS[r.status]?.[1]">{{ STATUS[r.status]?.[0] }}</span></td>
          <td class="o-num">{{ d.returns_available && r.stats.open_returns != null ? num(r.stats.open_returns) : '—' }}<span v-if="r.stats.overdue_returns" class="o-sub"><span class="r-badge r-err">{{ num(r.stats.overdue_returns) }} overdue</span></span></td>
          <td class="r-small">{{ r.stats.next_due ? r.stats.next_due.obligation + ' · ' + dateLabel(r.stats.next_due.due_date) : '—' }} <span v-if="r.stats.next_due?.status === 'overdue'" class="r-badge r-err">Overdue</span></td><td class="o-num">{{ r.stats.missing_facts ?? '—' }}</td>
          <td class="r-small">{{ r.stats.last_bundle ? dateLabel(r.stats.last_bundle.created_at) : '—' }}</td>
          <td class="o-actions"><p v-if="confirm === r.client.id" class="r-alert r-warn r-m0" role="alert">Unsaved changes ({{ unsavedLabels() }}) will be discarded.</p><button v-if="!r.active" type="button" class="r-btn r-sm" :disabled="Boolean(busy)" :data-test="'work-row-' + r.client.code" @click="work(r)">{{ busy === r.client.id ? 'Setting…' : confirm === r.client.id ? 'Discard and switch' : 'Work on' }}</button><RLink :to="'/records/workspace/clients/' + encodeURIComponent(r.client.id)" class="r-btn r-sm">Engagement</RLink></td></tr></tbody>
      </table></div></section>
      <p class="r-xs r-muted r-section">{{ d.note }}</p>
    </template>
  </div>
</template>

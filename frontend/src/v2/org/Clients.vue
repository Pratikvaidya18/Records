<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CON01 Consultant client portfolio: one row per client the caller may
// see, for one wage month. The month starts as the latest month that has
// payroll. Stage, the one next action and overdue days follow that month.
// Chasers are queued to a client contact. Email and WhatsApp are not sent.
import {ref, reactive, computed, onMounted, watch} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import Icon from '../components/Icon.vue';
import {api} from '../api.js';
import {navigate} from '../router.js';
import {can, P} from '../nav.js';
import {wctx, saveContext, loadContext, hasUnsaved, unsaved} from '../workContext.js';
import {num, dateLabel, periodLabel, BUNDLE_STATUS} from '../constants.js';
import {errorList, label} from './ui.js';
import {assess, factsFromPortfolioRow, stageCounts, loadFilters, saveFilters, portfolioPeriod, portfolioMonth, portfolioMonthTouched, portfolioDataMonths, fullPeriod} from '../journey.js';
import {pinPeriod, monthsFromRows, clientLatestMonth, filterClients, sortClients, portfolioCsv, verticalOf, ownerOf, queueFor, rowOverdueDays, lastActivityOf, contactsOf, chaserDraft, kindLabel, snoozeDate, DELIVERY_QUEUED} from '../consultantDesk.js';

const savedFilters = loadFilters('portfolio', 'desk');
const d = ref(null), desk = ref(null), loading = ref(true), error = ref(null), busy = ref(''), confirm = ref(''), view = ref(savedFilters?.view === 'table' ? 'table' : 'cards');
const q = ref(savedFilters?.q || ''), stageFilter = ref(savedFilters?.stage || ''), overdueFilter = ref(savedFilters?.overdue || ''), verticalFilter = ref(savedFilters?.vertical || ''), consultantFilter = ref(savedFilters?.consultant || '');
const sortKey = ref(savedFilters?.sortKey || 'overdue'), sortDir = ref(savedFilters?.sortDir === 'asc' ? 'asc' : 'desc');
const selected = ref({}), preview = ref(null), chaseNote = ref('');
const adding = ref(false), errs = ref([]);
const f = reactive({name: '', code: '', legal_form: 'private_limited', state: '', start_date: '', end_date: '', services: ['registers'], scope: ''});
const scopeFile = ref(null);
let loadGen = 0;

function listQuery() {
  const period = portfolioPeriod(wctx.context.period || '');
  const params = new URLSearchParams();
  if (period) params.set('period', period);
  params.set('limit', '500');
  return params;
}

async function load() {
  const gen = ++loadGen;
  loading.value = !d.value; error.value = null;
  const params = listQuery();
  try {
    const list = await api('/clients?' + params);
    if (gen !== loadGen) return;
    d.value = list;
    portfolioDataMonths.value = monthsFromRows(list.items || []);
  } catch (e) {
    if (gen === loadGen) error.value = e;
  } finally {
    if (gen === loadGen) loading.value = false;
  }
  try {
    const extra = await api('/clients/desk?' + params);
    if (gen !== loadGen) return;
    desk.value = extra;
  } catch (e) {
    if (gen === loadGen && e.status !== 404 && e.status !== 405) error.value = error.value || e;
  }
}
async function more() {
  if (!d.value?.next) return;
  busy.value = 'more'; error.value = null;
  const params = listQuery();
  params.set('after', d.value.next);
  try {
    const page = await api('/clients?' + params);
    d.value = {...d.value, items: [...(d.value.items || []), ...(page.items || [])], next: page.next || ''};
    portfolioDataMonths.value = monthsFromRows(d.value.items);
  } catch (e) { error.value = e; } finally { busy.value = ''; }
}
watch(() => portfolioPeriod(wctx.context.period || ''), (p, old) => { if (p !== old) load(); });
onMounted(() => { load(); loadContext().catch(() => {}); });
const STATUS = {active: ['Active engagement', 'r-ok'], upcoming: ['Starts soon', 'r-info'], expired: ['Engagement expired', 'r-err'], no_engagement: ['No engagement', 'r-warn'], inactive: ['Inactive', 'r-outline']};
const month = computed(() => portfolioPeriod(wctx.context.period || ''));
const enriched = computed(() => (d.value?.items || []).map(r => {
  const deskClient = (desk.value?.clients || []).find(c => c.id === r.client.id);
  const row = deskClient?.review_state ? {...r, desk: {review_state: deskClient.review_state}} : r;
  const journey = assess(factsFromPortfolioRow(row, month.value));
  return {...row, journey, month: month.value, latestMonth: clientLatestMonth(r), overdueDays: rowOverdueDays({...row, journey}, month.value, desk.value), lastActivity: lastActivityOf(r, deskClient)};
}));
const counts = computed(() => stageCounts(d.value?.items || [], month.value).filter(s => s.count));
const verticals = computed(() => [...new Set(enriched.value.map(verticalOf))].sort());
const consultants = computed(() => [...new Set(enriched.value.map(ownerOf))].sort());
const rows = computed(() => sortClients(filterClients(enriched.value, {
  q: q.value, stage: stageFilter.value, overdue: overdueFilter.value, vertical: verticalFilter.value, consultant: consultantFilter.value,
}), sortKey.value, sortDir.value));
const openItems = computed(() => queueFor(enriched.value, month.value, desk.value));
const shownItems = computed(() => {
  const ids = Object.keys(selected.value).filter(id => selected.value[id]);
  if (!ids.length) return openItems.value;
  return openItems.value.filter(i => ids.includes(i.client_id));
});
const deliveryNote = computed(() => desk.value?.delivery_note || DELIVERY_QUEUED);
watch([q, view, stageFilter, overdueFilter, verticalFilter, consultantFilter, sortKey, sortDir], () => saveFilters('portfolio', 'desk', {
  q: q.value, view: view.value, stage: stageFilter.value, overdue: overdueFilter.value, vertical: verticalFilter.value, consultant: consultantFilter.value, sortKey: sortKey.value, sortDir: sortDir.value,
}));
const active = computed(() => (d.value?.items || []).find(r => r.client.id === wctx.context.entity_id));

function openPeriod(row, forAction) {
  if ((forAction || portfolioMonthTouched.value) && portfolioMonth.value) return portfolioMonth.value;
  return row.latestMonth || portfolioMonth.value || wctx.context.period || '';
}
async function work(r, dest) {
  if (hasUnsaved.value && confirm.value !== r.client.id) { confirm.value = r.client.id; return; }
  busy.value = r.client.id; error.value = null;
  const period = openPeriod(r, Boolean(dest));
  try {
    if (r.status === 'inactive' || r.client.status === 'inactive') {
      await api('/entities/' + encodeURIComponent(r.client.id), {method: 'PUT', body: {...r.client, status: 'active', note: 'Enabled and set active'}});
    }
    pinPeriod(period);
    await saveContext({entity_id: r.client.id, location_ids: [], period}, `Opening this client, ${r.client.name}…`);
    navigate(dest || P.overview);
  } catch (e) { error.value = e; } finally { busy.value = ''; confirm.value = ''; }
}
const pick = reactive({}), assigning = ref(''), assigned = ref('');
async function assignPreparer(r) {
  const id = pick[r.client.id];
  if (!id) return;
  assigning.value = r.client.id; error.value = null; assigned.value = '';
  try {
    await api('/clients/' + encodeURIComponent(r.client.id) + '/preparer', {method: 'PUT', body: {preparer_id: id}});
    const who = (d.value?.assignable_preparers || []).find(m => m.id === id);
    assigned.value = `${who?.name || 'The preparer'} can now work on ${r.client.name}.`;
    pick[r.client.id] = '';
    await load();
  } catch (e) { error.value = e; } finally { assigning.value = ''; }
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
    navigate('/records/workspace/clients/' + encodeURIComponent(r.client.id) + '?record=1');
  } catch (e) { errs.value = errorList(e); } finally { busy.value = ''; }
}
const toggleService = (s, on) => { const x = new Set(f.services); on ? x.add(s) : x.delete(s); f.services = [...x]; };
function toggleSort(key) {
  if (sortKey.value === key) sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc';
  else { sortKey.value = key; sortDir.value = key === 'client' || key === 'owner' ? 'asc' : 'desc'; }
}
function toggleAll(on) {
  const next = {};
  if (on) for (const r of rows.value) next[r.client.id] = true;
  selected.value = next;
}
const selectedCount = computed(() => rows.value.filter(r => selected.value[r.client.id]).length);
function lineFor(item) {
  const row = enriched.value.find(r => r.client.id === item.client_id);
  const contacts = contactsOf(row);
  const contact = contacts.find(c => c.email) || contacts[0] || null;
  const channel = contact?.email ? 'email' : (contact?.phone ? 'whatsapp' : 'email');
  return {item, contact, contacts, channel, draft: contact ? chaserDraft(item, contact, channel) : null};
}
function openChase(items) {
  chaseNote.value = '';
  preview.value = {items: (items || []).map(lineFor)};
}
function setChannel(line, channel) {
  line.channel = channel;
  line.draft = line.contact ? chaserDraft(line.item, line.contact, channel) : null;
}
async function sendPreview() {
  if (!preview.value) return;
  busy.value = 'chase'; error.value = null; chaseNote.value = '';
  let queued = 0, skipped = 0;
  try {
    for (const line of preview.value.items) {
      if (!line.contact || !line.draft) { skipped++; continue; }
      if (line.channel === 'email' && !line.contact.email) { skipped++; continue; }
      if (line.channel === 'whatsapp' && !line.contact.phone) { skipped++; continue; }
      await api('/clients/chasers', {method: 'POST', body: {
        client_id: line.item.client_id, location_id: line.item.location_id || '', kind: line.item.kind, period: line.item.period,
        channel: line.channel, to_email: line.channel === 'email' ? line.contact.email : '', to_phone: line.channel === 'whatsapp' ? line.contact.phone : '',
        subject: line.draft.subject, body: line.draft.body,
      }});
      queued++;
    }
    chaseNote.value = queued
      ? `Queued ${queued} chaser${queued === 1 ? '' : 's'}. ${deliveryNote.value}.${skipped ? ` ${skipped} skipped: add a client contact first.` : ''}`
      : 'Nothing was queued. Add a client contact on the engagement first.';
    preview.value = null;
    await load();
  } catch (e) { error.value = e; } finally { busy.value = ''; }
}
async function snooze(item) {
  busy.value = 'snooze-' + (item.client_id + item.kind); error.value = null;
  try {
    await api('/clients/chasers/snooze', {method: 'POST', body: {
      client_id: item.client_id, location_id: item.location_id || '', kind: item.kind, period: item.period, until: snoozeDate(7),
    }});
    chaseNote.value = `Snoozed until ${dateLabel(snoozeDate(7))}. Nothing was sent.`;
    await load();
  } catch (e) { error.value = e; } finally { busy.value = ''; }
}
function exportCsv() {
  const text = portfolioCsv(rows.value);
  const blob = new Blob([text], {type: 'text/csv;charset=utf-8'});
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = `client-portfolio-${month.value || 'clients'}.csv`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}
function clearFilters() { stageFilter.value = ''; overdueFilter.value = ''; verticalFilter.value = ''; consultantFilter.value = ''; q.value = ''; }
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Portfolio</p><h1>Consultant client portfolio</h1><p>Every client you are authorised for, for <strong>{{ periodLabel(month) || 'the wage month' }}</strong>. Work always happens inside one client: their data, runs and outputs never mix. To open a client's own company account, that company grants this consultant access. You then open it from Support access.</p></div>
      <button v-if="can('client.manage')" type="button" class="r-btn r-primary" :disabled="adding" data-test="add-client" @click="adding = true">New client engagement</button>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="wctx.switching" class="r-alert r-info" role="status" data-test="portfolio-switching">{{ wctx.switching }}</p>
    <p v-if="d?.preparer_rule" class="r-small r-muted" data-test="preparer-rule">{{ d.preparer_rule }}</p>
    <p v-if="assigned" class="r-alert r-ok" role="status" data-test="assigned">{{ assigned }}</p>
    <p v-if="chaseNote" class="r-alert r-ok" role="status" data-test="chase-note">{{ chaseNote }}</p>
    <div v-if="active" class="o-banner" role="status" data-test="active-client"><span><Icon name="briefcase" :size="16" /> Working on <strong>{{ active.client.name }}</strong><template v-if="month"> · {{ periodLabel(month) }}</template>. Lists, runs and returns show only this client.</span><RLink :to="P.overview" class="r-btn r-sm">Open workspace</RLink></div>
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
        <section class="r-card r-sum-card"><h2 class="r-card-title">Missing facts</h2><Icon name="alert" class="r-sum-ico" /><div class="r-stat"><strong>{{ num(d.totals.missing_facts || 0) }}</strong><span>in each client's latest bundle</span></div></section>
        <section class="r-card r-sum-card"><h2 class="r-card-title">Handoffs to you</h2><Icon name="shuffle" class="r-sum-ico" /><div class="r-stat"><strong>{{ num(d.inbox.length) }}</strong><span>open, waiting for you</span></div></section>
      </div>
      <section v-if="d.inbox.length" class="r-card r-flush r-section-b" aria-labelledby="cl-in">
        <div class="r-card-head"><h2 id="cl-in">Handed to you</h2></div>
        <ul class="r-actions-list" data-test="inbox"><li v-for="h in d.inbox" :key="h.id"><span><strong>{{ label(h.subject) }}</strong> from {{ h.from_name }}<span class="o-sub">{{ (d.items.find(r => r.client.id === h.entity_id) || {}).client?.name }} · {{ dateLabel(h.created_at) }}<template v-if="h.note"> · “{{ h.note }}”</template></span></span>
          <RLink :to="'/records/workspace/clients/' + encodeURIComponent(h.entity_id)" class="r-btn r-sm">Open</RLink></li></ul>
      </section>
      <div class="r-stage-counts" data-test="stage-counts" role="group" aria-label="Clients by stage">
        <button type="button" class="o-chip" :class="{on: !stageFilter}" @click="stageFilter = ''">All {{ d.items.length }}</button>
        <button v-for="s in counts" :key="s.id" type="button" class="o-chip" :class="{on: stageFilter === s.id}" :data-stage="s.id" @click="stageFilter = stageFilter === s.id ? '' : s.id">{{ s.label }} {{ s.count }}</button>
      </div>
      <div class="r-row r-section-b" style="justify-content:space-between;gap:12px;flex-wrap:wrap">
        <label class="r-field" style="min-width:220px"><span class="r-sr">Search clients</span><input v-model="q" type="search" placeholder="Search clients" data-test="portfolio-search" /></label>
        <label class="r-field"><span class="r-sr">Overdue</span><select v-model="overdueFilter" aria-label="Overdue" data-test="portfolio-overdue"><option value="">Overdue: any</option><option value="yes">Overdue only</option><option value="no">Not overdue</option></select></label>
        <label class="r-field"><span class="r-sr">Vertical</span><select v-model="verticalFilter" aria-label="Vertical" data-test="portfolio-vertical"><option value="">Vertical: any</option><option v-for="v in verticals" :key="v" :value="v">{{ v }}</option></select></label>
        <label class="r-field"><span class="r-sr">Consultant</span><select v-model="consultantFilter" aria-label="Consultant" data-test="portfolio-consultant"><option value="">Consultant: any</option><option v-for="c in consultants" :key="c" :value="c">{{ c }}</option></select></label>
        <label class="r-field"><span class="r-sr">Sort</span><select :value="sortKey + ':' + sortDir" aria-label="Sort" data-test="portfolio-sort" @change="sortKey = $event.target.value.split(':')[0]; sortDir = $event.target.value.split(':')[1]"><option value="overdue:desc">Most overdue</option><option value="client:asc">Client name</option><option value="stage:asc">Stage</option><option value="activity:desc">Last activity</option><option value="owner:asc">Owner</option></select></label>
        <div class="r-row" style="gap:8px">
          <button type="button" class="r-btn r-sm" data-test="portfolio-export" @click="exportCsv">Export CSV</button>
          <button type="button" class="r-btn r-sm" data-test="portfolio-chase" :disabled="!shownItems.length" @click="openChase(shownItems)">{{ selectedCount ? `Queue chasers (${selectedCount})` : 'Queue chasers' }}</button>
          <div class="o-chips" role="radiogroup" aria-label="View"><label class="o-chip" :class="{on: view === 'cards'}"><input type="radio" value="cards" v-model="view" name="cv" /> Cards</label><label class="o-chip" :class="{on: view === 'table'}"><input type="radio" value="table" v-model="view" name="cv" /> Table</label></div>
        </div>
      </div>
      <div v-if="!d.items.length" class="r-card r-empty" data-test="portfolio-empty"><strong>No clients yet.</strong> <template v-if="can('client.manage')">Create a client engagement to start. <button type="button" class="r-btn r-primary r-sm" @click="adding = true">New client engagement</button></template><template v-else>Ask your administrator to assign you to a client engagement. <RLink to="/records/workspace/access">People and access</RLink></template></div>
      <p v-else-if="!rows.length" class="r-card r-empty">No client matches this search or filter. <button type="button" class="r-link-btn" @click="clearFilters">Show every client</button></p>
      <div v-else-if="view === 'cards'" class="o-card-grid" data-test="client-cards">
        <section v-for="r in rows" :key="r.client.id" class="r-card o-card" :class="{active: r.active}" :data-client="r.client.id" :aria-current="r.active ? 'true' : null">
          <div class="r-row" style="justify-content:space-between;align-items:flex-start;gap:8px"><h2>{{ r.client.name }}</h2><span class="r-row" style="gap:6px;flex-wrap:wrap"><span v-if="r.active" class="r-badge r-accent o-current" data-test="current-client">Current client</span><span class="r-badge r-accent" data-test="journey-stage">{{ r.journey.label }}</span><span class="r-badge" :class="r.client.status === 'inactive' ? 'r-warn' : 'r-ok'">{{ r.client.status === 'inactive' ? 'Client inactive' : 'Client active' }}</span><span class="r-badge" :class="STATUS[r.status]?.[1]">{{ STATUS[r.status]?.[0] || r.status }}</span></span></div>
          <p class="r-small" data-test="client-month"><strong>{{ periodLabel(r.month) || 'No month' }}</strong><template v-if="r.latestMonth && r.latestMonth !== r.month"> · latest file {{ periodLabel(r.latestMonth) }}</template><template v-if="r.overdueDays"> · <span class="r-badge r-err">{{ r.overdueDays }} days overdue</span></template></p>
          <p class="r-small" data-test="journey-why">{{ r.journey.why }}</p>
          <p v-if="r.journey.chasers[0]" class="r-small" data-test="journey-chaser">{{ r.journey.chasers[0].text }}</p>
          <p class="r-xs r-muted r-m0"><span class="r-mono">{{ r.client.code || '—' }}</span> · {{ r.stats.locations }} location{{ r.stats.locations === 1 ? '' : 's' }} · {{ verticalOf(r) }} · {{ r.stats.employees ? num(r.stats.employees) + ' employees' : 'no data yet' }}</p>
          <div class="o-row"><span>Next action</span><span><strong>{{ r.journey.action }}</strong></span></div>
          <div class="o-row"><span>Owner</span><span>{{ ownerOf(r) }}</span></div>
          <div class="o-row"><span>Next due return</span><span v-if="r.stats.next_due"><strong>{{ r.stats.next_due.obligation }}</strong> · {{ dateLabel(r.stats.next_due.due_date) }} <span v-if="r.stats.next_due.status === 'overdue'" class="r-badge r-err">Overdue</span></span><span v-else class="r-muted">{{ d.returns_available ? 'Nothing open' : '—' }}</span></div>
          <div class="o-row"><span>Open missing facts</span><span>{{ r.stats.missing_facts == null ? 'No bundle yet' : num(r.stats.missing_facts) }}</span></div>
          <div class="o-row"><span>Last bundle</span><span v-if="r.stats.last_bundle"><RLink :to="P.bundle(r.stats.last_bundle.id)" class="r-mono">{{ r.stats.last_bundle.id.slice(0, 12) }}…</RLink> <span class="r-badge" :class="BUNDLE_STATUS[r.stats.last_bundle.status]?.cls">{{ BUNDLE_STATUS[r.stats.last_bundle.status]?.label }}</span></span><span v-else class="r-muted">None</span></div>
          <div class="o-row"><span>Preparer / reviewer</span><span>{{ r.engagement?.preparer?.name || 'Unassigned' }} / {{ r.engagement?.reviewer?.name || 'Unassigned' }}</span></div>
          <div v-if="can('client.manage') && d.assignable_preparers?.length" class="o-row" :data-test="'assign-' + r.client.code"><span>Assign preparer</span><span class="r-row" style="gap:6px">
            <select v-model="pick[r.client.id]" :aria-label="'Preparer for ' + r.client.name"><option value="">Choose…</option><option v-for="m in d.assignable_preparers" :key="m.id" :value="m.id">{{ m.name }} ({{ m.role_label }})</option></select>
            <button type="button" class="r-btn r-sm" :disabled="!pick[r.client.id] || Boolean(assigning)" @click="assignPreparer(r)">{{ assigning === r.client.id ? 'Assigning…' : 'Assign' }}</button></span></div>
          <div v-if="r.open_handoffs" class="o-row"><span>Open handoffs</span><span>{{ r.open_handoffs }}</span></div>
          <p v-if="confirm === r.client.id" class="r-alert r-warn r-m0" role="alert">Unsaved changes ({{ Object.values(unsaved).map(u => u.label).join(', ') }}) will be discarded.</p>
          <div class="o-foot">
            <button v-if="!r.active" type="button" class="r-btn r-primary r-sm" :disabled="Boolean(busy)" :data-test="'next-' + r.client.code" @click="work(r, r.journey.href)">{{ busy === r.client.id ? 'Opening ' + r.client.name + '…' : r.journey.action }}</button>
            <RLink v-else :to="r.journey.href" class="r-btn r-primary r-sm" data-test="journey-next">{{ r.journey.action }}</RLink>
            <button v-if="!r.active" type="button" class="r-btn r-sm" :disabled="Boolean(busy)" :data-test="'work-' + r.client.code" @click="work(r)">{{ busy === r.client.id ? 'Setting…' : confirm === r.client.id ? 'Discard and switch' : (r.status === 'inactive' ? 'Set active' : 'Work on this client') }}</button>
            <RLink v-else :to="P.overview" class="r-btn r-sm">Resume work</RLink>
            <RLink :to="'/records/workspace/clients/' + encodeURIComponent(r.client.id) + (r.status === 'no_engagement' ? '?record=1' : '')" class="r-btn r-sm">{{ r.status === 'no_engagement' ? 'Record engagement' : 'Engagement' }}</RLink>
          </div>
        </section>
      </div>
      <section v-else class="r-card r-flush" data-test="client-table"><div class="r-table-wrap" tabindex="0" role="region" aria-label="Clients table"><table class="r-table">
        <thead><tr>
          <th scope="col"><input type="checkbox" aria-label="Select every client in this list" :checked="rows.length > 0 && selectedCount === rows.length" @change="toggleAll($event.target.checked)" /></th>
          <th scope="col"><button type="button" class="r-link-btn" @click="toggleSort('client')">Client</button></th>
          <th scope="col"><button type="button" class="r-link-btn" @click="toggleSort('locations')">Locations</button></th>
          <th scope="col"><button type="button" class="r-link-btn" @click="toggleSort('month')">Month</button></th>
          <th scope="col"><button type="button" class="r-link-btn" @click="toggleSort('stage')">Stage</button></th>
          <th scope="col"><button type="button" class="r-link-btn" @click="toggleSort('action')">Next action</button></th>
          <th scope="col"><button type="button" class="r-link-btn" @click="toggleSort('overdue')">Overdue days</button></th>
          <th scope="col"><button type="button" class="r-link-btn" @click="toggleSort('owner')">Owner</button></th>
          <th scope="col"><button type="button" class="r-link-btn" @click="toggleSort('activity')">Last activity</button></th>
          <th scope="col"><span class="r-sr">Actions</span></th>
        </tr></thead>
        <tbody><tr v-for="r in rows" :key="r.client.id" :class="{'is-current-client': r.active}" :aria-current="r.active ? 'true' : null">
          <td><input type="checkbox" :aria-label="'Select ' + r.client.name" :checked="Boolean(selected[r.client.id])" @change="selected = {...selected, [r.client.id]: $event.target.checked}" /></td>
          <td><strong>{{ r.client.name }}</strong><span v-if="r.active" class="r-badge r-accent o-current" data-test="current-client">Current client</span><span class="o-sub r-mono">{{ r.client.code }}</span></td>
          <td>{{ r.stats.locations }}</td>
          <td class="r-small" data-test="client-month">{{ periodLabel(r.month) }}<span v-if="r.latestMonth && r.latestMonth !== r.month" class="o-sub">Latest file {{ periodLabel(r.latestMonth) }}</span></td>
          <td><span class="r-badge r-accent">{{ r.journey.label }}</span></td>
          <td class="r-small">{{ r.journey.action }}</td>
          <td>{{ r.overdueDays || '—' }}</td>
          <td class="r-small">{{ ownerOf(r) }}</td>
          <td class="r-small">{{ r.lastActivity ? dateLabel(r.lastActivity) : '—' }}</td>
          <td class="o-actions"><RLink v-if="r.active" :to="r.journey.href" class="r-btn r-sm r-primary">{{ r.journey.action }}</RLink><button v-else type="button" class="r-btn r-sm r-primary" :disabled="Boolean(busy)" @click="work(r, r.journey.href)">{{ busy === r.client.id ? 'Opening…' : r.journey.action }}</button><button v-if="!r.active" type="button" class="r-btn r-sm" :disabled="Boolean(busy)" @click="work(r)">Work on</button><RLink :to="'/records/workspace/clients/' + encodeURIComponent(r.client.id) + (r.status === 'no_engagement' ? '?record=1' : '')" class="r-btn r-sm">{{ r.status === 'no_engagement' ? 'Record engagement' : 'Engagement' }}</RLink></td>
        </tr></tbody>
      </table></div></section>
      <p v-if="d.next" class="r-section-sm"><button type="button" class="r-btn" :disabled="busy === 'more'" @click="more">{{ busy === 'more' ? 'Loading…' : 'Load more clients' }}</button></p>

      <section class="r-card r-section" data-test="chaser-queue" aria-labelledby="chase-h">
        <div class="r-row" style="justify-content:space-between;align-items:flex-start;gap:12px">
          <div>
            <h2 id="chase-h">Chasers for {{ periodLabel(month) || 'this month' }}</h2>
            <p class="r-small r-muted">Overdue work by client and location: a missing upload, a pending approval, or unresolved anomalies. Preview, then queue. <strong data-test="delivery-state">{{ deliveryNote }}</strong></p>
          </div>
        </div>
        <div v-if="!openItems.length" class="r-empty" data-test="chaser-empty">
          <strong>Nothing overdue for {{ periodLabel(month) || 'this month' }}.</strong>
          <p>When a payroll file is late, an approval is waiting, or checks are still open, it is listed here with a way to queue a note to the client contact.</p>
          <button v-if="can('client.manage') && !d.items.length" type="button" class="r-btn r-primary r-sm" @click="adding = true">New client engagement</button>
        </div>
        <ul v-else class="r-actions-list">
          <li v-for="(item, i) in openItems" :key="item.client_id + item.location_id + item.kind + i">
            <span><strong>{{ item.client_name }}</strong> · {{ item.location_name || 'All locations' }} · {{ kindLabel(item.kind) }}<span class="o-sub">{{ fullPeriod(item.period) }} · {{ item.days ? item.days + ' days overdue' : 'Due this month' }} · {{ item.summary }}</span></span>
            <span class="r-row" style="gap:6px">
              <button type="button" class="r-btn r-sm" data-test="chaser-preview" @click="openChase([item])">Preview</button>
              <button type="button" class="r-btn r-sm" data-test="chaser-snooze" :disabled="Boolean(busy)" @click="snooze(item)">Snooze</button>
            </span>
          </li>
        </ul>
        <h3 class="r-small r-section-sm">What was queued</h3>
        <p v-if="!(desk?.history || []).length" class="r-small r-muted" data-test="chaser-history">Nothing has been queued yet.</p>
        <ul v-else class="r-actions-list" data-test="chaser-history">
          <li v-for="h in desk.history" :key="h.id"><span>{{ dateLabel(h.created_at) }} · {{ h.client_name }} · to {{ h.to_name }}<template v-if="h.channel === 'whatsapp'"> · WhatsApp {{ h.to_phone }}</template><template v-else> · {{ h.to_email }}</template> · by {{ h.created_by_name || 'you' }}<span class="o-sub">{{ h.subject }}</span></span><span class="r-badge r-warn">{{ h.delivery || deliveryNote }}</span></li>
        </ul>
        <p v-if="(desk?.snoozed || []).length" class="r-xs r-muted">Snoozed: <span v-for="s in desk.snoozed" :key="s.id">{{ s.client_name }} until {{ dateLabel(s.snooze_until) }}. </span></p>
      </section>

      <section v-if="preview" class="r-card r-section" role="dialog" aria-labelledby="chase-prev" data-test="chaser-dialog">
        <h2 id="chase-prev">Preview chaser</h2>
        <p class="r-alert r-warn" data-test="delivery-state">{{ deliveryNote }}. The note is not delivered.</p>
        <article v-for="(line, i) in preview.items" :key="i" class="r-section-sm">
          <p><strong>{{ line.item.client_name }}</strong> · {{ line.item.location_name }} · {{ kindLabel(line.item.kind) }}</p>
          <p v-if="!line.contact" class="r-alert r-warn">No client contact on this engagement. A chaser cannot go to staff. <RLink :to="'/records/workspace/clients/' + encodeURIComponent(line.item.client_id) + '?edit=1'">Add a client contact</RLink></p>
          <template v-else>
            <label class="r-field"><span>Send as</span>
              <select :value="line.channel" :aria-label="'Channel for ' + line.item.client_name" @change="setChannel(line, $event.target.value)">
                <option value="email" :disabled="!line.contact.email">Email {{ line.contact.email || '(no email)' }}</option>
                <option value="whatsapp" :disabled="!line.contact.phone">WhatsApp {{ line.contact.phone || '(no phone)' }}</option>
              </select>
            </label>
            <p class="r-small">To {{ line.contact.name }}<template v-if="line.contact.role">, {{ line.contact.role }}</template></p>
            <label class="r-field"><span>Subject</span><input v-model="line.draft.subject" maxlength="200" /></label>
            <label class="r-field"><span>Message</span><textarea v-model="line.draft.body" rows="6" maxlength="2000"></textarea></label>
          </template>
        </article>
        <div class="r-form-actions">
          <button type="button" class="r-btn r-primary" data-test="chaser-send" :disabled="busy === 'chase' || !preview.items.some(l => l.contact)" @click="sendPreview">{{ busy === 'chase' ? 'Queuing…' : 'Queue chaser' }}</button>
          <button type="button" class="r-btn r-ghost" @click="preview = null">Close</button>
        </div>
      </section>
      <p class="r-xs r-muted r-section">{{ d.note }}</p>
    </template>
  </div>
</template>

<style>
.r-stage-counts{display:flex;flex-wrap:wrap;gap:8px;margin:0 0 14px}
.r-stage-counts .o-chip{font:inherit}
.is-current-client{outline:2px solid var(--r-accent, #1d4e89); outline-offset:-2px}
</style>

<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Karma ops control centre and queues (owner sitemap OPS-CC-01, OPS-ONB-01,
// OPS-SCOPE-01, OPS-MAP-01, OPS-DATA-01, OPS-VAL-01, OPS-RISK-01, OPS-RET-01,
// OPS-BILL-01, OPS-CLIENT-01, OPS-QA-01). Live data of clients that granted
// Karma support access; actions go to POST /ops/items (recorded in the audit log).
import {computed, onMounted, reactive, ref, watch} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import RLink from '../components/RLink.vue';
import {api} from '../api.js';
import {route} from '../router.js';
import {SVC, OPS_QUEUES, when, day} from '../managed.js';

const view = computed(() => route.name === 'ops-client' ? 'client' : route.name === 'ops-queue' ? (route.params.queue === 'qa' ? 'qa' : 'queue') : 'center');
const data = ref(null);
const loading = ref(true);
const error = ref(null);
const notice = ref('');
const open = ref('');
const form = reactive({action: 'note', text: '', assignee: '', tag: 'client_confirmation_needed'});
const note = ref('');
const qaClient = ref('');

async function load() {
  loading.value = true; error.value = null; data.value = null; open.value = '';
  try {
    if (view.value === 'center') data.value = await api('/ops/summary');
    else if (view.value === 'queue') data.value = await api('/ops/queues/' + encodeURIComponent(route.params.queue));
    else if (view.value === 'client') data.value = await api('/ops/clients/' + encodeURIComponent(route.params.clientId));
    else {
      const [s, q] = await Promise.all([api('/ops/summary'), api('/ops/qa')]);
      data.value = {clients: s.clients.filter(c => c.access), runs: q.items};
    }
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
onMounted(load);
watch(() => route.full, load);

async function act(it) {
  error.value = null; notice.value = '';
  try {
    const r = await api('/ops/items', {method: 'POST', body: {queue: it.queue, client_org_id: it.client_org_id, key: it.key, action: form.action, text: form.text, assignee_id: form.assignee, tag: form.tag}});
    notice.value = {note: 'Internal note added.', assign: 'Owner set.', tag: 'Tagged.', chase: 'Chase sent: the client sees it in their managed service requests.', escalate: 'Escalated to the Karma service manager and sent to the client.'}[form.action] + (r.case_id ? ' Case opened.' : '');
    form.text = ''; await load();
  } catch (e) { error.value = e; }
}
async function addClientNote() {
  try { data.value = await api(`/ops/clients/${encodeURIComponent(route.params.clientId)}/notes`, {method: 'POST', body: {text: note.value}}); note.value = ''; notice.value = 'Note added.'; }
  catch (e) { error.value = e; }
}
async function runQA() {
  error.value = null; notice.value = '';
  try { const r = await api('/ops/qa', {method: 'POST', body: {client_org_id: qaClient.value}}); notice.value = `Re-ran ${r.checks_run} checks on “${r.dataset_name}”: ${r.findings} findings, ${r.blocking} blocking.`; await load(); }
  catch (e) { error.value = e; }
}
const sevCls = {high: 'r-err', medium: 'r-warn', low: 'r-info'};
const queueDef = computed(() => data.value?.queue || OPS_QUEUES.find(q => q.id === route.params.queue));
</script>

<template>
  <div class="r-ops">
    <p class="r-small"><RLink :to="SVC.queue">← Service queue</RLink> · <RLink :to="SVC.ops">Control centre</RLink> · <RLink :to="SVC.opsQueue('qa')">QA rerun</RLink></p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <button v-if="error && !data && !loading" type="button" class="r-btn" @click="load">Try again</button>

    <template v-if="view === 'center' && data">
      <div class="r-page-head"><div><p class="r-eyebrow">OPS-CC-01</p><h1>Ops control centre</h1><p>Where engaged clients are stuck, from their live data. {{ data.note }}</p></div></div>
      <div class="r-ops-grid">
        <RLink v-for="q in data.queues" :key="q.id" :to="SVC.opsQueue(q.id)" class="r-card r-ops-tile" :data-queue="q.id">
          <span class="r-xs r-muted">{{ q.screen }}</span><strong class="r-ops-n">{{ q.count }}</strong><span>{{ q.label }}</span>
          <span v-if="q.high" class="r-badge r-err">{{ q.high }} high</span><span class="r-xs r-muted">{{ q.source }}</span></RLink>
      </div>
      <section class="r-card r-flush r-section" aria-label="Engaged clients">
        <div class="r-card-head"><h2>Clients (OPS-CLIENT-01)</h2><span class="r-xs r-muted">{{ data.clients_with_access }} with active access</span></div>
        <p v-if="!data.clients.length" class="r-empty">No client has granted Karma access or asked for help yet.</p>
        <ul v-else class="r-actions-list r-card-body"><li v-for="c in data.clients" :key="c.id"><RLink :to="SVC.opsClient(c.id)">{{ c.name }}</RLink>
          <span class="r-badge" :class="c.access ? 'r-ok' : 'r-warn'">{{ c.access ? (c.grant.scope === 'prepare' ? 'Prepare' : 'Read') + ' access until ' + day(c.grant.expires_at) : 'No access' }}</span></li></ul>
      </section>
    </template>

    <template v-if="view === 'queue' && data">
      <div class="r-page-head"><div><p class="r-eyebrow">{{ queueDef?.screen }}</p><h1>{{ queueDef?.label }}</h1><p>Source: {{ data.queue.source }}.</p></div></div>
      <p v-if="data.no_access.length" class="r-small r-muted">Not shown, no active grant: {{ data.no_access.join(', ') }}.</p>
      <div v-if="!data.items.length" class="r-card r-empty"><strong>Nothing in this queue</strong>{{ data.empty }}</div>
      <section v-else class="r-card r-flush" aria-label="Queue items">
        <ul class="r-ops-items">
          <li v-for="it in data.items" :key="it.client_org_id + it.key">
            <div class="r-spread"><div><span class="r-badge" :class="sevCls[it.severity]">{{ it.severity }}</span> <strong>{{ it.title }}</strong><br>
              <span class="r-small">{{ it.client_org_name }} · {{ it.detail }}</span><br>
              <span class="r-xs r-muted">since {{ day(it.since) }}<template v-if="it.state?.owner_name"> · owner {{ it.state.owner_name }}</template><template v-if="it.state?.tags?.length"> · {{ it.state.tags.join(', ') }}</template><template v-if="it.state?.case_id"> · <RLink :to="SVC.case(it.state.case_id)">case</RLink></template></span></div>
              <button v-if="data.can_act" type="button" class="r-btn r-sm" :aria-expanded="open === it.client_org_id + it.key" @click="open = open === it.client_org_id + it.key ? '' : it.client_org_id + it.key">Act</button></div>
            <form v-if="open === it.client_org_id + it.key" class="r-soft r-form-grid r-section-sm" :aria-label="'Act on ' + it.title" @submit.prevent="act(it)">
              <label class="r-field"><span>Action</span><select v-model="form.action"><option value="note">Internal note</option><option value="assign">Assign owner</option><option value="tag">Tag</option><option value="chase">Chase the client</option><option value="escalate">Escalate to manager</option></select></label>
              <label v-if="form.action === 'assign'" class="r-field"><span>Owner</span><select v-model="form.assignee"><option value="">Choose…</option><option v-for="s in data.staff" :key="s.id" :value="s.id">{{ s.name }}</option></select></label>
              <label v-else-if="form.action === 'tag'" class="r-field"><span>Tag</span><select v-model="form.tag"><option value="client_confirmation_needed">Client confirmation needed</option><option value="advisory_needed">Advisory needed</option><option value="watch">Watch</option></select></label>
              <label v-else class="r-field"><span>{{ form.action === 'note' ? 'Note (Karma only)' : 'Message to the client' }}</span><input v-model="form.text" maxlength="1000" /></label>
              <div class="r-form-actions"><button type="submit" class="r-btn r-primary">Save</button></div>
            </form>
            <ul v-if="it.state?.notes?.length" class="r-xs r-muted"><li v-for="(n, i) in it.state.notes" :key="i">{{ when(n.at) }} · {{ n.by_name }}: {{ n.text }}</li></ul>
          </li>
        </ul>
      </section>
    </template>

    <template v-if="view === 'client' && data">
      <div class="r-page-head"><div><p class="r-eyebrow">OPS-CLIENT-01</p><h1>{{ data.client.name }}</h1><p>Client timeline and notes: requests, Karma work under grants and internal notes.</p></div>
        <span class="r-badge" :class="data.client.access ? 'r-ok' : 'r-warn'">{{ data.client.access ? 'Access granted' : 'No active grant' }}</span></div>
      <div class="r-wb-grid">
        <section class="r-card r-flush" aria-label="Timeline"><div class="r-card-head"><h2>Timeline</h2></div>
          <ol class="r-case-tl"><li v-for="(e, i) in data.timeline" :key="i"><span class="r-xs r-muted">{{ when(e.at) }} · {{ e.who }} · {{ e.kind }}</span><p class="r-small r-m0">{{ e.text }}</p></li>
            <li v-if="!data.timeline.length" class="r-small r-muted">Nothing yet.</li></ol></section>
        <aside class="r-stack">
          <section class="r-card"><h2>Cases</h2><ul class="r-small"><li v-for="c in data.cases" :key="c.id"><RLink :to="SVC.case(c.id)">{{ c.reference }}</RLink> {{ c.title }} — {{ c.status_label }}</li></ul><p v-if="!data.cases.length" class="r-small r-muted">No case.</p></section>
          <section class="r-card"><h2>Internal note</h2><form class="r-stack" @submit.prevent="addClientNote"><label class="r-field"><span>Note (Karma only)</span><textarea v-model="note" rows="3" maxlength="1000"></textarea></label><button type="submit" class="r-btn" :disabled="note.trim().length < 2">Add note</button></form></section>
        </aside>
      </div>
    </template>

    <template v-if="view === 'qa' && data">
      <div class="r-page-head"><div><p class="r-eyebrow">OPS-QA-01</p><h1>QA and reproduction</h1><p>Re-run the validations on a client’s latest dataset at the client’s plan tier. Needs the client’s prepare-scope grant.</p></div></div>
      <form class="r-card r-row" aria-label="Re-run validations" @submit.prevent="runQA">
        <label class="r-field"><span>Client</span><select v-model="qaClient"><option value="">Choose…</option><option v-for="c in data.clients" :key="c.id" :value="c.id">{{ c.name }} ({{ c.grant?.scope }})</option></select></label>
        <button type="submit" class="r-btn r-primary" :disabled="!qaClient">Re-run validations</button>
      </form>
      <section class="r-card r-flush r-section" aria-label="QA runs"><div class="r-card-head"><h2>Runs</h2></div>
        <p v-if="!data.runs.length" class="r-empty">No QA run yet.</p>
        <div v-else class="r-table-wrap"><table class="r-table"><thead><tr><th>When</th><th>Dataset</th><th>Tier</th><th class="r-num">Checks run</th><th class="r-num">Passed</th><th class="r-num">Findings</th><th class="r-num">Blocking</th><th>By</th></tr></thead>
          <tbody><tr v-for="r in data.runs" :key="r.id"><td class="r-small">{{ when(r.at) }}</td><td class="r-small">{{ r.dataset_name }}</td><td class="r-small">{{ r.tier }}</td><td class="r-num">{{ r.checks_run }}</td><td class="r-num">{{ r.checks_passed }}</td><td class="r-num">{{ r.findings }}</td><td class="r-num">{{ r.blocking }}</td><td class="r-small">{{ r.by_name }}</td></tr></tbody></table></div>
      </section>
    </template>
  </div>
</template>

<style>
.r-ops-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(200px,1fr));gap:12px}
.r-ops-tile{display:flex;flex-direction:column;gap:4px;text-decoration:none;color:inherit}
.r-ops-tile:hover{border-color:var(--r-orange)}
.r-ops-n{font-family:var(--r-font-heading);font-size:30px;color:var(--r-head)}
.r-ops-items{list-style:none;margin:0;padding:0}
.r-ops-items>li{padding:14px 18px;border-top:1px solid var(--r-rule)}
</style>

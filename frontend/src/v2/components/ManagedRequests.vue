<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Client side of the managed service (phase 2 C), shown inside Help:
// ask Karma for help (POST /service/requests), follow each request, reply,
// see the delivered outputs and every action Karma took in this workspace
// ("Karma operator X on behalf of client Y"), and grant or revoke Karma's
// time-bound support access (workstream E's /support/grants).
import {computed, onMounted, reactive, ref} from 'vue';
import ApiAlert from './ApiAlert.vue';
import RLink from './RLink.vue';
import {api} from '../api.js';
import {can} from '../nav.js';
import {store, refreshLocations} from '../store.js';
import {CASE_STATUS, SERVICE_TYPES, ATTACH_KINDS, typeLabel, statusLabel, when, day} from '../managed.js';

const list = ref(null);
const error = ref(null);
const notice = ref('');
const busy = ref('');
const showNew = ref(false);
const f = reactive({type: 'prepare_returns', title: '', notes: '', location_id: '', period: ''});
const fe = ref({});
const openId = ref('');
const detail = ref(null);
const reply = ref('');
const grants = ref(null);
const g = reactive({scope: 'prepare', hours: 48, reason: '', grantee: ''});

async function load() {
  error.value = null;
  try { list.value = await api('/service/requests'); } catch (e) { error.value = e; }
  if (can('support.grant')) {
    try { grants.value = await api('/support/grants'); if (!g.grantee) g.grantee = grants.value.grantees?.find(x => x.kind === 'karma')?.id || ''; } catch { grants.value = null; }
  }
}
onMounted(() => { load(); if (!store.locations) refreshLocations().catch(() => {}); });

async function create() {
  busy.value = 'new'; fe.value = {}; error.value = null;
  try {
    const subject = {};
    if (f.location_id) subject.location_id = f.location_id;
    if (f.period) subject.period = f.period;
    const r = await api('/service/requests', {method: 'POST', body: {type: f.type, title: f.title, notes: f.notes, subject}});
    notice.value = `Request ${r.reference} sent to Karma. It is in their queue now.`;
    Object.assign(f, {title: '', notes: '', location_id: '', period: ''}); showNew.value = false;
    await load(); await toggle(r.id);
  } catch (e) { fe.value = e.body?.fields || {}; error.value = e; }
  finally { busy.value = ''; }
}
async function toggle(id) {
  if (openId.value === id) { openId.value = ''; detail.value = null; return; }
  openId.value = id; detail.value = null;
  try { detail.value = await api('/service/requests/' + encodeURIComponent(id)); } catch (e) { error.value = e; }
}
async function sendReply() {
  busy.value = 'reply';
  try { detail.value = await api(`/service/requests/${encodeURIComponent(openId.value)}/reply`, {method: 'POST', body: {text: reply.value}}); reply.value = ''; notice.value = 'Reply sent.'; await load(); }
  catch (e) { error.value = e; } finally { busy.value = ''; }
}
async function grant() {
  busy.value = 'grant'; error.value = null;
  try { await api('/support/grants', {method: 'POST', body: {grantee_org_id: g.grantee, scope: g.scope, hours: Number(g.hours), reason: g.reason}}); notice.value = `Karma has ${g.scope === 'prepare' ? 'prepare' : 'read-only'} access for ${g.hours} hours. You can revoke it at any time.`; g.reason = ''; await load(); if (openId.value) { const id = openId.value; openId.value = ''; await toggle(id); } }
  catch (e) { error.value = e; } finally { busy.value = ''; }
}
async function revoke(id) {
  busy.value = 'revoke';
  try { await api(`/support/grants/${encodeURIComponent(id)}/revoke`, {method: 'POST', body: {}}); notice.value = 'Access revoked. Karma is out of your workspace from its next request.'; await load(); }
  catch (e) { error.value = e; } finally { busy.value = ''; }
}
const activeGrants = computed(() => (grants.value?.items || []).filter(x => x.status === 'active' && x.grantee_kind === 'karma'));
</script>

<template>
  <section id="managed-service" class="r-card r-section r-mreq" aria-labelledby="h-mreq">
    <div class="r-card-head r-mreq-head"><h2 id="h-mreq">Managed service requests</h2>
      <button v-if="can('service.request') && list?.provider_available" type="button" class="r-btn r-primary r-sm" @click="showNew = !showNew">Request help from Karma</button></div>
    <p class="r-small r-muted">Ask the Karma team to prepare registers, returns or notices, or for advice. {{ list?.note }}</p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="list && !list.provider_available" class="r-small"><span class="r-badge r-warn">Unavailable</span> No Karma managed-service team is set up on this server.</p>

    <form v-if="showNew" class="r-soft r-stack r-section-sm" aria-label="Request help from Karma" novalidate @submit.prevent="create">
      <div class="r-form-grid">
        <label class="r-field"><span>What do you need?</span><select v-model="f.type"><option v-for="t in SERVICE_TYPES" :key="t.id" :value="t.id">{{ t.label }}</option></select></label>
        <label class="r-field"><span>Title <small>optional</small></span><input v-model="f.title" maxlength="140" /><span v-if="fe.title" class="r-field-error">{{ fe.title }}</span></label>
        <label class="r-field"><span>Location <small>optional</small></span><select v-model="f.location_id"><option value="">Any / not specific</option><option v-for="l in store.locations || []" :key="l.id" :value="l.id">{{ l.name }}</option></select><span v-if="fe['subject.location_id']" class="r-field-error">{{ fe['subject.location_id'] }}</span></label>
        <label class="r-field"><span>Period <small>optional</small></span><input v-model="f.period" type="month" /></label>
      </div>
      <label class="r-field"><span>Details for Karma</span><textarea v-model="f.notes" rows="3" maxlength="4000" :aria-invalid="fe.notes ? 'true' : null"></textarea><span v-if="fe.notes" class="r-field-error">{{ fe.notes }}</span></label>
      <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="busy === 'new'">{{ busy === 'new' ? 'Sending…' : 'Send request' }}</button><button type="button" class="r-btn r-ghost" @click="showNew = false">Cancel</button></div>
    </form>

    <div v-if="grants" class="r-soft r-section-sm r-mreq-grant">
      <h3 class="r-m0">Karma support access</h3>
      <p class="r-small">Karma can open your workspace only while you grant access, only until it expires, and every action is listed below with the person’s name.</p>
      <ul v-if="activeGrants.length" class="r-small"><li v-for="x in activeGrants" :key="x.id"><span class="r-badge r-ok">Active</span> {{ x.grantee_org_name }} · {{ x.scope === 'prepare' ? 'prepare' : 'read-only' }} until {{ when(x.expires_at) }} <button type="button" class="r-btn r-sm r-danger" :disabled="busy === 'revoke'" @click="revoke(x.id)">Revoke</button></li></ul>
      <form v-else class="r-form-grid" aria-label="Grant Karma access" @submit.prevent="grant">
        <label class="r-field"><span>Access</span><select v-model="g.scope"><option value="read">Read only</option><option value="prepare">Prepare (validation, bundles, return files)</option></select></label>
        <label class="r-field"><span>For how long (hours)</span><input v-model="g.hours" type="number" min="1" max="720" /></label>
        <label class="r-field"><span>Why</span><input v-model="g.reason" maxlength="200" placeholder="e.g. Karma prepares the CLRA return" /></label>
        <div class="r-form-actions"><button type="submit" class="r-btn" :disabled="!g.grantee || g.reason.trim().length < 5 || busy === 'grant'">Grant Karma access</button></div>
      </form>
    </div>

    <div v-if="list" class="r-section-sm">
      <p v-if="!list.items.length" class="r-small r-muted">No requests yet.</p>
      <ul v-else class="r-mreq-list">
        <li v-for="r in list.items" :key="r.id">
          <button type="button" class="r-mreq-row" :aria-expanded="openId === r.id" @click="toggle(r.id)">
            <span><strong>{{ r.reference }}</strong> {{ r.title }}<br><span class="r-xs r-muted">{{ typeLabel(r.type) }} · {{ day(r.created_at) }}<template v-if="r.assignee_name"> · with {{ r.assignee_name }}</template></span></span>
            <span class="r-badge" :class="CASE_STATUS[r.status]?.cls" data-test="request-status">{{ statusLabel(r.status) }}</span></button>
          <div v-if="openId === r.id && detail" class="r-mreq-detail">
            <p class="r-small r-case-notes">{{ detail.notes }}</p>
            <h4>Updates</h4>
            <ol class="r-small r-mreq-tl"><li v-for="e in [...detail.timeline].reverse()" :key="e.id">{{ when(e.at) }} · {{ e.actor_name }}{{ e.side === 'karma' ? ' (Karma)' : '' }}: {{ e.text }}</li></ol>
            <template v-if="detail.attachments_list?.length"><h4>Delivered</h4>
              <ul class="r-small"><li v-for="x in detail.attachments_list" :key="x.id">{{ ATTACH_KINDS[x.kind] || x.kind }}: <RLink v-if="x.link" :to="x.link">{{ x.label }}</RLink><span v-else>{{ x.label }}</span></li></ul></template>
            <h4>What Karma did in your workspace</h4>
            <ul v-if="detail.support_activity?.length" class="r-small" data-test="support-activity"><li v-for="(x, i) in detail.support_activity" :key="i">{{ when(x.at) }} — {{ x.summary }}</li></ul>
            <p v-else class="r-small r-muted">Nothing yet{{ detail.grant ? '' : ': Karma has no access to your workspace' }}.</p>
            <form v-if="detail.status !== 'closed' && can('service.request')" class="r-row r-section-sm" aria-label="Reply to Karma" @submit.prevent="sendReply">
              <input v-model="reply" maxlength="4000" aria-label="Reply to Karma" placeholder="Reply or add information" class="r-mreq-reply" />
              <button type="submit" class="r-btn r-sm" :disabled="reply.trim().length < 2 || busy === 'reply'">Send</button></form>
          </div>
        </li>
      </ul>
      <p class="r-xs r-muted">{{ list.target_note }}</p>
    </div>
  </section>
</template>

<style>
.r-mreq-head{padding:0;border:0}
.r-mreq-list{list-style:none;margin:0;padding:0}
.r-mreq-list>li{border-top:1px solid var(--r-rule)}
.r-mreq-row{display:flex;justify-content:space-between;align-items:center;gap:12px;width:100%;background:none;border:0;padding:12px 2px;text-align:left;color:inherit}
.r-mreq-detail{padding:4px 2px 16px}
.r-mreq-detail h4{margin:12px 0 4px}
.r-mreq-tl{padding-left:1.2em}
.r-mreq-reply{flex:1 1 240px}
.r-mreq-grant h3{font-size:16px}
</style>

<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CON02 Client engagement and handoffs: scope, services, interval, client
// contacts, responsible preparer and reviewer (maker-checker), and the
// handoff log with in-app handoff to another member. Assigning someone as
// preparer or reviewer needs client.manage; a plain handoff goes only to a
// member who can already open the client. No email is sent to anyone.
import {ref, reactive, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api, session} from '../api.js';
import {route, navigate} from '../router.js';
import {P} from '../nav.js';
import {wctx, saveContext, loadContext, useUnsaved} from '../workContext.js';
import {dateLabel} from '../constants.js';
import {errorList, label} from './ui.js';

const d = ref(null), loading = ref(true), error = ref(null), errs = ref([]), herrs = ref([]), notice = ref(''), busy = ref(''), editing = ref(false), noClient = ref(false);
const eng = reactive({scope: '', services: [], start_date: '', end_date: '', client_contacts: [], preparer_id: '', reviewer_id: '', note: ''});
const hf = reactive({to_user_id: '', subjects: ['source_data'], note: '', assign_as: ''});
let initial = '';
useUnsaved('engagement', 'Engagement form', () => editing.value && JSON.stringify(eng) !== initial, () => { editing.value = false; });
useUnsaved('handoff', 'Handoff note', () => Boolean(hf.note.trim()), () => { hf.note = ''; });

async function load() {
  loading.value = !d.value; error.value = null;
  let id = route.params.clientId;
  if (!id || id === 'select') {
    await loadContext();
    id = wctx.context.entity_id;
    if (!id) { noClient.value = true; loading.value = false; return; }
  }
  try { d.value = await api(`/clients/${encodeURIComponent(id)}`); fillEng(); }
  catch (e) { error.value = e; } finally { loading.value = false; }
}
function fillEng() {
  const e = d.value?.engagement;
  Object.assign(eng, {scope: e?.scope || '', services: [...(e?.services || [])], start_date: e?.start_date || '', end_date: e?.end_date || '',
    client_contacts: (e?.client_contacts || []).map(c => ({...c})), preparer_id: e?.preparer_id || '', reviewer_id: e?.reviewer_id || '', note: ''});
  initial = JSON.stringify(eng);
}
const c = computed(() => d.value?.client || {});
const e = computed(() => d.value?.engagement);
onMounted(async () => {
  await load();
  const q = route.query || {};
  if (d.value?.can_manage && (q.record === '1' || q.edit === '1') && (!e.value || q.edit === '1')) editing.value = true;
});
const STATUS = {active: ['Active engagement', 'r-ok'], upcoming: ['Starts soon', 'r-info'], expired: ['Engagement expired', 'r-err'], no_engagement: ['No engagement recorded', 'r-warn']};
const preparers = computed(() => (d.value?.members || []).filter(m => ['consultant_admin', 'consultant_preparer'].includes(m.role)));
const reviewers = computed(() => (d.value?.members || []).filter(m => ['consultant_admin', 'reviewer', 'client_approver'].includes(m.role)));
const target = computed(() => (d.value?.handoff_targets || []).find(t => t.id === hf.to_user_id));
const toggleSvc = (s, on) => { const x = new Set(eng.services); on ? x.add(s) : x.delete(s); eng.services = [...x]; };

async function uploadScope(ev) {
  const file = ev.target.files && ev.target.files[0];
  ev.target.value = '';
  if (!file) return;
  errs.value = [];
  busy.value = 'file';
  try {
    const form = new FormData();
    form.append('file', file);
    await api(`/clients/${encodeURIComponent(c.value.id)}/scope-file`, {method: 'POST', form});
    notice.value = 'Scope page saved. The fee pages are not read.';
    await load();
  } catch (err) { errs.value = errorList(err); } finally { busy.value = ''; }
}
async function removeScope() {
  busy.value = 'file';
  try {
    await api(`/clients/${encodeURIComponent(c.value.id)}/scope-file`, {method: 'DELETE'});
    notice.value = 'Scope page removed.';
    await load();
  } catch (err) { error.value = err; } finally { busy.value = ''; }
}
async function saveEng() {
  errs.value = [];
  if (!eng.start_date) { errs.value = ['Start date is required.']; return; }
  if (eng.preparer_id && eng.preparer_id === eng.reviewer_id) { errs.value = ['The reviewer must be a different person from the preparer (maker-checker).']; return; }
  busy.value = 'eng';
  try {
    await api(`/clients/${encodeURIComponent(c.value.id)}/engagement`, {method: 'PUT', body: {...eng, client_contacts: eng.client_contacts.filter(x => x.name || x.email), version: e.value?.version || 0}});
    editing.value = false; notice.value = 'Engagement saved. The change is in the client history.'; await load();
  } catch (err) { errs.value = errorList(err); } finally { busy.value = ''; }
}
async function handoff() {
  herrs.value = [];
  if (!hf.to_user_id) { herrs.value = ['Choose who receives the handoff.']; return; }
  if (!hf.subjects.length) { herrs.value = ['Tick at least one thing to hand off.']; return; }
  if (target.value && !target.value.has_access && !hf.assign_as) { herrs.value = [`${target.value.name} cannot open this client yet. ${d.value.can_manage ? 'Hand off as preparer or reviewer to give access.' : 'Ask an administrator to assign them.'}`]; return; }
  busy.value = 'handoff';
  try {
    const h = await api(`/clients/${encodeURIComponent(c.value.id)}/handoffs`, {method: 'POST', body: {...hf}});
    notice.value = `Handed ${label(h.subject).toLowerCase()} to ${h.to_name}. They see it in their portfolio; no email is sent.`;
    Object.assign(hf, {to_user_id: '', subjects: ['source_data'], note: '', assign_as: ''}); await load();
  } catch (err) { herrs.value = errorList(err); } finally { busy.value = ''; }
}
async function ack(h) {
  busy.value = h.id;
  try { await api(`/clients/${encodeURIComponent(c.value.id)}/handoffs/${encodeURIComponent(h.id)}/acknowledge`, {method: 'POST'}); notice.value = 'Handoff acknowledged.'; await load(); }
  catch (err) { error.value = err; } finally { busy.value = ''; }
}
async function workOn() {
  busy.value = 'work';
  try { await saveContext({entity_id: c.value.id, location_ids: [], period: wctx.context.period}); navigate(P.overview); }
  catch (err) { error.value = err; } finally { busy.value = ''; }
}
</script>

<template>
  <div>
    <div v-if="noClient" class="r-card r-empty" data-test="choose-client"><strong>Choose a client</strong> to see its engagement and handoffs.<RLink to="/records/workspace/clients" class="r-btn r-primary">Client portfolio</RLink></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading engagement…</p>
    <template v-else-if="d">
      <div class="r-page-head">
        <div><p class="r-eyebrow">Portfolio · <RLink to="/records/workspace/clients">Clients</RLink></p><h1>{{ c.name }}</h1>
          <div class="o-meta"><span class="r-mono">{{ c.code }}</span><span class="r-badge" :class="STATUS[d.status]?.[1]">{{ STATUS[d.status]?.[0] }}</span><span v-if="d.active" class="r-badge r-accent">Active client</span>
            <span>{{ d.locations.length }} location{{ d.locations.length === 1 ? '' : 's' }}</span></div></div>
        <div class="r-row"><button v-if="!d.active" type="button" class="r-btn r-primary" :disabled="busy === 'work'" @click="workOn">Work on this client</button><RLink v-else :to="P.overview" class="r-btn r-primary">Open client workspace</RLink></div>
      </div>
      <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
      <div v-if="e?.unassigned?.length" class="r-alert r-warn" role="note"><span class="r-alert-icon" aria-hidden="true">!</span><div><strong>Unassigned {{ e.unassigned.join(' and ') }}.</strong> Work can be prepared, but nobody is named to {{ e.unassigned.includes('reviewer') ? 'review it' : 'prepare it' }}.</div></div>
      <div v-if="d.status === 'expired'" class="r-alert r-err" role="note"><span class="r-alert-icon" aria-hidden="true">!</span><div><strong>Engagement expired {{ dateLabel(e.end_date) }}.</strong> Renew it before preparing new periods.</div></div>

      <div class="o-two">
        <section class="r-card" aria-labelledby="ce-h">
          <div class="r-row" style="justify-content:space-between"><h2 id="ce-h">Engagement</h2><button v-if="d.can_manage && !editing" type="button" class="r-btn r-sm" @click="editing = true" data-test="edit-engagement">{{ e ? 'Edit' : 'Record engagement' }}</button></div>
          <template v-if="!editing">
            <div v-if="!e" class="r-empty" data-test="no-engagement">
              <strong>No engagement recorded.</strong>
              <p>Record the scope, the start date and a client contact. Chasers go to that contact. Until you record it, this client has no owner and no one to write to.</p>
              <button v-if="d.can_manage" type="button" class="r-btn r-primary" data-test="record-engagement" @click="editing = true">Record engagement</button>
              <p v-else class="r-small">Ask a consultant administrator to record the engagement. This role cannot create one. <RLink to="/records/workspace/access">People and access</RLink></p>
            </div>
            <dl v-else class="o-kv">
              <div><dt>Scope of work</dt><dd style="white-space:pre-wrap">{{ e.scope || '—' }}</dd></div>
              <div><dt>Services</dt><dd>{{ e.services.map(label).join(', ') || '—' }}</dd></div>
              <div><dt>Start</dt><dd>{{ dateLabel(e.start_date) }}</dd></div>
              <div><dt>End</dt><dd>{{ e.end_date ? dateLabel(e.end_date) : 'Open-ended' }}</dd></div>
              <div><dt>Responsible preparer</dt><dd data-test="eng-preparer">{{ e.preparer?.name || 'Unassigned' }}</dd></div>
              <div><dt>Reviewer</dt><dd data-test="eng-reviewer">{{ e.reviewer?.name || 'Unassigned' }}</dd></div>
              <div style="grid-column:1/-1"><dt>Client contacts</dt><dd><template v-if="e.client_contacts.length"><div v-for="x in e.client_contacts" :key="x.name">{{ x.name }}<span class="r-xs r-muted"><template v-if="x.role"> · {{ x.role }}</template><template v-if="x.email"> · {{ x.email }}</template><template v-if="x.phone"> · {{ x.phone }}</template></span></div></template><span v-else>—</span></dd></div>
            </dl>
          </template>
          <form v-else novalidate aria-label="Edit engagement" @submit.prevent="saveEng">
            <div v-if="errs.length" class="r-alert r-err" role="alert"><ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div>
            <label class="r-field"><span>Scope of work</span><textarea id="ce-scope" v-model="eng.scope" rows="6" maxlength="1500"></textarea><small>{{ eng.scope.length }} / 1500. Line breaks are kept. This is shown as text, not as a formatted page.</small></label>
            <fieldset class="r-section-sm"><legend class="r-label">Services</legend><div class="o-chips"><label v-for="s in d.services" :key="s" class="o-chip" :class="{on: eng.services.includes(s)}"><input type="checkbox" :checked="eng.services.includes(s)" @change="toggleSvc(s, $event.target.checked)" /> {{ label(s) }}</label></div></fieldset>
            <div class="r-form-grid r-section-sm">
              <label class="r-field"><span>Start *</span><input id="ce-start" v-model="eng.start_date" type="date" /></label>
              <label class="r-field"><span>End</span><input id="ce-end" v-model="eng.end_date" type="date" /></label>
              <label class="r-field"><span>Responsible preparer</span><select id="ce-prep" v-model="eng.preparer_id"><option value="">Unassigned</option><option v-for="m in preparers" :key="m.id" :value="m.id">{{ m.name }} ({{ m.role_label }})</option></select></label>
              <label class="r-field"><span>Reviewer</span><select id="ce-rev" v-model="eng.reviewer_id"><option value="">Unassigned</option><option v-for="m in reviewers" :key="m.id" :value="m.id">{{ m.name }} ({{ m.role_label }})</option></select></label>
            </div>
            <fieldset class="r-section-sm"><legend class="r-label">Client contacts</legend>
              <div v-for="(x, i) in eng.client_contacts" :key="i" class="r-form-grid r-section-sm">
                <label class="r-field"><span>Name</span><input v-model="x.name" /></label><label class="r-field"><span>Role</span><input v-model="x.role" /></label>
                <label class="r-field"><span>Email</span><input v-model="x.email" type="email" /></label><label class="r-field"><span>Phone</span><input v-model="x.phone" /></label>
                <button type="button" class="r-btn r-sm r-ghost" style="align-self:end" @click="eng.client_contacts.splice(i, 1)">Remove contact</button>
              </div>
              <button v-if="eng.client_contacts.length < 10" type="button" class="r-btn r-sm r-section-sm" @click="eng.client_contacts.push({name: '', role: '', email: '', phone: ''})">Add contact</button>
              <p class="r-xs r-muted">Chasers are queued to these contacts. Email and WhatsApp are not connected, so a chaser stays queued and is not delivered.</p>
            </fieldset>
            <label class="r-field r-section-sm"><span>Reason for the change</span><input v-model="eng.note" maxlength="300" /></label>
            <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="busy === 'eng'" data-test="save-engagement">{{ busy === 'eng' ? 'Saving…' : 'Save engagement' }}</button><button type="button" class="r-btn r-ghost" @click="editing = false; fillEng()">Cancel</button></div>
          </form>
          <div v-if="e" class="r-section-sm">
            <h3 class="r-small">Agreement page</h3>
            <p class="r-xs r-muted">Upload only the section that states the scope. Mask the fees and commercials first. A PDF or a picture, up to 8 MB. The file is kept as you uploaded it. It is not read for figures.</p>
            <p v-if="e.scope_file_name"><a :href="'/api/v2/clients/' + encodeURIComponent(c.id) + '/scope-file'" target="_blank" rel="noopener">{{ e.scope_file_name }}</a></p>
            <img v-if="e.scope_file_type && e.scope_file_type.startsWith('image/')" :src="'/api/v2/clients/' + encodeURIComponent(c.id) + '/scope-file'" alt="Scope section of the agreement" style="max-width:100%;border:1px solid var(--r-rule);border-radius:8px" />
            <div v-if="d.can_manage" class="r-row r-section-sm">
              <label class="r-btn r-sm">{{ busy === 'file' ? 'Saving…' : 'Upload scope page' }}<input type="file" accept="application/pdf,image/png,image/jpeg,image/webp" hidden :disabled="busy === 'file'" @change="uploadScope" /></label>
              <button v-if="e.scope_file_name" type="button" class="r-btn r-sm r-ghost" :disabled="busy === 'file'" @click="removeScope">Remove page</button>
            </div>
          </div>
        </section>

        <section class="r-card" aria-labelledby="ce-ho">
          <h2 id="ce-ho">Handoffs</h2>
          <form v-if="d.can_handoff" class="r-stack" novalidate aria-label="Hand off work" @submit.prevent="handoff">
            <div v-if="herrs.length" class="r-alert r-err" role="alert"><ul class="o-errlist"><li v-for="m in herrs" :key="m">{{ m }}</li></ul></div>
            <div class="r-form-grid">
              <label class="r-field"><span>Hand to</span><select id="ho-to" v-model="hf.to_user_id"><option value="">Choose a member…</option><option v-for="t in d.handoff_targets" :key="t.id" :value="t.id">{{ t.name }} — {{ t.role_label }}{{ t.has_access ? '' : ' (no access yet)' }}</option></select></label>
              <fieldset class="r-field"><legend>What <span class="r-muted">tick one or many</span></legend><div class="r-row" style="flex-wrap:wrap;gap:10px"><label v-for="s in d.subjects" :key="s"><input type="checkbox" :value="s" v-model="hf.subjects" /> {{ label(s) }}</label></div></fieldset>
            </div>
            <label v-if="d.can_manage" class="r-field"><span>Also make them responsible as</span><select id="ho-assign" v-model="hf.assign_as"><option value="">No change to the engagement</option><option value="preparer">Preparer</option><option value="reviewer">Reviewer</option></select></label>
            <label class="r-field"><span>Note</span><textarea id="ho-note" v-model="hf.note" rows="2" maxlength="600" placeholder="What is done, what is left"></textarea></label>
            <div><button type="submit" class="r-btn r-primary" :disabled="busy === 'handoff'" data-test="handoff">{{ busy === 'handoff' ? 'Handing off…' : 'Hand off' }}</button></div>
          </form>
          <ol class="o-timeline r-section" data-test="handoff-log">
            <li v-for="h in d.handoffs" :key="h.id">
              <strong>{{ h.from_name }}</strong> → <strong>{{ h.to_name }}</strong> · {{ (h.subjects && h.subjects.length ? h.subjects : String(h.subject||"").split(",")).map(label).join(", ") }} <span v-if="h.assign_as" class="r-badge r-info">as {{ h.assign_as }}</span>
              <div class="o-when">{{ dateLabel(h.created_at) }} · <span class="r-badge" :class="h.status === 'open' ? 'r-warn' : 'r-ok'">{{ h.status === 'open' ? 'Open' : 'Acknowledged ' + dateLabel(h.acknowledged_at) }}</span></div>
              <p v-if="h.note" class="r-small r-m0">“{{ h.note }}”</p>
              <button v-if="h.status === 'open' && h.to_user_id === session.user?.id" type="button" class="r-btn r-sm" :disabled="busy === h.id" data-test="ack" @click="ack(h)">Acknowledge</button>
            </li>
            <li v-if="!d.handoffs.length" class="r-muted">No handoffs yet.</li>
          </ol>
        </section>
      </div>
      <section class="r-card r-flush r-section" aria-labelledby="ce-loc">
        <div class="r-card-head"><h2 id="ce-loc">Approved sites</h2><span class="r-xs r-muted">Locations of this client</span></div>
        <ul class="r-actions-list"><li v-for="l in d.locations" :key="l.id"><span>{{ l.name }}<span class="o-sub">{{ l.city }}, {{ l.state }}</span></span></li><li v-if="!d.locations.length"><span class="r-muted">No locations yet.</span></li></ul>
      </section>
    </template>
  </div>
</template>

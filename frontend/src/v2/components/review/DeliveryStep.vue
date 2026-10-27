<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// RUN15 Secure delivery and receipts: share the approved version of a bundle
// with a member or an external recipient by a time-limited link (no email is
// sent: the link is shown once to copy), revoke links, and read the delivery
// log with every download receipt (who, when, IP hash, artefact hash).
// Delivery is never a filing.
import {ref, computed, onMounted, watch} from 'vue';
import ApiAlert from '../ApiAlert.vue';
import RLink from '../RLink.vue';
import './review.css';
import {can, P} from '../../nav.js';
import {dateLabel} from '../../constants.js';
import {REVIEW_STATE, LINK_STATE, SUBJECT_LABEL, reviewSubject, listLinks, createLink, revokeLink, listReceipts, reviewers, short, absoluteUrl} from '../../review.js';

const props = defineProps({bundleId: {type: String, default: ''}});
const sub = ref(null);
const links = ref([]);
const receipts = ref([]);
const members = ref([]);
const scope = ref(props.bundleId ? 'bundle' : 'all');
const form = ref({kind: 'external', user_id: '', name: '', email: '', hours: 72, note: ''});
const created = ref(null);
const copied = ref(false);
const busy = ref(false);
const error = ref(null);
const loading = ref(true);

async function load() {
  loading.value = true; error.value = null;
  try {
    const f = scope.value === 'bundle' && props.bundleId ? {subject_type: 'bundle', subject_id: props.bundleId} : {};
    const [l, r] = await Promise.all([listLinks(f), listReceipts(f)]);
    links.value = l.links || []; receipts.value = r.receipts || [];
    if (props.bundleId) sub.value = await reviewSubject('bundle', props.bundleId);
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
onMounted(async () => { load(); try { members.value = await reviewers(); } catch { members.value = []; } });
watch([scope, () => props.bundleId], load);

const approved = computed(() => ['approved', 'released'].includes(sub.value?.review_state));
const state = computed(() => REVIEW_STATE[sub.value?.review_state] || REVIEW_STATE.preview);
const linkTitle = id => links.value.find(l => l.id === id)?.recipient?.name || '';

async function share() {
  busy.value = true; error.value = null; created.value = null; copied.value = false;
  try {
    const recipient = form.value.kind === 'member' ? {kind: 'member', user_id: form.value.user_id} : {kind: 'external', name: form.value.name.trim(), email: form.value.email.trim()};
    created.value = await createLink({subject_type: 'bundle', subject_id: props.bundleId, recipient, expires_in_hours: Number(form.value.hours), note: form.value.note.trim()});
    form.value.name = ''; form.value.email = ''; form.value.note = '';
    await load();
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
async function copy() {
  try { await navigator.clipboard.writeText(absoluteUrl(created.value.url)); copied.value = true; } catch { copied.value = false; }
}
async function revoke(l) {
  if (!window.confirm(`Revoke the link for ${l.recipient.name}? It stops working at once.`)) return;
  error.value = null;
  try { await revokeLink(l.id); await load(); } catch (e) { error.value = e; }
}
</script>

<template>
  <div class="r-stack" data-test="delivery-step" data-tour="delivery">
    <ApiAlert :error="error" @dismiss="error = null" />
    <section v-if="bundleId" class="r-card r-raised" aria-labelledby="dl-share-h">
      <div class="r-spread"><h2 id="dl-share-h" class="r-m0">Share the approved version</h2><span v-if="sub" class="r-badge" :class="state.cls">{{ state.label }}</span></div>
      <p class="r-small r-muted">A link gives one recipient the exact approved ZIP (version <span class="r-mono">{{ short(sub?.version_hash) }}</span>) until it expires or you revoke it. No email is sent: copy the link and send it yourself. Delivery is not a filing.</p>
      <p v-if="sub && !approved" class="r-alert r-warn r-small" role="status"><span class="r-alert-icon" aria-hidden="true">!</span><span>Only an approved version can be shared. <RLink :to="P.run('approval', bundleId)">Request review in Approval</RLink>.</span></p>
      <form v-else-if="sub && can('delivery.send')" class="r-stack" @submit.prevent="share">
        <fieldset class="r-field"><legend class="r-label">Recipient</legend>
          <div class="r-checks"><label class="r-check"><input type="radio" value="external" v-model="form.kind" /> External recipient (link only)</label><label class="r-check"><input type="radio" value="member" v-model="form.kind" /> A member of this organisation (must sign in)</label></div>
        </fieldset>
        <div v-if="form.kind === 'external'" class="rv-form-row">
          <label class="r-field"><span class="r-label">Name</span><input v-model="form.name" required maxlength="120" autocomplete="off" /></label>
          <label class="r-field"><span class="r-label">Email (label only; nothing is sent)</span><input v-model="form.email" type="email" maxlength="200" autocomplete="off" /></label>
        </div>
        <label v-else class="r-field"><span class="r-label">Member</span>
          <select v-model="form.user_id" required><option value="" disabled>Choose</option><option v-for="m in members" :key="m.id" :value="m.id">{{ m.name }} — {{ m.role_label }}</option></select></label>
        <div class="rv-form-row">
          <label class="r-field"><span class="r-label">Expires after</span><select v-model="form.hours"><option :value="1">1 hour</option><option :value="24">1 day</option><option :value="72">3 days</option><option :value="168">7 days</option><option :value="720">30 days</option></select></label>
          <label class="r-field"><span class="r-label">Message shown with the file</span><input v-model="form.note" maxlength="1000" /></label>
        </div>
        <div class="r-row"><button type="submit" class="r-btn r-primary" :disabled="busy">{{ busy ? 'Creating…' : 'Create share link' }}</button></div>
      </form>
      <p v-else-if="sub" class="r-small r-muted">Your role can read deliveries but not share.</p>
      <div v-if="created" class="r-section" data-test="created-link">
        <p class="r-small"><strong>Link for {{ created.recipient.name }}</strong>, valid until {{ dateLabel(created.expires_at) }}. It is shown only once.</p>
        <div class="rv-link-box"><input readonly :value="absoluteUrl(created.url)" aria-label="Share link" data-test="share-url" @focus="$event.target.select()" /><button type="button" class="r-btn r-sm" @click="copy">{{ copied ? 'Copied' : 'Copy link' }}</button></div>
        <p class="r-xs r-muted">{{ created.no_email_sent }}</p>
      </div>
    </section>

    <section class="r-card r-flush" aria-labelledby="dl-log-h">
      <div class="r-card-head"><h2 id="dl-log-h">Delivery log</h2>
        <span v-if="bundleId" class="r-row"><label class="r-check r-xs"><input type="radio" value="bundle" v-model="scope" /> This bundle</label><label class="r-check r-xs"><input type="radio" value="all" v-model="scope" /> All deliveries</label></span></div>
      <p v-if="loading" class="r-card-body r-muted r-small">Loading…</p>
      <p v-else-if="!links.length" class="r-card-body r-small r-muted">No links yet.</p>
      <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Share links">
        <table class="r-table" data-test="link-table">
          <thead><tr><th scope="col">Recipient</th><th scope="col">Artefact</th><th scope="col">Shared</th><th scope="col">Expires</th><th scope="col">Status</th><th scope="col" class="r-num">Downloads</th><th scope="col"></th></tr></thead>
          <tbody><tr v-for="l in links" :key="l.id">
            <td>{{ l.recipient.name }}<br><span class="r-xs r-muted">{{ l.recipient.kind === 'member' ? 'member' : 'external' }}{{ l.recipient.email ? ' · ' + l.recipient.email : '' }}</span></td>
            <td>{{ SUBJECT_LABEL[l.subject_type] }} <span class="r-mono r-xs">{{ l.subject_id }}</span><br><span class="r-xs r-muted r-mono">{{ short(l.version_hash) }}</span></td>
            <td>{{ dateLabel(l.created_at) }}<br><span class="r-xs r-muted">{{ l.created_by_name }}</span></td>
            <td>{{ dateLabel(l.expires_at) }}</td>
            <td><span class="r-badge" :class="LINK_STATE[l.status]?.cls">{{ LINK_STATE[l.status]?.label }}</span></td>
            <td class="r-num">{{ l.downloads }}</td>
            <td><button v-if="l.status === 'active' && can('delivery.revoke')" type="button" class="r-btn r-sm" @click="revoke(l)">Revoke</button></td>
          </tr></tbody>
        </table>
      </div>
    </section>

    <section class="r-card r-flush" aria-labelledby="dl-rc-h">
      <div class="r-card-head"><h2 id="dl-rc-h">Download receipts</h2><span class="r-badge">{{ receipts.length }}</span></div>
      <p v-if="!receipts.length" class="r-card-body r-small r-muted">No downloads recorded yet. Every download by link, and every member download of a bundle ZIP, is recorded here.</p>
      <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Receipts">
        <table class="r-table" data-test="receipt-table">
          <thead><tr><th scope="col">When</th><th scope="col">Who</th><th scope="col">Channel</th><th scope="col">Artefact SHA-256</th><th scope="col">IP hash</th></tr></thead>
          <tbody><tr v-for="x in receipts" :key="x.id">
            <td>{{ dateLabel(x.at) }}</td><td>{{ x.who_label }}</td>
            <td>{{ x.channel === 'link' ? 'Share link' : 'Member download' }}<span v-if="x.link_id" class="r-xs r-muted"> ({{ linkTitle(x.link_id) }})</span><br><span class="r-xs" :class="x.approved ? '' : 'r-muted'">{{ x.approved ? 'approved version' : 'not approved' }}</span></td>
            <td class="r-mono r-xs" :title="x.artefact_sha256">{{ short(x.artefact_sha256) }}</td><td class="r-mono r-xs">{{ x.ip_hash.slice(0, 10) }}…</td>
          </tr></tbody>
        </table>
      </div>
      <p class="r-xs r-muted r-card-body">IP addresses are stored only as a salted hash. A receipt shows a file was downloaded; it is not a filing or an acknowledgement by any authority.</p>
    </section>
  </div>
</template>

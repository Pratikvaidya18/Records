<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-NTF-01 Notifications centre (workstream E): GET /notifications,
// POST /notifications/read. In-app only — nothing is emailed or texted.
import {ref, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import {api, session} from '../../api.js';
import {when, useLoader} from '../../components/admin/adminUi.js';
const kind = ref('');
const unreadOnly = ref(false);
const list = useLoader(() => api('/notifications?' + new URLSearchParams({...(kind.value ? {kind: kind.value} : {}), ...(unreadOnly.value ? {unread: '1'} : {})})));
const err = ref(null);
onMounted(() => list.run());
const KIND = {system: 'System', ops: 'Operations', billing: 'Billing'};
async function mark(body) {
  err.value = null;
  try { await api('/notifications/read', {method: 'POST', body}); window.dispatchEvent(new Event('records:notifications')); await list.run(); }
  catch (e) { err.value = e; }
}
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">MySpace</p><h1>Notifications</h1><p>System, operations and billing alerts for {{ session.org?.name || 'your organisation' }}. {{ list.data.value?.channel || 'In-app only.' }}</p></div>
      <button type="button" class="r-btn" :disabled="!list.data.value?.unread?.all" @click="mark({all: true})">Mark all as read</button></div>
    <div class="r-row r-section-b">
      <label class="r-field r-inline"><span>Show</span><select v-model="kind" aria-label="Kind" @change="list.run()"><option value="">All</option><option value="system">System</option><option value="ops">Operations</option><option value="billing">Billing</option></select></label>
      <label class="r-check"><input v-model="unreadOnly" type="checkbox" @change="list.run()" /> Unread only</label>
    </div>
    <ApiAlert :error="err || list.error.value" @dismiss="err = null" />
    <p v-if="list.loading.value && !list.data.value" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <ul v-else class="r-adm-ntf" aria-label="Notifications">
      <li v-for="n in list.data.value?.items || []" :key="n.id" class="r-card" :class="{unread: !n.read}">
        <div class="r-spread"><span><span class="r-badge" :class="n.kind === 'billing' ? 'r-accent' : n.kind === 'ops' ? 'r-teal' : ''">{{ KIND[n.kind] }}</span> <strong>{{ n.title }}</strong></span><span class="r-xs r-muted r-nowrap">{{ when(n.created_at) }}</span></div>
        <p v-if="n.body" class="r-small r-m0">{{ n.body }}</p>
        <div class="r-row"><RLink v-if="n.link" :to="n.link" class="r-small">Open</RLink><button v-if="!n.read" type="button" class="r-link-btn r-xs" :aria-label="'Mark read: ' + n.title" @click="mark({ids: [n.id]})">Mark as read</button></div>
      </li>
      <li v-if="!(list.data.value?.items || []).length" class="r-empty">No notifications.</li>
    </ul>
  </div>
</template>
<style>
.r-adm-ntf{list-style:none;padding:0;margin:0;display:flex;flex-direction:column;gap:10px}
.r-adm-ntf .r-card{display:flex;flex-direction:column;gap:6px;padding:14px 16px}
.r-adm-ntf .unread{border-left:3px solid var(--r-orange,#D95616)}
.r-inline{flex-direction:row;align-items:center;gap:8px}
.r-section-b{margin-bottom:16px}
</style>

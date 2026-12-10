<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-TEN-01 Tenant switcher (group selection) and CL-TEN-02 Create group.
// Switching moves this session into the chosen group; every list then
// belongs to that group. No invitation email is sent anywhere.
import {ref, reactive, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api, asList, refreshMe} from '../api.js';
import {route, navigate} from '../router.js';
import {resetStore} from '../store.js';
import {loadContext, resetContext, discardUnsaved, hasUnsaved, unsaved} from '../workContext.js';
import {dateLabel} from '../constants.js';
import {errorList, CREATE_GROUP_DENIED, GROUP_NAME_HINT, GROUP_SWITCH_NOTE} from './ui.js';
import {P} from '../nav.js';

const creating = computed(() => route.name === 'CL-TEN-02');
const d = ref(null), loading = ref(true), error = ref(null), errs = ref([]), busy = ref(''), q = ref(''), confirm = ref('');
const f = reactive({name: '', billing_mode: 'tenant'});
const fe = reactive({name: ''});
async function load() { loading.value = true; error.value = null; try { d.value = await api('/tenants'); } catch (e) { error.value = e; } finally { loading.value = false; } }
onMounted(load);
const shown = computed(() => asList(d.value, 'items').filter(t => !q.value || t.name.toLowerCase().includes(q.value.toLowerCase())));
async function switchTo(t) {
  if (hasUnsaved.value && confirm.value !== t.org_id) { confirm.value = t.org_id; return; }
  busy.value = t.org_id; error.value = null;
  try {
    await api('/me/tenant', {method: 'PUT', body: {org_id: t.org_id}});
    discardUnsaved(); resetStore(); resetContext();
    await refreshMe(); await loadContext({force: true});
    navigate(P.overview);
  } catch (e) { error.value = e; } finally { busy.value = ''; confirm.value = ''; }
}
async function create() {
  fe.name = f.name.trim() ? '' : 'Group name is required.'; errs.value = [];
  if (fe.name) return;
  busy.value = 'create';
  try {
    const r = await api('/tenants', {method: 'POST', body: {name: f.name.trim(), billing_mode: f.billing_mode}});
    await api('/me/tenant', {method: 'PUT', body: {org_id: r.org.id}});
    discardUnsaved(); resetStore(); resetContext(); await refreshMe(); await loadContext({force: true});
    sessionStorage?.setItem?.('records-flash', r.message);
    navigate('/records/workspace/organizations/new');
  } catch (e) { errs.value = errorList(e); } finally { busy.value = ''; }
}
</script>
<template>
  <div>
    <template v-if="!creating">
      <div class="r-page-head">
        <div><p class="r-eyebrow">Organization</p><h1>Groups</h1><p>Choose the group you work in. A group holds one or more companies; each company keeps its own scope, runs and outputs.</p></div>
        <RLink v-if="d?.can_create" to="/records/workspace/groups/new" class="r-btn r-primary">Create new group</RLink>
        <button v-else-if="d" type="button" class="r-btn" disabled :title="CREATE_GROUP_DENIED" data-test="create-group-disabled">Create new group</button>
      </div>
      <ApiAlert :error="error" @dismiss="error = null" />
      <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading groups…</p>
      <template v-else-if="d">
        <label class="r-field r-section-b" style="max-width:360px"><span class="r-sr">Search groups</span><input v-model="q" type="search" placeholder="Search groups" /></label>
        <div v-if="!shown.length" class="r-card r-empty">No groups found. Create a group to manage one or more companies.</div>
        <div class="o-card-grid" data-test="groups">
          <section v-for="t in shown" :key="t.org_id" class="r-card o-card" :class="{active: t.current}">
            <h2>{{ t.name }}</h2>
            <div class="o-row"><span>Your role</span><strong>{{ t.role_label }}</strong></div>
            <div class="o-row"><span>Companies</span><span>{{ t.companies }}</span></div>
            <div class="o-row"><span>Billing</span><span>{{ t.billing_mode === 'company' ? 'Company-level' : 'Tenant-level' }}</span></div>
            <div class="o-row"><span>Last used</span><span>{{ t.last_used_at ? dateLabel(t.last_used_at) : 'Never' }}</span></div>
            <p v-if="confirm === t.org_id" class="r-alert r-warn r-m0" role="alert">Unsaved changes ({{ Object.values(unsaved).map(u => u.label).join(', ') }}) will be discarded.</p>
            <div class="o-foot">
              <span v-if="t.current" class="r-badge r-accent">Current group</span>
              <button v-else type="button" class="r-btn r-primary r-sm" :disabled="Boolean(busy)" @click="switchTo(t)">{{ busy === t.org_id ? 'Switching…' : confirm === t.org_id ? 'Discard and switch' : 'Switch to this group' }}</button>
            </div>
          </section>
        </div>
        <p class="r-xs r-muted r-section">{{ d.note }}</p>
      </template>
    </template>
    <template v-else>
      <div class="r-page-head"><div><p class="r-eyebrow">Organization · Groups</p><h1>Create group</h1><p>A new group (tenant) for one or more companies. You join it as group administrator.</p></div></div>
      <div v-if="errs.length" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><ul class="o-errlist"><li v-for="m in errs" :key="m">{{ m }}</li></ul></div>
      <form class="r-card" style="max-width:640px" novalidate aria-label="Create group" @submit.prevent="create">
        <label class="r-field"><span>Group name *</span><input id="tg-name" v-model="f.name" placeholder="ABC Group" :aria-invalid="fe.name ? 'true' : null" /><small class="r-hint" data-test="group-name-hint">{{ GROUP_NAME_HINT }}</small><span v-if="fe.name" class="r-field-error">{{ fe.name }}</span></label>
        <fieldset class="r-section-sm"><legend class="r-label">Billing mode *</legend>
          <label class="r-check"><input type="radio" value="tenant" v-model="f.billing_mode" name="tg-b" /> Tenant-level billing (recommended for groups)</label>
          <label class="r-check"><input type="radio" value="company" v-model="f.billing_mode" name="tg-b" /> Company-level billing</label>
          <small class="r-hint">Tenant billing means one wallet for all companies in the group.</small>
        </fieldset>
        <div class="r-form-grid r-section-sm">
          <label class="r-field"><span>Default timezone</span><input value="Asia/Kolkata" readonly /></label>
          <label class="r-field"><span>Default currency</span><input value="INR" readonly /></label>
        </div>
        <p class="r-xs r-muted r-section-sm" data-test="group-switch-note">{{ GROUP_SWITCH_NOTE }}</p>
        <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="busy === 'create'" data-test="create-group">{{ busy === 'create' ? 'Creating…' : 'Create group' }}</button><RLink to="/records/workspace/groups" class="r-btn r-ghost">Cancel</RLink></div>
      </form>
    </template>
  </div>
</template>

<script setup>
// ORG04 People and access (docs/project/CONTRACTS_ROLES.md): GET/POST/PATCH/
// DELETE /members and GET /roles. Until the server has them (404), the page
// shows the spec's Unavailable state. No email is sent: the administrator
// hands over the initial password.
import LocationPicker from '../components/LocationPicker.vue'; // phase 2 A: paged, searchable
import {ref, reactive, computed, onMounted} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import Unavailable from '../components/Unavailable.vue';
import {api, asList, session} from '../api.js';
import {store, refreshLocations, locationName} from '../store.js';
import {can} from '../nav.js';
import {dateLabel} from '../constants.js';
import BulkUploadCard from '../components/BulkUploadCard.vue'; // workstream U: bulk upload

const members = ref([]);
const roles = ref([]);
const rolesNote = ref('');
const loading = ref(true);
const missing = ref(false);
const error = ref(null);
const notice = ref('');
const adding = ref(false);
const busy = ref('');
const confirmId = ref('');
const f = reactive({name: '', email: '', role: '', location_ids: [], initial_password: ''});
const fe = reactive({name: '', email: '', role: '', initial_password: '', location_ids: ''});
const manage = computed(() => can('access.manage'));

async function load() {
  loading.value = true; error.value = null;
  try {
    const [m, r] = await Promise.all([api('/members'), api('/roles').catch(() => null)]);
    members.value = asList(m, 'items');
    roles.value = asList(r, 'roles');
    rolesNote.value = r?.note || '';
  } catch (e) { if (e.status === 404) missing.value = true; else error.value = e; }
  finally { loading.value = false; }
}
onMounted(() => { load(); if (!store.locations) refreshLocations().catch(() => {}); });
const roleLabel = id => roles.value.find(r => (r.id || r.role) === id)?.label || id;
const needsLocations = computed(() => f.role === 'location_user');

async function add() {
  for (const k of Object.keys(fe)) fe[k] = '';
  if (!f.name.trim()) fe.name = 'Enter a name.';
  if (!/^\S+@\S+\.\S+$/.test(f.email.trim())) fe.email = 'Enter a valid email.';
  if (!f.role) fe.role = 'Choose a role.';
  if (f.initial_password.length < 10) fe.initial_password = 'At least 10 characters.';
  if (needsLocations.value && !f.location_ids.length) fe.location_ids = 'Choose at least one location.';
  if (Object.values(fe).some(Boolean)) return;
  busy.value = 'add'; error.value = null;
  try {
    const m = await api('/members', {method: 'POST', body: {name: f.name.trim(), email: f.email.trim(), role: f.role, location_ids: needsLocations.value ? [...f.location_ids] : [], initial_password: f.initial_password}});
    notice.value = `Added ${m?.email || f.email}. Hand them the initial password yourself; no email is sent.`;
    Object.assign(f, {name: '', email: '', role: '', location_ids: [], initial_password: ''}); adding.value = false;
    await load();
  } catch (e) { error.value = e; }
  finally { busy.value = ''; }
}
async function changeRole(m, role) {
  busy.value = m.id; error.value = null;
  try { await api(`/members/${encodeURIComponent(m.id)}`, {method: 'PATCH', body: {role}}); notice.value = `${m.email} is now ${roleLabel(role)}.`; await load(); }
  catch (e) { error.value = e; await load(); }
  finally { busy.value = ''; }
}
async function remove(m) {
  if (confirmId.value !== m.id) { confirmId.value = m.id; return; }
  busy.value = m.id; error.value = null;
  try { await api(`/members/${encodeURIComponent(m.id)}`, {method: 'DELETE'}); notice.value = `Removed ${m.email}.`; confirmId.value = ''; await load(); }
  catch (e) { error.value = e; }
  finally { busy.value = ''; }
}
</script>

<template>
  <div>
    <Unavailable v-if="missing" screen-id="ORG04" reason="The members API is not deployed on this server yet. People cannot be added until it is." />
    <template v-else>
      <div class="r-page-head">
        <div><p class="r-eyebrow">Organization</p><h1>People and access</h1><p>Who can use this workspace, in which role, and for which locations. The server enforces every role.</p></div>
        <button v-if="manage" type="button" class="r-btn r-primary" :disabled="adding" @click="adding = true">Add a person</button>
      </div>
      <ApiAlert :error="error" @dismiss="error = null" />
      <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>

      <form v-if="adding" class="r-card r-raised r-section-b" aria-label="Add a person" novalidate @submit.prevent="add">
        <h2>Add a person</h2>
        <p v-if="rolesNote" class="r-small">{{ rolesNote }}</p>
        <p class="r-small r-muted">No invitation email is sent in this build. Set an initial password and hand it over yourself. Use synthetic people only.</p>
        <div class="r-form-grid">
          <label class="r-field"><span>Name</span><input id="mb-name" v-model="f.name" autocomplete="off" :aria-invalid="fe.name ? 'true' : null" /><span v-if="fe.name" class="r-field-error">{{ fe.name }}</span></label>
          <label class="r-field"><span>Email</span><input id="mb-email" v-model="f.email" type="email" autocomplete="off" :aria-invalid="fe.email ? 'true' : null" /><span v-if="fe.email" class="r-field-error">{{ fe.email }}</span></label>
          <label class="r-field"><span>Role</span><select id="mb-role" v-model="f.role" :aria-invalid="fe.role ? 'true' : null"><option value="">Choose…</option><option v-for="r in roles" :key="r.id || r.role" :value="r.id || r.role">{{ r.label || r.id || r.role }}</option></select><span v-if="fe.role" class="r-field-error">{{ fe.role }}</span></label>
          <label class="r-field"><span>Initial password</span><input id="mb-pw" v-model="f.initial_password" type="text" autocomplete="new-password" :aria-invalid="fe.initial_password ? 'true' : null" /><span v-if="fe.initial_password" class="r-field-error">{{ fe.initial_password }}</span></label>
        </div>
        <fieldset v-if="needsLocations" class="r-section-sm">
          <legend class="r-label">Locations this person may see</legend>
          <LocationPicker v-model="f.location_ids" multiple label="Locations this person may see" />
          <span v-if="fe.location_ids" class="r-field-error">{{ fe.location_ids }}</span>
        </fieldset>
        <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="busy === 'add'">{{ busy === 'add' ? 'Adding…' : 'Add person' }}</button><button type="button" class="r-btn r-ghost" @click="adding = false">Cancel</button></div>
      </form>

      <section class="r-card r-flush" aria-label="People">
        <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="People table">
          <table class="r-table">
            <thead><tr><th scope="col">Person</th><th scope="col">Role</th><th scope="col">Locations</th><th scope="col">Added</th><th scope="col">Last sign-in</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
            <tbody>
              <tr v-for="m in members" :key="m.id">
                <td><strong>{{ m.name || "—" }}</strong> <span v-if="m.id === session.user?.id" class="r-badge r-outline">you</span><br><span class="r-xs r-muted">{{ m.email }}</span></td>
                <td>
                  <select v-if="manage && m.id !== session.user?.id && roles.length" :value="m.role" :aria-label="'Role of ' + m.email" :disabled="busy === m.id" @change="changeRole(m, $event.target.value)"><option v-for="r in roles" :key="r.id || r.role" :value="r.id || r.role">{{ r.label || r.id || r.role }}</option></select>
                  <span v-else>{{ m.role_label || roleLabel(m.role) }}</span>
                </td>
                <td class="r-small">{{ m.location_ids?.length ? m.location_ids.map(locationName).join(', ') : 'All locations' }}</td>
                <td class="r-small">{{ dateLabel(m.created_at) }}</td>
                <td class="r-small">{{ m.last_login_at ? dateLabel(m.last_login_at) : 'Never' }}</td>
                <td class="r-nowrap"><template v-if="manage && m.id !== session.user?.id">
                  <button type="button" class="r-btn r-sm r-danger" :disabled="busy === m.id" @click="remove(m)" :aria-label="(confirmId === m.id ? 'Confirm remove ' : 'Remove ') + m.email">{{ confirmId === m.id ? 'Confirm remove' : 'Remove' }}</button>
                  <button v-if="confirmId === m.id" type="button" class="r-btn r-sm r-ghost" @click="confirmId = ''">Keep</button>
                </template></td>
              </tr>
              <tr v-if="!members.length"><td colspan="6" class="r-empty">No people listed.</td></tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>
    <BulkUploadCard kind="members" />
  </div>
</template>

<style>
.r-section-b{margin-bottom:16px}
.r-section-sm{margin-top:14px}
</style>

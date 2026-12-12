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
import {can, access} from '../nav.js';
import {dateLabel} from '../constants.js';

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
const manage = computed(() => can('access.manage') || access.role === 'karma_vertical_head' || access.role === 'platform_admin');
// grantBusy is '' when idle and 'save' or 'role' while a request runs. A bare
// '' bound to :disabled renders disabled="" in Vue 3, which greyed out Save
// access for everyone, so the buttons bind real booleans below.
const catalogue = ref(null), grantsFor = ref(''), grantRole = ref(''), grantName = ref(''), grantEmail = ref(''), ticks = ref({}), prefed = ref({}), customised = ref(false), notify = ref({email: true, whatsapp: false, events: []}), grantBusy = ref(''), uamQ = ref(''), customRoles = ref([]), newRole = ref('');
const savedGrant = ref('');
// grantKey is a stable fingerprint of the ticks that are on, the notify
// settings and whether the person is customised, so a tick switched on and
// off again does not count as a change.
function grantKey(t, n, c) {
  const on = [];
  for (const row of Object.keys(t || {}).sort()) for (const act of Object.keys(t[row] || {}).sort()) if (t[row][act]) on.push(row + '.' + act);
  return JSON.stringify({on, email: !!n?.email, whatsapp: !!n?.whatsapp, events: [...(n?.events || [])].sort(), c: !!c});
}
const grantsDirty = computed(() => !!grantsFor.value && grantKey(ticks.value, notify.value, customised.value) !== savedGrant.value);
const saveDisabled = computed(() => !!grantBusy.value || !grantsDirty.value);
async function openGrants(m) {
  grantsFor.value = m.id; error.value = null; grantName.value = m.name || m.email; grantEmail.value = m.email;
  try {
    if (!catalogue.value) catalogue.value = await api('/uam/catalogue');
    const g = await api('/members/' + encodeURIComponent(m.id) + '/grants');
    grantRole.value = g.role || m.role || '';
    grantName.value = m.name || m.email;
    grantEmail.value = m.email;
    prefed.value = g.prefed || {};
    customised.value = !!g.customised;
    ticks.value = g.ticks || g.prefed || {};
    notify.value = g.notify || {email: true, whatsapp: false, events: []};
    savedGrant.value = grantKey(ticks.value, notify.value, customised.value);
  } catch (e) { error.value = e; grantsFor.value = ''; } finally { document.getElementById('uam-matrix')?.scrollIntoView({behavior:'smooth', block:'start'}); }
}
function openById(id) { const m = members.value.find(x => x.id === id); if (m) openGrants(m); }
async function loadRoles() { try { customRoles.value = (await api('/uam/roles')).roles || []; } catch { /* roles are optional */ } }
async function saveRole() {
  const label = newRole.value.trim();
  if (!label) { error.value = {message: 'Name the role.'}; return; }
  grantBusy.value = 'role'; error.value = null;
  try {
    const saved = await api('/uam/roles', {method: 'PUT', body: {label, ticks: ticks.value}});
    newRole.value = '';
    await loadRoles();
    notice.value = 'Role ' + saved.label + ' saved. Assign it to a person and they start with these ticks.';
  } catch (e) { error.value = e; } finally { grantBusy.value = ''; }
}
function tick(row, action) {
  if (!ticks.value[row]) ticks.value[row] = {};
  ticks.value[row][action] = !ticks.value[row][action];
}
function on(row, action) { return !!(ticks.value[row] && ticks.value[row][action]); }
const filteredRows = computed(() => {
  const q = uamQ.value.trim().toLowerCase();
  const rows = (catalogue.value?.rows || []).filter(r => !q || r.label.toLowerCase().includes(q) || r.group.toLowerCase().includes(q));
  const out = []; let last = '';
  for (const r of rows) { if (r.group !== last) { out.push({_head: true, group: r.group, id: 'h-' + r.group}); last = r.group; } out.push(r); }
  return out;
});
function colAll(action, value) {
  for (const r of catalogue.value?.rows || []) {
    if (!ticks.value[r.id]) ticks.value[r.id] = {};
    ticks.value[r.id][action] = value;
  }
}
async function saveGrants() {
  grantBusy.value = 'save'; error.value = null;
  try {
    const id = grantsFor.value;
    await api('/members/' + encodeURIComponent(id) + '/grants', {method: 'PUT', body: {ticks: ticks.value, notify: notify.value}});
    // Read the grant back from the server so what is on screen is what was stored.
    const m = members.value.find(x => x.id === id);
    if (m) await openGrants(m);
    notice.value = 'Access saved. The role was only a starting point. These ticks are what this person can do.';
  } catch (e) { error.value = e; } finally { grantBusy.value = ''; }
}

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
onMounted(async () => { await load(); if (!store.locations) refreshLocations().catch(() => {}); const other = members.value.find(m => m.id !== session.user?.id) || members.value[0]; if (other && manage.value) openGrants(other); loadRoles(); });
const roleLabel = id => roles.value.find(r => (r.id || r.role) === id)?.label || customRoles.value.find(r => r.id === id)?.label || id;
const allRoles = computed(() => [...roles.value, ...customRoles.value.map(r => ({id: r.id, label: r.label}))]);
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
  try {
    await api(`/members/${encodeURIComponent(m.id)}`, {method: 'PATCH', body: {role}}); notice.value = `${m.email} is now ${roleLabel(role)}.`; await load();
    // E-01: the access matrix open for this person still showed the ticks
    // pre-fed from the old role; saving it later stored the old role's rights
    // (e.g. an administrator's organisation and access rows) on the new role.
    // Read the matrix back so it shows what the person now has.
    const now = members.value.find(x => x.id === m.id);
    if (grantsFor.value === m.id && now) await openGrants(now);
  }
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
      <p class="r-small r-muted">A role is a starting template. Consultant preparer means a person who prepares registers for clients handed to them. The matrix below is the access. Pick a person. Every screen and every function is a row. Tick view, add, edit, delete, approve, download, export or configure. Mail and WhatsApp are at the bottom.</p>
      <ApiAlert :error="error" @dismiss="error = null" />
      <section v-if="grantsFor && catalogue" id="uam-matrix" class="r-card r-section-b" aria-labelledby="uam-h">
        <h2 id="uam-h">Granular access for {{ grantName }}</h2>
        <p class="r-small"><strong>{{ grantName }}</strong> · {{ grantEmail }} · role {{ roleLabel(grantRole) }}</p>
        <label class="r-field" style="max-width:360px"><span>Person</span>
          <select :value="grantsFor" @change="openById($event.target.value)">
            <option v-for="m in members" :key="m.id" :value="m.id">{{ m.name }} — {{ m.email }}</option>
          </select>
        </label>
        <p class="r-small">Pre-fed from the role <strong>{{ roleLabel(grantRole) }}</strong>. Change any tick for this person only. Reset puts the role back. Every tick on means this person can do anything.</p>
        <p v-if="customised" class="r-small r-muted">This person already has a customisation. The ticks below are theirs, not the plain role.</p>
        <label class="r-field" style="max-width:320px"><span class="r-sr">Filter</span><input v-model="uamQ" type="search" placeholder="Filter menus and functions" /></label>
        <div style="overflow:auto;max-height:60vh">
          <table class="r-table">
            <thead><tr><th>Function</th><th v-for="a in catalogue.actions" :key="a.id">{{ a.label }}<br /><button type="button" class="r-btn r-sm" @click="colAll(a.id, true)">All</button> <button type="button" class="r-btn r-sm" @click="colAll(a.id, false)">None</button></th></tr></thead>
            <tbody>
              <template v-for="row in filteredRows" :key="row.id">
                <tr v-if="row._head"><th colspan="9" style="background:#f4f6f8">{{ row.group }}</th></tr>
                <tr v-else>
                  <th scope="row">{{ row.label }}</th>
                  <td v-for="a in catalogue.actions" :key="a.id"><input type="checkbox" :checked="on(row.id, a.id)" :aria-label="row.label + ' ' + a.label" @change="tick(row.id, a.id)" /></td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>
        <fieldset class="r-section-sm">
          <legend>Notifications</legend>
          <label><input type="checkbox" v-model="notify.email" /> Email</label>
          <label><input type="checkbox" v-model="notify.whatsapp" /> WhatsApp</label>
          <div class="r-row" style="flex-wrap:wrap;gap:12px;margin-top:8px">
            <label v-for="ev in catalogue.events" :key="ev"><input type="checkbox" :value="ev" v-model="notify.events" /> {{ ev.replaceAll('_', ' ') }}</label>
          </div>
        </fieldset>
        <div class="r-form-actions">
          <button type="button" class="r-btn r-primary" data-test="save-access" :disabled="saveDisabled" @click="saveGrants">{{ grantBusy === 'save' ? 'Saving…' : 'Save access' }}</button>
          <span v-if="!grantBusy && !grantsDirty" class="r-small r-muted" data-test="no-changes">No changes to save.</span>
          <button type="button" class="r-btn" @click="ticks = JSON.parse(JSON.stringify(prefed)); customised = false">Reset to role</button>
          <label class="r-field" style="display:inline-flex;align-items:center;gap:8px"><span class="r-sr">New role name</span><input v-model="newRole" placeholder="Name a role from these ticks" style="width:220px" /><button type="button" class="r-btn" :disabled="!!grantBusy" @click="saveRole">Save as role</button></label>
          <button type="button" class="r-btn" @click="grantsFor = ''">Close</button>
        </div>
      </section>
      <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>

      <form v-if="adding" class="r-card r-raised r-section-b" aria-label="Add a person" novalidate @submit.prevent="add">
        <h2>Add a person</h2>
        <p v-if="rolesNote" class="r-small">{{ rolesNote }}</p>
        <p class="r-small r-muted">No invitation email is sent in this build. Set an initial password and hand it over yourself. Use synthetic people only.</p>
        <div class="r-form-grid">
          <label class="r-field"><span>Name</span><input id="mb-name" v-model="f.name" autocomplete="off" :aria-invalid="fe.name ? 'true' : null" /><span v-if="fe.name" class="r-field-error">{{ fe.name }}</span></label>
          <label class="r-field"><span>Email</span><input id="mb-email" v-model="f.email" type="email" autocomplete="off" :aria-invalid="fe.email ? 'true' : null" /><span v-if="fe.email" class="r-field-error">{{ fe.email }}</span></label>
          <label class="r-field"><span>Role</span><select id="mb-role" v-model="f.role" :aria-invalid="fe.role ? 'true' : null"><option value="">Choose…</option><option v-for="r in allRoles" :key="r.id || r.role" :value="r.id || r.role">{{ r.label || r.id || r.role }}</option></select><span v-if="fe.role" class="r-field-error">{{ fe.role }}</span></label>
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
              <tr v-for="m in members" :key="m.id" :style="m.id === grantsFor ? 'background:#fff4ef' : null">
                <td><strong>{{ m.name || "—" }}</strong> <span v-if="m.id === session.user?.id" class="r-badge r-outline">you</span><br><span class="r-xs r-muted">{{ m.email }}</span></td>
                <td>
                  <select v-if="manage && m.id !== session.user?.id && roles.length" :value="m.role" :aria-label="'Role of ' + m.email" :disabled="busy === m.id" @change="changeRole(m, $event.target.value)"><option v-for="r in allRoles" :key="r.id || r.role" :value="r.id || r.role">{{ r.label || r.id || r.role }}</option></select>
                  <span v-else>{{ m.role_label || roleLabel(m.role) }}</span>
                </td>
                <td class="r-small">{{ m.location_ids?.length ? m.location_ids.map(locationName).join(', ') : 'All locations' }}</td>
                <td class="r-small">{{ dateLabel(m.created_at) }}</td>
                <td class="r-small">{{ m.last_login_at ? dateLabel(m.last_login_at) : 'Never' }}</td>
                <td class="r-nowrap">
                  <button v-if="manage" type="button" class="r-btn r-sm r-primary" @click="openGrants(m)">Granular access</button>
                  <template v-if="manage && m.id !== session.user?.id">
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
  </div>
</template>

<style>
.r-section-b{margin-bottom:16px}
.r-section-sm{margin-top:14px}
</style>

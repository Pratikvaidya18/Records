<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// KAR01 Karma service queue: GET /service/cases (counts, filters), bulk
// triage / assignment / priority (POST /service/cases/bulk, managers only).
// Operators see only the cases assigned to them; the server decides.
import {computed, onMounted, reactive, ref} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import RLink from '../components/RLink.vue';
import {api} from '../api.js';
import {can} from '../nav.js';
import {route, setQuery} from '../router.js';
import {SVC, CASE_STATUS, SLA, PRIORITIES, PRIORITY_LABEL, typeLabel, day} from '../managed.js';

const data = ref(null);
const loading = ref(true);
const error = ref(null);
const notice = ref('');
const busy = ref(false);
const selected = ref([]);
const f = reactive({status: route.query.status || '', assignee: route.query.assignee || '', priority: route.query.priority || '', client: route.query.client || '', sla: route.query.sla || '', q: route.query.q || '', escalated: route.query.escalated || ''});
const bulk = reactive({assignee: '', priority: 'high'});
const manage = computed(() => can('service.manage'));

async function load() {
  loading.value = true; error.value = null;
  const qs = new URLSearchParams(Object.entries(f).filter(([, v]) => v)).toString();
  try { data.value = await api('/service/cases' + (qs ? '?' + qs : '')); selected.value = selected.value.filter(id => data.value.items.some(i => i.id === id)); }
  catch (e) { error.value = e; }
  finally { loading.value = false; }
}
function apply() { setQuery({...f}); load(); }
function quick(k, v) { Object.assign(f, {status: '', assignee: '', sla: '', priority: '', client: '', q: '', escalated: ''}); if (k) f[k] = v; apply(); }
function reset() { quick(); }
onMounted(load);

const items = computed(() => data.value?.items || []);
const allChecked = computed(() => items.value.length > 0 && selected.value.length === items.value.length);
function toggleAll(e) { selected.value = e.target.checked ? items.value.map(i => i.id) : []; }

async function runBulk(action) {
  if (!selected.value.length) return;
  busy.value = true; error.value = null; notice.value = '';
  const body = {ids: [...selected.value], action};
  if (action === 'assign') body.assignee_id = bulk.assignee;
  if (action === 'priority') body.priority = bulk.priority;
  try {
    const r = await api('/service/cases/bulk', {method: 'POST', body});
    const failed = (r.results || []).filter(x => x.error);
    notice.value = `${r.done} of ${body.ids.length} cases updated.` + (failed.length ? ` Not changed: ${failed.map(x => x.error).join('; ')}.` : '');
    selected.value = [];
    await load();
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
const staffName = id => data.value?.staff?.find(s => s.id === id)?.name || '';
</script>

<template>
  <div class="r-svc">
    <div class="r-page-head">
      <div><p class="r-eyebrow">Managed services</p><h1>Karma service queue</h1>
        <p>Client requests and the cases working them: status, owner, service target and escalations. {{ data ? 'Showing ' + data.scope + '.' : '' }}</p></div>
      <div class="r-row"><RLink :to="SVC.ops" class="r-btn">Ops control centre</RLink></div>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="error && !data"><button type="button" class="r-btn" @click="load">Try again</button></p>
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>

    <div v-if="data" class="r-svc-stats" aria-label="Queue counts">
      <button type="button" class="r-card r-stat r-svc-stat" @click="quick()"><strong>{{ data.counts.open }}</strong><span>Open cases</span></button>
      <button type="button" class="r-card r-stat r-svc-stat" @click="quick('assignee', 'none')"><strong>{{ data.counts.unassigned }}</strong><span>Unassigned</span></button>
      <button type="button" class="r-card r-stat r-svc-stat" @click="quick('sla', 'breached')"><strong :class="{'r-err-text': data.counts.breached}">{{ data.counts.breached }}</strong><span>Service target missed</span></button>
      <button type="button" class="r-card r-stat r-svc-stat" @click="quick('sla', 'due_soon')"><strong>{{ data.counts.due_soon }}</strong><span>Due within 24 h</span></button>
      <button type="button" class="r-card r-stat r-svc-stat" @click="quick('escalated', 'true')"><strong>{{ data.counts.escalated }}</strong><span>Escalated</span></button>
      <button type="button" class="r-card r-stat r-svc-stat" @click="quick('assignee', 'me')"><strong>{{ data.counts.mine }}</strong><span>Assigned to me</span></button>
    </div>

    <form class="r-card r-svc-filters" aria-label="Filter cases" @submit.prevent="apply">
      <label class="r-field"><span>Status</span><select v-model="f.status"><option value="">Open (not closed)</option><option v-for="(s, k) in CASE_STATUS" :key="k" :value="k">{{ s.label }} ({{ data?.by_status?.[k] ?? 0 }})</option></select></label>
      <label class="r-field"><span>Owner</span><select v-model="f.assignee"><option value="">Anyone</option><option value="me">Me</option><option value="none">Unassigned</option><option v-for="s in data?.staff || []" :key="s.id" :value="s.id">{{ s.name }}</option></select></label>
      <label class="r-field"><span>Priority</span><select v-model="f.priority"><option value="">Any</option><option v-for="p in PRIORITIES" :key="p" :value="p">{{ PRIORITY_LABEL[p] }}</option></select></label>
      <label class="r-field"><span>Client</span><select v-model="f.client"><option value="">All clients</option><option v-for="c in data?.clients || []" :key="c.id" :value="c.id">{{ c.name }}</option></select></label>
      <label class="r-field"><span>Service target</span><select v-model="f.sla"><option value="">Any</option><option v-for="(s, k) in SLA" :key="k" :value="k">{{ s.label }}</option></select></label>
      <label class="r-field"><span>Search</span><input v-model="f.q" type="search" placeholder="Reference, title or client" /></label>
      <div class="r-form-actions"><button type="submit" class="r-btn r-primary">Apply</button><button type="button" class="r-btn r-ghost" @click="reset">Reset</button></div>
    </form>

    <div v-if="manage && selected.length" class="r-card r-soft r-svc-bulk" role="region" aria-label="Bulk triage">
      <strong>{{ selected.length }} selected</strong>
      <button type="button" class="r-btn r-sm" :disabled="busy" @click="runBulk('triage')">Mark triaged</button>
      <label class="r-field r-inline"><span class="r-sr">Assign to</span><select v-model="bulk.assignee" aria-label="Assign selected to"><option value="">Assign to…</option><option v-for="s in data?.staff || []" :key="s.id" :value="s.id">{{ s.name }} ({{ s.role_label }})</option></select></label>
      <button type="button" class="r-btn r-sm" :disabled="busy || !bulk.assignee" @click="runBulk('assign')">Assign</button>
      <label class="r-field r-inline"><span class="r-sr">Priority</span><select v-model="bulk.priority" aria-label="Priority for selected"><option v-for="p in PRIORITIES" :key="p" :value="p">{{ PRIORITY_LABEL[p] }}</option></select></label>
      <button type="button" class="r-btn r-sm" :disabled="busy" @click="runBulk('priority')">Set priority</button>
    </div>

    <section class="r-card r-flush r-section" aria-label="Cases">
      <p v-if="loading && !data" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading the queue…</p>
      <div v-else-if="data && !items.length" class="r-empty"><strong>No cases match</strong>{{ data.counts.total ? 'Change or reset the filters.' : (manage ? 'No client has asked for help yet. Requests appear here as soon as a client sends one.' : 'No case is assigned to you yet.') }}</div>
      <div v-else-if="data" class="r-table-wrap" tabindex="0" role="region" aria-label="Cases table">
        <table class="r-table">
          <thead><tr>
            <th v-if="manage" scope="col"><input type="checkbox" :checked="allChecked" aria-label="Select all cases" @change="toggleAll" /></th>
            <th scope="col">Case</th><th scope="col">Client</th><th scope="col">Status</th><th scope="col">Priority</th><th scope="col">Owner</th><th scope="col">Service target</th>
          </tr></thead>
          <tbody>
            <tr v-for="c in items" :key="c.id" :data-case="c.id">
              <td v-if="manage"><input v-model="selected" type="checkbox" :value="c.id" :aria-label="'Select ' + c.reference" /></td>
              <td><RLink :to="SVC.case(c.id)"><strong>{{ c.reference }}</strong> {{ c.title }}</RLink><br><span class="r-xs r-muted">{{ typeLabel(c.type) }} · asked by {{ c.created_by_name }} · {{ day(c.created_at) }}</span>
                <span v-if="c.escalated" class="r-badge r-err">Escalated</span></td>
              <td class="r-small">{{ c.client_org_name }}</td>
              <td><span class="r-badge" :class="CASE_STATUS[c.status]?.cls">{{ CASE_STATUS[c.status]?.label || c.status }}</span></td>
              <td class="r-small">{{ PRIORITY_LABEL[c.priority] }}</td>
              <td class="r-small">{{ c.assignee_name || 'Unassigned' }}</td>
              <td><span class="r-badge" :class="SLA[c.sla]?.cls">{{ SLA[c.sla]?.label }}</span><br><span class="r-xs r-muted">{{ day(c.due_at) }}</span></td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
    <p v-if="data" class="r-xs r-muted r-section">{{ data.target_note }} <span v-if="staffName(f.assignee)">Owner filter: {{ staffName(f.assignee) }}.</span></p>
  </div>
</template>

<style>
.r-svc-stats{display:grid;grid-template-columns:repeat(auto-fit,minmax(118px,1fr));gap:12px;margin:16px 0}
.r-svc-stat{text-align:left;cursor:pointer;font:inherit}
.r-svc-stats .r-badge{white-space:normal;line-height:1.3}
.r-svc-stat:hover{border-color:var(--r-orange)}
.r-svc-filters{display:grid;grid-template-columns:repeat(auto-fit,minmax(170px,1fr));gap:12px;align-items:end}
.r-svc-bulk{display:flex;flex-wrap:wrap;gap:10px;align-items:center;margin-top:12px}
.r-inline{flex-direction:row;align-items:center}
</style>

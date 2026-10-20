<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-TASK-01 Tasks home: my tasks, all, overdue and by run.
import LocationPicker from '../../components/LocationPicker.vue'; // phase 2 A: typeahead
import {ref, reactive, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import HPill from '../../components/owner/HPill.vue';
import HDrawer from '../../components/owner/HDrawer.vue';
import {api, HP, SEV, TASK_STATUS} from '../../ownerH.js';
import {route, setQuery} from '../../router.js';
import {can} from '../../nav.js';
import {store, locationName, refreshLocations} from '../../store.js';
import BulkUploadCard from '../../components/BulkUploadCard.vue'; // workstream U: bulk upload
const TABS = {mine: 'My tasks', all: 'All tasks', overdue: 'Overdue', by_run: 'By run'};
const view = ref(TABS[route.query.view] ? route.query.view : 'mine');
const data = ref(null), error = ref(null), loading = ref(true), creating = ref(false), notice = ref('');
const nt = reactive({title: '', type: 'other', severity: 'medium', location_id: '', owner_id: '', due_date: ''});
async function load() { loading.value = true; error.value = null; try { data.value = await api('/tasks?view=' + view.value); } catch (e) { error.value = e; } finally { loading.value = false; } }
onMounted(() => { if (!store.locations) refreshLocations().catch(() => {}); load(); });
function tab(t) { view.value = t; setQuery({view: t}); load(); }
async function create() {
  try { const t = await api('/tasks', {method: 'POST', body: {...nt}}); notice.value = 'Task created: ' + t.task.title; creating.value = false; Object.assign(nt, {title: '', type: 'other', severity: 'medium', location_id: '', owner_id: '', due_date: ''}); await load(); }
  catch (e) { error.value = e; }
}
const groups = computed(() => { const m = {}; for (const x of data.value?.items || []) (m[x.task.run_id || '—'] ||= []).push(x); return m; });
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Work</p><h1>Tasks</h1><p>Every gap becomes a task: data gaps, mapping, templates, audit fixes, return and record evidence. Chasers are in-app only.</p></div>
      <div class="h-row-actions"><RLink :to="HP.sla" class="r-btn">SLA and escalations</RLink><button v-if="can('task.write')" type="button" class="r-btn r-primary" @click="creating = true">New task</button></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <div class="r-tabs" role="tablist" aria-label="Task views"><button v-for="(l, k) in TABS" :key="k" type="button" role="tab" :aria-selected="view === k" :class="{active: view === k}" @click="tab(k)">{{ l }}<template v-if="data?.counts && (k === 'mine' || k === 'overdue')"> ({{ data.counts[k] || 0 }})</template></button></div>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <div v-else-if="!data?.items?.length" class="r-card r-empty"><strong>No tasks here</strong>Create tasks from findings, recommendations, anomalies or records.</div>
    <template v-else>
      <section v-for="(list, run) in view === 'by_run' ? groups : {'': data.items}" :key="run" class="r-card r-flush r-section" :aria-label="run ? 'Run ' + run : 'Tasks'">
        <div v-if="run" class="r-card-head"><h2 class="r-mono r-small">Run {{ run }}</h2></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Task list"><table class="r-table"><thead><tr><th scope="col">Task</th><th scope="col">Type</th><th scope="col">Severity</th><th scope="col">Location</th><th scope="col">Period</th><th scope="col">Linked to</th><th scope="col">Owner</th><th scope="col">Due</th><th scope="col">Status</th></tr></thead>
          <tbody><tr v-for="x in list" :key="x.task.id"><td><RLink :to="HP.task(x.task.id)"><strong>{{ x.task.title }}</strong></RLink></td><td class="r-small">{{ data.types[x.task.type] }}</td><td><HPill :map="SEV" :value="x.task.severity" /></td>
            <td class="r-small">{{ x.task.location_id ? locationName(x.task.location_id) : '—' }}</td><td class="r-small">{{ x.task.period || '—' }}</td><td class="r-xs">{{ x.task.link.type === 'none' ? '—' : x.task.link.type + (x.task.link.label ? ': ' + x.task.link.label : '') }}</td>
            <td class="r-small">{{ x.task.owner_name }}</td><td class="r-small">{{ x.task.due_date }}<span v-if="x.overdue" class="r-badge r-err">{{ x.days_overdue }}d overdue</span></td><td><HPill :map="TASK_STATUS" :value="x.task.status" /></td></tr></tbody></table></div>
      </section>
    </template>
    <HDrawer v-if="creating" title="New task" modal @close="creating = false">
      <form class="r-stack" aria-label="New task" @submit.prevent="create">
        <label class="r-field"><span>Title *</span><input v-model="nt.title" maxlength="200" aria-label="Title" /></label>
        <div class="r-form-grid">
          <label class="r-field"><span>Type</span><select v-model="nt.type" aria-label="Type"><option v-for="(l, k) in data?.types || {}" :key="k" :value="k">{{ l }}</option></select></label>
          <label class="r-field"><span>Severity</span><select v-model="nt.severity" aria-label="Severity"><option v-for="(s, k) in SEV" :key="k" :value="k">{{ s.label }}</option></select></label>
          <div class="r-field"><span>Location</span><LocationPicker v-model="nt.location_id" label="Location" empty-label="None" /></div>
          <label class="r-field"><span>Owner</span><select v-model="nt.owner_id" aria-label="Owner"><option value="">Me</option><option v-for="m in data?.members || []" :key="m.id" :value="m.id">{{ m.name }}</option></select></label>
          <label class="r-field"><span>Due (default from SLA)</span><input v-model="nt.due_date" type="date" aria-label="Due date" /></label>
        </div>
      </form>
      <template #actions><button type="button" class="r-btn r-ghost" @click="creating = false">Cancel</button><button type="button" class="r-btn r-primary" :disabled="!nt.title.trim()" @click="create">Create task</button></template>
    </HDrawer>
    <BulkUploadCard kind="tasks" />
  </div>
</template>

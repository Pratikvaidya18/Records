<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-INS-03 Recommendations: a fix plan from findings, overdue returns,
// missing records and missing templates, with task creation.
import {ref, reactive, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import WagesRestructure from '../../components/WagesRestructure.vue';
import {run} from '../../store.js';
import {api, HP, saveBlob} from '../../ownerH.js';
import {can} from '../../nav.js';
const PR = {P0: 'r-err', P1: 'r-warn', P2: ''};
const data = ref(null), error = ref(null), loading = ref(true), busy = ref(false), notice = ref(''), sel = ref([]), sortBy = ref('priority');
const f = reactive({priority: '', type: ''});
async function load() { loading.value = true; try { data.value = await api('/insights/recommendations'); } catch (e) { error.value = e; } finally { loading.value = false; } }
onMounted(load);
const items = computed(() => (data.value?.items || []).filter(x => (!f.priority || x.priority === f.priority) && (!f.type || x.type === f.type))
  .slice().sort((a, b) => sortBy.value === 'due' ? a.suggested_due_date.localeCompare(b.suggested_due_date) : a.priority.localeCompare(b.priority)));
const types = computed(() => [...new Set((data.value?.items || []).map(x => x.type))].sort());
async function create(ids) {
  busy.value = true; error.value = null;
  try { const r = await api('/insights/recommendations/tasks', {method: 'POST', body: {ids}}); notice.value = `${r.created.length} task(s) created${r.skipped.length ? ', ' + r.skipped.length + ' already had one' : ''}.`; sel.value = []; await load(); }
  catch (e) { error.value = e; } finally { busy.value = false; }
}
// The Code on Wages 50% finding links to restructuring on the wages site.
const wageRec = computed(() => (data.value?.items || []).find(x => (x.rule_ids || []).some(id => id === 'PLAT_WAGE_DEFINITION' || id === 'COW-001')));
const p0 = computed(() => (data.value?.items || []).filter(x => x.priority === 'P0' && !x.task_id).map(x => x.id));
async function xlsx() { try { await saveBlob('/insights/recommendations.xlsx', 'recommendations.xlsx'); } catch (e) { error.value = e; } }
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Insights</p><h1>Recommendations</h1><p>A fix plan derived from the latest score, records evidence, overdue returns and the scope. Each item can become a task.</p></div>
      <div class="h-row-actions"><button v-if="can('task.write')" type="button" class="r-btn r-primary" :disabled="!p0.length || busy" @click="create(p0)">Create tasks for all P0 items</button><button type="button" class="r-btn" @click="xlsx">Export recommendations (Excel)</button></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-else-if="data">
      <div class="h-tiles" aria-label="Fix priority dashboard"><div v-for="p in ['P0', 'P1', 'P2']" :key="p" class="h-tile"><strong>{{ data.counts[p] || 0 }}</strong><span>{{ p }} {{ {P0: 'fix now', P1: 'this week', P2: 'planned'}[p] }}</span></div></div>
      <p class="r-xs r-muted">{{ data.note }}</p>
      <form class="r-card h-toolbar" aria-label="Filter recommendations" @submit.prevent>
        <label class="r-field"><span>Priority</span><select v-model="f.priority" aria-label="Priority"><option value="">Any</option><option>P0</option><option>P1</option><option>P2</option></select></label>
        <label class="r-field"><span>Type</span><select v-model="f.type" aria-label="Recommendation type"><option value="">Any</option><option v-for="t in types" :key="t">{{ t }}</option></select></label>
        <label class="r-field"><span>Sort</span><select v-model="sortBy" aria-label="Sort"><option value="priority">Priority</option><option value="due">Suggested due date</option></select></label>
        <button v-if="can('task.write')" type="button" class="r-btn" :disabled="!sel.length || busy" @click="create(sel)">Create tasks for selected ({{ sel.length }})</button>
      </form>
      <div v-if="!items.length" class="r-card r-empty"><strong>Nothing to fix</strong>Compute the <RLink :to="HP.score">compliance score</RLink> to derive recommendations from findings.</div>
      <div v-else class="r-card r-flush r-table-wrap" tabindex="0" role="region" aria-label="Recommendations">
        <table class="r-table"><thead><tr><th scope="col"><span class="r-sr">Select</span></th><th scope="col">Priority</th><th scope="col">Recommendation</th><th scope="col">Type</th><th scope="col">Linked issues</th><th scope="col">Locations</th><th scope="col">Owner role</th><th scope="col">Due</th><th scope="col">Task</th></tr></thead>
          <tbody><tr v-for="x in items" :key="x.id"><td><input v-if="!x.task_id" v-model="sel" type="checkbox" :value="x.id" :aria-label="'Select ' + x.title" /></td>
            <td><span class="r-badge" :class="PR[x.priority]">{{ x.priority }}</span></td><td><strong>{{ x.title }}</strong><br><span class="r-xs r-muted">{{ x.detail }}</span></td><td class="r-small">{{ x.type }}</td>
            <td class="r-xs r-mono">{{ x.rule_ids.join(', ') }}</td><td class="r-small">{{ (x.locations || []).join(', ') || '—' }}</td><td class="r-small">{{ x.suggested_owner_role }}</td><td class="r-small">{{ x.suggested_due_date }}</td>
            <td><RLink v-if="x.task_id" :to="HP.task(x.task_id)">Open task</RLink><button v-else-if="can('task.write')" type="button" class="r-btn r-sm" :aria-label="'Create task: ' + x.title" @click="create([x.id])">Create task</button></td></tr></tbody></table>
      </div>
      <WagesRestructure v-if="wageRec" :dataset-id="run.datasetId" :period="wageRec.period || ''" :affected="wageRec.count" />
    </template>
  </div>
</template>

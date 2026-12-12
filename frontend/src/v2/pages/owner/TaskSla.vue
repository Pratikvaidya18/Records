<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-TASK-03 SLA and escalations: the policy, tasks needing attention and the
// in-app chasers sent. No email or SMS is sent.
import {ref, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import HPill from '../../components/owner/HPill.vue';
import {api, HP, SEV, fmtTime} from '../../ownerH.js';
import {can} from '../../nav.js';
const data = ref(null), mine = ref(null), error = ref(null), notice = ref('');
async function load() { try { [data.value, mine.value] = await Promise.all([api('/tasks/sla'), api('/tasks/chasers')]); } catch (e) { error.value = e; } }
onMounted(load);
async function run() { try { const r = await api('/tasks/sla/run', {method: 'POST', body: {}}); notice.value = 'Chasers sent: ' + (Object.entries(r.sent).map(([k, v]) => v + ' ' + k).join(', ') || 'none due today'); await load(); } catch (e) { error.value = e; } }
async function read(c) { try { await api('/tasks/chasers/' + c.id + '/read', {method: 'POST', body: {}}); await load(); } catch (e) { error.value = e; } }
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Work</p><h1>SLA and escalations</h1><p>Due dates come from severity. Overdue tasks get an in-app chaser to the owner, then escalate to administrators. {{ data?.note }}</p></div>
      <div class="h-row-actions"><RLink :to="HP.tasks" class="r-btn">Tasks</RLink><button v-if="can('task.write')" type="button" class="r-btn r-primary" @click="run">Send due chasers now</button></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="!data && !error" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-if="data">
      <section class="r-card r-section" aria-labelledby="sla-p"><h2 id="sla-p">Policy</h2>
        <dl class="h-kv"><template v-for="(n, s) in data.policy.days_by_severity" :key="s"><dt>{{ SEV[s].label }}</dt><dd>due in {{ n }} day(s)</dd></template>
          <dt>Due-soon chaser</dt><dd>{{ data.policy.due_soon_days }} day(s) before the due date</dd><dt>Overdue</dt><dd>daily in-app chaser to the owner (level 1)</dd><dt>Escalation</dt><dd>after {{ data.policy.escalate_after_days_overdue }} days overdue, administrators are chased (level 2)</dd></dl></section>
      <section class="r-card r-flush r-section" aria-labelledby="sla-a"><div class="r-card-head"><h2 id="sla-a">Needs attention</h2></div>
        <p v-if="!data.attention.length" class="r-empty">Nothing overdue or due soon.</p>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Tasks needing attention"><table class="r-table"><thead><tr><th scope="col">Task</th><th scope="col">Severity</th><th scope="col">Owner</th><th scope="col">Due</th><th scope="col">Escalation</th></tr></thead>
          <tbody><tr v-for="x in data.attention" :key="x.task.id"><td><RLink :to="HP.task(x.task.id)">{{ x.task.title }}</RLink></td><td><HPill :map="SEV" :value="x.task.severity" /></td><td>{{ x.task.owner_name }}</td><td>{{ x.task.due_date }}<span v-if="x.overdue" class="r-badge r-err">{{ x.days_overdue }}d overdue</span></td><td>{{ ['None', 'Chaser sent', 'Escalated to administrators'][x.task.escalation_level] }}</td></tr></tbody></table></div></section>
      <section class="r-card r-flush r-section" aria-labelledby="sla-m"><div class="r-card-head"><h2 id="sla-m">My chasers ({{ mine?.unread || 0 }} unread)</h2></div>
        <p v-if="!mine?.items?.length" class="r-empty">No chasers for you.</p>
        <ul v-else class="h-list r-card-body"><li v-for="c in mine.items" :key="c.id">{{ fmtTime(c.at) }} · {{ c.message }} <RLink :to="HP.task(c.task_id)">Open</RLink> <button v-if="!c.read_at" type="button" class="r-link-btn r-xs" @click="read(c)">Mark read</button></li></ul></section>
      <section class="r-card r-flush r-section" aria-labelledby="sla-h"><div class="r-card-head"><h2 id="sla-h">Chaser log</h2></div>
        <p v-if="!data.chasers.length" class="r-empty">No chasers sent yet.</p>
        <ul v-else class="h-list r-card-body r-small"><li v-for="c in data.chasers" :key="c.id">{{ c.day }} · level {{ c.level }} · {{ c.kind }} · {{ c.message }}</li></ul></section>
    </template>
  </div>
</template>

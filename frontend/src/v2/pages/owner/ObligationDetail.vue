<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-SCOPE-03 Obligation detail: metadata, why it applies, data required,
// overrides, change requests, evidence and linked tasks.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import HPill from '../../components/owner/HPill.vue';
import ScopeWhy from './ScopeWhy.vue';
import ScopeDataReq from './ScopeDataReq.vue';
import OverrideModal from './OverrideModal.vue';
import {api, HP, SCOPE_STATUS, ITEM_TYPE, TASK_STATUS, fmtTime, shortHash} from '../../ownerH.js';
import {route} from '../../router.js';
import {can} from '../../nav.js';

const d = ref(null), error = ref(null), drawer = ref(''), notice = ref(''), busy = ref(false);
const id = computed(() => route.params.obligationId);
async function load() { error.value = null; try { d.value = await api('/scope/items/' + encodeURIComponent(id.value)); } catch (e) { error.value = e; } }
onMounted(load);
const it = computed(() => d.value?.item);
const active = computed(() => (d.value?.overrides || []).find(o => o.status === 'active'));
async function task() {
  busy.value = true;
  try {
    const t = await api('/tasks', {method: 'POST', body: {title: (it.value.item_type === 'record' ? 'Upload evidence: ' : 'Review obligation: ') + it.value.name + ' — ' + it.value.location_name,
      type: it.value.item_type === 'record' ? 'record_evidence' : 'scope', severity: 'medium', location_id: it.value.location_id, link: {type: 'scope_item', id: it.value.id, label: it.value.name}}});
    notice.value = 'Task created: ' + t.task.title; await load();
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
</script>

<template>
  <div>
    <p class="r-small"><RLink :to="HP.matrix">← Scope matrix</RLink></p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="!d && !error" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-if="it">
      <div class="r-page-head"><div><p class="r-eyebrow">{{ ITEM_TYPE[it.item_type] }} · {{ it.location_name }}</p><h1>{{ it.name }}</h1><p>{{ it.act }}<template v-if="it.form_id"> · {{ it.form_id }}</template></p></div>
        <div class="h-row-actions">
          <button type="button" class="r-btn" @click="drawer = 'why'">Why applicable</button>
          <button type="button" class="r-btn" @click="drawer = 'req'">Data required</button>
          <button v-if="can('scope.manage') && !active" type="button" class="r-btn r-ghost" @click="drawer = 'override'">Hold or exclude</button>
          <RLink v-if="it.item_type === 'record' && can('evidence.write')" :to="HP.upload(it.id)" class="r-btn r-primary">Upload evidence</RLink>
          <button v-if="can('task.write')" type="button" class="r-btn r-ghost" :disabled="busy" @click="task">Create task</button>
        </div></div>
      <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
      <p><HPill :map="SCOPE_STATUS" :value="active ? (active.action === 'hold' ? 'held' : 'excluded') : it.status" /> <span class="r-small r-muted">Engine status: {{ SCOPE_STATUS[it.status]?.label }}</span></p>
      <div class="r-grid-2">
        <section class="r-card" aria-labelledby="od-m"><h2 id="od-m">Obligation</h2>
          <dl class="h-kv">
            <dt>Applicable Act</dt><dd>{{ it.act || '—' }}</dd><dt>Form ID</dt><dd>{{ it.form_id || '—' }}</dd><dt>State scope</dt><dd>{{ it.state_scope }} (location in {{ it.state }})</dd>
            <dt>Frequency</dt><dd>{{ it.frequency || '—' }}</dd><dt>Appropriate government</dt><dd>{{ it.appropriate_government || '—' }}</dd><dt>Industry tags</dt><dd>{{ it.industry_tags || '—' }}</dd>
            <dt>Format type</dt><dd>{{ it.format_type || '—' }}</dd><dt>Maintained by</dt><dd>{{ it.maintained_by || '—' }}</dd><dt>SLA (days)</dt><dd>{{ it.sla_days || '—' }}</dd>
            <dt>Retention</dt><dd>{{ it.retention || '—' }}</dd><dt>Authority</dt><dd>{{ it.authority || '—' }}</dd><dt>Penalty</dt><dd>{{ it.penalty || '—' }}</dd>
            <dt>Labour Code ready</dt><dd>{{ it.labour_code_ready || '—' }} {{ it.labour_code_mapping }}</dd><dt>Auto-generation</dt><dd>{{ it.auto_generation }}</dd>
            <dt>Template</dt><dd>{{ it.template_status === 'mapped' ? 'Mapped: ' + (it.format_id || 'notices pack') : 'Not found in the format library' }}</dd>
            <dt>Remarks</dt><dd>{{ it.remarks || '—' }}</dd><dt>Source</dt><dd class="r-small">{{ it.source }}<template v-if="it.source_row"> row {{ it.source_row }}</template></dd>
          </dl></section>
        <section class="r-card" aria-labelledby="od-w"><h2 id="od-w">Why it applies</h2>
          <p class="r-small"><strong>Act rule:</strong> {{ it.why.act_rule }}</p>
          <ul class="h-list r-small"><li v-for="(t, i) in it.why.triggers" :key="i">{{ t }}</li></ul>
          <p class="r-small"><strong>Regime basis:</strong> {{ it.why.regime_basis }}</p>
          <p class="r-small"><strong>Data domains:</strong> {{ it.data_domains.join(', ') || '—' }} ({{ d.data_required.mandatory_count }} mandatory fields)</p>
          <p v-if="d.other_locations.length" class="r-small"><strong>Also at:</strong> <template v-for="(o, i) in d.other_locations" :key="o.id"><RLink :to="HP.obligation(o.id)">{{ o.location_name }}</RLink> ({{ SCOPE_STATUS[o.status]?.label }})<template v-if="i < d.other_locations.length - 1">, </template></template></p>
        </section>
      </div>
      <section class="r-card r-section" aria-labelledby="od-o"><h2 id="od-o">Overrides and requests</h2>
        <p v-if="!d.overrides.length && !d.requests.length" class="r-small r-muted">None.</p>
        <ul class="h-list r-small"><li v-for="o in d.overrides" :key="o.id">{{ o.action }} ({{ o.status }}) — {{ o.reason }}: {{ o.notes }} · {{ fmtTime(o.created_at) }}<template v-if="o.evidence_id"> · evidence attached</template></li>
          <li v-for="c in d.requests" :key="c.id">Request ({{ c.status }}) — {{ c.message }}<template v-if="c.decision"> · decision: {{ c.decision }}</template></li></ul></section>
      <section class="r-card r-section" aria-labelledby="od-e"><h2 id="od-e">Evidence</h2>
        <p v-if="!d.evidence.length" class="r-small r-muted">No evidence uploaded.</p>
        <ul class="h-list r-small"><li v-for="e in d.evidence" :key="e.id">v{{ e.version }} {{ e.file_name }} — sha256 <span class="r-mono">{{ shortHash(e.sha256) }}</span> · {{ fmtTime(e.uploaded_at) }}<template v-if="e.superseded"> (superseded)</template></li></ul></section>
      <section class="r-card r-section" aria-labelledby="od-t"><h2 id="od-t">Tasks</h2>
        <p v-if="!d.tasks.length" class="r-small r-muted">No tasks.</p>
        <ul class="h-list r-small"><li v-for="t in d.tasks" :key="t.id"><RLink :to="HP.task(t.id)">{{ t.title }}</RLink> <HPill :map="TASK_STATUS" :value="t.status" /></li></ul></section>
      <ScopeWhy v-if="drawer === 'why'" :item-id="it.id" @close="drawer = ''" />
      <ScopeDataReq v-if="drawer === 'req'" :item-id="it.id" @close="drawer = ''" />
      <OverrideModal v-if="drawer === 'override'" :item="it" @close="drawer = ''" @saved="o => { drawer = ''; notice = 'Override recorded.'; load(); }" />
    </template>
  </div>
</template>

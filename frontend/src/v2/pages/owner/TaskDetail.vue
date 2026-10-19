<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-TASK-02 Task detail: summary, checklist, comments, attachments, status.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import HPill from '../../components/owner/HPill.vue';
import {api, HP, SEV, TASK_STATUS, fmtTime, uploadEvidence, ALLOWED_EVIDENCE, saveBlob, shortHash} from '../../ownerH.js';
import {route} from '../../router.js';
import {can, P} from '../../nav.js';
const d = ref(null), error = ref(null), comment = ref(''), notice = ref(''), status = ref(''), busy = ref(false), file = ref(null), input = ref(null);
const id = computed(() => route.params.taskId);
async function load() { try { d.value = await api('/tasks/' + encodeURIComponent(id.value)); status.value = d.value.task.status; } catch (e) { error.value = e; } }
onMounted(load);
const t = computed(() => d.value?.task);
async function patch(body, msg) { error.value = null; try { d.value = {...d.value, ...(await api('/tasks/' + t.value.id, {method: 'PATCH', body}))}; notice.value = msg; await load(); } catch (e) { error.value = e; status.value = t.value.status; } }
async function send() { busy.value = true; try { await api('/tasks/' + t.value.id + '/comments', {method: 'POST', body: {text: comment.value}}); comment.value = ''; await load(); } catch (e) { error.value = e; } finally { busy.value = false; } }
async function attach() {
  busy.value = true; error.value = null;
  try { const ev = await uploadEvidence({file: file.value, subjectType: 'task', subjectId: t.value.id}); await api('/tasks/' + t.value.id + '/attachments', {method: 'POST', body: {evidence_id: ev.id}}); file.value = null; if (input.value) input.value.value = ''; notice.value = 'Attachment added.'; await load(); }
  catch (e) { error.value = e; } finally { busy.value = false; }
}
const linkTo = computed(() => { const l = t.value?.link; if (!l) return ''; return l.type === 'record' || l.type === 'scope_item' ? HP.obligation(l.id) : l.type === 'scope_request' ? HP.requests : l.type === 'return' ? P.reminders : l.type === 'anomaly' ? HP.anomalies : l.type === 'finding' ? HP.score : l.type === 'recommendation' ? HP.recommendations : ''; });
</script>
<template>
  <div>
    <p class="r-small"><RLink :to="HP.tasks">← Tasks</RLink></p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="!d && !error" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-if="t">
      <div class="r-page-head"><div><p class="r-eyebrow">Task · {{ t.type }}</p><h1>{{ t.title }}</h1><p><HPill :map="SEV" :value="t.severity" /> <HPill :map="TASK_STATUS" :value="t.status" /> <span v-if="d.overdue" class="r-badge r-err">{{ d.days_overdue }} day(s) overdue</span><span v-if="t.escalation_level === 2" class="r-badge r-err">Escalated</span></p></div></div>
      <div class="r-grid-2">
        <section class="r-card" aria-labelledby="td-s"><h2 id="td-s">Summary</h2>
          <p>{{ t.summary || 'No summary.' }}</p>
          <dl class="h-kv"><dt>Owner</dt><dd>{{ t.owner_name }}</dd><dt>Due</dt><dd>{{ t.due_date }} (SLA {{ t.sla_days }} days)</dd><dt>Period</dt><dd>{{ t.period || '—' }}</dd>
            <dt>Linked to</dt><dd><RLink v-if="linkTo" :to="linkTo">{{ t.link.type }}: {{ t.link.label || t.link.id }}</RLink><span v-else>—</span></dd></dl>
          <h3 class="r-small">What is needed</h3><ul class="h-list"><li v-for="(c, i) in t.checklist" :key="i">{{ c }}</li><li v-if="!t.checklist?.length" class="r-muted">No checklist.</li></ul>
          <div class="h-toolbar">
            <label class="r-field"><span>Status</span><select v-model="status" aria-label="Task status" :disabled="!can('task.write')"><option v-for="(s, k) in TASK_STATUS" :key="k" :value="k" :disabled="k === 'done' && !d.can_close">{{ s.label }}</option></select></label>
            <button type="button" class="r-btn" :disabled="status === t.status" @click="patch({status}, 'Status updated.')">Update status</button>
          </div>
          <p v-if="!d.can_close" class="r-xs r-muted">Only owner or admin can close this task.</p>
          <label v-if="can('task.manage')" class="r-field"><span>Reassign</span><select aria-label="Reassign owner" :value="t.owner_id" @change="patch({owner_id: $event.target.value}, 'Owner changed.')"><option v-for="m in d.members" :key="m.id" :value="m.id">{{ m.name }}</option></select></label>
        </section>
        <section class="r-card" aria-labelledby="td-c"><h2 id="td-c">Comments</h2>
          <ol class="h-comments"><li v-for="c in t.comments" :key="c.id"><strong>{{ c.by_name }}</strong> <span class="r-xs r-muted">{{ fmtTime(c.at) }}</span><p class="r-m0">{{ c.text }}</p></li><li v-if="!t.comments.length" class="r-small r-muted">No comments yet.</li></ol>
          <form v-if="can('task.write')" class="r-stack" aria-label="Add comment" @submit.prevent="send"><label class="r-field"><span>Comment</span><textarea v-model="comment" rows="2" maxlength="2000" aria-label="Comment"></textarea></label><button type="submit" class="r-btn r-sm" :disabled="!comment.trim() || busy">Add comment</button></form>
          <h2 class="r-section">Attachments</h2>
          <ul class="h-list r-small"><li v-for="e in d.attachments" :key="e.id"><button type="button" class="r-link-btn" @click="saveBlob('/evidence/' + e.id + '/download', e.file_name)">{{ e.file_name }}</button> · {{ shortHash(e.sha256) }}</li><li v-if="!d.attachments.length" class="r-muted">None.</li></ul>
          <div v-if="can('evidence.write')" class="h-toolbar"><label class="r-field"><span>Upload here</span><input ref="input" type="file" :accept="ALLOWED_EVIDENCE" aria-label="Attachment file" @change="file = $event.target.files[0] || null" /></label><button type="button" class="r-btn r-sm" :disabled="!file || busy" @click="attach">Attach</button></div>
        </section>
      </div>
      <section class="r-card r-section" aria-labelledby="td-h"><h2 id="td-h">History</h2><ol class="h-list r-small"><li v-for="(h, i) in t.history" :key="i">{{ fmtTime(h.at) }} · {{ h.by_name || h.by }} · {{ h.action }}<template v-if="h.note"> — {{ h.note }}</template></li></ol></section>
    </template>
  </div>
</template>
<style>.h-comments{list-style:none;padding:0;margin:0 0 12px;display:grid;gap:10px}.h-comments li{border-left:3px solid var(--r-rule);padding-left:10px}</style>

<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// KAR02 Managed-service case and escalation: GET /service/cases/{id} and the
// case actions (assign, status, escalate/resolve, request info, notes,
// handoff, attach the produced output). "Open client workspace" works only
// under the client's active support access grant (X-Records-Acting-Org).
import {computed, onMounted, reactive, ref, watch} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import RLink from '../components/RLink.vue';
import {api, setActing, loadMe} from '../api.js';
import {route, navigate} from '../router.js';
import {SVC, CASE_STATUS, SLA, PRIORITIES, PRIORITY_LABEL, ATTACH_KINDS, typeLabel, statusLabel, when, day} from '../managed.js';

const c = ref(null);
const loading = ref(true);
const error = ref(null);
const actionError = ref(null);
const notice = ref('');
const busy = ref('');
const missing = ref(false);
const st = reactive({status: '', note: ''});
const asg = reactive({to: '', note: ''});
const esc = reactive({level: 'manager', reason: '', resolution: ''});
const info = reactive({text: ''});
const note = reactive({text: '', internal: true});
const att = reactive({kind: 'bundle', ref: ''});
const prio = ref('');

const id = computed(() => route.params.caseId);
async function load() {
  if (!id.value || id.value === 'select') { loading.value = false; missing.value = true; return; }
  loading.value = true; error.value = null; missing.value = false;
  try { c.value = await api('/service/cases/' + encodeURIComponent(id.value)); prio.value = c.value.priority; }
  catch (e) { if (e.status === 404) missing.value = true; else error.value = e; }
  finally { loading.value = false; }
}
onMounted(load);
watch(id, load);
const staff = ref([]);
onMounted(async () => { try { staff.value = (await api('/service/staff')).items || []; } catch { staff.value = []; } });

async function act(name, path, body, msg) {
  busy.value = name; actionError.value = null; notice.value = '';
  try { c.value = await api(`/service/cases/${encodeURIComponent(id.value)}/${path}`, {method: 'POST', body}); prio.value = c.value.priority; notice.value = msg; return true; }
  catch (e) { actionError.value = e; return false; }
  finally { busy.value = ''; }
}
async function changeStatus() { if (await act('status', 'status', {status: st.status, note: st.note}, `Status changed to ${statusLabel(st.status)}.`)) { st.status = ''; st.note = ''; } }
async function assign() { if (await act('assign', 'assign', {assignee_id: asg.to, note: asg.note}, 'Case assigned.')) { asg.to = ''; asg.note = ''; } }
async function handoff() { if (await act('handoff', 'handoff', {to_user_id: asg.to, note: asg.note}, 'Case handed off.')) { asg.to = ''; asg.note = ''; } }
async function escalate() { if (await act('esc', 'escalate', {level: esc.level, reason: esc.reason}, 'Escalated. Delivery is blocked until the escalation is resolved.')) esc.reason = ''; }
async function resolve() { if (await act('res', 'escalation/resolve', {resolution: esc.resolution}, 'Escalation resolved.')) esc.resolution = ''; }
async function requestInfo() { if (await act('info', 'request-info', {text: info.text}, 'Request sent to the client; the case now waits for their reply.')) info.text = ''; }
async function addNote() { if (await act('note', 'notes', {text: note.text, internal: note.internal}, note.internal ? 'Internal note added.' : 'Note added; the client can see it.')) note.text = ''; }
async function setPriority() { await act('prio', 'priority', {priority: prio.value}, 'Priority changed; the service target moved with it.'); }
async function attach() { if (await act('attach', 'attachments', {kind: att.kind, ref_id: att.ref.trim()}, 'Output attached to the case.')) att.ref = ''; }

async function openWorkspace() {
  setActing({org_id: c.value.client_org_id, org_name: c.value.client_org_name});
  try { await loadMe(); navigate('/records/workspace'); }
  catch (e) { setActing(null); actionError.value = e; await loadMe().catch(() => {}); }
}

const ctx = computed(() => c.value?.client_context || {});
const refOptions = computed(() => {
  if (att.kind === 'bundle') return (ctx.value.recent_bundles || []).map(b => ({id: b.id, label: `${b.id} · ${b.status} · ${b.total} registers`}));
  if (att.kind === 'workbench') return (ctx.value.workbench_returns || []).map(d => ({id: d.id, label: `${d.form_id} · ${d.period}`}));
  return [];
});
const can = computed(() => c.value?.can || {});
const work = computed(() => can.value.manage || can.value.work);
</script>

<template>
  <div class="r-case">
    <p class="r-small"><RLink :to="SVC.queue">← Service queue</RLink></p>
    <div v-if="missing" class="r-card r-empty"><strong>Case not found</strong>It may belong to another Karma team, or it is not assigned to you. Open a case from the <RLink :to="SVC.queue">service queue</RLink>.</div>
    <p v-else-if="loading && !c" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading the case…</p>
    <template v-else-if="c">
      <div class="r-page-head">
        <div><p class="r-eyebrow">{{ c.reference }} · {{ typeLabel(c.type) }}</p><h1>{{ c.title }}</h1>
          <p>{{ c.client_org_name }} · asked by {{ c.created_by_name }} on {{ day(c.created_at) }}</p></div>
        <div class="r-row r-case-badges">
          <span class="r-badge" :class="CASE_STATUS[c.status]?.cls" data-test="case-status">{{ statusLabel(c.status) }}</span>
          <span class="r-badge" :class="SLA[c.sla]?.cls">{{ SLA[c.sla]?.label }} · {{ day(c.due_at) }}</span>
          <span class="r-badge r-outline">{{ PRIORITY_LABEL[c.priority] }}</span>
          <span class="r-badge r-outline">Owner: {{ c.assignee_name || 'unassigned' }}</span>
        </div>
      </div>
      <ApiAlert :error="actionError" @dismiss="actionError = null" />
      <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
      <div v-if="c.escalation && !c.escalation.resolved_at" class="r-alert r-err" role="note"><span class="r-alert-icon" aria-hidden="true">!</span>
        <div><strong>Escalated to {{ c.escalation.level === 'policy_legal' ? 'policy / legal review' : 'the Karma service manager' }}</strong> by {{ c.escalation.raised_by_name }}: {{ c.escalation.reason }}. Delivery is blocked until it is resolved with evidence.</div></div>

      <div class="r-case-grid">
        <div class="r-stack">
          <section class="r-card" aria-labelledby="h-req"><h2 id="h-req">Request</h2>
            <p class="r-small r-case-notes">{{ c.notes }}</p>
            <dl class="r-facts">
              <div><dt>Location</dt><dd>{{ c.subject?.location_name || '—' }}</dd></div>
              <div><dt>Period</dt><dd>{{ c.subject?.period || '—' }}</dd></div>
            </dl>
          </section>

          <section class="r-card" aria-labelledby="h-ctx"><h2 id="h-ctx">Client context</h2>
            <template v-if="c.grant">
              <p class="r-small"><span class="r-badge r-ok">Access granted</span> {{ c.grant.scope === 'prepare' ? 'Prepare' : 'Read-only' }} access until {{ when(c.grant.expires_at) }}, granted by {{ c.grant.created_by_email }}<template v-if="c.grant.reason">: “{{ c.grant.reason }}”</template>.</p>
              <ul class="r-small">
                <li v-if="ctx.locations">Locations: {{ ctx.locations.join(', ') || 'none' }}</li>
                <li v-if="ctx.latest_dataset">Latest data: {{ ctx.latest_dataset.name }} ({{ ctx.latest_dataset.employees }} employees, {{ (ctx.latest_dataset.periods || []).join(', ') }})</li>
                <li>Bundles: {{ ctx.bundles ?? 0 }} · datasets: {{ ctx.datasets ?? 0 }}</li>
              </ul>
              <button v-if="can.enter_workspace" type="button" class="r-btn r-primary" @click="openWorkspace">Open client workspace</button>
              <p v-else class="r-xs r-muted">Only the assigned operator opens the client workspace.</p>
            </template>
            <template v-else>
              <p class="r-small"><span class="r-badge r-warn">No access</span> {{ ctx.grant_needed }}</p>
            </template>
          </section>

          <section class="r-card" aria-labelledby="h-att"><h2 id="h-att">Delivered outputs</h2>
            <ul v-if="c.attachments_list?.length" class="r-actions-list">
              <li v-for="x in c.attachments_list" :key="x.id"><span><strong>{{ ATTACH_KINDS[x.kind] || x.kind }}</strong> {{ x.label }}<br><span class="r-xs r-muted">added by {{ x.added_by }} · {{ when(x.added_at) }}<template v-if="x.sha256"> · sha256 {{ x.sha256.slice(0, 12) }}…</template></span></span></li>
            </ul>
            <p v-else class="r-small r-muted">Nothing attached yet. Prepare the output in the client workspace, then attach it here.</p>
            <form v-if="work && c.grant" class="r-form-grid r-section-sm" aria-label="Attach an output" @submit.prevent="attach">
              <label class="r-field"><span>Output</span><select v-model="att.kind"><option value="bundle">Register bundle</option><option value="workbench">Workbench return</option><option value="return_generation">Return file (calendar item id)</option></select></label>
              <label class="r-field"><span>Which one</span>
                <select v-if="refOptions.length" v-model="att.ref" aria-label="Which output"><option value="">Choose…</option><option v-for="o in refOptions" :key="o.id" :value="o.id">{{ o.label }}</option></select>
                <input v-else v-model="att.ref" aria-label="Output id" placeholder="id, e.g. ret_…" /></label>
              <div class="r-form-actions"><button type="submit" class="r-btn" :disabled="!att.ref || busy === 'attach'">Attach</button></div>
            </form>
          </section>

          <section class="r-card r-flush" aria-labelledby="h-tl"><div class="r-card-head"><h2 id="h-tl">Timeline</h2><span class="r-xs r-muted">Internal entries are never shown to the client</span></div>
            <ol class="r-case-tl">
              <li v-for="e in [...c.timeline].reverse()" :key="e.id" :class="{'r-int': e.internal}">
                <span class="r-xs r-muted">{{ when(e.at) }} · {{ e.actor_name }} ({{ e.side === 'client' ? 'client' : 'Karma' }})</span>
                <span v-if="e.internal" class="r-badge r-outline">Internal</span>
                <p class="r-small r-m0">{{ e.text }}</p>
              </li>
            </ol>
          </section>

          <section class="r-card" aria-labelledby="h-act"><h2 id="h-act">Work done in the client workspace</h2>
            <ul v-if="c.support_activity?.length" class="r-small r-case-activity"><li v-for="(x, i) in c.support_activity" :key="i">{{ when(x.at) }} — {{ x.summary }}</li></ul>
            <p v-else class="r-small r-muted">Nothing yet. Every request made under the client’s grant is listed here and in the client’s view, with the person’s name.</p>
          </section>
        </div>

        <aside class="r-stack" aria-label="Case actions">
          <section v-if="work" class="r-card"><h2>Status</h2>
            <form class="r-stack" aria-label="Change status" @submit.prevent="changeStatus">
              <label class="r-field"><span>Move to</span><select v-model="st.status"><option value="">Choose…</option><option v-for="s in c.next_statuses" :key="s" :value="s">{{ statusLabel(s) }}</option></select></label>
              <label class="r-field"><span>Note <small>optional; required to close without delivery</small></span><input v-model="st.note" maxlength="1000" /></label>
              <button type="submit" class="r-btn r-primary" :disabled="!st.status || busy === 'status'">Change status</button>
            </form>
            <p class="r-xs r-muted">Delivery needs an attached output, no open escalation and a check by someone other than the preparer (a Karma manager).</p>
          </section>

          <section v-if="work" class="r-card"><h2>Ask the client</h2>
            <form class="r-stack" aria-label="Request information from the client" @submit.prevent="requestInfo">
              <label class="r-field"><span>Message to the client</span><textarea v-model="info.text" rows="3" maxlength="4000"></textarea></label>
              <button type="submit" class="r-btn" :disabled="info.text.trim().length < 2 || busy === 'info'">Request information</button>
            </form>
          </section>

          <section v-if="work || can.manage" class="r-card"><h2>Owner</h2>
            <form class="r-stack" aria-label="Assign or hand off" @submit.prevent="can.manage ? assign() : handoff()">
              <label class="r-field"><span>{{ can.manage ? 'Assign to' : 'Hand off to' }}</span><select v-model="asg.to"><option value="">Choose…</option><option v-for="s in staff" :key="s.id" :value="s.id">{{ s.name }} ({{ s.role_label }})</option></select></label>
              <label class="r-field"><span>Handoff note {{ can.manage ? '(optional)' : '' }}</span><input v-model="asg.note" maxlength="500" /></label>
              <button type="submit" class="r-btn" :disabled="!asg.to || busy === 'assign' || busy === 'handoff'">{{ can.manage ? 'Assign' : 'Hand off' }}</button>
            </form>
            <ul v-if="c.handoffs?.length" class="r-xs r-muted r-section-sm"><li v-for="(h, i) in c.handoffs" :key="i">{{ when(h.at) }}: {{ h.from_name || 'unassigned' }} → {{ h.to_name }} by {{ h.by_name }}<template v-if="h.note"> — {{ h.note }}</template></li></ul>
          </section>

          <section v-if="can.manage" class="r-card"><h2>Priority</h2>
            <div class="r-row"><select v-model="prio" aria-label="Priority"><option v-for="p in PRIORITIES" :key="p" :value="p">{{ PRIORITY_LABEL[p] }}</option></select>
              <button type="button" class="r-btn r-sm" :disabled="prio === c.priority || busy === 'prio'" @click="setPriority">Set</button></div>
          </section>

          <section v-if="work" class="r-card"><h2>Escalation</h2>
            <form v-if="!c.escalation || c.escalation.resolved_at" class="r-stack" aria-label="Escalate" @submit.prevent="escalate">
              <label class="r-field"><span>Escalate to</span><select v-model="esc.level"><option value="manager">Karma service manager</option><option value="policy_legal">Policy / legal review</option></select></label>
              <label class="r-field"><span>Reason</span><input v-model="esc.reason" maxlength="1000" /></label>
              <button type="submit" class="r-btn r-danger" :disabled="esc.reason.trim().length < 2 || busy === 'esc'">Escalate</button>
            </form>
            <form v-else-if="can.manage" class="r-stack" aria-label="Resolve escalation" @submit.prevent="resolve">
              <label class="r-field"><span>Resolution and evidence</span><input v-model="esc.resolution" maxlength="1000" /></label>
              <button type="submit" class="r-btn" :disabled="esc.resolution.trim().length < 2 || busy === 'res'">Resolve escalation</button>
            </form>
            <p v-else class="r-small r-muted">Waiting for the manager to resolve it.</p>
          </section>

          <section v-if="work" class="r-card"><h2>Note</h2>
            <form class="r-stack" aria-label="Add a note" @submit.prevent="addNote">
              <label class="r-field"><span>Note</span><textarea v-model="note.text" rows="2" maxlength="4000"></textarea></label>
              <label class="r-check"><input v-model="note.internal" type="checkbox" /> Internal (Karma only)</label>
              <button type="submit" class="r-btn" :disabled="note.text.trim().length < 2 || busy === 'note'">Add note</button>
            </form>
          </section>
          <p class="r-xs r-muted">{{ c.target_note }}</p>
        </aside>
      </div>
    </template>
    <template v-else>
      <ApiAlert :error="error" @dismiss="error = null" />
      <button type="button" class="r-btn" @click="load">Try again</button>
    </template>
  </div>
</template>

<style>
.r-case-grid{display:grid;grid-template-columns:minmax(0,1fr) 340px;gap:16px;margin-top:16px;align-items:start}
@media (max-width:1000px){.r-case-grid{grid-template-columns:1fr}}
.r-case-badges{gap:8px}
.r-case-notes{white-space:pre-wrap}
.r-case-tl{list-style:none;margin:0;padding:0}
.r-case-tl li{padding:12px 18px;border-top:1px solid var(--r-rule)}
.r-case-tl li.r-int{background:#FBFAF6}
.r-case-activity{padding-left:1.2em}
.r-section-sm{margin-top:14px}
</style>

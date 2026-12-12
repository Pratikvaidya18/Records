<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-REP-02 Register viewer: binder tree (period → location → Act →
// register) with the generated PDF and the register's metadata.
import {ref, reactive, computed, onMounted, onUnmounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import {api, fmtTime, shortHash} from '../../ownerH.js';
import {P} from '../../nav.js';
import {actLabel} from '../../constants.js';
import {downloadFile, api as postApi, session} from '../../api.js';
import SignGate from '../../components/SignGate.vue';
const STATUS = {generated: {label: 'Generated', cls: 'r-ok'}, blocked: {label: 'Blocked', cls: 'r-err'}, skipped: {label: 'Skipped', cls: ''}};
const data = ref(null), error = ref(null), loading = ref(true), sel = ref(null), pdfUrl = ref(''), pdfErr = ref(null), pdfBusy = ref(false);
const f = reactive({q: '', status: '', act: '', location: ''});
onMounted(async () => { try { data.value = await api('/binder/tree'); } catch (e) { error.value = e; } finally { loading.value = false; } });
onUnmounted(() => { if (pdfUrl.value) URL.revokeObjectURL?.(pdfUrl.value); });
const match = r => (!f.q || (r.form_code + ' ' + r.title + ' ' + r.format_id).toLowerCase().includes(f.q.toLowerCase())) && (!f.status || r.status === f.status);
const tree = computed(() => (data.value?.periods || []).map(p => ({...p, locations: p.locations.filter(l => !f.location || l.location_id === f.location)
  .map(l => ({...l, acts: l.acts.filter(a => !f.act || a.act_code === f.act).map(a => ({...a, registers: a.registers.filter(match)})).filter(a => a.registers.length)})).filter(l => l.acts.length)})).filter(p => p.locations.length));
const acts = computed(() => [...new Set((data.value?.periods || []).flatMap(p => p.locations.flatMap(l => l.acts.map(a => a.act_code))))].sort());
const locs = computed(() => [...new Map((data.value?.periods || []).flatMap(p => p.locations.map(l => [l.location_id, l.location_name]))).entries()]);
async function open(p, l, a, r) {
  sel.value = {period: p.period, location: l.location_name, locationId: l.location_id, act: a.act_code, r};
  if (pdfUrl.value) { URL.revokeObjectURL?.(pdfUrl.value); pdfUrl.value = ''; }
  pdfErr.value = null;
  if (r.status !== 'generated') return;
  pdfBusy.value = true;
  try {
    const res = await api(`/bundles/${encodeURIComponent(r.bundle_id)}/items/${r.n}.pdf`, {raw: true, headers: {Accept: 'application/pdf'}});
    const blob = await res.blob();
    pdfUrl.value = URL.createObjectURL ? URL.createObjectURL(blob) : '';
  } catch (e) { pdfErr.value = e; } finally { pdfBusy.value = false; }
}
async function dl() { try { await downloadFile(`/bundles/${encodeURIComponent(sel.value.r.bundle_id)}/items/${sel.value.r.n}.pdf`, `${sel.value.r.form_code || 'register'}-${sel.value.period}.pdf`); } catch (e) { pdfErr.value = e; } }
const talk = reactive({notes: '', scope: 'this_place', sent: '', busy: false});
const clientSide = computed(() => session.user && !['karma', 'platform'].includes(session.org?.kind));
const payrollAct = computed(() => ['epf', 'pf', 'esi', 'esic'].includes(String(sel.value?.act || '').toLowerCase()));
async function raise(kind) {
  if (!sel.value || !clientSide.value) return;
  talk.busy = true; talk.sent = ''; pdfErr.value = null;
  const r = sel.value.r;
  const reach = {this_place: 'this place only', this_client: 'this company only', global: 'every company, if the vertical head adopts it'}[talk.scope];
  const notes = kind === 'excel_copy'
    ? `Please prepare an Excel copy of ${r.form_code || ''} ${r.title} for ${sel.value.location}, ${sel.value.period}. This is a request. The viewer downloads PDF only.`
    : `${talk.notes.trim()}\n\nSuggested reach: ${reach}. Place: ${sel.value.location}. Period: ${sel.value.period}. Format: ${r.format_id}.`;
  if (kind === 'format_discussion' && talk.notes.trim().length < 10) { talk.busy = false; pdfErr.value = {message: 'Describe the format issue in at least 10 characters.'}; return; }
  try {
    const subject = {period: sel.value.period, bundle_id: r.bundle_id};
    if (sel.value.locationId) subject.location_id = sel.value.locationId;
    await postApi('/service/requests', {method: 'POST', body: {type: kind, title: (kind === 'excel_copy' ? 'Excel copy: ' : 'Format: ') + (r.form_code || r.title), notes, subject}});
    talk.sent = kind === 'excel_copy' ? 'The Excel request was sent to Karma. It is not a download.' : 'The discussion was sent to the Karma vertical head.';
    if (kind === 'format_discussion') talk.notes = '';
  } catch (e) { pdfErr.value = e; }
  finally { talk.busy = false; }
}
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Records</p><h1>Register viewer</h1><p>The binder of generated registers by month, location and Act. The newest pack version is shown; locked versions are marked.</p></div>
      <RLink :to="P.repository" class="r-btn">Repository</RLink></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <section class="r-card" aria-label="Records this module does not produce">
      <h2 class="r-card-title">Not produced here</h2>
      <p class="r-small">An inspection pack from this screen is the register PDF for the month and the Act you choose. Records does not produce a PF or ESI challan, an electronic challan cum return, a dues-versus-paid reconciliation, a ledger, or a balance sheet.</p>
      <p class="r-small">Those belong to payroll compliance and to the accounts. The handoff to that module is not connected in this build. Nothing here is a filing or a payment.</p>
    </section>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading the binder…</p>
    <div v-else-if="!data?.periods?.length" class="r-card r-empty"><strong>No registers generated yet</strong>Generate a pack from a <RLink to="/records/workspace/runs/new/context">register run</RLink>.</div>
    <div v-else class="h-viewer">
      <nav class="r-card h-tree" aria-label="Binder tree">
        <label class="r-field"><span class="r-sr">Search</span><input v-model="f.q" type="search" placeholder="Search register name / Form ID / Act" aria-label="Search registers" /></label>
        <div class="h-tree-filters">
          <select v-model="f.status" aria-label="Status"><option value="">Any status</option><option v-for="(s, k) in STATUS" :key="k" :value="k">{{ s.label }}</option></select>
          <select v-model="f.act" aria-label="Act"><option value="">All Acts</option><option v-for="a in acts" :key="a" :value="a">{{ actLabel(a) }}</option></select>
          <select v-model="f.location" aria-label="Location"><option value="">All locations</option><option v-for="[id, n] in locs" :key="id" :value="id">{{ n }}</option></select>
        </div>
        <details v-for="p in tree" :key="p.period" open><summary><strong>{{ p.period }}</strong></summary>
          <details v-for="l in p.locations" :key="l.location_id" open class="h-tree-l"><summary>{{ l.location_name }} <span class="r-badge r-ok">{{ l.generated }}</span><span v-if="l.blocked" class="r-badge r-warn">{{ l.blocked }} not generated</span></summary>
            <details v-for="a in l.acts" :key="a.act_code" open class="h-tree-a"><summary>{{ actLabel(a.act_code) }} ({{ a.registers.length }})</summary>
              <ul class="h-tree-r"><li v-for="r in a.registers" :key="r.bundle_id + r.format_id"><button type="button" class="r-link-btn" :class="{active: sel?.r === r}" :aria-label="'Open ' + r.form_code + ' ' + r.title + ', ' + l.location_name + ', ' + p.period" @click="open(p, l, a, r)">{{ r.form_code }} {{ r.title }}</button> <span class="r-badge" :class="STATUS[r.status].cls">{{ STATUS[r.status].label }}</span><span v-if="r.locked" class="r-badge r-accent">Locked</span></li></ul>
            </details></details></details>
      </nav>
      <section class="r-card h-pdf" aria-label="Register">
        <p v-if="!sel" class="r-empty">Choose a register in the binder tree.</p>
        <template v-else>
          <h2 class="r-m0">{{ sel.r.form_code }} {{ sel.r.title }}</h2>
          <p class="r-small r-muted">{{ sel.location }} · {{ sel.period }} · {{ actLabel(sel.act) }}</p>
          <p v-if="sel.r.status !== 'generated'" class="r-alert r-warn">This register cannot be shown: {{ sel.r.reason || 'it was not generated' }}.</p>
          <ApiAlert :error="pdfErr" title="PDF not available." @dismiss="pdfErr = null" />
          <p v-if="pdfBusy" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading the PDF…</p>
          <template v-if="pdfUrl"><iframe :src="pdfUrl" class="h-frame" :title="'PDF of ' + sel.r.form_code"></iframe>
            <SignGate v-if="sel.r.pdf_sha256" :sha="sel.r.pdf_sha256" :label="(sel.r.form_code || 'Register') + ' ' + (sel.r.title || '')" @download="dl" />
            <div v-else class="h-row-actions"><button type="button" class="r-btn r-sm" @click="dl">Download unsigned draft</button></div>
          </template>
          <p v-if="clientSide && sel.r.status === 'generated'" class="r-row"><button type="button" class="r-btn r-sm" :disabled="talk.busy" @click="raise('excel_copy')">Ask for an Excel copy</button><span class="r-xs r-muted">Excel is a request to Karma, not a file from this screen.</span></p>
          <p class="r-xs r-muted">Viewing a register uses the same charging as downloading its bundle (once per bundle).</p>
        <p v-if="payrollAct" class="r-alert r-warn" role="note">This Act also needs the challan and the electronic return from payroll compliance. They are not in this register.</p>
        <form v-if="clientSide" class="r-stack" aria-label="Raise a format discussion" @submit.prevent="raise('format_discussion')">
          <h2 class="r-small">Raise a discussion</h2>
          <p class="r-xs r-muted">Anyone in the company can recommend a change. It goes to the Karma vertical head. They may keep it for this place, for this company, or adopt it for every company. A company user cannot edit the format.</p>
          <label class="r-field"><span>What should change</span><textarea v-model="talk.notes" rows="3" aria-label="What should change" required minlength="10"></textarea></label>
          <label class="r-field"><span>Suggested reach</span>
            <select v-model="talk.scope" aria-label="Suggested reach"><option value="this_place">This place only</option><option value="this_client">This company only</option><option value="global">Every company</option></select>
          </label>
          <button type="submit" class="r-btn r-sm" :disabled="talk.busy">Send to the vertical head</button>
          <p v-if="talk.sent" class="r-alert r-ok" role="status">{{ talk.sent }}</p>
        </form>
        <p v-else-if="session.user" class="r-xs r-muted">Format discussions are raised by the client. A Karma vertical head or a platform administrator acts on them in the service queue and in the register editor.</p>
        </template>
      </section>
      <aside v-if="sel" class="r-card h-meta" aria-label="Register metadata">
        <h2 class="r-small">Register</h2>
        <dl class="h-kv"><dt>Form</dt><dd>{{ sel.r.form_code }}</dd><dt>State scope</dt><dd>{{ sel.r.state_scope || '—' }}</dd><dt>Frequency</dt><dd>{{ sel.r.frequency || '—' }}</dd><dt>Maintained by</dt><dd>{{ sel.r.maintained_by || '—' }}</dd><dt>Retention</dt><dd>{{ sel.r.retention || '—' }}</dd></dl>
        <h2 class="r-small">Template</h2>
        <dl class="h-kv"><dt>Format</dt><dd class="r-mono r-xs">{{ sel.r.format_id }}</dd><dt>Regime</dt><dd>{{ sel.r.regime || '—' }}</dd></dl>
        <h2 class="r-small">Data readiness</h2>
        <p class="r-small">Domains: {{ (sel.r.data_domains || []).join(', ') || '—' }}</p>
        <p class="r-small">{{ sel.r.missing_count }} missing fact(s)</p>
        <ul v-if="sel.r.missing_by_binding" class="h-list r-xs"><li v-for="(n, k) in sel.r.missing_by_binding" :key="k">{{ k }}: {{ n }}</li></ul>
        <h2 class="r-small">Run</h2>
        <dl class="h-kv"><dt>Bundle</dt><dd><RLink :to="P.bundle(sel.r.bundle_id)" class="r-mono r-xs">{{ sel.r.bundle_id }}</RLink></dd><dt>Pack version</dt><dd>v{{ sel.r.pack_version }}{{ sel.r.locked ? ' (locked)' : '' }}</dd><dt>Pages</dt><dd>{{ sel.r.pages || '—' }}</dd><dt>PDF SHA-256</dt><dd class="r-mono r-xs">{{ shortHash(sel.r.pdf_sha256) }}</dd></dl>
      </aside>
    </div>
  </div>
</template>
<style>
.h-viewer{display:grid;grid-template-columns:300px minmax(0,1fr) 260px;gap:16px;align-items:start}
.h-tree{max-height:78vh;overflow:auto}
.h-tree summary{cursor:pointer;min-height:36px;display:flex;align-items:center;gap:6px;flex-wrap:wrap}
.h-tree-l{margin-left:10px}.h-tree-a{margin-left:10px}
.h-tree-r{list-style:none;margin:0 0 6px 8px;padding:0}.h-tree-r li{margin:4px 0;font-size:14px}
.h-tree-r .active{font-weight:700;text-decoration:underline}
.h-tree-filters{display:flex;flex-direction:column;gap:6px;margin:8px 0}
.h-frame{width:100%;height:66vh;border:1px solid var(--r-rule);border-radius:10px;margin:10px 0}
@media (max-width:1680px){.h-viewer{grid-template-columns:260px minmax(0,1fr)}.h-meta{grid-column:1/-1}.h-meta .h-kv{grid-template-columns:minmax(120px,30%) 1fr}}
@media (max-width:760px){.h-viewer{grid-template-columns:minmax(0,1fr)}.h-tree{max-height:none}}
</style>

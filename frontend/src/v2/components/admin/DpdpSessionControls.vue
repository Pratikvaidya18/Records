<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Admin Settings → DPDP & session controls (security.manage; shown beside
// Security & session flags on Processing operations):
//   - your sessions: GET /auth/sessions, POST /auth/sessions/revoke-all
//   - DPDP policy: GET/PUT /admin/dpdp-policy (retention days, erasure mode, DPO)
//   - data subject requests: GET /admin/dpdp/export?employee_code=…,
//     POST /admin/dpdp/erase {employee_code, confirm: "ERASE <code>"}
// Export and erasure are written to the audit log as dpdp.data_export and
// dpdp.data_erase. The parent mounts this only for security.manage holders,
// so nobody else makes (or sees a 403 from) these requests.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../ApiAlert.vue';
import {api} from '../../api.js';
import {when, useLoader, fieldErrors} from './adminUi.js';

const sessions = useLoader(() => api('/auth/sessions'));
const policy = useLoader(() => api('/admin/dpdp-policy'));
const err = ref(null);
const notice = ref('');
const busy = ref('');
const form = ref({payroll_retention_days: 0, register_retention_days: 0, dpo_email: ''});
const code = ref('');
const confirmText = ref('');
const erased = ref(null);

const fill = d => { if (d?.policy) form.value = {payroll_retention_days: d.policy.payroll_retention_days, register_retention_days: d.policy.register_retention_days, dpo_email: d.policy.dpo_email || ''}; };
onMounted(async () => { await Promise.all([sessions.run(), policy.run()]); fill(policy.data.value); });

const others = computed(() => (sessions.data.value?.sessions || []).filter(s => !s.current).length);
const fe = computed(() => fieldErrors(err.value));
const codeOk = computed(() => code.value.trim().length > 0);
const phrase = computed(() => 'ERASE ' + code.value.trim());

async function run(key, fn, done) {
  err.value = null; notice.value = ''; busy.value = key;
  try { await fn(); if (done) notice.value = done; }
  catch (e) { err.value = e; }
  finally { busy.value = ''; }
}
const revokeOthers = () => run('revoke', async () => {
  const r = await api('/auth/sessions/revoke-all', {method: 'POST', body: {}});
  await sessions.run();
  notice.value = r.revoked ? `Signed out ${r.revoked} other session${r.revoked === 1 ? '' : 's'}.` : 'No other sessions were signed in.';
});
const savePolicy = () => run('policy', async () => {
  policy.data.value = await api('/admin/dpdp-policy', {method: 'PUT', body: {
    payroll_retention_days: Number(form.value.payroll_retention_days), register_retention_days: Number(form.value.register_retention_days), dpo_email: form.value.dpo_email}});
  fill(policy.data.value);
}, 'DPDP policy saved.');
const exportData = () => run('export', async () => {
  const c = code.value.trim();
  const d = await api('/admin/dpdp/export?employee_code=' + encodeURIComponent(c));
  const url = URL.createObjectURL(new Blob([JSON.stringify(d, null, 2)], {type: 'application/json'}));
  const a = document.createElement('a');
  a.href = url; a.download = `dpdp-export-${d.subject_ref || 'employee'}.json`; a.rel = 'noopener';
  document.body.appendChild(a); a.click(); a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 30000);
  notice.value = `Exported ${d.counts?.datasets ?? 0} dataset(s) and ${d.counts?.wage_rows ?? 0} wage row(s). The export is in the audit log.`;
});
const erase = () => run('erase', async () => {
  const r = await api('/admin/dpdp/erase', {method: 'POST', body: {employee_code: code.value.trim(), confirm: confirmText.value.trim()}});
  erased.value = r; confirmText.value = '';
  notice.value = `Anonymised as ${r.pseudonym}: ${r.counts.employee_records} employee record(s), ${r.counts.wage_rows} wage row(s) re-keyed; wage figures unchanged.`;
});
</script>

<template>
  <section class="r-card r-flush r-section" aria-labelledby="dpdp-h" data-test="dpdp-session-controls">
    <div class="r-card-head"><h2 id="dpdp-h">DPDP &amp; session controls</h2></div>
    <ApiAlert :error="err || sessions.error.value || policy.error.value" @dismiss="err = null" />
    <p v-if="notice" class="r-alert r-ok" role="status" data-test="dpdp-notice">{{ notice }}</p>

    <div class="r-adm-pad" data-test="my-sessions">
      <h3>Your sessions</h3>
      <table v-if="sessions.data.value" class="r-table r-small">
        <thead><tr><th>Device</th><th>Network</th><th>Signed in</th><th>Last seen</th></tr></thead>
        <tbody>
          <tr v-for="s in sessions.data.value.sessions" :key="s.id" :data-test="'session-' + s.id">
            <td>{{ s.device }} <span v-if="s.current" class="r-badge r-ok">This session</span></td>
            <td>{{ s.ip_prefix || '—' }}</td><td>{{ when(s.created_at) }}</td><td>{{ when(s.last_seen_at) }}</td>
          </tr>
        </tbody>
      </table>
      <div class="r-form-actions"><button type="button" class="r-btn r-sm" data-test="revoke-others" :disabled="!!busy || !others" @click="revokeOthers">Sign out all other sessions</button></div>
    </div>

    <form v-if="policy.data.value" class="r-adm-pad r-section-sm" data-test="dpdp-policy" @submit.prevent="savePolicy">
      <h3>DPDP retention policy</h3>
      <p class="r-xs r-muted">{{ policy.data.value.note }}<template v-if="policy.data.value.legal_hold"> This organisation is on legal hold: erasure is suspended.</template></p>
      <div class="r-row">
        <label class="r-field"><span>Payroll data (days)</span>
          <input v-model="form.payroll_retention_days" type="number" data-test="dpdp-payroll-days" :min="policy.data.value.min_retention_days" :max="policy.data.value.max_retention_days" />
          <small v-if="fe.payroll_retention_days" class="r-err-text">{{ fe.payroll_retention_days }}</small></label>
        <label class="r-field"><span>Statutory registers (days)</span>
          <input v-model="form.register_retention_days" type="number" data-test="dpdp-register-days" :min="policy.data.value.min_retention_days" :max="policy.data.value.max_retention_days" />
          <small v-if="fe.register_retention_days" class="r-err-text">{{ fe.register_retention_days }}</small></label>
        <label class="r-field"><span>Data Protection Officer email</span>
          <input v-model="form.dpo_email" type="email" data-test="dpdp-dpo" placeholder="dpo@company.com" />
          <small v-if="fe.dpo_email" class="r-err-text">{{ fe.dpo_email }}</small></label>
      </div>
      <p class="r-xs r-muted">Erasure mode: anonymise. <template v-if="policy.data.value.policy.updated_by">Last changed by {{ policy.data.value.policy.updated_by }} on {{ when(policy.data.value.policy.updated_at) }}.</template></p>
      <div class="r-form-actions"><button type="submit" class="r-btn r-sm r-primary" data-test="dpdp-save" :disabled="!!busy">Save policy</button></div>
    </form>

    <div class="r-adm-pad r-section-sm" data-test="dpdp-rights">
      <h3>Employee data requests</h3>
      <p class="r-xs r-muted">Export everything stored about one employee, or anonymise their personal details. Both are recorded in the audit log.</p>
      <label class="r-field"><span>Employee code</span><input v-model="code" data-test="dpdp-code" maxlength="64" /></label>
      <div class="r-form-actions">
        <button type="button" class="r-btn r-sm" data-test="dpdp-export" :disabled="!!busy || !codeOk" @click="exportData">Export data (JSON)</button>
      </div>
      <label class="r-field r-section-sm"><span>To erase, type <code>{{ phrase }}</code></span><input v-model="confirmText" data-test="dpdp-confirm" /></label>
      <div class="r-form-actions">
        <button type="button" class="r-btn r-sm r-danger" data-test="dpdp-erase" :disabled="!!busy || !codeOk || confirmText.trim() !== phrase" @click="erase">Anonymise employee</button>
      </div>
    </div>
  </section>
</template>

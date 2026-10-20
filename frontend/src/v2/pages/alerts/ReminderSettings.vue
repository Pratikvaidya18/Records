<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-CAL-02 Reminder settings: the organisation's rules (lead times,
// overdue and escalation, quiet hours, channels, recipients by role, practice
// dates), editable by administrators, and every member's own channel opt-in.
import {ref, reactive, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {AP} from '../../alerts.js';

const data = ref(null), error = ref(null), saved = ref(''), prefSaved = ref('');
const form = reactive({lead: '', overdue_daily: true, escalate_after_days: 3, quiet_start: '', quiet_end: '', timezone: 'Asia/Kolkata',
  channels: {in_app: true, email: false, whatsapp: false}, kinds: {}, escalate_roles: [], register_due_day: 10, payroll_upload_day: 5, licence_lead_days: 30,
  priority: {urgency: 0.4, exposure: 0.25, readiness: 0.25, mode: 0.1, horizon_days: 30}});
const prefs = reactive({email: false, whatsapp: false, phone: '', language: 'en', opt_out: {}});
const prefView = ref(null);

function fill(s) {
  Object.assign(form, {lead: (s.lead_days || []).join(', '), overdue_daily: s.overdue_daily, escalate_after_days: s.escalate_after_days, quiet_start: s.quiet_start, quiet_end: s.quiet_end,
    timezone: s.timezone, channels: {...s.channels}, escalate_roles: [...(s.escalate_roles || [])], register_due_day: s.register_due_day, payroll_upload_day: s.payroll_upload_day,
    licence_lead_days: s.licence_lead_days, priority: {...(s.priority || form.priority)}, kinds: Object.fromEntries(Object.entries(s.kinds || {}).map(([k, v]) => [k, {enabled: v.enabled, roles: [...(v.roles || [])]}]))});
}
async function load() {
  error.value = null;
  try {
    const [d, p] = await Promise.all([api('/alerts/settings'), api('/alerts/preferences')]);
    data.value = d; fill(d.settings);
    prefView.value = p.preferences; Object.assign(prefs, {email: p.preferences.email, whatsapp: p.preferences.whatsapp, phone: '', language: p.preferences.language, opt_out: {...p.preferences.opt_out}});
  } catch (e) { error.value = e; }
}
onMounted(load);

async function save() {
  saved.value = ''; error.value = null;
  const lead = form.lead.split(/[,\s]+/).filter(Boolean).map(Number);
  const body = {lead_days: lead, overdue_daily: form.overdue_daily, escalate_after_days: Number(form.escalate_after_days), escalate_roles: form.escalate_roles,
    quiet_start: form.quiet_start, quiet_end: form.quiet_end, timezone: form.timezone, channels: form.channels, kinds: form.kinds,
    register_due_day: Number(form.register_due_day), payroll_upload_day: Number(form.payroll_upload_day), licence_lead_days: Number(form.licence_lead_days),
    priority: Object.fromEntries(Object.entries(form.priority).map(([k, v]) => [k, Number(v)]))};
  try { const r = await api('/alerts/settings', {method: 'PUT', body}); fill(r.settings); data.value.settings = r.settings; saved.value = `Saved as version ${r.settings.version}.`; }
  catch (e) { error.value = e; }
}
async function savePrefs() {
  prefSaved.value = ''; error.value = null;
  const body = {email: prefs.email, whatsapp: prefs.whatsapp, language: prefs.language, opt_out: prefs.opt_out};
  if (prefs.phone.trim()) body.phone = prefs.phone.trim();
  try { const r = await api('/alerts/preferences', {method: 'PUT', body}); prefView.value = r.preferences; prefs.phone = ''; prefSaved.value = 'Your preferences are saved.'; }
  catch (e) { error.value = e; }
}
function toggleRole(list, id) { const i = list.indexOf(id); if (i < 0) list.push(id); else list.splice(i, 1); }
</script>

<template>
  <div class="n-set">
    <div class="r-page-head"><div><p class="r-eyebrow">Settings</p><h1>Reminder settings</h1>
      <p>When and to whom Records sends reminders about returns, registers, licences, notices and missing data. {{ data?.note }}</p></div>
      <div class="n-actions"><RLink :to="AP.calendar" class="r-btn">Compliance calendar</RLink><RLink v-if="can('alerts.outbox')" :to="AP.outbox" class="r-btn">Outbox</RLink></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="!data && !error" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-if="data">
      <section class="r-card r-section" aria-labelledby="n-ch"><h2 id="n-ch">Channels</h2>
        <ul class="n-ch"><li v-for="c in data.channels" :key="c.channel" :data-test="'channel-' + c.channel"><strong>{{ c.label }}</strong> <span class="r-badge" :class="c.mode === 'live' ? 'r-ok' : 'r-warn'">{{ c.mode === 'live' ? 'Live' : 'Outbox mode' }}</span><span class="r-xs r-muted"> {{ c.note }}</span></li></ul>
      </section>

      <form class="r-card r-section" aria-labelledby="n-org" @submit.prevent="save">
        <h2 id="n-org">Organisation rules <span v-if="data.settings.version" class="r-xs r-muted">version {{ data.settings.version }}</span></h2>
        <p v-if="!data.can_configure" class="r-small r-muted">Only administrators change these rules.</p>
        <fieldset :disabled="!data.can_configure" class="n-grid">
          <label>Lead times (days before the due date; 0 is the due day)<input v-model="form.lead" type="text" aria-label="Lead times" placeholder="7, 3, 1, 0"></label>
          <label class="n-check"><input v-model="form.overdue_daily" type="checkbox" aria-label="Remind daily while overdue"> Remind daily while overdue</label>
          <label>Escalate after (days overdue; 0 never)<input v-model="form.escalate_after_days" type="number" min="0" max="60" aria-label="Escalate after days"></label>
          <label>Licence first reminder (days before expiry)<input v-model="form.licence_lead_days" type="number" min="0" max="180" aria-label="Licence lead days"></label>
          <label>Quiet hours start<input v-model="form.quiet_start" type="time" aria-label="Quiet hours start"></label>
          <label>Quiet hours end<input v-model="form.quiet_end" type="time" aria-label="Quiet hours end"></label>
          <label>Registers due on day<input v-model="form.register_due_day" type="number" min="1" max="28" aria-label="Register due day"></label>
          <label>Payroll upload due on day<input v-model="form.payroll_upload_day" type="number" min="1" max="28" aria-label="Payroll upload day"></label>
          <p class="r-xs r-muted n-wide">Quiet hours hold email and WhatsApp until they end; in-app reminders still appear. Register and payroll days are of the month after the wage period: practice defaults, not statutory dates.</p>
          <div class="n-wide"><span class="n-lbl">Return priority weights (0 to 1; the same score orders the returns queue)</span>
            <label v-for="k in ['urgency', 'exposure', 'readiness', 'mode']" :key="k" class="n-check">{{ k }} <input v-model="form.priority[k]" type="number" step="0.05" min="0" max="1" :aria-label="'Priority weight ' + k" class="n-num"></label>
            <label class="n-check">horizon (days) <input v-model="form.priority.horizon_days" type="number" min="1" max="120" aria-label="Priority horizon days" class="n-num"></label></div>
          <div class="n-wide"><span class="n-lbl">Channels for the organisation</span>
            <label class="n-check"><input v-model="form.channels.in_app" type="checkbox" aria-label="In-app"> In-app</label>
            <label class="n-check"><input v-model="form.channels.email" type="checkbox" aria-label="Email (outbox)"> Email (outbox)</label>
            <label class="n-check"><input v-model="form.channels.whatsapp" type="checkbox" aria-label="WhatsApp (outbox)"> WhatsApp (outbox)</label></div>
          <div class="n-wide"><span class="n-lbl">Escalate to (empty: administrators)</span>
            <label v-for="r in data.roles" :key="r.id" class="n-check"><input type="checkbox" :checked="form.escalate_roles.includes(r.id)" :aria-label="'Escalate to ' + r.label" @change="toggleRole(form.escalate_roles, r.id)"> {{ r.label }}</label></div>
        </fieldset>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Reminder types">
          <table class="r-table"><thead><tr><th scope="col">Reminder</th><th scope="col">On</th><th scope="col">Recipients by role (empty: administrators)</th></tr></thead>
            <tbody><tr v-for="(label, k) in data.kinds" :key="k"><td>{{ label }}</td>
              <td><input v-if="form.kinds[k]" v-model="form.kinds[k].enabled" type="checkbox" :disabled="!data.can_configure" :aria-label="label + ' on'"></td>
              <td class="n-roles"><label v-for="r in data.roles" :key="r.id" class="n-check r-xs"><input type="checkbox" :disabled="!data.can_configure || !form.kinds[k]" :checked="form.kinds[k]?.roles.includes(r.id)" :aria-label="label + ': ' + r.label" @change="toggleRole(form.kinds[k].roles, r.id)"> {{ r.label }}</label></td></tr></tbody></table>
        </div>
        <p class="r-xs r-muted">Missing-information requests and tasks always go to the person who owes the answer; location users hear only about their locations.</p>
        <div class="n-actions"><button v-if="data.can_configure" type="submit" class="r-btn r-primary">Save rules</button><span v-if="saved" class="r-small" role="status" data-test="settings-saved">{{ saved }}</span></div>
      </form>

      <form class="r-card r-section" aria-labelledby="n-me" @submit.prevent="savePrefs">
        <h2 id="n-me">My reminders</h2>
        <p class="r-small">Choose how you receive reminders. Email goes to {{ prefView?.email_masked }}. WhatsApp messages carry no salary figures or employee details: they link into Records.</p>
        <div class="n-grid">
          <label class="n-check"><input v-model="prefs.email" type="checkbox" aria-label="Email me"> Email me</label>
          <label class="n-check"><input v-model="prefs.whatsapp" type="checkbox" aria-label="WhatsApp me"> WhatsApp me</label>
          <label>Mobile for WhatsApp <span v-if="prefView?.has_phone" class="r-xs r-muted">(saved: {{ prefView.phone_masked }})</span><input v-model="prefs.phone" type="tel" autocomplete="tel" placeholder="+91…" aria-label="Mobile number"></label>
          <label>Language<select v-model="prefs.language" aria-label="Language"><option value="en">English</option><option value="hi">हिन्दी (Hindi)</option></select></label>
          <div class="n-wide"><span class="n-lbl">Turn off</span>
            <label v-for="(label, k) in data.kinds" :key="k" class="n-check r-xs"><input v-model="prefs.opt_out[k]" type="checkbox" :aria-label="'Turn off ' + label"> {{ label }}</label></div>
        </div>
        <div class="n-actions"><button v-if="can('alerts.subscribe')" type="submit" class="r-btn r-primary">Save my preferences</button><span v-if="prefSaved" class="r-small" role="status" data-test="prefs-saved">{{ prefSaved }}</span></div>
      </form>
    </template>
  </div>
</template>

<style scoped>
.n-actions { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; margin-top: 8px; }
.n-ch { list-style: none; padding: 0; margin: 0; display: grid; gap: 6px; }
.n-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 12px 16px; border: 0; padding: 0; margin: 0 0 12px; min-width: 0; }
.n-grid label { display: flex; flex-direction: column; gap: 4px; font-size: 0.85rem; }
.n-grid .n-check, .n-check { flex-direction: row; align-items: center; gap: 6px; display: inline-flex; margin-right: 12px; }
.n-wide { grid-column: 1 / -1; }
.n-lbl { display: block; font-weight: 600; font-size: 0.85rem; margin-bottom: 4px; }
.n-roles { min-width: 16rem; }
.n-num { width: 5.5rem; }
input[type=text], input[type=number], input[type=tel], input[type=time], select { max-width: 100%; }
</style>

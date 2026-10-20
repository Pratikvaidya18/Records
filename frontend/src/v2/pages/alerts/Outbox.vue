<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-CAL-03 Outbox: email and WhatsApp reminders rendered in outbox mode.
// Nothing listed here has been sent; addresses are masked.
import {ref, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {AP} from '../../alerts.js';

const data = ref(null), runs = ref(null), error = ref(null), channel = ref(''), open = ref(''), offset = ref(0);
async function load() {
  error.value = null;
  try {
    const q = new URLSearchParams({limit: '50', offset: String(offset.value)});
    if (channel.value) q.set('channel', channel.value);
    [data.value, runs.value] = await Promise.all([api('/alerts/outbox?' + q), api('/alerts/runs')]);
  } catch (e) { error.value = e; }
}
onMounted(load);
const fmt = s => { const d = new Date(s); return isNaN(d) ? s : d.toLocaleString('en-IN', {day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit'}); };
function page(n) { offset.value = Math.max(0, n); load(); }
async function runNow() { try { await api('/reminders/run', {method: 'POST', body: {}}); offset.value = 0; await load(); } catch (e) { error.value = e; } }
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Settings</p><h1>Outbox</h1>
      <p>Email and WhatsApp reminders as they would be sent. <strong>Nothing here has been sent:</strong> no provider is approved yet, so each message reads “not sent — channel not configured”.</p></div>
      <div class="n-actions"><RLink :to="AP.settings" class="r-btn">Reminder settings</RLink><button v-if="can('alerts.run')" type="button" class="r-btn r-primary" @click="runNow">Run reminders now</button></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="!data && !error" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-if="data">
      <div class="n-tabs" role="group" aria-label="Channel">
        <button v-for="c in [['', 'All'], ['email', 'Email'], ['whatsapp', 'WhatsApp']]" :key="c[0]" type="button" class="r-btn r-sm" :class="{'r-primary': channel === c[0]}" :aria-pressed="channel === c[0]" @click="channel = c[0]; offset = 0; load()">{{ c[1] }}<template v-if="c[0]"> ({{ data.counts[c[0]] || 0 }})</template></button>
      </div>
      <p v-if="!data.items.length" class="r-empty r-card" data-test="outbox-empty">The outbox is empty. Turn on email or WhatsApp in Reminder settings and opt in under My reminders; the next run renders messages here.</p>
      <ul v-else class="n-ob">
        <li v-for="m in data.items" :key="m.id" class="r-card n-msg" data-test="outbox-item">
          <div class="n-msg-top">
            <span class="r-badge">{{ m.channel === 'email' ? 'Email' : 'WhatsApp' }}</span>
            <span class="r-badge r-warn" data-test="outbox-status">{{ m.status_label }}</span>
            <span class="r-xs r-muted">{{ fmt(m.created_at) }} · to {{ m.to_name }} ({{ m.to_masked }}) · {{ m.language === 'hi' ? 'Hindi' : 'English' }}</span>
          </div>
          <p class="n-subj"><strong>{{ m.subject || m.template }}</strong></p>
          <button type="button" class="r-link-btn r-xs" :aria-expanded="open === m.id" @click="open = open === m.id ? '' : m.id">{{ open === m.id ? 'Hide message' : 'Show message' }}</button>
          <template v-if="open === m.id">
            <pre class="n-body">{{ m.body }}</pre>
            <p v-if="m.variables?.length" class="r-xs r-muted">Template {{ m.template }} · variables: {{ m.variables.join(' | ') }}</p>
          </template>
        </li>
      </ul>
      <div class="n-actions"><button v-if="offset > 0" type="button" class="r-btn r-sm" @click="page(offset - 50)">Newer</button><button v-if="data.next_offset" type="button" class="r-btn r-sm" @click="page(data.next_offset)">Older</button></div>
      <section v-if="runs" class="r-card r-section" aria-labelledby="n-runs"><h2 id="n-runs">Runs</h2>
        <p class="r-xs r-muted">{{ runs.scheduler.enabled ? 'Scheduler on (' + runs.scheduler.interval + ').' : 'Scheduler off: reminders run when an administrator runs them.' }} {{ runs.scheduler.note }}</p>
        <p v-if="!runs.items.length" class="r-small r-muted">No runs yet.</p>
        <ul v-else class="n-runs r-small"><li v-for="r in runs.items.slice(0, 10)" :key="r.id">{{ fmt(r.at) }} · {{ r.by === 'scheduler' ? 'scheduler' : 'manual' }} · in-app {{ r.counts.in_app || 0 }}, email {{ r.counts.email || 0 }}, WhatsApp {{ r.counts.whatsapp || 0 }}<template v-if="r.deferred_quiet_hours"> · {{ r.deferred_quiet_hours }} held for quiet hours</template></li></ul>
      </section>
      <p class="r-xs r-muted">{{ data.note }}</p>
    </template>
  </div>
</template>

<style scoped>
.n-actions { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; margin: 8px 0; }
.n-tabs { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 12px; }
.n-ob { list-style: none; padding: 0; margin: 0; display: grid; gap: 10px; }
.n-msg { padding: 12px 16px; }
.n-msg-top { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
.n-subj { margin: 6px 0 2px; overflow-wrap: anywhere; }
.n-body { white-space: pre-wrap; overflow-wrap: anywhere; font-size: 0.8rem; background: var(--r-surface-2, #f6f7f9); padding: 8px; border-radius: 6px; margin: 6px 0; }
.n-runs { margin: 0; padding-left: 18px; }
</style>

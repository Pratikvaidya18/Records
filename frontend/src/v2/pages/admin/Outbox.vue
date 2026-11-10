<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-OUTBOX-01 Outbox: every email and WhatsApp message Records rendered for
// this organisation (reminders, chases), with its delivery status. Until a
// provider is approved and configured nothing here is sent: the outbox is
// the record of what would go out. Administrators can run the reminder
// rules now (POST /reminders/run) and the repeat chasers now
// (POST /chases/run); both only queue messages here unless email is live.
import {computed, onMounted, ref, watch} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';

const data = ref(null);
const runs = ref(null);
const chaseInfo = ref(null);
const error = ref(null);
const notice = ref('');
const busy = ref(false);
const channel = ref('');
const status = ref('');
const offset = ref(0);
const open = ref('');
const LIMIT = 50;

const STATUS = [
  ['', 'Any status'],
  ['not_sent_channel_not_configured', 'Not sent (channel not configured)'],
  ['sent', 'Sent'],
  ['failed', 'Failed'],
];

async function load() {
  error.value = null;
  const q = new URLSearchParams({limit: String(LIMIT), offset: String(offset.value)});
  if (channel.value) q.set('channel', channel.value);
  if (status.value) q.set('status', status.value);
  try {
    const [o, r, c] = await Promise.all([
      api('/alerts/outbox?' + q.toString()),
      api('/alerts/runs').catch(() => null),
      can('collection.read') ? api('/chases/scheduler').catch(() => null) : Promise.resolve(null),
    ]);
    data.value = o; runs.value = r; chaseInfo.value = c;
  } catch (e) { error.value = e; }
}
onMounted(load);
watch([channel, status], () => { offset.value = 0; load(); });

const items = computed(() => data.value?.items || []);
const when = t => t ? new Date(t).toLocaleString() : '';

async function runReminders() {
  busy.value = true; error.value = null; notice.value = '';
  try {
    const r = await api('/reminders/run', {method: 'POST'});
    const counts = Object.entries(r.run?.counts || {}).map(([k, v]) => `${k} ${v}`).join(', ');
    notice.value = 'Reminder rules ran' + (counts ? ': ' + counts : '') + '. ' + (r.note || '');
    await load();
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
async function runChases() {
  busy.value = true; error.value = null; notice.value = '';
  try {
    const r = await api('/chases/run', {method: 'POST'});
    notice.value = `Repeat chasers ran: ${r.queued || 0} chase(s) queued; ${(r.series || []).length} series checked. ${r.email?.note || ''}`;
    await load();
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
function page(d) { offset.value = Math.max(0, offset.value + d * LIMIT); load(); }
</script>

<template>
  <div>
    <div class="r-page-head">
      <div>
        <p class="r-eyebrow">Alerts</p>
        <h1>Outbox</h1>
        <p>{{ data?.note || 'Every email and WhatsApp message Records prepared for this organisation, and whether it was sent.' }}</p>
      </div>
      <div class="r-row">
        <button v-if="can('alerts.run')" type="button" class="r-btn" data-test="outbox-run-reminders" :disabled="busy" @click="runReminders">Run reminders now</button>
        <button v-if="can('collection.write')" type="button" class="r-btn" data-test="outbox-run-chases" :disabled="busy" @click="runChases">Run repeat chasers now</button>
      </div>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>

    <section v-if="data?.channels" class="r-card" aria-label="Channels">
      <h2>Channels</h2>
      <ul class="r-small">
        <li v-for="c in data.channels" :key="c.channel"><strong>{{ c.label }}</strong>: {{ c.mode === 'live' ? 'live' : 'outbox only, not sent' }}<template v-if="data.counts?.[c.channel]"> · {{ data.counts[c.channel] }} message(s)</template></li>
      </ul>
      <p v-if="runs?.scheduler" class="r-xs r-muted">Reminder scheduler: {{ runs.scheduler.enabled ? 'on, every ' + runs.scheduler.interval : 'off' }}. {{ runs.scheduler.note }}</p>
      <p v-if="chaseInfo?.scheduler" class="r-xs r-muted" data-test="outbox-chase-scheduler">Repeat chasers: {{ chaseInfo.scheduler.enabled ? 'on, every ' + chaseInfo.scheduler.interval : 'off' }}. {{ chaseInfo.scheduler.note }}</p>
    </section>

    <section class="r-card r-section" aria-label="Messages">
      <div class="r-row">
        <label class="r-field"><span>Channel</span>
          <select v-model="channel" aria-label="Channel" data-test="outbox-channel">
            <option value="">Email and WhatsApp</option>
            <option value="email">Email</option>
            <option value="whatsapp">WhatsApp</option>
          </select>
        </label>
        <label class="r-field"><span>Status</span>
          <select v-model="status" aria-label="Status" data-test="outbox-status">
            <option v-for="[v, l] in STATUS" :key="v" :value="v">{{ l }}</option>
          </select>
        </label>
      </div>
      <p v-if="data && !items.length" class="r-small r-muted" data-test="outbox-empty">Nothing in the outbox for this filter.</p>
      <div v-else-if="items.length" class="r-table-wrap" tabindex="0" role="region" aria-label="Outbox messages">
        <table class="r-table" data-test="outbox-table">
          <thead><tr><th>When</th><th>Channel</th><th>Type</th><th>To</th><th>Subject</th><th>Status</th><th></th></tr></thead>
          <tbody>
            <template v-for="m in items" :key="m.id">
              <tr>
                <td>{{ when(m.created_at) }}</td>
                <td>{{ m.channel }}</td>
                <td>{{ m.message_type }}<template v-if="m.stage"> · {{ m.stage }}</template></td>
                <td>{{ m.to_name }} <span class="r-xs r-muted">{{ m.to_masked }}</span></td>
                <td>{{ m.subject || m.template }}</td>
                <td><span class="r-badge" :class="m.status === 'sent' ? 'r-ok' : m.status === 'failed' ? 'r-err' : 'r-outline'">{{ m.status_label || m.status }}</span><div v-if="m.error" class="r-xs r-err-text">{{ m.error }}</div></td>
                <td><button type="button" class="r-link-btn r-xs" :aria-expanded="open === m.id" @click="open = open === m.id ? '' : m.id">{{ open === m.id ? 'Hide' : 'Show' }} message</button></td>
              </tr>
              <tr v-if="open === m.id"><td colspan="7"><pre class="r-small" style="white-space:pre-wrap">{{ m.body }}</pre></td></tr>
            </template>
          </tbody>
        </table>
      </div>
      <div v-if="data && (offset > 0 || data.next_offset)" class="r-row r-section-sm">
        <button type="button" class="r-btn r-sm" :disabled="offset === 0" @click="page(-1)">Newer</button>
        <span class="r-xs r-muted">{{ offset + 1 }}–{{ offset + items.length }} of {{ data.total }}</span>
        <button type="button" class="r-btn r-sm" :disabled="!data.next_offset" @click="page(1)">Older</button>
      </div>
    </section>

    <section v-if="runs?.items?.length" class="r-card r-section" aria-label="Reminder runs">
      <h2>Recent reminder runs</h2>
      <ul class="r-small">
        <li v-for="r in runs.items.slice(0, 10)" :key="r.id">{{ when(r.at) }} · {{ r.by === 'scheduler' ? 'scheduler' : 'run by hand' }} · {{ Object.entries(r.counts || {}).map(([k, v]) => k + ' ' + v).join(', ') || 'nothing due' }}</li>
      </ul>
    </section>
  </div>
</template>

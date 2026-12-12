<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// MySpace card for the managed service (phase 2 C): send a request to Karma
// (POST /service/requests) or list the status of your requests.
import {reactive, ref} from 'vue';
import RLink from './RLink.vue';
import ApiAlert from './ApiAlert.vue';
import {api} from '../api.js';
import {SERVICE_TYPES, CASE_STATUS, statusLabel} from '../managed.js';

const props = defineProps({card: {type: Object, required: true}, uid: {type: String, required: true}});
const emit = defineEmits(['note']);
const f = reactive({type: 'prepare_returns', notes: ''});
const sent = ref('');
const busy = ref(false);
const error = ref(null);
async function send() {
  busy.value = true; error.value = null;
  try {
    const r = await api('/service/requests', {method: 'POST', body: {type: f.type, notes: f.notes}});
    sent.value = `Request ${r.reference} sent to Karma (status: ${statusLabel(r.status)}).`;
    emit('note', sent.value);
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
</script>

<template>
  <div class="r-cc-service">
    <form v-if="card.mode === 'new' && !sent" class="r-stack" :aria-label="'Request help from Karma ' + uid" @submit.prevent="send">
      <label class="r-field"><span>What do you need?</span><select v-model="f.type"><option v-for="t in SERVICE_TYPES" :key="t.id" :value="t.id">{{ t.label }}</option></select></label>
      <label class="r-field"><span>Details for Karma</span><textarea v-model="f.notes" rows="3" maxlength="4000"></textarea></label>
      <ApiAlert :error="error" @dismiss="error = null" />
      <div class="r-row"><button type="submit" class="r-btn r-primary r-sm" :disabled="busy || f.notes.trim().length < 10">{{ busy ? 'Sending…' : 'Send to Karma' }}</button>
        <span class="r-xs r-muted">at least 10 characters</span></div>
    </form>
    <p v-else-if="sent" class="r-small" role="status">{{ sent }}</p>
    <ul v-if="card.mode === 'status' && card.items?.length" class="r-actions-list">
      <li v-for="x in card.items" :key="x.id"><span><strong>{{ x.reference }}</strong> {{ x.title }}<br><span class="r-xs r-muted">{{ x.assignee ? 'with ' + x.assignee : 'not yet assigned' }}</span></span>
        <span class="r-badge" :class="CASE_STATUS[x.status]?.cls">{{ statusLabel(x.status) }}</span></li>
    </ul>
    <p class="r-xs"><RLink :to="card.href">Open managed service requests</RLink></p>
  </div>
</template>

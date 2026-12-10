<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// The reviewer's decision on one exact version: approve, request changes or
// reject, always with a note. The server enforces maker ≠ checker, the
// assigned reviewer and the version hash; this form only shows why not.
import {ref, computed} from 'vue';
import ApiAlert from '../ApiAlert.vue';
import {decideApproval} from '../../review.js';

const props = defineProps({approval: {type: Object, required: true}});
const emit = defineEmits(['decided']);
const decision = ref('approve');
const note = ref('');
const busy = ref(false);
const error = ref(null);
const canSubmit = computed(() => props.approval.can_decide && note.value.trim().length > 0 && !busy.value);
async function submit() {
  if (!canSubmit.value) return;
  busy.value = true; error.value = null;
  try {
    const r = await decideApproval(props.approval.id, {decision: decision.value, note: note.value.trim(), expected_version_hash: props.approval.version_hash});
    note.value = '';
    emit('decided', r);
  } catch (e) { error.value = e; if (e.status === 409) emit('decided', null); }
  finally { busy.value = false; }
}
</script>

<template>
  <form class="r-stack" :aria-labelledby="'dec-h-' + approval.id" @submit.prevent="submit" data-test="approval-decision">
    <h3 :id="'dec-h-' + approval.id" class="r-m0">Your decision</h3>
    <p v-if="!approval.can_decide" class="r-alert r-warn r-small" role="status"><span class="r-alert-icon" aria-hidden="true">!</span><span>You cannot decide this approval: {{ approval.cannot_decide_reason || 'not eligible' }}.</span></p>
    <template v-else>
      <fieldset class="r-field">
        <legend class="r-label">Decision for version <span class="r-mono">{{ approval.version_hash.slice(0, 12) }}…</span></legend>
        <div class="r-checks">
          <label class="r-check"><input type="radio" value="approve" v-model="decision" /> Approve this exact version</label>
          <label class="r-check"><input type="radio" value="request_changes" v-model="decision" data-test="send-back" /> Send back with a comment</label>
          <label class="r-check"><input type="radio" value="reject" v-model="decision" /> Reject</label>
        </div>
      </fieldset>
      <label class="r-field"><span class="r-label">Note (required)</span>
        <textarea v-model="note" rows="3" maxlength="2000" required :aria-describedby="'dec-help-' + approval.id"></textarea>
        <small :id="'dec-help-' + approval.id">What you checked, or what must change. Recorded with your name and the version hash.</small>
      </label>
      <ApiAlert :error="error" @dismiss="error = null" />
      <div class="r-row">
        <button type="submit" class="r-btn r-primary" :disabled="!canSubmit">{{ busy ? 'Recording…' : decision === 'approve' ? 'Approve version' : decision === 'reject' ? 'Reject version' : 'Send back' }}</button>
        <span class="r-xs r-muted">Approval does not file anything and does not certify legal sufficiency.</span>
      </div>
    </template>
  </form>
</template>

<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Raise a scope change request (CL-SCOPE-05): Karma reviews it.
import {ref, computed} from 'vue';
import HDrawer from '../../components/owner/HDrawer.vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api, uploadEvidence, ALLOWED_EVIDENCE} from '../../ownerH.js';
const props = defineProps({item: {type: Object, required: true}});
const emit = defineEmits(['close', 'saved']);
const KINDS = {should_not_apply: 'Should not apply to this location', should_apply: 'Should apply (currently excluded or not applicable)', details_wrong: 'Details are wrong (form, frequency, authority)'};
const kind = ref('should_not_apply'), message = ref(''), file = ref(null), error = ref(null), busy = ref(false);
const missing = computed(() => !message.value.trim() ? 'Describe the dispute.' : '');
async function save() {
  busy.value = true; error.value = null;
  try {
    let evidence_id = '';
    if (file.value) evidence_id = (await uploadEvidence({file: file.value, subjectType: 'scope_request', subjectId: props.item.id, evidenceType: 'other'})).id;
    emit('saved', await api('/scope/requests', {method: 'POST', body: {item_id: props.item.id, kind: kind.value, message: message.value, evidence_id}}));
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
</script>
<template>
  <HDrawer title="Request a scope change" modal @close="emit('close')">
    <p><strong>{{ item.name }}</strong> · {{ item.location_name }}</p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <form class="r-stack" aria-label="Scope change request" @submit.prevent="save">
      <label class="r-field"><span>What is wrong *</span><select v-model="kind" aria-label="What is wrong"><option v-for="(l, k) in KINDS" :key="k" :value="k">{{ l }}</option></select></label>
      <label class="r-field"><span>Explain *</span><textarea v-model="message" rows="3" maxlength="2000" aria-label="Explain"></textarea></label>
      <label class="r-field"><span>Supporting evidence (optional)</span><input type="file" :accept="ALLOWED_EVIDENCE" aria-label="Supporting evidence" @change="file = $event.target.files[0] || null" /></label>
      <p class="r-xs r-muted">Karma reviews the request; an accepted request changes the scope with a recorded override.</p>
    </form>
    <template #actions>
      <button type="button" class="r-btn r-ghost" @click="emit('close')">Cancel</button>
      <button type="button" class="r-btn r-primary" :disabled="Boolean(missing) || busy" :title="missing" @click="save">{{ busy ? 'Sending…' : 'Send request' }}</button>
    </template>
  </HDrawer>
</template>

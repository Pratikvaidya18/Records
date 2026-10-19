<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Hold / exclude an obligation (CL-SCOPE-04): reason and notes are required;
// evidence is required to exclude and for an exemption.
import {ref, computed} from 'vue';
import HDrawer from '../../components/owner/HDrawer.vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api, uploadEvidence, ALLOWED_EVIDENCE} from '../../ownerH.js';
const props = defineProps({item: {type: Object, required: true}, action: {type: String, default: 'hold'}});
const emit = defineEmits(['close', 'saved']);
const REASONS = {exempt: 'Exempt (exemption order or notification)', not_applicable_in_fact: 'Not applicable in fact', closed: 'Establishment closed or not operating', under_dispute: 'Under dispute with the authority', other: 'Other'};
const act = ref(props.action), reason = ref(''), notes = ref(''), file = ref(null), error = ref(null), busy = ref(false);
const needEvidence = computed(() => act.value === 'exclude' || reason.value === 'exempt');
const missing = computed(() => !reason.value ? 'Choose a reason.' : !notes.value.trim() ? 'Notes are required.' : needEvidence.value && !file.value ? 'Attach evidence.' : '');
async function save() {
  busy.value = true; error.value = null;
  try {
    let evidence_id = '';
    if (file.value) evidence_id = (await uploadEvidence({file: file.value, subjectType: 'override', subjectId: props.item.id, evidenceType: 'scan_copy', notes: notes.value})).id;
    const o = await api('/scope/overrides', {method: 'POST', body: {item_id: props.item.id, action: act.value, reason: reason.value, notes: notes.value, evidence_id}});
    emit('saved', o);
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
</script>
<template>
  <HDrawer :title="act === 'hold' ? 'Hold obligation' : 'Exclude obligation'" modal @close="emit('close')">
    <p><strong>{{ item.name }}</strong> · {{ item.location_name }}</p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <form class="r-stack" aria-label="Override" @submit.prevent="save">
      <fieldset class="r-field"><legend>Action</legend>
        <label class="r-check"><input v-model="act" type="radio" value="hold" /> Hold (pause; stays in history)</label>
        <label class="r-check"><input v-model="act" type="radio" value="exclude" /> Exclude (logged to the audit trail)</label>
      </fieldset>
      <label class="r-field"><span>Reason *</span><select v-model="reason" aria-label="Reason"><option value="">Choose a reason</option><option v-for="(l, k) in REASONS" :key="k" :value="k">{{ l }}</option></select></label>
      <label class="r-field"><span>Notes *</span><textarea v-model="notes" rows="3" maxlength="2000" aria-label="Notes"></textarea></label>
      <label class="r-field"><span>Evidence {{ needEvidence ? '*' : '(optional)' }}</span><input type="file" :accept="ALLOWED_EVIDENCE" aria-label="Evidence file" @change="file = $event.target.files[0] || null" /><span class="r-xs r-muted">PDF, PNG, JPG, XLSX or DOCX up to 10 MB; scanned for macros and active content.</span></label>
      <p class="r-xs r-muted">{{ act === 'hold' ? 'Hold remains in history.' : 'Exclude logged to audit trail.' }} Held and excluded registers are not rendered in new bundles.</p>
    </form>
    <template #actions>
      <span v-if="missing" class="r-xs r-muted">{{ missing }}</span>
      <button type="button" class="r-btn r-ghost" @click="emit('close')">Cancel</button>
      <button type="button" class="r-btn r-primary" :disabled="Boolean(missing) || busy" :title="missing" @click="save">{{ busy ? 'Saving…' : act === 'hold' ? 'Confirm hold' : 'Confirm exclude' }}</button>
    </template>
  </HDrawer>
</template>

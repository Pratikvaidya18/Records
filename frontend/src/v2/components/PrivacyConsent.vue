<script setup>
// Short privacy notice and the required consent checkbox (sign-up and
// dataset upload). The backend refuses the request without it and records
// the consent with NOTICE_VERSION (backend/platform/privacy_notice.go).
import {NOTICE_VERSION, GRIEVANCE_CONTACT} from '../privacyNotice.js';

const props = defineProps({
  modelValue: {type: Boolean, default: false},
  context: {type: String, default: 'signup'}, // signup | upload
  id: {type: String, default: 'privacy-consent'},
  error: {type: String, default: ''},
});
const emit = defineEmits(['update:modelValue']);
</script>

<template>
  <section class="r-privacy" :aria-labelledby="id + '-h'">
    <h2 :id="id + '-h'" class="r-label">Privacy notice</h2>
    <ul class="r-xs r-muted r-privacy-list">
      <template v-if="context === 'upload'">
        <li><strong>Purpose:</strong> we use the employee data in this file only to prepare your statutory registers and returns.</li>
        <li><strong>Data:</strong> names, employee codes, UAN/ESI numbers, wages, attendance, leave and the other register fields in the file. Aadhaar and bank numbers must be masked.</li>
        <li><strong>Your duty:</strong> you confirm you may share this data with us for that purpose and have told your employees.</li>
      </template>
      <template v-else>
        <li><strong>Purpose:</strong> we use your name, work email and organisation details to run your Records account and send service messages.</li>
        <li><strong>Data:</strong> your account details, and the employee data your organisation uploads later.</li>
      </template>
      <li><strong>Retention:</strong> kept while your account is active and for the period your organisation sets; you can ask us to export or delete it.</li>
      <li><strong>Contact:</strong> {{ GRIEVANCE_CONTACT }}</li>
    </ul>
    <label class="r-privacy-check">
      <input :id="id" type="checkbox" :checked="props.modelValue" :aria-invalid="!!error" :aria-describedby="id + '-e'"
        @change="emit('update:modelValue', $event.target.checked)" />
      <span>{{ context === 'upload' ? 'I have read the privacy notice and confirm I may share this employee data for this purpose.' : 'I have read the privacy notice and agree to it.' }}</span>
    </label>
    <span :id="id + '-e'" class="r-field-error" aria-live="polite">{{ error }}</span>
    <span class="r-sr">Notice version {{ NOTICE_VERSION }}</span>
  </section>
</template>

<style>
.r-privacy{border:1px solid var(--r-line, #ddd);border-radius:8px;padding:10px 12px}
.r-privacy h2{margin:0 0 4px}
.r-privacy-list{margin:0 0 8px;padding-left:18px}
.r-privacy-check{display:flex;gap:8px;align-items:flex-start}
.r-privacy-check input{margin-top:3px}
</style>

<script setup>
// A download is a draft. Signing is optional. Download and continue work
// without a signature. Signing is only for a client submission, an audit
// submission, or an inspection. The signature is an electronic confirmation
// bound to this file. It is not a digital signature certificate.
import {ref, reactive, computed, watch} from 'vue';
import {api, session} from '../api.js';
import {can} from '../nav.js';

const props = defineProps({
  sha: {type: String, default: ''},
  label: {type: String, default: 'This file'},
});
const emit = defineEmits(['download']);

const purpose = ref('copy');
const signatories = ref([]);
const assign = reactive({name: '', designation: '', email: ''});
const me = reactive({name: session.user?.name || '', designation: '', confirm: false});
const signature = ref(null);
const store = ref('');
const error = ref('');
const notice = ref('');
const busy = ref('');

const sha = computed(() => (props.sha || '').trim().toLowerCase());
const shaOk = computed(() => /^[a-f0-9]{64}$/.test(sha.value));
const signedThis = computed(() => signature.value && signature.value.file_sha256 === sha.value);
const submission = computed(() => ['client_submission', 'audit_submission', 'inspection'].includes(purpose.value));
const standing = computed(() => signatories.value.length ? signatories.value[signatories.value.length - 1] : null);

watch(sha, () => { signature.value = null; me.confirm = false; notice.value = ''; });

async function load() {
  try {
    const d = await api('/mandates/signatories');
    signatories.value = d.signatories || [];
    store.value = d.store || '';
    if (standing.value) { me.name = standing.value.name; me.designation = standing.value.designation; }
  } catch (e) { error.value = e.message || 'The signatory list could not be loaded.'; }
}
load();

async function saveSignatory() {
  error.value = ''; notice.value = '';
  busy.value = 'assign';
  try {
    const saved = await api('/mandates/signatories', {method: 'POST', body: {name: assign.name, designation: assign.designation, email: assign.email}});
    signatories.value = [...signatories.value.filter(s => s.name.toLowerCase() !== saved.name.toLowerCase()), saved];
    me.name = saved.name; me.designation = saved.designation;
    assign.name = ''; assign.designation = ''; assign.email = '';
    notice.value = saved.name + ' is the authorised signatory. Only that person can sign.';
  } catch (e) { error.value = e.message || 'The signatory could not be saved.'; }
  finally { busy.value = ''; }
}

async function sign() {
  error.value = ''; notice.value = '';
  if (!shaOk.value) { error.value = 'This file has no SHA-256 yet, so it cannot be signed.'; return; }
  busy.value = 'sign';
  try {
    signature.value = await api('/mandates/signatures', {method: 'POST', body: {file_sha256: sha.value, name: me.name, designation: me.designation, confirm: me.confirm}});
    notice.value = 'Signed. Copy the credentials below onto every page you send.';
  } catch (e) { error.value = e.message || 'The signature was not accepted.'; }
  finally { busy.value = ''; }
}

function downloadDraft() {
  error.value = '';
  purpose.value = 'copy';
  emit('download', {purpose: 'copy', signature: signature.value || null});
}

function continueWithoutSignature() {
  error.value = '';
  emit('download', {purpose: purpose.value, signature: signature.value || null});
}
</script>
<template>
  <section class="r-card r-stack" aria-label="Signature">
    <h2 class="r-card-title">Signature</h2>
    <p class="r-small">{{ label }} can be downloaded without a signature. You can continue without signing. Signing is only for a client submission, an audit submission, or an inspection.</p>
    <p v-if="store" class="r-xs r-muted">Saved in {{ store === 'postgres' ? 'the shared database' : 'the server file' }}. The screen and the server use the same record.</p>
    <fieldset class="r-field"><legend>What this copy is for</legend>
      <label class="r-check"><input v-model="purpose" type="radio" value="copy" /> Keep a copy. Signing is optional.</label>
      <label class="r-check"><input v-model="purpose" type="radio" value="client_submission" /> Client submission. Signing is only for this.</label>
      <label class="r-check"><input v-model="purpose" type="radio" value="audit_submission" /> Audit submission. Signing is only for this.</label>
      <label class="r-check"><input v-model="purpose" type="radio" value="inspection" /> Inspection. Signing is only for this.</label>
    </fieldset>

    <form v-if="can('organization.manage')" class="r-stack" aria-label="Authorised signatory" @submit.prevent="saveSignatory">
      <h3 class="r-small">Authorised signatory</h3>
      <p class="r-xs r-muted">Leave this empty and you can sign yourself. If you name someone, only that person can sign.</p>
      <p v-if="standing" class="r-small">Current signatory: <strong>{{ standing.name }}</strong>, {{ standing.designation }}.</p>
      <div class="h-toolbar">
        <label class="r-field"><span>Name</span><input v-model="assign.name" aria-label="Signatory name" /></label>
        <label class="r-field"><span>Designation</span><input v-model="assign.designation" aria-label="Signatory designation" /></label>
        <label class="r-field"><span>Email, if you have it</span><input v-model="assign.email" type="email" aria-label="Signatory email" /></label>
      </div>
      <button type="submit" class="r-btn r-sm" :disabled="busy === 'assign'">{{ busy === 'assign' ? 'Saving…' : 'Assign this person to sign' }}</button>
    </form>

    <form v-if="submission" class="r-stack" aria-label="Sign this file" @submit.prevent="sign">
      <h3 class="r-small">Sign this file</h3>
      <p class="r-xs r-muted">The electronic signature is your name and designation, and your confirmation. It is then bound to the SHA-256 of this exact file. That binding is not a digital signature certificate and not an Aadhaar eSign. Another file needs its own signature.</p>
      <p v-if="!shaOk" class="r-xs r-muted">The file reference appears after the file is built. You can download a draft first.</p>
      <div class="h-toolbar">
        <label class="r-field"><span>Name</span><input v-model="me.name" required aria-label="Name of the person signing" /></label>
        <label class="r-field"><span>Designation</span><input v-model="me.designation" required aria-label="Designation of the person signing" /></label>
      </div>
      <label class="r-check"><input v-model="me.confirm" type="checkbox" /> I am signing this exact file.</label>
      <button type="submit" class="r-btn r-sm" :disabled="!shaOk || !me.confirm || busy === 'sign'">{{ busy === 'sign' ? 'Signing…' : 'Sign electronically and bind it to this file' }}</button>
    </form>

    <div v-if="signedThis" class="r-alert r-ok" role="status">
      <p><strong>Copy these credentials onto the cover and onto every page you send.</strong></p>
      <p class="r-small">Name: {{ signature.name }}</p>
      <p class="r-small">Designation: {{ signature.designation }}</p>
      <p class="r-small">Reference: {{ signature.reference }}</p>
      <p class="r-small">Date: {{ signature.signed_at }}</p>
      <p class="r-small r-mono">File: {{ signature.file_sha256 }}</p>
      <p class="r-xs">{{ signature.statement }} {{ signature.copy_through }} This screen does not print the signature onto the PDF. Copy it yourself.</p>
    </div>
    <p v-if="error" class="r-alert r-warn" role="alert">{{ error }}</p>
    <p v-if="notice" class="r-small" role="status">{{ notice }}</p>
    <div class="r-form-actions">
      <button type="button" class="r-btn" @click="downloadDraft">Download as a draft</button>
      <button type="button" class="r-btn r-primary" @click="continueWithoutSignature">Continue</button>
    </div>
  </section>
</template>

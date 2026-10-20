<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-SEC-01 Two-factor sign-in (workstream K): set up an authenticator app by
// QR code or key, keep recovery codes, replace them, or turn the factor off
// when the organisation's policy allows. The QR image is drawn by the server.
import {computed, onMounted, ref} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api} from '../../api.js';
import {when} from '../../components/admin/adminUi.js';

const st = ref(null);
const err = ref(null);
const enrol = ref(null);
const code = ref('');
const codes = ref([]);
const notice = ref('');
const fieldErr = ref('');
async function load() { try { st.value = await api('/auth/mfa'); } catch (e) { err.value = e; } }
onMounted(load);
// The SVG comes from our own API and contains only <svg>, <rect> and <path>;
// it is shown through an image data URL, never inserted as HTML.
const qrSrc = computed(() => enrol.value?.qr_svg ? 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(enrol.value.qr_svg) : '');
const keyGroups = computed(() => (enrol.value?.secret || '').match(/.{1,4}/g)?.join(' ') || '');
async function start() {
  err.value = null; notice.value = ''; codes.value = [];
  try { enrol.value = await api('/auth/mfa/enrol', {method: 'POST', body: {}}); } catch (e) { err.value = e; }
}
function sixDigits() {
  fieldErr.value = /^\d{6}$/.test(code.value.trim()) ? '' : 'Enter the 6-digit code from the app.';
  return !fieldErr.value;
}
async function confirm() {
  if (!sixDigits()) return;
  try {
    const r = await api('/auth/mfa/enrol/confirm', {method: 'POST', body: {code: code.value.trim()}});
    codes.value = r.recovery_codes; enrol.value = null; code.value = '';
    notice.value = 'Two-factor sign-in is on. Keep these recovery codes somewhere safe: each works once, and they are not shown again.';
    await load();
  } catch (e) { if (e.status === 422) fieldErr.value = 'The code is not correct; check the time on your phone and try the next code.'; else err.value = e; }
}
async function newCodes() {
  if (!sixDigits()) return;
  try { codes.value = (await api('/auth/mfa/recovery-codes', {method: 'POST', body: {code: code.value.trim()}})).recovery_codes; code.value = ''; notice.value = 'New recovery codes: the old ones no longer work.'; await load(); }
  catch (e) { if (e.status === 422) fieldErr.value = 'The code is not correct.'; else err.value = e; }
}
async function turnOff() {
  if (!sixDigits()) return;
  try { await api('/auth/mfa/disable', {method: 'POST', body: {code: code.value.trim()}}); code.value = ''; notice.value = 'Two-factor sign-in is off.'; await load(); }
  catch (e) { if (e.status === 422) fieldErr.value = 'The code is not correct.'; else err.value = e; }
}
</script>
<template>
  <div class="r-adm">
    <div class="r-page-head"><div><p class="r-eyebrow">Account</p><h1>Two-factor sign-in</h1>
      <p>After your password, Records asks for a code from an authenticator app on your phone (Google Authenticator, Microsoft Authenticator, 1Password and others). Recovery codes let you in if you lose the phone.</p></div></div>
    <ApiAlert :error="err" @dismiss="err = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <div v-if="st" class="r-card r-adm-status" data-test="mfa-status">
      <span>Status: <strong>{{ st.enrolled ? 'On' : 'Off' }}</strong><template v-if="st.enrolled"> since {{ when(st.enrolled_at) }} · {{ st.recovery_remaining }} recovery codes left</template></span>
      <span v-if="st.required" class="r-badge r-warn">Required for your role by your organisation{{ st.enforced && !st.enrolled ? ': set it up to continue working' : '' }}</span>
    </div>
    <section v-if="st && !st.enrolled" class="r-card r-section">
      <button v-if="!enrol" type="button" class="r-btn r-primary" @click="start">Set up an authenticator app</button>
      <div v-else data-test="mfa-enrol">
        <p>1. Scan this code with the app, or type the key.</p>
        <img v-if="qrSrc" :src="qrSrc" width="200" height="200" alt="QR code for your authenticator app" data-test="mfa-qr" />
        <p class="r-small">Key: <span class="r-mono" data-test="mfa-key">{{ keyGroups }}</span> · account {{ enrol.account }} · issuer {{ enrol.issuer }}</p>
        <label class="r-field"><span>2. Enter the 6-digit code the app shows</span><input v-model="code" inputmode="numeric" maxlength="6" autocomplete="one-time-code" aria-label="Code from the app" /></label>
        <p v-if="fieldErr" class="r-field-error" role="alert">{{ fieldErr }}</p>
        <button type="button" class="r-btn r-primary" @click="confirm">Turn on</button>
      </div>
    </section>
    <section v-if="codes.length" class="r-card r-section" data-test="mfa-codes" aria-label="Recovery codes">
      <h2>Recovery codes</h2>
      <ul class="r-mono"><li v-for="c in codes" :key="c">{{ c }}</li></ul>
    </section>
    <section v-if="st?.enrolled" class="r-card r-section">
      <label class="r-field"><span>Code from the app (or a recovery code)</span><input v-model="code" maxlength="14" aria-label="Current code" /></label>
      <p v-if="fieldErr" class="r-field-error" role="alert">{{ fieldErr }}</p>
      <div class="r-form-actions">
        <button type="button" class="r-btn" @click="newCodes">New recovery codes</button>
        <button v-if="!st.required" type="button" class="r-btn" @click="turnOff">Turn off</button>
      </div>
      <p v-if="st.required" class="r-xs r-muted">Your organisation requires it for your role, so it cannot be turned off. If you lose your phone and codes, another administrator can reset it.</p>
    </section>
  </div>
</template>

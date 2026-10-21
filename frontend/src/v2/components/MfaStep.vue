<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Workstream K: the second sign-in step for users with two-factor sign-in.
// A code from the authenticator app, a recovery code, or a one-time code sent
// by email or SMS when those providers are configured.
import {ref} from 'vue';
import {api, loadMe} from '../api.js';
const props = defineProps({challenge: {type: Object, required: true}});
const emit = defineEmits(['done', 'restart']);
const code = ref('');
const recovery = ref(false);
const error = ref('');
const notice = ref('');
const busy = ref(false);
const methods = props.challenge.methods || ['totp', 'recovery'];
async function verify() {
  error.value = ''; notice.value = '';
  const c = code.value.trim();
  if (!(recovery.value ? /^[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}$/i : /^\d{6}$/).test(c)) {
    error.value = recovery.value ? 'Enter a recovery code like 1a2b-3c4d-5e6f.' : 'Enter the 6-digit code.';
    return;
  }
  busy.value = true;
  try {
    const r = await api('/auth/mfa/verify', {method: 'POST', body: {challenge: props.challenge.challenge, code: c}});
    await loadMe();
    emit('done', r);
  } catch (e) {
    if (e.code === 'mfa_challenge_expired') { emit('restart', e.message); return; }
    error.value = e.status === 429 ? 'Too many wrong codes. Wait a few minutes and sign in again.' : 'The code is not correct.';
    code.value = '';
  } finally { busy.value = false; }
}
async function send(channel) {
  error.value = ''; notice.value = '';
  try {
    await api('/auth/mfa/otp', {method: 'POST', body: {challenge: props.challenge.challenge, channel}});
    notice.value = channel === 'email' ? 'A code was sent to your email.' : 'A code was sent by SMS.';
  } catch (e) { error.value = e.message; }
}
</script>
<template>
  <form novalidate class="r-stack" aria-label="Two-factor sign-in" data-test="mfa-step" @submit.prevent="verify">
    <p class="r-small">{{ recovery ? 'Enter one of your recovery codes. Each code works once.' : 'Enter the 6-digit code from your authenticator app.' }}</p>
    <div v-if="error" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div>{{ error }}</div></div>
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <label class="r-field"><span>{{ recovery ? 'Recovery code' : 'Code' }}</span>
      <input id="li-mfa" v-model="code" :inputmode="recovery ? 'text' : 'numeric'" autocomplete="one-time-code" maxlength="14" aria-label="Second-factor code" /></label>
    <button type="submit" class="r-btn r-primary r-lg r-wide" :disabled="busy">{{ busy ? 'Checking…' : 'Continue' }}</button>
    <div class="r-xs r-muted">
      <button type="button" class="r-btn r-link r-xs" @click="recovery = !recovery; code = ''">{{ recovery ? 'Use the authenticator app' : 'Use a recovery code' }}</button>
      <button v-if="methods.includes('email_otp')" type="button" class="r-btn r-link r-xs" @click="send('email')">Email me a code</button>
      <button v-if="methods.includes('sms_otp')" type="button" class="r-btn r-link r-xs" @click="send('sms')">Text me a code</button>
    </div>
  </form>
</template>

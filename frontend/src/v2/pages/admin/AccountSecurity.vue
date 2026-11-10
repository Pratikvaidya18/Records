<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-SEC-01 Sign-in security: turn the authenticator (TOTP, 6 digits, 30
// seconds) on or off for your own account. Setup gives a key; nothing
// changes until you confirm with a code from the app. Once on, sign-in
// asks for the code after the password. Turning it off needs a code too.
import {computed, ref} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api, loadMe, session} from '../../api.js';

const enabled = computed(() => Boolean(session.access?.mfa_enabled));
const setup = ref(null);
const code = ref('');
const offCode = ref('');
const busy = ref(false);
const error = ref(null);
const notice = ref('');
const codeOK = v => /^\d{6}$/.test(String(v).trim());
const grouped = computed(() => (setup.value?.secret || '').replace(/(.{4})/g, '$1 ').trim());

async function start() {
  busy.value = true; error.value = null; notice.value = '';
  try { setup.value = await api('/me/mfa/setup', {method: 'POST'}); code.value = ''; }
  catch (e) { error.value = e; }
  finally { busy.value = false; }
}
async function confirm() {
  if (!codeOK(code.value)) { error.value = 'Type the 6-digit code from the authenticator app.'; return; }
  busy.value = true; error.value = null;
  try {
    await api('/me/mfa/confirm', {method: 'POST', body: {code: code.value.trim()}});
    setup.value = null; code.value = '';
    await loadMe();
    notice.value = 'The authenticator is on. Next time you sign in, Records asks for a code after your password.';
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
async function disable() {
  if (!codeOK(offCode.value)) { error.value = 'Type the 6-digit code from the authenticator app.'; return; }
  busy.value = true; error.value = null; notice.value = '';
  try {
    await api('/me/mfa/disable', {method: 'POST', body: {code: offCode.value.trim()}});
    offCode.value = '';
    await loadMe();
    notice.value = 'The authenticator is off. Sign-in asks for your password only.';
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
</script>

<template>
  <div>
    <div class="r-page-head">
      <div>
        <p class="r-eyebrow">MySpace</p>
        <h1>Sign-in security</h1>
        <p>Add an authenticator app (Google Authenticator, Microsoft Authenticator, 1Password or similar) so signing in needs a 6-digit code as well as your password.</p>
      </div>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>

    <section class="r-card" aria-label="Authenticator">
      <h2>Authenticator</h2>
      <p class="r-small" data-test="mfa-state">Status: <strong>{{ enabled ? 'On' : 'Off' }}</strong></p>

      <template v-if="!enabled && !setup">
        <button type="button" class="r-btn r-primary" data-test="mfa-start" :disabled="busy" @click="start">Turn on the authenticator</button>
      </template>

      <form v-else-if="!enabled && setup" class="r-stack" data-test="mfa-setup" @submit.prevent="confirm">
        <ol class="r-small">
          <li>In the authenticator app, add an account and choose to enter a setup key.</li>
          <li>Account: your email. Key: <span class="r-mono" data-test="mfa-secret">{{ grouped }}</span>. Type: time based.</li>
          <li>Or, on a phone with the app, open <a :href="setup.otpauth" class="r-mono">this setup link</a>.</li>
          <li>Type the 6-digit code the app shows.</li>
        </ol>
        <p class="r-xs r-muted">{{ setup.note }}</p>
        <label class="r-field"><span>Code from the app</span><input v-model="code" inputmode="numeric" autocomplete="one-time-code" maxlength="6" pattern="[0-9]{6}" aria-label="6-digit code" data-test="mfa-code" /></label>
        <div class="r-form-actions">
          <button type="submit" class="r-btn r-primary" :disabled="busy">{{ busy ? 'Checking…' : 'Confirm and turn on' }}</button>
          <button type="button" class="r-btn" :disabled="busy" @click="setup = null">Cancel</button>
        </div>
      </form>

      <form v-else class="r-stack" data-test="mfa-disable" @submit.prevent="disable">
        <p class="r-small">Sign-in asks for a code from your authenticator. To turn it off, type a current code.</p>
        <label class="r-field"><span>Code from the app</span><input v-model="offCode" inputmode="numeric" autocomplete="one-time-code" maxlength="6" pattern="[0-9]{6}" aria-label="6-digit code" /></label>
        <div class="r-form-actions"><button type="submit" class="r-btn" :disabled="busy">Turn off the authenticator</button></div>
      </form>
    </section>
  </div>
</template>

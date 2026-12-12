<script setup>
import {reactive, ref} from 'vue';
import RLink from '../components/RLink.vue';
import AuthAside from '../components/AuthAside.vue';
import Icon from '../components/Icon.vue';
import {login, loginMFA} from '../api.js';
import {navigate, route, safeNext} from '../router.js';
import {resetStore} from '../store.js';

const f = reactive({email: '', password: '', code: ''});
const error = ref('');
const fieldErr = reactive({email: '', password: '', code: ''});
const busy = ref(false);
const mfa = ref(null);
const showPassword = ref(false);
const next = safeNext(route.query.next);
const expired = Boolean(route.query.next);

async function submit() {
  error.value = ''; fieldErr.email = ''; fieldErr.password = '';
  if (!f.email.trim()) fieldErr.email = 'Enter your email.';
  if (!f.password) fieldErr.password = 'Enter your password.';
  if (fieldErr.email || fieldErr.password) { document.getElementById(fieldErr.email ? 'li-email' : 'li-password')?.focus(); return; }
  busy.value = true;
  try {
    const r = await login(f.email.trim(), f.password);
    if (r.mfa_required) { mfa.value = r.token; return; }
    resetStore();
    navigate(next);
  } catch (e) {
    error.value = e.status === 401 ? 'Email or password is incorrect.' : e.message;
    f.password = '';
    document.getElementById('li-password')?.focus();
  } finally { busy.value = false; }
}

async function confirmCode() {
  error.value = ''; fieldErr.code = '';
  if (!f.code.trim()) { fieldErr.code = 'Enter the 6-digit code.'; return; }
  busy.value = true;
  try {
    await loginMFA(mfa.value, f.code.trim());
    resetStore();
    navigate(next);
  } catch (e) {
    error.value = e.message || 'That code is not right.';
    f.code = '';
  } finally { busy.value = false; }
}
</script>

<template>
  <div class="r-pub-inner r-auth">
   <div class="r-auth-split">
    <AuthAside title="A single doorway into your work." :points="['Your locations, data and runs in one workspace', 'Checks and missing facts visible before you prepare', 'Every register traced back to the data it came from']" />
    <div class="r-auth-card narrow r-card r-raised">
      <p class="r-eyebrow">Sign in</p>
      <h1>Welcome back</h1>
      <p v-if="expired" class="r-small r-muted" role="status">Sign in to continue to the page you asked for.</p>
      <div v-if="error" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div>{{ error }}</div></div>
      <form v-if="mfa" novalidate class="r-stack" @submit.prevent="confirmCode">
        <p>Enter the 6-digit code from your authenticator app.</p>
        <label class="r-field"><span>Authenticator code</span>
          <input v-model="f.code" inputmode="numeric" autocomplete="one-time-code" maxlength="6" />
          <span class="r-field-error">{{ fieldErr.code }}</span></label>
        <button type="submit" class="r-btn r-primary r-lg r-wide" :disabled="busy">{{ busy ? 'Checking…' : 'Confirm' }}</button>
      </form>
      <form v-else novalidate class="r-stack" @submit.prevent="submit">
        <label class="r-field"><span>Email</span>
          <input id="li-email" v-model="f.email" type="email" autocomplete="username" :aria-invalid="!!fieldErr.email" aria-describedby="li-email-e" />
          <span id="li-email-e" class="r-field-error" aria-live="polite">{{ fieldErr.email }}</span></label>
        <div class="r-field">
          <label class="r-label" for="li-password">Password</label>
          <div class="r-pw-row">
            <input id="li-password" v-model="f.password" :type="showPassword ? 'text' : 'password'" autocomplete="current-password" :aria-invalid="!!fieldErr.password" aria-describedby="li-pw-e" />
            <button type="button" class="r-btn r-ghost r-sm" :aria-label="showPassword ? 'Hide password' : 'Show password'" @click="showPassword = !showPassword">
              <Icon :name="showPassword ? 'eyeOff' : 'eye'" :size="18" />
            </button>
          </div>
          <span id="li-pw-e" class="r-field-error" aria-live="polite">{{ fieldErr.password }}</span>
        </div>
        <button type="submit" class="r-btn r-primary r-lg r-wide" :disabled="busy">{{ busy ? 'Signing in…' : 'Sign in' }}</button>
        <p class="r-small"><RLink to="/records/forgot-password">Forgot password</RLink></p>
        <p class="r-small r-muted">New to Records? <RLink to="/records/sign-up">Create a free account</RLink></p>
      </form>
    </div>
   </div>
  </div>
</template>

<style>
.r-field .r-pw-row{display:flex;gap:8px;align-items:stretch}
.r-field .r-pw-row input{flex:1 1 auto;min-width:0;width:auto}
.r-field .r-pw-row .r-btn{flex:none;padding:0 12px}
</style>

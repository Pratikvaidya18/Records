<script setup>
import {reactive, ref} from 'vue';
import RLink from '../components/RLink.vue';
import AuthAside from '../components/AuthAside.vue';
import {login} from '../api.js';
import {navigate, route, safeNext} from '../router.js';
import {resetStore} from '../store.js';
import MfaStep from '../components/MfaStep.vue'; // workstream K: two-factor sign-in

const f = reactive({email: '', password: ''});
const error = ref('');
const fieldErr = reactive({email: '', password: ''});
const busy = ref(false);
const next = safeNext(route.query.next);
const expired = Boolean(route.query.next);
const mfa = ref(null); // workstream K: second sign-in step
function finish(r) { resetStore(); navigate(r?.user?.role === 'principal_employer' && !route.query.next ? '/records/workspace/audience' : next); }

async function submit() {
  error.value = ''; fieldErr.email = ''; fieldErr.password = '';
  if (!f.email.trim()) fieldErr.email = 'Enter your email.';
  if (!f.password) fieldErr.password = 'Enter your password.';
  if (fieldErr.email || fieldErr.password) { document.getElementById(fieldErr.email ? 'li-email' : 'li-password')?.focus(); return; }
  busy.value = true;
  try {
    const r = await login(f.email.trim(), f.password);
    if (r?.mfa_required) { mfa.value = r; f.password = ''; return; } // workstream K
    resetStore();
    // phase 2 A (R04.05): a principal employer's login opens its audience copies
    navigate(r?.user?.role === 'principal_employer' && !route.query.next ? '/records/workspace/audience' : next);
  } catch (e) {
    error.value = e.status === 401 ? 'Email or password is incorrect.' : e.message;
    f.password = '';
    document.getElementById('li-password')?.focus();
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
      <MfaStep v-if="mfa" :challenge="mfa" @done="finish" @restart="msg => { mfa = null; error = msg; }" />
      <form v-else novalidate class="r-stack" @submit.prevent="submit">
        <label class="r-field"><span>Email</span>
          <input id="li-email" v-model="f.email" type="email" autocomplete="username" :aria-invalid="!!fieldErr.email" aria-describedby="li-email-e" />
          <span id="li-email-e" class="r-field-error" aria-live="polite">{{ fieldErr.email }}</span></label>
        <label class="r-field"><span>Password</span>
          <input id="li-password" v-model="f.password" type="password" autocomplete="current-password" :aria-invalid="!!fieldErr.password" aria-describedby="li-pw-e" />
          <span id="li-pw-e" class="r-field-error" aria-live="polite">{{ fieldErr.password }}</span></label>
        <button type="submit" class="r-btn r-primary r-lg r-wide" :disabled="busy">{{ busy ? 'Signing in…' : 'Sign in' }}</button>
        <p class="r-small r-muted">New to Records? <RLink to="/records/sign-up">Create a free account</RLink></p>
        <p class="r-xs r-muted">Password reset is not available yet; contact your Records administrator.</p>
      </form>
    </div>
   </div>
  </div>
</template>

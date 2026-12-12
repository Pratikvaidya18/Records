<script setup>
import {reactive, ref} from 'vue';
import RLink from '../components/RLink.vue';
import AuthAside from '../components/AuthAside.vue';
import {api} from '../api.js';

const f = reactive({email: ''});
const fieldErr = ref('');
const formError = ref('');
const busy = ref(false);
const done = ref(null);

async function submit() {
  fieldErr.value = ''; formError.value = '';
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(f.email.trim())) {
    fieldErr.value = 'Enter the email you use to sign in.';
    return;
  }
  busy.value = true;
  try {
    done.value = await api('/auth/forgot-password', {method: 'POST', body: {email: f.email.trim()}});
  } catch (e) {
    formError.value = e.status === 429 ? 'Too many tries. Wait a few minutes and try again.' : (e.message || 'Could not start a reset.');
  } finally { busy.value = false; }
}
</script>

<template>
  <div class="r-pub-inner r-auth">
    <div class="r-auth-split">
      <AuthAside title="A new password, sent only to you." :points="['The link works once', 'It expires in 30 minutes', 'We never ask you to reply with a password']" />
      <div class="r-auth-card narrow r-card r-raised">
        <p class="r-eyebrow">Password</p>
        <h1>Forgot your password</h1>
        <div v-if="done" class="r-stack">
          <p v-if="done.mail === 'sent'">If an account uses that email, a reset link is on its way. It works once and expires in 30 minutes.</p>
          <p v-else>This server is not sending mail yet. If you have an account, ask your Records administrator to set a new password. They hand it to you. Nothing is emailed.</p>
          <p class="r-small"><RLink to="/records/sign-in">Back to sign in</RLink></p>
        </div>
        <form v-else novalidate class="r-stack" @submit.prevent="submit">
          <p class="r-small r-muted">Enter the email on the account. If it is registered, we prepare a reset link. We do not say whether the email was found.</p>
          <div v-if="formError" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div>{{ formError }}</div></div>
          <label class="r-field"><span>Email</span>
            <input id="fp-email" v-model="f.email" type="email" autocomplete="username" :aria-invalid="fieldErr ? 'true' : null" aria-describedby="fp-email-e" />
            <span id="fp-email-e" class="r-field-error" aria-live="polite">{{ fieldErr }}</span>
          </label>
          <button type="submit" class="r-btn r-primary r-lg r-wide" :disabled="busy">{{ busy ? 'Sending…' : 'Send reset link' }}</button>
          <p class="r-small r-muted"><RLink to="/records/sign-in">Back to sign in</RLink></p>
        </form>
      </div>
    </div>
  </div>
</template>

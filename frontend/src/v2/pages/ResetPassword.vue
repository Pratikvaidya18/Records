<script setup>
import {reactive, ref, computed} from 'vue';
import RLink from '../components/RLink.vue';
import AuthAside from '../components/AuthAside.vue';
import Icon from '../components/Icon.vue';
import {api} from '../api.js';
import {route} from '../router.js';

const token = typeof route.query.token === 'string' ? route.query.token : '';
const f = reactive({password: '', confirm: ''});
const showPassword = ref(false);
const showConfirm = ref(false);
const busy = ref(false);
const formError = ref('');
const done = ref(false);
const rules = computed(() => [
  {ok: f.password.length >= 10, text: 'At least 10 characters'},
  {ok: f.password.length > 0 && f.confirm === f.password, text: 'Both password fields match'},
]);

async function submit() {
  formError.value = '';
  if (f.password.length < 10 || f.password !== f.confirm) return;
  busy.value = true;
  try {
    await api('/auth/reset-password', {method: 'POST', body: {token, password: f.password}});
    done.value = true;
  } catch (e) {
    formError.value = e.message || 'This reset link is not valid or has expired.';
  } finally { busy.value = false; }
}
</script>

<template>
  <div class="r-pub-inner r-auth">
    <div class="r-auth-split">
      <AuthAside title="Choose a password you have not used here." :points="['At least 10 characters', 'The link works once', 'Other sessions are signed out']" />
      <div class="r-auth-card narrow r-card r-raised">
        <p class="r-eyebrow">Password</p>
        <h1>Set a new password</h1>
        <div v-if="!token" class="r-stack">
          <p>This page needs the link from the reset email. Ask for a new one if that link has expired.</p>
          <p class="r-small"><RLink to="/records/forgot-password">Forgot password</RLink></p>
        </div>
        <div v-else-if="done" class="r-stack">
          <p>Your password is changed. Sign in with the new one. Older sessions are signed out.</p>
          <p class="r-small"><RLink to="/records/sign-in">Sign in</RLink></p>
        </div>
        <form v-else novalidate class="r-stack" @submit.prevent="submit">
          <div v-if="formError" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div>{{ formError }}</div></div>
          <div class="r-field">
            <label class="r-label" for="rp-password">New password</label>
            <div class="r-pw-row">
              <input id="rp-password" v-model="f.password" :type="showPassword ? 'text' : 'password'" autocomplete="new-password" />
              <button type="button" class="r-btn r-ghost r-sm" :aria-label="showPassword ? 'Hide password' : 'Show password'" @click="showPassword = !showPassword">
                <Icon :name="showPassword ? 'eyeOff' : 'eye'" :size="18" />
              </button>
            </div>
          </div>
          <div class="r-field">
            <label class="r-label" for="rp-confirm">Confirm password</label>
            <div class="r-pw-row">
              <input id="rp-confirm" v-model="f.confirm" :type="showConfirm ? 'text' : 'password'" autocomplete="new-password" />
              <button type="button" class="r-btn r-ghost r-sm" :aria-label="showConfirm ? 'Hide password' : 'Show password'" @click="showConfirm = !showConfirm">
                <Icon :name="showConfirm ? 'eyeOff' : 'eye'" :size="18" />
              </button>
            </div>
          </div>
          <ul class="r-pw-rules r-xs" aria-label="Password rules">
            <li v-for="r in rules" :key="r.text" :class="{ok: r.ok}"><span aria-hidden="true">{{ r.ok ? '✓' : '○' }}</span> {{ r.text }}</li>
          </ul>
          <button type="submit" class="r-btn r-primary r-lg r-wide" :disabled="busy || f.password.length < 10 || f.password !== f.confirm">{{ busy ? 'Saving…' : 'Save password' }}</button>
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

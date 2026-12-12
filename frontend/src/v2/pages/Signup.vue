<script setup>
import {reactive, ref, computed} from 'vue';
import RLink from '../components/RLink.vue';
import AuthAside from '../components/AuthAside.vue';
import Icon from '../components/Icon.vue';
import PrivacyConsent from '../components/PrivacyConsent.vue';
import {NOTICE_VERSION} from '../privacyNotice.js';
import {register} from '../api.js';
import {navigate, route} from '../router.js';
import {SIGNUP_KINDS} from '../constants.js';

const f = reactive({name: '', email: '', password: '', confirm: '', org_name: '', org_kind: 'company', consent: false});
const touched = reactive({});
const serverField = reactive({});
const formError = ref('');
const busy = ref(false);
const showPassword = ref(false);
const showConfirm = ref(false);
const plan = typeof route.query.plan === 'string' ? route.query.plan : '';

const rules = computed(() => [
  {ok: f.password.length >= 10, text: 'At least 10 characters'},
  {ok: f.password.length > 0 && f.confirm === f.password, text: 'Both password fields match'},
]);
const errors = computed(() => ({
  name: !f.name.trim() ? 'Enter your name.' : '',
  email: !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(f.email.trim()) ? 'Enter a valid email address.' : serverField.email || '',
  password: f.password.length < 10 ? 'Password must be at least 10 characters.' : serverField.password || '',
  confirm: f.confirm !== f.password ? 'Passwords do not match.' : '',
  org_name: !f.org_name.trim() ? 'Enter your organisation name.' : '',
  org_kind: !f.org_kind ? 'Choose what describes you best.' : '',
  consent: !f.consent ? 'Tick the box to accept the privacy notice.' : serverField.consent || '',
}));
const show = k => (touched[k] || touched._submit) && errors.value[k];
function edit(k) { serverField[k] = ''; }

async function submit() {
  touched._submit = true; formError.value = '';
  if (Object.values(errors.value).some(Boolean)) {
    const first = Object.keys(errors.value).find(k => errors.value[k]);
    document.getElementById(first === 'consent' ? 'su-consent' : 'su-' + first)?.focus();
    return;
  }
  busy.value = true;
  try {
    await register({name: f.name.trim(), email: f.email.trim(), password: f.password, org_name: f.org_name.trim(), org_kind: f.org_kind, consent: true, notice_version: NOTICE_VERSION});
    navigate('/records/onboarding' + (plan ? '?plan=' + encodeURIComponent(plan) : ''));
  } catch (e) {
    const msg = e.message || 'Could not create the account.';
    if (e.status === 409 || /email/i.test(e.code) || /already/i.test(msg)) { serverField.email = e.status === 409 ? 'An account with this email already exists. Sign in instead.' : msg; document.getElementById('su-email')?.focus(); }
    else if (e.code === 'consent_required' || e.code === 'notice_outdated') { serverField.consent = msg; document.getElementById('su-consent')?.focus(); }
    else if (/password/i.test(e.code) || /password/i.test(msg)) { serverField.password = msg; document.getElementById('su-password')?.focus(); }
    else formError.value = msg;
  } finally { busy.value = false; }
}
</script>

<template>
  <div class="r-pub-inner r-auth">
   <div class="r-auth-split wide">
    <AuthAside title="Your data. The right records. One guided workflow." :points="['Mandatory checks free on every plan', 'Try it first with the synthetic demo company', 'Outputs prepared from your data, for your own review']" />
    <div class="r-auth-card r-card r-raised">
      <p class="r-eyebrow">Create account</p>
      <h1>Start with Records</h1>
      <p class="r-muted">Free plan includes every mandatory check. <span v-if="plan">You picked the <strong>{{ plan }}</strong> plan — you can confirm it in Billing after setup.</span></p>
      <div v-if="formError" class="r-alert r-err" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><div>{{ formError }}</div></div>
      <form novalidate @submit.prevent="submit" class="r-stack">
        <label class="r-field"><span>Your name</span>
          <input id="su-name" v-model="f.name" autocomplete="name" :aria-invalid="!!show('name')" aria-describedby="su-name-e" @blur="touched.name = true" />
          <span id="su-name-e" class="r-field-error" aria-live="polite">{{ show('name') || '' }}</span></label>
        <label class="r-field"><span>Work email</span>
          <input id="su-email" v-model="f.email" type="email" autocomplete="email" :aria-invalid="!!show('email')" aria-describedby="su-email-e" @blur="touched.email = true" @input="edit('email')" />
          <span id="su-email-e" class="r-field-error" aria-live="polite">{{ show('email') || '' }}<template v-if="serverField.email && show('email')"> <RLink to="/records/sign-in">Sign in</RLink></template></span></label>
        <div class="r-form-grid">
          <div class="r-field">
            <label class="r-label" for="su-password">Password</label>
            <div class="r-pw-row">
              <input id="su-password" v-model="f.password" :type="showPassword ? 'text' : 'password'" autocomplete="new-password" :aria-invalid="!!show('password')" aria-describedby="su-pw-rules su-password-e" @blur="touched.password = true" @input="edit('password')" />
              <button type="button" class="r-btn r-ghost r-sm" :aria-label="showPassword ? 'Hide password' : 'Show password'" @click="showPassword = !showPassword">
                <Icon :name="showPassword ? 'eyeOff' : 'eye'" :size="18" />
              </button>
            </div>
            <span id="su-password-e" class="r-field-error" aria-live="polite">{{ show('password') || '' }}</span>
          </div>
          <div class="r-field">
            <label class="r-label" for="su-confirm">Confirm password</label>
            <div class="r-pw-row">
              <input id="su-confirm" v-model="f.confirm" :type="showConfirm ? 'text' : 'password'" autocomplete="new-password" :aria-invalid="!!show('confirm')" aria-describedby="su-confirm-e" @blur="touched.confirm = true" />
              <button type="button" class="r-btn r-ghost r-sm" :aria-label="showConfirm ? 'Hide password' : 'Show password'" @click="showConfirm = !showConfirm">
                <Icon :name="showConfirm ? 'eyeOff' : 'eye'" :size="18" />
              </button>
            </div>
            <span id="su-confirm-e" class="r-field-error" aria-live="polite">{{ show('confirm') || '' }}</span>
          </div>
        </div>
        <ul id="su-pw-rules" class="r-pw-rules r-xs" aria-label="Password rules">
          <li v-for="r in rules" :key="r.text" :class="{ok: r.ok}"><span aria-hidden="true">{{ r.ok ? '✓' : '○' }}</span> {{ r.text }}<span class="r-sr">{{ r.ok ? ' (met)' : ' (not met)' }}</span></li>
        </ul>
        <label class="r-field"><span>Organisation name</span>
          <input id="su-org_name" v-model="f.org_name" autocomplete="organization" :aria-invalid="!!show('org_name')" aria-describedby="su-org-e" @blur="touched.org_name = true" />
          <span id="su-org-e" class="r-field-error" aria-live="polite">{{ show('org_name') || '' }}</span></label>
        <fieldset>
          <legend class="r-label">Which describes you best?</legend>
          <div class="r-kind-grid">
            <label v-for="k in SIGNUP_KINDS" :key="k.value" class="r-kind" :class="{sel: f.org_kind === k.value}">
              <input type="radio" name="org_kind" :value="k.value" v-model="f.org_kind" />
              <span><strong>{{ k.label }}</strong><small>{{ k.hint }}</small></span>
            </label>
          </div>
        </fieldset>
        <PrivacyConsent id="su-consent" v-model="f.consent" context="signup" :error="show('consent') || ''" @update:model-value="serverField.consent = ''" />
        <button type="submit" class="r-btn r-primary r-lg r-wide" :disabled="busy">{{ busy ? 'Creating account…' : 'Create account' }}</button>
        <p class="r-small r-muted">Already registered? <RLink to="/records/sign-in">Sign in</RLink></p>
      </form>
    </div>
   </div>
  </div>
</template>

<style>
.r-auth{padding-top:44px;display:flex;justify-content:center}
.r-auth-split{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,440px);gap:20px;width:100%;max-width:980px;align-items:stretch}
.r-auth-split.wide{grid-template-columns:minmax(0,.85fr) minmax(0,1.15fr);max-width:1120px}
.r-auth-card{width:100%;max-width:640px;padding:36px 36px 30px}
.r-auth-card.narrow{max-width:none}
.r-auth-card h1{font-size:30px;margin-bottom:10px}
.r-auth-card .r-eyebrow{color:var(--r-orange-ink)}
@media (max-width:900px){.r-auth-split,.r-auth-split.wide{grid-template-columns:minmax(0,1fr);max-width:560px}}
@media (max-width:560px){.r-auth{padding-top:20px}.r-auth-card{padding:24px 18px}}
.r-pw-rules{list-style:none;padding:0;margin:-6px 0 0;display:flex;gap:16px;flex-wrap:wrap;color:var(--r-text-2)}
.r-pw-rules li.ok{color:var(--r-ok)}
.r-kind-grid{display:grid;grid-template-columns:1fr 1fr;gap:10px;margin-top:8px}
@media (max-width:560px){.r-kind-grid{grid-template-columns:minmax(0,1fr)}}
.r-wide{width:100%}
.r-field-error:empty{display:none}
.r-field .r-pw-row{display:flex;gap:8px;align-items:stretch}
.r-field .r-pw-row input{flex:1 1 auto;min-width:0;width:auto}
.r-field .r-pw-row .r-btn{flex:none;padding:0 12px}
</style>

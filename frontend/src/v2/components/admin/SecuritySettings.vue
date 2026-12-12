<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Admin Settings → Security and session flags (holders of security.manage: the
// system administrator and the Karma vertical head): GET /admin/security-settings, PUT /admin/security-settings
// {secure_cookies?, same_site?, reset?}. The RECORDS_SECURE_COOKIES
// environment variable is the default until a choice is saved here. Secure
// cookies need HTTPS; the server refuses to turn them on over plain HTTP.
import {ref, onMounted} from 'vue';
import ApiAlert from '../ApiAlert.vue';
import {api} from '../../api.js';
import {when, useLoader} from './adminUi.js';

const st = useLoader(() => api('/admin/security-settings'));
const err = ref(null);
const notice = ref('');
const busy = ref(false);
const tick = ref(0); // re-renders the controls so a refused change snaps back
onMounted(() => st.run());

async function save(body, done) {
  err.value = null; notice.value = ''; busy.value = true;
  try { st.data.value = await api('/admin/security-settings', {method: 'PUT', body}); notice.value = done; }
  catch (e) { err.value = e; await st.run(); tick.value++; }
  finally { busy.value = false; }
}
const setSecure = on => save({secure_cookies: on}, on ? 'Secure cookies are on. The next sign-in sets Secure session cookies.' : 'Secure cookies are off.');
const setSameSite = v => save({same_site: v}, `SameSite is now ${v}.`);
const reset = () => save({reset: true}, 'Back to the server defaults (RECORDS_SECURE_COOKIES, SameSite strict).');
</script>

<template>
  <section class="r-card r-flush r-section" aria-labelledby="sec-h" data-test="security-settings">
    <div class="r-card-head"><h2 id="sec-h">Security &amp; session flags</h2></div>
    <p class="r-small r-adm-pad">Session cookie settings for everyone who signs in. Changes apply to the next sign-in or sign-out; people already signed in stay signed in. Only holders of the security right (the system administrator and the Karma vertical head) can change them.</p>
    <ApiAlert :error="err || st.error.value" @dismiss="err = null" />
    <p v-if="notice" class="r-alert r-ok" role="status" data-test="sec-notice">{{ notice }}</p>
    <div v-if="st.data.value" :key="tick" class="r-adm-pad">
      <p class="r-alert r-warn" role="note" data-test="sec-https-note">Secure cookies work only over HTTPS. Turn them on only when this site is served on https://; with them on, a browser on plain http:// cannot sign in.
        <template v-if="!st.data.value.request_is_https"> You are on plain HTTP now, so this screen will refuse to turn them on.</template></p>
      <div class="r-row r-section-sm">
        <label class="r-row r-small"><input type="checkbox" role="switch" data-test="sec-secure" :checked="st.data.value.secure_cookies" :disabled="busy"
          aria-label="Secure session cookies" @change="setSecure($event.target.checked)" /> Secure session cookies (HTTPS only)</label>
        <span class="r-badge" :class="st.data.value.secure_cookies ? 'r-ok' : 'r-warn'">{{ st.data.value.secure_cookies ? 'On' : 'Off' }}</span>
      </div>
      <p class="r-xs r-muted" data-test="sec-source">{{ st.data.value.secure_cookies_source === 'setting' ? 'Set here' + (st.data.value.updated_by ? ' by ' + st.data.value.updated_by + ' on ' + when(st.data.value.updated_at) : '') : 'Default from the server (' + st.data.value.env_var + '=' + st.data.value.secure_cookies_env + ')' }}.</p>
      <label class="r-field r-section-sm"><span>SameSite mode</span>
        <select data-test="sec-samesite" :value="st.data.value.same_site" :disabled="busy" aria-label="SameSite mode" @change="setSameSite($event.target.value)">
          <option v-for="o in st.data.value.same_site_options" :key="o" :value="o">{{ o === 'strict' ? 'Strict (recommended)' : 'Lax (allows links from other sites to keep you signed in)' }}</option>
        </select>
      </label>
      <div class="r-form-actions"><button type="button" class="r-btn r-sm" data-test="sec-reset" :disabled="busy || (st.data.value.secure_cookies_source !== 'setting' && st.data.value.same_site === 'strict')" @click="reset">Reset to server defaults</button></div>
    </div>
  </section>
</template>

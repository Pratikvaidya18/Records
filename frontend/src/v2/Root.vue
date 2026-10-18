<script setup>
// Records v2 root: public site + authenticated app. Mount this component; it
// owns routing (history API), the auth guard (GET /api/v2/me) and the shells.
import './tokens.css';
import './base.css';
import {computed, onMounted, onUnmounted, ref, watch, nextTick, defineAsyncComponent} from 'vue';
import {route, navigate, startRouter, stopRouter} from './router.js';
import {session, loadMe, onUnauthorized, clearSession} from './api.js';
import {resetStore} from './store.js';
import PublicShell from './components/PublicShell.vue';
import AppShell from './components/AppShell.vue';
import BrandLogo from './components/BrandLogo.vue';
import RLink from './components/RLink.vue';
import Landing from './pages/Landing.vue';
import Coverage from './pages/Coverage.vue';
import Pricing from './pages/Pricing.vue';
import Signup from './pages/Signup.vue';
import Login from './pages/Login.vue';
import MySpace from './pages/MySpace.vue';
import Onboarding from './pages/Onboarding.vue';
import Records from './pages/Records.vue';
import Repository from './pages/Repository.vue';
import Returns from './pages/Returns.vue';
import Clients from './pages/Clients.vue';
import Service from './pages/Service.vue';
import Rules from './pages/Rules.vue';
import Locations from './pages/Locations.vue';
import Data from './pages/Data.vue';
import LibraryDetail from './pages/LibraryDetail.vue';
import Billing from './pages/Billing.vue';
// The pilot workspace is large; load it only when /records/workspace/classic-mapping is opened.
const ClassicApp = defineAsyncComponent(() => import('../App.vue'));

const PAGES = {
  landing: [Landing, 'Records by Karma — registers and returns from your payroll data'],
  coverage: [Coverage, 'Format library coverage'],
  pricing: [Pricing, 'Pricing'],
  signup: [Signup, 'Create your account'],
  login: [Login, 'Sign in'],
  myspace: [MySpace, 'MySpace'],
  onboarding: [Onboarding, 'Get started'],
  records: [Records, 'Records run'],
  'bundle-detail': [Records, 'Bundle preview'],
  repository: [Repository, 'Repository'],
  returns: [Returns, 'Returns & reminders'],
  clients: [Clients, 'Client workspaces'],
  service: [Service, 'Service queue'],
  rules: [Rules, 'Rule & form builder'],
  locations: [Locations, 'Locations'],
  data: [Data, 'Data'],
  'library-detail': [LibraryDetail, 'Format'],
  billing: [Billing, 'Plans & pricing'],
};

const authError = ref('');
let mePromise = null;
function ensureSession() {
  if (session.user) return Promise.resolve(session);
  if (!mePromise) mePromise = loadMe().finally(() => { mePromise = null; });
  return mePromise;
}

async function guard() {
  authError.value = '';
  if (!route.auth) {
    if (route.unknown && window.location.pathname !== '/') navigate('/', {replace: true});
    return;
  }
  if (session.user) return;
  try {
    const me = await ensureSession();
    if (!me && route.auth) navigate('/records/sign-in?next=' + encodeURIComponent(route.full), {replace: true});
  } catch (e) {
    authError.value = e.message;
  }
}

const page = computed(() => PAGES[route.name]?.[0] || Landing);
const ready = computed(() => !route.auth || Boolean(session.user));
const isClassic = computed(() => route.name === 'classic');

let first = true;
watch(() => route.full, async () => {
  await guard();
  document.title = (PAGES[route.name]?.[1] || (isClassic.value ? 'Classic mapping workspace' : 'Records')) + (route.name === 'landing' ? '' : ' · Records by Karma');
  if (!first) { await nextTick(); document.getElementById('r-main')?.focus({preventScroll: true}); }
  first = false;
});

onMounted(() => {
  startRouter();
  onUnauthorized(() => {
    clearSession(); resetStore();
    if (route.auth) navigate('/records/sign-in?next=' + encodeURIComponent(route.full), {replace: true});
  });
  document.title = PAGES[route.name]?.[1] || 'Records';
  guard().then(() => { first = false; });
  // Public pages: learn quietly whether a session exists (header shows "Open Records").
  if (!route.auth) ensureSession().catch(() => {});
});
onUnmounted(() => { stopRouter(); onUnauthorized(null); });
</script>

<template>
  <div v-if="isClassic && ready" class="v2-classic">
    <div class="v2-root r-classic-bar">
      <BrandLogo to="/myspace/records" compact />
      <span class="r-small r-muted">Classic mapping workspace · map arbitrary client files field by field</span>
      <RLink to="/myspace/records" class="r-btn r-sm">Back to Records</RLink>
    </div>
    <ClassicApp />
  </div>
  <div v-else class="v2-root">
    <template v-if="route.auth">
      <div v-if="!ready" class="r-gate" role="status" aria-live="polite">
        <BrandLogo />
        <template v-if="authError">
          <p class="r-alert r-err">{{ authError }}</p>
          <button type="button" class="r-btn r-primary" @click="guard">Try again</button>
        </template>
        <p v-else class="r-muted"><span class="r-spinner" aria-hidden="true"></span> Checking your session…</p>
      </div>
      <AppShell v-else>
        <component :is="page" :key="route.name + ':' + (route.params.id || '')" />
      </AppShell>
    </template>
    <PublicShell v-else>
      <component :is="page" :key="route.name" />
    </PublicShell>
  </div>
</template>

<style>
.r-gate{min-height:100vh;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:18px;padding:24px;text-align:center}
.v2-classic{min-height:100vh}
.v2-root.r-classic-bar{min-height:0;display:flex;align-items:center;gap:16px;flex-wrap:wrap;padding:8px 16px;border-bottom:3px solid var(--r-orange);background:#fff;position:relative;z-index:10}
.v2-root.r-classic-bar .r-btn{margin-left:auto}
</style>

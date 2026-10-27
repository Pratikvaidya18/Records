<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Records v2 root: public site + authenticated app. Mount this component; it
// owns routing (history API), the auth guard (GET /api/v2/me), the screen
// registry (route name = MENU_CONFIG screen id) and the shells.
import '@fontsource/manrope/500.css';
import '@fontsource/manrope/600.css';
import '@fontsource/manrope/700.css';
import '@fontsource/manrope/800.css';
import '@fontsource/dm-sans/400.css';
import '@fontsource/dm-sans/500.css';
import '@fontsource/dm-sans/700.css';
import '../../../docs/design/Records_UI_UX/design-tokens.css';
import './tokens.css';
import './base.css';
import {computed, onMounted, onUnmounted, ref, watch, nextTick, defineAsyncComponent, h} from 'vue';
import {route, navigate, startRouter, stopRouter} from './router.js';
import {session, loadMe, onUnauthorized, clearSession} from './api.js';
import {resetStore} from './store.js';
import {SCREENS, allowed, P} from './nav.js';
import PublicShell from './components/PublicShell.vue';
import AppShell from './components/AppShell.vue';
import BrandLogo from './components/BrandLogo.vue';
import RLink from './components/RLink.vue';
import Unavailable from './components/Unavailable.vue';
import {ORG_PAGES, ChooseClient} from './org/pages.js'; // phase 2 A
import {ORG_TITLES} from './org/routes.js';
import {wctx, needsClientFor} from './workContext.js';
import Landing from './pages/Landing.vue';
import Coverage from './pages/Coverage.vue';
import Pricing from './pages/Pricing.vue';
import Signup from './pages/Signup.vue';
import Login from './pages/Login.vue';
import Help from './pages/Help.vue';
import RuleCatalogue from './pages/RuleCatalogue.vue';
import MySpace from './pages/MySpace.vue';
import Overview from './pages/Overview.vue';
import Queue from './pages/Queue.vue';
import Onboarding from './pages/Onboarding.vue';
import Records from './pages/Records.vue';
import InputTemplates from './pages/InputTemplates.vue';
import Repository from './pages/Repository.vue';
import InspectionPack from './pages/InspectionPack.vue';
import Returns from './pages/Returns.vue';
import Rules from './pages/Rules.vue';
import OrgProfile from './pages/OrgProfile.vue';
import Members from './pages/Members.vue';
import Locations from './pages/Locations.vue';
import Data from './pages/Data.vue';
import LibraryDetail from './pages/LibraryDetail.vue';
import Billing from './pages/Billing.vue';
import NoticeData from './pages/NoticeData.vue';
import ServiceQueue from './pages/ServiceQueue.vue'; // phase 2 C
import ServiceCase from './pages/ServiceCase.vue'; // phase 2 C
import ReturnWork from './pages/ReturnWork.vue'; // phase 2 C
import ReturnsInsight from './pages/ReturnsInsight.vue'; // phase 2 C
import OpsCenter from './pages/OpsCenter.vue'; // phase 2 C
import ReturnsDesk from './pages/ReturnsDesk.vue'; // phase 2 C
import ReturnFormEditor from './pages/ReturnFormEditor.vue'; // phase 2 C
import {B_PAGES, B_TITLES} from './pages/review/index.js'; // phase 2 B
import {ADMIN_PAGES} from './pages/admin/index.js'; // phase 2 E
import {D_PAGES} from './pages/gov/index.js'; // phase 2 D: governance and owner-sitemap library/template screens
import {labelFor, loadLabelOverrides} from './gov-nav.js'; // phase 2 D: published label overrides (GOV05)
import {N_PAGES} from './pages/alerts/index.js'; // phase 2 N: compliance calendar, reminders, outbox, penalty reference
import {O1_PAGES} from './pages/empdocs/index.js'; // workstream O1: employee documents and signing
import {V_PAGES} from './pages/freshness/index.js'; // workstream V: data freshness
import {O2_PAGES} from './pages/o2/index.js'; // phase 2 O2: display-notice proof, year-end consolidation
import {K_PAGES} from './pages/settings/index.js'; // workstream K: settings and decisions
import {I_PAGES} from './pages/integrations/index.js'; // workstream I: integrations
// The classic pilot mapping workspace is large; load it only when opened.
const ClassicApp = defineAsyncComponent(() => import('../App.vue'));

const GovRules = {name: 'GovRules', render: () => h(Unavailable, {screenId: 'GOV02'}, () => [
  h('h2', {class: 'r-section'}, 'Read-only reference available now'),
  h('p', {class: 'r-small r-muted'}, 'The regime per wage period and the effective-dated parameters the engine uses, with their sources.'),
  h(Rules, {embedded: true}),
])};

// Owner-sitemap screens (phase 2 workstream H), loaded on first use.
const OWNER_PAGES = Object.fromEntries(Object.entries(import.meta.glob('./pages/owner/*.vue')).map(([path, load]) => [path.split('/').pop().replace('.vue', ''), defineAsyncComponent(load)]));
const OWNER_PAGE_OF = {'CL-SCOPE-01': 'ScopeBuilder', 'CL-SCOPE-02': 'ScopeMatrix', 'CL-SCOPE-03': 'ObligationDetail', 'CL-SCOPE-04': 'ScopeOverrides', 'CL-SCOPE-05': 'ScopeRequests',
  'CL-RUN-03': 'ApplicabilityConfig', 'CL-EVD-01': 'EvidenceVault', 'CL-REC-01': 'RecordsWorkspace', 'CL-REC-02': 'EvidenceUpload', 'CL-REC-03': 'RecordsBinder',
  'CL-REP-02': 'RegisterViewer', 'CL-REP-04': 'BinderExport', 'CL-INS-01': 'InsightsScore', 'CL-INS-02': 'Anomalies', 'CL-INS-03': 'Recommendations', 'CL-INS-04': 'Trends',
  'CL-TASK-01': 'Tasks', 'CL-TASK-02': 'TaskDetail', 'CL-TASK-03': 'TaskSla', 'ADM-SCORE-01': 'ScoreConfig', 'ADM-ANOM-01': 'AnomalyConfig'};

// Screen id (or extra route name) → [component, props].
const PAGES = {
  PUB01: [Landing], PUB02: [Pricing], PUB03: [Coverage], PUB04: [Login], PUB05: [Onboarding], PUB06: [Help], signup: [Signup], 'rule-catalogue': [RuleCatalogue],
  HOME01: [MySpace], HOME02: [Overview], HOME03: [Queue],
  ORG02: [OrgProfile], ORG03: [Locations], ORG04: [Members],
  RUN06: [InputTemplates],
  RET01: [Returns, {mode: 'overview'}], RET03: [Returns, {mode: 'reminders'}],
  REP01: [Repository], REP02: [InspectionPack], ADM03: [Billing],
  GOV02: [GovRules],
  data: [Data], 'library-detail': [LibraryDetail], 'notice-data': [NoticeData],
  ...B_PAGES, // phase 2 B (pages/review/index.js)
  ...ADMIN_PAGES, // phase 2 E (pages/admin/index.js)
};
Object.assign(PAGES, D_PAGES); // phase 2 D (pages/gov/index.js)
Object.assign(PAGES, N_PAGES); // phase 2 N (pages/alerts/index.js)
Object.assign(PAGES, O1_PAGES); // workstream O1 (pages/empdocs/index.js)
Object.assign(PAGES, V_PAGES); // workstream V (pages/freshness/index.js)
Object.assign(PAGES, O2_PAGES); // phase 2 O2 (pages/o2/index.js)
Object.assign(PAGES, K_PAGES); // workstream K (pages/settings/index.js)
Object.assign(PAGES, I_PAGES); // workstream I (pages/integrations/index.js)
PAGES['DR-01'] = [defineAsyncComponent(() => import('./pages/docreview/DocReviews.vue'))]; // workstream DR: document reviews
Object.assign(PAGES, ORG_PAGES); // phase 2 A: ORG01/02, CON01/02, CTR01/02 and the CL-* onboarding screens
const EXTRA_TITLES = {signup: 'Create your account', 'rule-catalogue': 'Rule catalogue', data: 'Data', 'library-detail': 'Format', classic: 'Classic mapping workspace', 'notice-data': 'Notice data', ...B_TITLES};
Object.assign(EXTRA_TITLES, ORG_TITLES);
Object.assign(PAGES, {KAR01: [ServiceQueue], KAR02: [ServiceCase], RET02: [ReturnWork], 'returns-evidence': [ReturnsInsight, {mode: 'vault'}], 'returns-summary': [ReturnsInsight, {mode: 'summary'}], 'returns-queue': [ReturnsDesk], 'returns-form': [ReturnFormEditor], ops: [OpsCenter], 'ops-queue': [OpsCenter], 'ops-client': [OpsCenter]}); // phase 2 C
Object.assign(EXTRA_TITLES, {'returns-evidence': 'Returns evidence vault', 'returns-summary': 'Returns summary', 'returns-queue': 'Returns queue', 'returns-form': 'Returns form editor', ops: 'Ops control centre', 'ops-queue': 'Ops queue', 'ops-client': 'Client timeline and notes'}); // phase 2 C
function pageFor(name) {
  if (PAGES[name]) return PAGES[name];
  if (OWNER_PAGE_OF[name]) return [OWNER_PAGES[OWNER_PAGE_OF[name]]];
  if (/^RUN\d+$/.test(name)) return [Records];
  return [Unavailable, {screenId: name}];
}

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
    if (route.unknown && window.location.pathname !== P.home) navigate(P.home, {replace: true});
    return;
  }
  if (session.user) return;
  try {
    const me = await ensureSession();
    if (!me && route.auth) navigate(P.signIn + '?next=' + encodeURIComponent(route.full), {replace: true});
  } catch (e) {
    authError.value = e.message;
  }
}

// Public screens a signed-in person reaches from the workspace menu stay inside the app shell.
const IN_APP_WHEN_SIGNED_IN = new Set(['PUB06', 'rule-catalogue']);
const inApp = computed(() => route.auth || (Boolean(session.user) && IN_APP_WHEN_SIGNED_IN.has(route.name)));
const forbidden = computed(() => route.auth && Boolean(session.user) && !allowed(route.name));
const page = computed(() => forbidden.value ? [Unavailable, {screenId: route.name, forbidden: true}] : needsClientFor(route.name) ? [ChooseClient] : pageFor(route.name)); // phase 2 A: consultant client gate
const ready = computed(() => !route.auth || Boolean(session.user));
const isClassic = computed(() => route.name === 'classic');
const title = () => (SCREENS[route.name] ? labelFor(route.name, SCREENS[route.name].title) : EXTRA_TITLES[route.name] || 'Records'); // phase 2 D: label overrides
// Records keeps one instance across its steps (the run context must survive).
const pageKey = computed(() => /^RUN\d+$/.test(route.name) && route.name !== 'RUN06' ? 'run:' + (route.params.runId || '') : route.name + ':' + JSON.stringify(route.params) + ':ctx' + wctx.version); // phase 2 A: re-mount on a context switch

let first = true;
watch(() => route.full, async () => {
  await guard();
  document.title = route.name === 'PUB01' ? 'Records · ComplyMgmt.ai — registers and returns from your payroll data' : title() + ' · Records · ComplyMgmt.ai';
  if (!first) { await nextTick(); document.getElementById('r-main')?.focus({preventScroll: true}); }
  first = false;
});

onMounted(() => {
  startRouter();
  loadLabelOverrides(); // phase 2 D: GET /config/labels (cosmetic; MENU_CONFIG titles without it)
  onUnauthorized(() => {
    clearSession(); resetStore();
    if (route.auth) navigate(P.signIn + '?next=' + encodeURIComponent(route.full), {replace: true});
  });
  document.title = route.name === 'PUB01' ? 'Records · ComplyMgmt.ai — registers and returns from your payroll data' : title() + ' · Records · ComplyMgmt.ai';
  guard().then(() => { first = false; });
  // Public pages: learn quietly whether a session exists (header shows "Open Records").
  if (!route.auth) ensureSession().catch(() => {});
});
onUnmounted(() => { stopRouter(); onUnauthorized(null); });
</script>

<template>
  <div v-if="isClassic && ready" class="v2-classic">
    <div class="v2-root r-classic-bar">
      <BrandLogo :to="P.overview" compact />
      <span class="r-small r-muted">Classic mapping workspace · map arbitrary client files field by field</span>
      <RLink :to="P.overview" class="r-btn r-sm">Back to Records</RLink>
    </div>
    <ClassicApp />
  </div>
  <div v-else class="v2-root">
    <template v-if="inApp">
      <div v-if="!ready" class="r-gate" role="status" aria-live="polite">
        <BrandLogo />
        <template v-if="authError">
          <p class="r-alert r-err">{{ authError }}</p>
          <button type="button" class="r-btn r-primary" @click="guard">Try again</button>
        </template>
        <p v-else class="r-muted"><span class="r-spinner" aria-hidden="true"></span> Checking your session…</p>
      </div>
      <AppShell v-else>
        <component :is="page[0]" v-bind="page[1] || {}" :key="pageKey" />
      </AppShell>
    </template>
    <PublicShell v-else>
      <component :is="page[0]" v-bind="page[1] || {}" :key="route.name" />
    </PublicShell>
  </div>
</template>

<style>
.r-gate{min-height:100vh;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:18px;padding:24px;text-align:center}
.v2-classic{min-height:100vh}
.v2-root.r-classic-bar{min-height:0;display:flex;align-items:center;gap:16px;flex-wrap:wrap;padding:8px 16px;border-bottom:3px solid var(--r-orange);background:#fff;position:relative;z-index:10}
.v2-root.r-classic-bar .r-btn{margin-left:auto}
</style>

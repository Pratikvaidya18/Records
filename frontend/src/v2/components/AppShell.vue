<script setup>
import {ref, watch, onMounted, onUnmounted, computed, nextTick} from 'vue';
import BrandLogo from './BrandLogo.vue';
import RLink from './RLink.vue';
import Icon from './Icon.vue';
import RightRail from './RightRail.vue';
import SupportBanner from './admin/SupportBanner.vue'; // phase 2 E
import NotificationBell from './admin/NotificationBell.vue'; // phase 2 E
import ContextSwitcher from './ContextSwitcher.vue'; // phase 2 A
import PortfolioMonth from './PortfolioMonth.vue';
import {wctx, installClientHeaderGuard, saveContext} from '../workContext.js';
import {snapWorkspacePeriod, pinnedPeriod} from '../consultantDesk.js';
import {markCurrentClient} from '../portfolioCurrent.js';
import {ORG_PARENT} from '../org/routes.js';
import {route, navigate} from '../router.js';
import {session, logout} from '../api.js';
import {store, refreshDatasets, refreshBundles, hasSampleData, currentTier, runningBundles, resetStore, run, runFrom, runTo} from '../store.js';
import {sidebar, access, MENUS, SCREENS, P, OWNER_PARENT} from '../nav.js';
import {iconFor} from '../icons.js';
import {inlineFor, chatBus} from '../inline.js';
import {TIER_SHORT, orgKindLabel, periodLabel} from '../constants.js';
import HelpDrawer from './HelpDrawer.vue';

installClientHeaderGuard();

const open = ref(false);
const helpOpen = ref(false);
const signingOut = ref(false);
function panePref(key) {
  try { return localStorage.getItem(key) === 'open'; } catch { return false; }
}
const testOpen = import.meta.env.MODE === 'test';
const sideMini = ref(testOpen ? false : !panePref('records.nav.side'));
const railMini = ref(testOpen ? false : !panePref('records.nav.rail'));
function remember(key, mini) {
  try { localStorage.setItem(key, mini ? 'mini' : 'open'); } catch { /* private mode: the choice lasts for this view only */ }
}
function toggleSide() { sideMini.value = !sideMini.value; remember('records.nav.side', sideMini.value); }
function toggleRail() { railMini.value = !railMini.value; remember('records.nav.rail', railMini.value); }
watch(() => route.full, () => { open.value = false; helpOpen.value = false; });
// A sidebar click answered inline on MySpace closes the mobile drawer too.
watch(() => chatBus.seq, () => { open.value = false; });

// Right rail beside the content on wide screens (≥1200px). Narrower, in a real
// browser, it moves below the content; without matchMedia it is not rendered.
const mq = typeof window.matchMedia === 'function' ? window.matchMedia('(min-width: 1200px)') : null;
const wide = ref(Boolean(mq?.matches));
const onMq = e => { wide.value = e.matches; };
const onKey = e => {
  if (e.key !== 'Escape') return;
  if (helpOpen.value) { helpOpen.value = false; return; }
  if (open.value) { open.value = false; document.querySelector('.r-app-menu')?.focus(); }
};
const portfolio = computed(() => route.name === 'CON01' && route.path === '/records/workspace/clients');
// A saved month that has no payroll (September 2026 over a September 2025
// file) moves to the latest month that does, unless the person pinned it.
let snapKey = '';
watch(() => [wctx.loaded, wctx.requiresClient, wctx.context.entity_id, wctx.context.period, (wctx.periods || []).join('|'), wctx.switching], () => {
  if (!wctx.loaded || !wctx.requiresClient || !wctx.context.entity_id || wctx.switching) return;
  const next = snapWorkspacePeriod(wctx.context.period, wctx.periods, pinnedPeriod());
  if (!next) return;
  const key = `${wctx.context.entity_id}|${next}`;
  if (snapKey === key) return;
  snapKey = key;
  saveContext({
    entity_id: wctx.context.entity_id,
    location_ids: wctx.context.location_ids || [],
    period: next,
  }, `Opening ${periodLabel(next)}, the latest month with payroll…`).catch(() => { snapKey = ''; });
});
function paintCurrent() {
  if (!portfolio.value) return;
  markCurrentClient(document.getElementById('r-main'));
}
let currentObs;
function watchCurrent() {
  currentObs?.disconnect();
  currentObs = null;
  if (!portfolio.value) return;
  paintCurrent();
  const main = document.getElementById('r-main');
  if (main && typeof MutationObserver === 'function') {
    currentObs = new MutationObserver(() => paintCurrent());
    currentObs.observe(main, {childList: true, subtree: true, attributes: true, attributeFilter: ['class']});
  }
}
onMounted(() => {
  if (store.datasets === null) refreshDatasets().catch(() => {});
  if (store.bundles === null) refreshBundles().catch(() => {});
  mq?.addEventListener?.('change', onMq);
  window.addEventListener('keydown', onKey);
  watchCurrent();
});
onUnmounted(() => { currentObs?.disconnect(); mq?.removeEventListener?.('change', onMq); window.removeEventListener('keydown', onKey); });
watch(portfolio, () => nextTick(watchCurrent));

// Which menu item is current: the screen itself, or the menu entry a screen belongs under.
const PARENT = {...ORG_PARENT, RUN02: 'RUN01', RUN04: 'RUN03', RUN05: 'RUN03', RUN07: 'RUN01', RUN08: 'RUN01', RUN09: 'RUN01', RUN10: 'RUN01', RUN11: 'RUN01', RUN12: 'RUN01', RUN13: 'RUN01', RUN14: 'RUN01', RUN15: 'RUN01',
  RET02: 'RET01', data: 'RUN03', 'library-detail': 'REP01', classic: 'RUN06', PUB05: 'HOME01', 'notice-data': 'ORG03'};
const current = computed(() => {
  const ids = new Set(sidebar.value.flatMap(g => g.items.map(i => i.id)));
  if (ids.has(route.name)) return route.name;
  let p = PARENT[route.name] || OWNER_PARENT[route.name];
  while (p && !ids.has(p)) p = PARENT[p];
  return p || '';
});
const BADGE = {HOME03: () => runningBundles.value};
const wsLabel = computed(() => MENUS[access.value.workspace]?.label || '');
const crumb = computed(() => SCREENS[route.name]?.title || '');
const scopeText = computed(() => {
  const n = run.locationIds.length, all = store.locationsTotal || store.locations?.length || 0;
  return !all ? '' : n === all ? `All ${all} locations` : `${n} of ${all} locations`;
});
const periodText = computed(() => !run.periods.length ? '' : run.periods.length === 1 ? periodLabel(run.periods[0]) : `${periodLabel(runFrom.value)} – ${periodLabel(runTo.value)}`);
const initials = computed(() => (session.user?.name || session.user?.email || '?').split(/\s+/).map(s => s[0]).slice(0, 2).join('').toUpperCase());
async function signOut() {
  signingOut.value = true;
  try { await logout(); } catch { /* session cleared locally regardless */ }
  resetStore();
  signingOut.value = false;
  navigate(P.home);
}
</script>
<template>
  <div class="r-app" :class="{'nav-open': open, 'with-rail': wide && access.workspace !== 'administration', 'side-mini': sideMini, 'rail-mini': railMini}">
    <a class="r-skip" href="#r-main">Skip to content</a>
    <header class="r-topbar">
      <button type="button" class="r-btn r-ghost r-sm r-app-menu" :aria-expanded="open" aria-controls="r-side" @click="open = !open"><Icon :name="open ? 'x' : 'menu'" /><span class="r-app-menu-txt">Menu</span></button>
      <div class="r-top-brand"><BrandLogo :to="P.myspace" compact /></div>
      <div class="r-top-org" aria-label="Organisation context" role="group">
        <div class="r-top-crumb">
          <RLink :to="P.myspace" class="r-top-ms r-hide-sm">MySpace</RLink><span class="r-top-sep r-hide-sm" aria-hidden="true">/</span>
          <strong>{{ session.org?.name || 'Your organisation' }}</strong>
        </div>
        <div class="r-top-meta">
          <span class="r-xs r-muted r-hide-sm">{{ orgKindLabel(session.org?.kind) }} · {{ wsLabel }}</span>
          <ContextSwitcher />
          <span v-if="scopeText && !(wctx.available && wctx.loaded)" class="r-ctx-pill r-hide-sm" title="Location scope of the current run">{{ scopeText }}</span>
          <span v-if="periodText && !(wctx.available && wctx.loaded)" class="r-ctx-pill r-hide-sm" title="Processing period of the current run">{{ periodText }}</span>
          <RLink :to="P.billing" class="r-badge r-accent r-plan-badge" :title="'Current plan tier: ' + TIER_SHORT[currentTier]">{{ TIER_SHORT[currentTier] }} plan</RLink>
          <span v-if="hasSampleData" class="r-demo-chip r-hide-sm" title="This organisation has the built-in synthetic demo dataset loaded. All names and numbers in it are invented.">Synthetic demo data</span>
        </div>
      </div>
      <div class="r-top-user">
        <NotificationBell />
        <button type="button" class="r-btn r-ghost r-sm" aria-label="Help for this page" aria-haspopup="dialog" :aria-expanded="helpOpen" @click="helpOpen = true"><Icon name="help" :size="17" /><span class="r-hide-sm">Help</span></button>
        <span class="r-hide-sm r-top-who">{{ session.user?.name || session.user?.email }}<small v-if="access.roleLabel">{{ access.roleLabel }}</small></span>
        <span class="r-avatar" aria-hidden="true">{{ initials }}</span>
        <button type="button" class="r-btn r-sm r-signout" :disabled="signingOut" @click="signOut"><Icon name="logout" :size="17" /><span>{{ signingOut ? 'Signing out…' : 'Sign out' }}</span></button>
      </div>
    </header>
    <SupportBanner />
    <p v-if="hasSampleData" class="r-band-notice" role="note"><strong>Synthetic data</strong><span>This organisation has the built-in demo dataset loaded. All names and numbers in it are invented.</span></p>
    <div class="r-app-frame">
      <aside id="r-side" class="r-side" aria-label="Records navigation">
        <div class="r-side-brand"><BrandLogo :to="P.myspace" compact /></div>
        <button type="button" class="r-side-toggle" :aria-expanded="!sideMini" aria-controls="r-side-nav" :aria-label="sideMini ? 'Show the menu' : 'Hide the menu'" @click="toggleSide">
          <Icon :name="sideMini ? 'chevronRight' : 'arrowLeft'" :size="16" />
          <span class="r-nav-label">{{ sideMini ? 'Show menu' : 'Hide menu' }}</span>
        </button>
        <nav id="r-side-nav" aria-label="Workspace" class="r-side-nav" :data-workspace="access.workspace">
          <div v-for="g in sidebar" :key="g.id" class="r-nav-group" role="group" :aria-labelledby="sideMini ? null : 'nav-g-' + g.id">
            <div :id="'nav-g-' + g.id" class="r-nav-section">{{ g.label }}</div>
            <RLink v-for="item in g.items" :key="item.id" :to="item.to" :inline="inlineFor(item.id, item.status)" class="r-nav-item" :class="{active: current === item.id, off: item.status === 'unavailable'}" :aria-current="current === item.id ? 'page' : null" :aria-label="sideMini ? item.label : undefined" :title="item.label" :data-nav="item.id">
              <Icon :name="iconFor(item.id)" class="r-nav-ico" />
              <span class="r-nav-label">{{ item.label }}</span>
              <span v-if="BADGE[item.id]?.()" class="r-nav-badge" :title="BADGE[item.id]() + ' runs generating now'"><span aria-hidden="true">{{ BADGE[item.id]() }}</span><span class="r-sr">: {{ BADGE[item.id]() }} runs generating now</span></span>
              <span v-else-if="item.status === 'unavailable'" class="r-nav-tag">Unavailable</span>
            </RLink>
          </div>
        </nav>
        <p class="r-side-note r-xs r-muted">Outputs are prepared from your data. Legal certification remains with your compliance reviewer.</p>
      </aside>
      <div v-if="open" class="r-scrim" @click="open = false" aria-hidden="true"></div>
      <div class="r-app-main">
        <div class="r-app-body">
          <main id="r-main" tabindex="-1" class="r-app-content" :aria-busy="wctx.switching ? 'true' : 'false'">
            <nav v-if="crumb" class="r-crumbs r-xs" aria-label="Breadcrumb"><RLink :to="P.myspace">MySpace</RLink> <span aria-hidden="true">/</span> <RLink :to="P.overview">{{ wsLabel || 'Workspace' }}</RLink> <span aria-hidden="true">/</span> <span aria-current="page">{{ crumb }}</span></nav>
            <p v-if="wctx.clientNotice" class="r-alert r-warn" role="status" data-test="client-notice"><span>{{ wctx.clientNotice }}</span> <button type="button" class="r-link-btn" @click="wctx.clientNotice = ''">Dismiss</button></p>
            <PortfolioMonth v-if="portfolio" />
            <slot />
            <div v-if="wctx.switching" class="r-switch-cover" role="status" aria-live="polite" data-test="client-switch"><p><span class="r-spinner" aria-hidden="true"></span> {{ wctx.switching }}</p></div>
          </main>
          <RightRail v-if="(wide || mq) && access.workspace !== 'administration'" :class="{'r-rail-below': !wide}" :mini="railMini && wide" @collapse="toggleRail" @expand="toggleRail" />
        </div>
      </div>
    </div>
    <HelpDrawer v-if="helpOpen" @close="helpOpen = false" />
  </div>
</template>
<style>
.r-app{min-height:100vh;background:var(--r-surface);display:flex;flex-direction:column}
/* header */
.r-topbar{display:grid;grid-template-columns:auto minmax(0,1fr) auto;align-items:center;gap:24px;min-height:var(--r-head-h);padding:10px 28px;background:var(--r-page);border-bottom:1px solid var(--r-rule);position:sticky;top:0;z-index:40;box-shadow:0 2px 12px rgba(18,36,58,.025)}
.r-top-brand{display:flex;align-items:center;min-width:216px}
.r-top-org{display:flex;flex-direction:column;align-items:center;gap:3px;min-width:0;text-align:center}
.r-top-crumb{display:flex;align-items:center;gap:10px;min-width:0;font-size:15px}
.r-top-ms{color:var(--r-text-2);text-decoration:none;font-weight:500}
.r-top-ms:hover{color:var(--r-head);text-decoration:underline}
.r-top-sep{color:#B5BFCB}
.r-top-org strong{font-family:var(--r-font-heading);font-weight:700;color:var(--r-head);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:380px}
.r-top-meta{display:flex;align-items:center;justify-content:center;gap:6px 8px;flex-wrap:wrap;min-width:0}
.r-ctx-pill{font-size:12px;font-weight:600;border:1px solid var(--r-rule);border-radius:999px;padding:1px 10px;background:var(--r-surface);color:var(--r-head)}
.r-plan-badge{text-decoration:none;font-size:12px;padding:1px 10px}
.r-plan-badge:hover{color:var(--r-orange-hover)}
.r-top-meta .r-demo-chip{font-size:11.5px}
.r-top-user{display:flex;align-items:center;gap:12px;justify-content:flex-end}
.r-top-who{display:flex;flex-direction:column;line-height:1.25;text-align:right;font-size:14px;font-weight:600;color:var(--r-head)}
.r-top-who small{color:var(--r-text-2);font-size:12px;font-weight:500;letter-spacing:.02em}
.r-avatar{width:38px;height:38px;border-radius:50%;background:#EEF1F5;border:1px solid var(--r-rule);display:grid;place-items:center;font-size:12.5px;font-weight:700;color:var(--r-neutral);flex-shrink:0}
.r-signout{gap:6px}
.r-switch-cover{position:fixed;inset:0;z-index:80;display:flex;align-items:center;justify-content:center;background:rgba(255,255,255,.78);padding:24px}
.r-switch-cover p{margin:0;display:flex;align-items:center;gap:10px;font-weight:700;font-size:16px;color:var(--r-head)}
/* frame */
.r-app-frame{background:linear-gradient(to right,#fff var(--r-side-w),transparent var(--r-side-w));display:grid;grid-template-columns:var(--r-side-w) minmax(0,1fr);flex:1;min-height:0;transition:grid-template-columns var(--r-dur) var(--r-ease)}
.r-side-toggle{display:flex;align-items:center;gap:12px;width:100%;min-height:40px;margin:0 0 6px;padding:8px 12px;border:0;border-radius:10px;background:transparent;color:var(--r-text-2);font:inherit;font-size:13px;font-weight:600;text-align:left;cursor:pointer}
.r-side-toggle:hover{background:var(--r-surface);color:var(--r-head)}
.r-app.side-mini{--r-side-w:72px}
.r-app.side-mini .r-app-frame{grid-template-columns:72px minmax(0,1fr)}
.r-app.side-mini .r-nav-label,.r-app.side-mini .r-nav-section,.r-app.side-mini .r-side-note,.r-app.side-mini .r-nav-tag{display:none}
.r-app.side-mini .r-side{padding-left:10px;padding-right:10px}
.r-app.side-mini .r-nav-item,.r-app.side-mini .r-side-toggle{justify-content:center;padding-left:0;padding-right:0;gap:0}
.r-app.side-mini .r-nav-item{position:relative}
.r-app.side-mini .r-nav-badge{position:absolute;top:2px;right:2px;min-width:16px;height:16px;padding:0 4px;font-size:10px}
.r-side{background:var(--r-page);border-right:1px solid var(--r-rule);padding:22px 14px 18px;display:flex;flex-direction:column;gap:6px;position:sticky;top:var(--r-head-h);height:calc(100vh - var(--r-head-h));overflow-y:auto;z-index:30;scrollbar-width:thin}
.r-side-brand{display:none}
.r-side-nav{display:flex;flex-direction:column;gap:6px}
.r-nav-group{display:flex;flex-direction:column;gap:2px}
.r-nav-section{font-size:11px;font-weight:700;letter-spacing:.15em;text-transform:uppercase;color:#7B8696;padding:14px 12px 6px}
.r-nav-group:first-child .r-nav-section{padding-top:2px}
.r-nav-item{display:flex;align-items:center;gap:12px;min-height:var(--r-control-h);padding:8px 12px;border-radius:10px;color:#4A5869;text-decoration:none;font-weight:500;font-size:14px;line-height:1.3;position:relative;transition:background var(--r-dur) var(--r-ease),color var(--r-dur) var(--r-ease)}
.r-nav-ico{width:20px;height:20px;color:#7D8A9C;transition:color var(--r-dur) var(--r-ease)}
.r-nav-item:hover{background:var(--r-surface);color:var(--r-head)}
.r-nav-item:hover .r-nav-ico{color:var(--r-head)}
.r-nav-item.active{background:var(--r-orange-tint);color:var(--r-orange-deep);font-weight:600}
.r-nav-item.active .r-nav-ico{color:var(--r-orange)}
.r-nav-item.off{color:#6A7686}
.r-nav-item.off .r-nav-ico{color:#A3ADBA}
.r-nav-label{flex:1;min-width:0}
.r-nav-badge{min-width:22px;height:22px;padding:0 7px;border-radius:999px;background:var(--r-orange-btn);color:#fff;font-size:12px;font-weight:700;display:inline-grid;place-items:center}
.r-nav-tag{font-size:10.5px;font-weight:600;color:#6A7686;background:var(--r-surface);border:1px solid var(--r-rule);border-radius:6px;padding:0 6px;white-space:nowrap;letter-spacing:.01em}
.r-side-note{margin-top:auto;padding:16px 12px 0;border-top:1px solid var(--r-rule);line-height:1.5}
.r-app-main{min-width:0;display:flex;flex-direction:column}
.r-app-body{display:grid;grid-template-columns:minmax(0,1fr);flex:1;min-width:0}
.r-app.with-rail .r-app-body{grid-template-columns:minmax(0,1fr) var(--records-assistance-rail,300px);transition:grid-template-columns var(--r-dur) var(--r-ease)}
.r-app.with-rail.rail-mini .r-app-body{grid-template-columns:minmax(0,1fr) 64px}
.r-app-content{padding:28px 32px 48px;max-width:none;width:100%;outline:none;min-width:0}
.r-crumbs{display:flex;gap:6px;flex-wrap:wrap;color:var(--r-text-2);margin-bottom:14px;font-size:12.5px}
.r-crumbs a{color:var(--r-text-2);text-decoration:none}
.r-crumbs a:hover{color:var(--r-head);text-decoration:underline}
.r-crumbs [aria-current]{color:var(--r-head);font-weight:600}
.r-app-menu{display:none}
.r-scrim{display:none}
@media (max-width:1280px){.r-top-brand{min-width:0}}
@media (max-width:1024px){
  .r-app-content{padding:24px 22px 36px}
  .r-topbar{padding:8px 18px;gap:12px;grid-template-columns:auto auto minmax(0,1fr) auto}
  .r-app-frame{grid-template-columns:minmax(0,1fr);background:none}
  .r-side-toggle{display:none}
  .r-app.side-mini .r-nav-label,.r-app.side-mini .r-nav-section,.r-app.side-mini .r-side-note,.r-app.side-mini .r-nav-tag{display:block}
  .r-app.side-mini .r-nav-label{flex:1}
  .r-app.side-mini .r-nav-item{justify-content:flex-start;gap:12px;padding:8px 12px}
  .r-side{position:fixed;left:0;top:0;bottom:0;height:100vh;width:288px;transform:translateX(-100%);transition:transform var(--r-dur) var(--r-ease),visibility var(--r-dur);box-shadow:var(--r-shadow-3);visibility:hidden;z-index:60;padding-top:16px}
  .r-side-brand{display:block;padding:4px 10px 14px;margin-bottom:6px;border-bottom:1px solid var(--r-rule)}
  .r-app.nav-open .r-side{transform:none;visibility:visible}
  .r-scrim{display:block;position:fixed;inset:0;background:rgba(21,40,63,.38);z-index:55}
  .r-app-menu{display:inline-flex;padding:0 10px}
  .r-top-org{align-items:flex-start;text-align:left}
  .r-top-meta{justify-content:flex-start}
}
@media (max-width:760px){
  .r-topbar{grid-template-columns:auto minmax(0,1fr) auto;row-gap:6px;padding:8px var(--r-gutter)}
  .r-top-brand{grid-column:2;justify-content:flex-start}
  .r-top-user{grid-column:3;grid-row:1}
  .r-top-org{grid-column:1/-1;grid-row:2;flex-direction:row;align-items:center;justify-content:space-between;gap:8px;border-top:1px solid var(--r-rule);padding-top:6px}
  .r-top-crumb{font-size:14px}
  .r-top-org strong{max-width:200px}
  .r-app-content{padding:18px var(--r-gutter) 28px}
  .r-hide-sm{display:none}
  .r-avatar{display:none}
  .r-signout span{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
  .r-signout{padding:0 10px}
  .r-app-menu-txt{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
  .r-app-menu{padding:0 8px;min-height:40px}
  .r-band-notice{font-size:12px;padding:7px var(--r-gutter)}
}
</style>

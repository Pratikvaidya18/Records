<script setup>
import {ref, watch, onMounted, onUnmounted, computed} from 'vue';
import BrandLogo from './BrandLogo.vue';
import RLink from './RLink.vue';
import RightRail from './RightRail.vue';
import {route, navigate} from '../router.js';
import {session, logout} from '../api.js';
import {store, refreshDatasets, refreshBundles, hasSampleData, currentTier, runningBundles, resetStore, run, runFrom, runTo} from '../store.js';
import {sidebar, access, MENUS, SCREENS, P} from '../nav.js';
import {TIER_SHORT, orgKindLabel, periodLabel} from '../constants.js';

const open = ref(false);
const signingOut = ref(false);
watch(() => route.full, () => { open.value = false; });

// Right rail (300px) only on wide screens; below 1200px it is not rendered.
const mq = typeof window.matchMedia === 'function' ? window.matchMedia('(min-width: 1200px)') : null;
const wide = ref(Boolean(mq?.matches));
const onMq = e => { wide.value = e.matches; };
onMounted(() => {
  if (store.datasets === null) refreshDatasets().catch(() => {});
  if (store.bundles === null) refreshBundles().catch(() => {});
  mq?.addEventListener?.('change', onMq);
});
onUnmounted(() => { mq?.removeEventListener?.('change', onMq); });

// Which menu item is current: the screen itself, or the menu entry a screen belongs under.
const PARENT = {RUN02: 'RUN01', RUN04: 'RUN03', RUN05: 'RUN03', RUN07: 'RUN01', RUN08: 'RUN01', RUN09: 'RUN01', RUN10: 'RUN01', RUN11: 'RUN01', RUN12: 'RUN01', RUN13: 'RUN01', RUN14: 'RUN01', RUN15: 'RUN01',
  RET02: 'RET01', data: 'RUN03', 'library-detail': 'REP01', classic: 'RUN06', PUB05: 'HOME01'};
const current = computed(() => {
  const ids = new Set(sidebar.value.flatMap(g => g.items.map(i => i.id)));
  if (ids.has(route.name)) return route.name;
  let p = PARENT[route.name];
  while (p && !ids.has(p)) p = PARENT[p];
  return p || '';
});
const BADGE = {HOME03: () => runningBundles.value};
const wsLabel = computed(() => MENUS[access.value.workspace]?.label || '');
const crumb = computed(() => SCREENS[route.name]?.title || '');
const scopeText = computed(() => {
  const n = run.locationIds.length, all = store.locations?.length || 0;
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
  <div class="r-app" :class="{'nav-open': open, 'with-rail': wide}">
    <a class="r-skip" href="#r-main">Skip to content</a>
    <aside id="r-side" class="r-side" aria-label="Records navigation">
      <div class="r-side-brand"><BrandLogo :to="P.myspace" /></div>
      <nav aria-label="Workspace" class="r-side-nav" :data-workspace="access.workspace">
        <div v-for="g in sidebar" :key="g.id" class="r-nav-group" role="group" :aria-labelledby="'nav-g-' + g.id">
          <div :id="'nav-g-' + g.id" class="r-nav-section">{{ g.label }}</div>
          <RLink v-for="item in g.items" :key="item.id" :to="item.to" class="r-nav-item" :class="{active: current === item.id, off: item.status === 'unavailable'}" :aria-current="current === item.id ? 'page' : null" :data-nav="item.id">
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
      <header class="r-topbar">
        <button type="button" class="r-btn r-ghost r-sm r-app-menu" :aria-expanded="open" aria-controls="r-side" @click="open = !open"><span aria-hidden="true">☰</span> Menu</button>
        <div class="r-top-org" aria-label="Organisation context" role="group">
          <strong>{{ session.org?.name || 'Your organisation' }}</strong>
          <span class="r-xs r-muted r-hide-sm">{{ orgKindLabel(session.org?.kind) }} · {{ wsLabel }}</span>
          <span v-if="scopeText" class="r-ctx-pill r-hide-sm" title="Location scope of the current run">{{ scopeText }}</span>
          <span v-if="periodText" class="r-ctx-pill r-hide-sm" title="Processing period of the current run">{{ periodText }}</span>
          <RLink :to="P.billing" class="r-badge r-accent r-plan-badge" :title="'Current plan tier: ' + TIER_SHORT[currentTier]">{{ TIER_SHORT[currentTier] }} plan</RLink>
          <span v-if="hasSampleData" class="r-demo-chip" title="This organisation has the built-in synthetic demo dataset loaded. All names and numbers in it are invented.">Synthetic demo data</span>
        </div>
        <div class="r-top-user">
          <span class="r-avatar" aria-hidden="true">{{ initials }}</span>
          <span class="r-hide-sm r-small r-top-who">{{ session.user?.name || session.user?.email }}<small v-if="access.roleLabel">{{ access.roleLabel }}</small></span>
          <button type="button" class="r-btn r-sm" :disabled="signingOut" @click="signOut">{{ signingOut ? 'Signing out…' : 'Sign out' }}</button>
        </div>
      </header>
      <div class="r-app-body">
        <main id="r-main" tabindex="-1" class="r-app-content">
          <nav v-if="crumb" class="r-crumbs r-xs" aria-label="Breadcrumb"><RLink :to="P.myspace">MySpace</RLink> <span aria-hidden="true">/</span> <RLink :to="P.overview">{{ wsLabel || 'Workspace' }}</RLink> <span aria-hidden="true">/</span> <span aria-current="page">{{ crumb }}</span></nav>
          <slot />
        </main>
        <RightRail v-if="wide" />
      </div>
    </div>
  </div>
</template>
<style>
.r-app{display:grid;grid-template-columns:var(--records-sidebar,240px) minmax(0,1fr);min-height:100vh;background:var(--r-surface)}
.r-side{background:var(--r-page);border-right:1px solid var(--r-rule);padding:18px 12px;display:flex;flex-direction:column;gap:12px;position:sticky;top:0;height:100vh;overflow-y:auto;z-index:30}
.r-side-brand{padding:4px 10px 12px;border-bottom:1px solid var(--r-rule)}
.r-side-nav{display:flex;flex-direction:column;gap:4px}
.r-nav-group{display:flex;flex-direction:column;gap:1px}
.r-nav-section{font-family:var(--r-font-heading);font-size:11.5px;font-weight:800;letter-spacing:.1em;text-transform:uppercase;color:var(--r-text-3);padding:12px 12px 4px}
.r-nav-item{display:flex;align-items:center;gap:8px;min-height:var(--records-touch-target,44px);padding:6px 12px;border-radius:var(--r-radius-sm);color:var(--r-text);text-decoration:none;font-weight:500;font-size:var(--r-fs-sm);line-height:1.3;position:relative}
.r-nav-item:hover{background:var(--r-surface);color:var(--r-text)}
.r-nav-item.active{background:var(--r-orange-tint);color:var(--r-orange-ink);font-weight:700}
.r-nav-item.active::before{content:"";position:absolute;left:0;top:8px;bottom:8px;width:3px;border-radius:3px;background:var(--r-orange)}
.r-nav-item.off{color:var(--r-text-2)}
.r-nav-label{flex:1;min-width:0}
.r-nav-badge{min-width:22px;height:22px;padding:0 7px;border-radius:999px;background:var(--r-orange);color:#fff;font-size:12px;font-weight:700;display:inline-grid;place-items:center}
.r-nav-tag{font-size:10px;font-weight:700;color:var(--r-text-3);border:1px dashed var(--r-rule-strong);border-radius:999px;padding:1px 6px;text-transform:uppercase;letter-spacing:.04em;white-space:nowrap}
.r-side-note{margin-top:auto;padding:12px 10px 0;border-top:1px solid var(--r-rule)}
.r-app-main{min-width:0;display:flex;flex-direction:column}
.r-app-body{display:grid;grid-template-columns:minmax(0,1fr);flex:1;min-width:0}
.r-app.with-rail .r-app-body{grid-template-columns:minmax(0,1fr) var(--records-assistance-rail,300px)}
.r-topbar{display:flex;align-items:center;justify-content:space-between;gap:12px;min-height:68px;padding:8px 28px;background:var(--r-page);border-bottom:1px solid var(--r-rule);position:sticky;top:0;z-index:20;box-shadow:var(--r-shadow-1)}
.r-top-org{display:flex;align-items:center;gap:10px;flex-wrap:wrap;min-width:0}
.r-top-org strong{font-family:var(--r-font-heading);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:280px}
.r-ctx-pill{font-size:12.5px;font-weight:600;border:1px solid var(--r-rule);border-radius:999px;padding:2px 10px;background:var(--r-surface)}
.r-plan-badge{text-decoration:none}
.r-top-user{display:flex;align-items:center;gap:10px}
.r-top-who{display:flex;flex-direction:column;line-height:1.2}
.r-top-who small{color:var(--r-text-3);font-size:11.5px}
.r-avatar{width:34px;height:34px;border-radius:50%;background:var(--r-surface-2);display:grid;place-items:center;font-size:12px;font-weight:700;color:var(--r-text-2)}
.r-app-content{padding:24px 28px 32px;max-width:1320px;width:100%;outline:none;min-width:0}
.r-crumbs{display:flex;gap:6px;flex-wrap:wrap;color:var(--r-text-3);margin-bottom:10px}
.r-crumbs a{color:var(--r-text-2)}
.r-app-menu{display:none}
.r-scrim{display:none}
@media (max-width:1199px){.r-rail{display:none}}
@media (max-width:1024px){.r-app-content{padding:22px}.r-topbar{padding:8px 22px}}
@media (max-width:1024px){
  .r-app{grid-template-columns:minmax(0,1fr)}
  .r-side{position:fixed;left:0;top:0;bottom:0;width:280px;transform:translateX(-100%);transition:transform var(--r-dur) var(--r-ease);box-shadow:var(--r-shadow-3);visibility:hidden}
  .r-app.nav-open .r-side{transform:none;visibility:visible}
  .r-scrim{display:block;position:fixed;inset:0;background:rgba(31,35,40,.35);z-index:25}
  .r-app-menu{display:inline-flex}
}
@media (max-width:760px){
  .r-app-content{padding:16px var(--r-gutter)}
  .r-topbar{padding:8px var(--r-gutter)}
  .r-hide-sm{display:none}
  .r-top-org strong{max-width:140px}
}
</style>

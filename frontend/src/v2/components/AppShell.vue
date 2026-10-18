<script setup>
import {ref, watch, onMounted, onUnmounted, computed} from 'vue';
import BrandLogo from './BrandLogo.vue';
import RLink from './RLink.vue';
import RightRail from './RightRail.vue';
import {route, navigate} from '../router.js';
import {session, logout} from '../api.js';
import {store, refreshDatasets, refreshBundles, hasSampleData, currentTier, runningBundles, resetStore} from '../store.js';
import {TIER_SHORT, orgKindLabel} from '../constants.js';

const open = ref(false);
const signingOut = ref(false);
watch(() => route.full, () => { open.value = false; });

// Right rail only on wide screens; below 1200px it is not rendered at all.
const mq = typeof window.matchMedia === 'function' ? window.matchMedia('(min-width: 1200px)') : null;
const wide = ref(Boolean(mq?.matches));
const onMq = e => { wide.value = e.matches; };
onMounted(() => {
  if (store.datasets === null) refreshDatasets().catch(() => {});
  if (store.bundles === null) refreshBundles().catch(() => {});
  mq?.addEventListener?.('change', onMq);
});
onUnmounted(() => { mq?.removeEventListener?.('change', onMq); });

/**
 * The approved information architecture (docs/visual-reference shell()).
 * Role items derive from the organisation kind in /me, never from the URL.
 */
const kind = computed(() => session.org?.kind || '');
const nav = computed(() => {
  const items = [
    {to: '/', label: 'Records overview', icon: '◉', match: () => false},
    {to: '/records/workspace/billing', label: 'Plans & pricing', icon: '▤', match: p => p === '/records/workspace/billing'},
    {to: '/myspace/records', label: 'MySpace', icon: '⌂', match: p => p === '/myspace/records' || p === '/records/onboarding'},
    {section: 'Workspace'},
    {to: '/records/workspace/runs/new/context', label: 'Records', icon: '▦', badge: runningBundles.value, badgeTitle: 'bundles currently running', match: p => p === '/records/workspace/runs/new/context' || p.startsWith('/app/bundles/')},
    {to: '/records/workspace/repository', label: 'Repository', icon: '▱', match: p => p === '/records/workspace/repository' || p.startsWith('/records/workspace/library/')},
    {to: '/records/workspace/returns/reminders', label: 'Returns & reminders', icon: '◷', match: p => p === '/records/workspace/returns/reminders'},
  ];
  if (kind.value === 'consultant') items.push({to: '/app/clients', label: 'Client workspaces', icon: '◫', tag: 'Limited', match: p => p === '/app/clients'});
  if (kind.value === 'managed_service') items.push({to: '/app/service', label: 'Service queue', icon: '⇄', match: p => p === '/app/service'});
  items.push({to: '/app/rules', label: 'Rule & form builder', icon: '⌘', tag: 'Read-only', match: p => p === '/app/rules'});
  items.push({section: 'Setup'});
  items.push({to: '/records/workspace/locations', label: 'Locations', icon: '⌖', match: p => p === '/records/workspace/locations'});
  items.push({to: '/records/workspace/data', label: 'Data', icon: '⇪', match: p => p === '/records/workspace/data'});
  items.push({to: '/records/workspace/classic-mapping', label: 'Classic mapping', icon: '⇆', match: p => p === '/records/workspace/classic-mapping'});
  return items;
});
const isActive = item => item.match(route.path);
const initials = computed(() => (session.user?.name || session.user?.email || '?').split(/\s+/).map(s => s[0]).slice(0, 2).join('').toUpperCase());
async function signOut() {
  signingOut.value = true;
  try { await logout(); } catch { /* session cleared locally regardless */ }
  resetStore();
  signingOut.value = false;
  navigate('/');
}
</script>
<template>
  <div class="r-app" :class="{'nav-open': open, 'with-rail': wide}">
    <a class="r-skip" href="#r-main">Skip to content</a>
    <aside id="r-side" class="r-side" aria-label="Records navigation">
      <div class="r-side-brand"><BrandLogo to="/myspace/records" /></div>
      <nav aria-label="App" class="r-side-nav">
        <template v-for="item in nav" :key="item.to || item.section">
          <div v-if="item.section" class="r-nav-section" role="presentation">{{ item.section }}</div>
          <RLink v-else :to="item.to" class="r-nav-item" :class="{active: isActive(item)}" :aria-current="isActive(item) ? 'page' : null" :data-nav="item.label">
            <span class="r-nav-icon" aria-hidden="true">{{ item.icon }}</span><span class="r-nav-label">{{ item.label }}</span>
            <span v-if="item.badge" class="r-nav-badge" :title="item.badge + ' ' + item.badgeTitle"><span aria-hidden="true">{{ item.badge }}</span><span class="r-sr">: {{ item.badge }} {{ item.badgeTitle }}</span></span>
            <span v-else-if="item.tag" class="r-nav-tag">{{ item.tag }}</span>
          </RLink>
        </template>
      </nav>
      <p class="r-side-note r-xs r-muted">Outputs are prepared from your data. Legal certification remains with your compliance reviewer.</p>
    </aside>
    <div v-if="open" class="r-scrim" @click="open = false" aria-hidden="true"></div>
    <div class="r-app-main">
      <header class="r-topbar">
        <button type="button" class="r-btn r-ghost r-sm r-app-menu" :aria-expanded="open" aria-controls="r-side" @click="open = !open"><span aria-hidden="true">☰</span> Menu</button>
        <div class="r-top-org" aria-label="Organisation context" role="group">
          <span class="r-xs r-muted r-hide-sm">MySpace /</span>
          <strong>{{ session.org?.name || 'Your organisation' }}</strong>
          <span class="r-xs r-muted r-hide-sm">{{ orgKindLabel(session.org?.kind) }}</span>
          <RLink to="/records/workspace/billing" class="r-badge r-accent r-plan-badge" :title="'Current plan tier: ' + TIER_SHORT[currentTier]">{{ TIER_SHORT[currentTier] }} plan</RLink>
          <span v-if="hasSampleData" class="r-demo-chip" title="This organisation has the built-in synthetic demo dataset loaded. All names and numbers in it are invented.">Synthetic demo data</span>
        </div>
        <div class="r-top-user">
          <span class="r-avatar" aria-hidden="true">{{ initials }}</span>
          <span class="r-hide-sm r-small">{{ session.user?.name || session.user?.email }}</span>
          <button type="button" class="r-btn r-sm" :disabled="signingOut" @click="signOut">{{ signingOut ? 'Signing out…' : 'Sign out' }}</button>
        </div>
      </header>
      <div class="r-app-body">
        <main id="r-main" tabindex="-1" class="r-app-content"><slot /></main>
        <RightRail v-if="wide" />
      </div>
    </div>
  </div>
</template>
<style>
.r-app{display:grid;grid-template-columns:248px minmax(0,1fr);min-height:100vh;background:var(--r-surface)}
.r-side{background:#fff;border-right:1px solid var(--r-rule);padding:18px 12px;display:flex;flex-direction:column;gap:14px;position:sticky;top:0;height:100vh;overflow-y:auto;z-index:30}
.r-side-brand{padding:4px 10px 12px;border-bottom:1px solid var(--r-rule)}
.r-side-nav{display:flex;flex-direction:column;gap:2px}
.r-nav-section{font-size:11px;font-weight:700;letter-spacing:.12em;text-transform:uppercase;color:var(--r-text-3);padding:16px 12px 6px}
.r-nav-item{display:flex;align-items:center;gap:12px;min-height:42px;padding:0 12px;border-radius:var(--r-radius-sm);color:var(--r-text);text-decoration:none;font-weight:600;font-size:var(--r-fs-sm);position:relative}
.r-nav-item:hover{background:var(--r-surface);color:var(--r-text)}
.r-nav-item.active{background:var(--r-orange-tint);color:var(--r-orange-ink)}
.r-nav-item.active::before{content:"";position:absolute;left:0;top:8px;bottom:8px;width:3px;border-radius:3px;background:var(--r-orange)}
.r-nav-icon{width:20px;text-align:center;color:var(--r-text-3);font-size:15px}
.r-nav-item.active .r-nav-icon{color:var(--r-orange)}
.r-nav-label{flex:1;min-width:0}
.r-nav-badge{min-width:22px;height:22px;padding:0 7px;border-radius:999px;background:var(--r-orange);color:#fff;font-size:12px;font-weight:700;display:inline-grid;place-items:center}
.r-nav-tag{font-size:10.5px;font-weight:700;color:var(--r-text-3);border:1px solid var(--r-rule);border-radius:999px;padding:1px 7px;text-transform:uppercase;letter-spacing:.04em}
.r-side-note{margin-top:auto;padding:12px 10px 0;border-top:1px solid var(--r-rule)}
.r-app-main{min-width:0;display:flex;flex-direction:column}
.r-app-body{display:grid;grid-template-columns:minmax(0,1fr);flex:1;min-width:0}
.r-app.with-rail .r-app-body{grid-template-columns:minmax(0,1fr) 300px}
.r-topbar{display:flex;align-items:center;justify-content:space-between;gap:12px;min-height:60px;padding:8px 28px;background:#fff;border-bottom:1px solid var(--r-rule);position:sticky;top:0;z-index:20;box-shadow:var(--r-shadow-1)}
.r-top-org{display:flex;align-items:center;gap:10px;flex-wrap:wrap;min-width:0}
.r-top-org strong{white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:280px}
.r-plan-badge{text-decoration:none}
.r-top-user{display:flex;align-items:center;gap:10px}
.r-avatar{width:32px;height:32px;border-radius:50%;background:var(--r-surface-2);display:grid;place-items:center;font-size:12px;font-weight:700;color:var(--r-text-2)}
.r-app-content{padding:28px;max-width:1320px;width:100%;outline:none;min-width:0}
.r-app-menu{display:none}
.r-scrim{display:none}
@media (max-width:1199px){.r-rail{display:none}}
@media (max-width:1024px){.r-app{grid-template-columns:212px minmax(0,1fr)}.r-app-content{padding:22px}.r-topbar{padding:8px 22px}}
@media (max-width:860px){
  .r-app{grid-template-columns:minmax(0,1fr)}
  .r-side{position:fixed;left:0;top:0;bottom:0;width:272px;transform:translateX(-100%);transition:transform var(--r-dur) var(--r-ease);box-shadow:var(--r-shadow-3);visibility:hidden}
  .r-app.nav-open .r-side{transform:none;visibility:visible}
  .r-scrim{display:block;position:fixed;inset:0;background:rgba(31,35,40,.35);z-index:25}
  .r-app-menu{display:inline-flex}
  .r-app-content{padding:16px var(--r-gutter)}
  .r-topbar{padding:8px var(--r-gutter)}
  .r-hide-sm{display:none}
  .r-top-org strong{max-width:140px}
}
</style>

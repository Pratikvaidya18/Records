<script setup>
import {ref, watch} from 'vue';
import BrandLogo from './BrandLogo.vue';
import RLink from './RLink.vue';
import {route} from '../router.js';
import {session} from '../api.js';
import {P} from '../nav.js';
const open = ref(false);
watch(() => route.full, () => { open.value = false; });
// Public header from the spec: Records home · Coverage · Pricing · Help · Sign in.
const links = [[P.home, 'Records home'], [P.coverage, 'Coverage'], [P.pricing, 'Pricing'], [P.help, 'Help']];
</script>
<template>
  <div class="r-public">
    <a class="r-skip" href="#r-main">Skip to content</a>
    <header class="r-pub-head">
      <div class="r-pub-inner">
        <BrandLogo to="/records" />
        <button type="button" class="r-btn r-ghost r-menu-btn" :aria-expanded="open" aria-controls="r-pub-nav" @click="open = !open">
          <span aria-hidden="true">☰</span> Menu
        </button>
        <nav id="r-pub-nav" class="r-pub-nav" :class="{open}" aria-label="Main">
          <RLink v-for="[to, label] in links" :key="to" :to="to" class="r-pub-link" :aria-current="route.path === to ? 'page' : null">{{ label }}</RLink>
          <template v-if="session.user">
            <RLink to="/myspace/records" class="r-btn r-primary">Open Records</RLink>
          </template>
          <template v-else>
            <RLink to="/records/sign-in" class="r-pub-link" :aria-current="route.path === '/records/sign-in' ? 'page' : null">Sign in</RLink>
            <RLink to="/records/sign-up" class="r-btn r-primary">Start free</RLink>
          </template>
        </nav>
      </div>
    </header>
    <main id="r-main" tabindex="-1" class="r-pub-main"><slot /></main>
    <footer class="r-pub-foot">
      <div class="r-pub-inner r-pub-foot-inner">
        <div>
          <BrandLogo compact />
          <p class="r-xs r-muted">Records by Karma · a ComplyMgmt product for Indian registers and returns.</p>
        </div>
        <p class="r-xs r-muted r-pub-legal">Outputs are prepared from your data; legal certification remains with your compliance reviewer. Prices shown are illustrative and checkout runs in test mode.</p>
        <nav aria-label="Footer" class="r-row r-small">
          <RLink to="/records/coverage">Coverage</RLink><RLink to="/records/pricing">Pricing</RLink><RLink to="/records/help">Help</RLink><RLink to="/records/sign-up">Create account</RLink><RLink to="/records/sign-in">Sign in</RLink>
        </nav>
      </div>
    </footer>
  </div>
</template>
<style>
.r-public{display:flex;flex-direction:column;min-height:100vh;background:var(--r-page)}
.r-pub-inner{max-width:1180px;margin:0 auto;padding:0 var(--r-gutter);width:100%}
@media (min-width:768px){.r-pub-inner{padding:0 32px}}
.r-pub-head{position:sticky;top:0;z-index:20;background:rgba(255,255,255,.94);backdrop-filter:saturate(1.2) blur(6px);border-bottom:1px solid var(--r-rule)}
.r-pub-head .r-pub-inner{display:flex;align-items:center;justify-content:space-between;min-height:68px;gap:16px;position:relative}
.r-pub-head::before{content:"";position:absolute;left:0;right:0;top:0;height:3px;background:var(--r-orange)}
.r-pub-nav{display:flex;align-items:center;gap:22px}
.r-pub-link{color:var(--r-text);text-decoration:none;font-weight:600;font-size:var(--r-fs-sm);padding:8px 2px;border-bottom:2px solid transparent}
.r-pub-link:hover{color:var(--r-orange-ink)}
.r-pub-link[aria-current=page]{border-bottom-color:var(--r-orange)}
.r-menu-btn{display:none}
@media (max-width:760px){
  .r-menu-btn{display:inline-flex}
  .r-pub-nav{display:none;position:absolute;top:100%;left:0;right:0;background:#fff;border-bottom:1px solid var(--r-rule);box-shadow:var(--r-shadow-2);flex-direction:column;align-items:stretch;padding:12px var(--r-gutter) 18px;gap:6px}
  .r-pub-nav.open{display:flex}
  .r-pub-link{padding:12px 4px}
}
.r-pub-main{flex:1;outline:none}
.r-pub-foot{border-top:1px solid var(--r-rule);background:var(--r-surface);padding:32px 0 40px;margin-top:64px}
.r-pub-foot-inner{display:grid;grid-template-columns:1.2fr 2fr auto;gap:24px;align-items:start}
.r-pub-foot-inner .r-row{gap:18px}
.r-pub-legal{max-width:520px}
@media (max-width:900px){.r-pub-foot-inner{grid-template-columns:minmax(0,1fr)}}
</style>

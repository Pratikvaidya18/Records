<script setup>
import {ref, watch} from 'vue';
import BrandLogo from './BrandLogo.vue';
import RLink from './RLink.vue';
import Icon from './Icon.vue';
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
          <Icon :name="open ? 'x' : 'menu'" /> Menu
        </button>
        <nav id="r-pub-nav" class="r-pub-nav" :class="{open}" aria-label="Main">
          <RLink v-for="[to, label] in links" :key="to" :to="to" class="r-pub-link" :aria-current="route.path === to ? 'page' : null">{{ label }}</RLink>
          <template v-if="session.user">
            <RLink to="/myspace/records" class="r-btn r-primary r-pub-cta">Open Records</RLink>
          </template>
          <template v-else>
            <RLink to="/records/sign-in" class="r-pub-link" :aria-current="route.path === '/records/sign-in' ? 'page' : null">Sign in</RLink>
            <RLink to="/records/sign-up" class="r-btn r-primary r-pub-cta">Start free</RLink>
          </template>
        </nav>
      </div>
    </header>
    <p class="r-band-notice" role="note"><strong>Synthetic data</strong><span>Examples on this site use invented names and figures. Prices are illustrative and checkout runs in test mode.</span></p>
    <main id="r-main" tabindex="-1" class="r-pub-main"><slot /></main>
    <footer class="r-pub-foot">
      <div class="r-pub-inner r-pub-foot-inner">
        <div class="r-pub-foot-brand">
          <BrandLogo compact />
          <p class="r-small r-muted">Records is a ComplyMgmt.ai product for preparing Indian statutory registers and returns from your own data.</p>
        </div>
        <nav aria-label="Footer" class="r-pub-foot-nav r-small">
          <span class="r-pub-foot-h">Product</span>
          <RLink to="/records/coverage">Coverage</RLink><RLink to="/records/pricing">Pricing</RLink><RLink to="/records/help">Help</RLink>
          <span class="r-pub-foot-h">Account</span>
          <RLink to="/records/sign-up">Create account</RLink><RLink to="/records/sign-in">Sign in</RLink>
        </nav>
        <p class="r-xs r-muted r-pub-legal">Outputs are prepared from your data; legal certification remains with your compliance reviewer. Prices shown are illustrative and checkout runs in test mode.</p>
      </div>
    </footer>
  </div>
</template>
<style>
.r-public{display:flex;flex-direction:column;min-height:100vh;background:var(--r-cream)}
.r-pub-inner{max-width:1200px;margin:0 auto;padding:0 var(--r-gutter);width:100%}
@media (min-width:768px){.r-pub-inner{padding:0 40px}}
.r-pub-head{position:sticky;top:0;z-index:40;background:#fff;border-bottom:1px solid var(--r-rule);box-shadow:0 2px 12px rgba(18,36,58,.025)}
.r-pub-head .r-pub-inner{display:flex;align-items:center;justify-content:space-between;min-height:84px;gap:16px;position:relative}
.r-pub-nav{display:flex;align-items:center;gap:28px}
.r-pub-link{color:#3C4C60;text-decoration:none;font-weight:500;font-size:15px;padding:8px 0;border-bottom:2px solid transparent;transition:color var(--r-dur) var(--r-ease),border-color var(--r-dur) var(--r-ease)}
.r-pub-link:hover{color:var(--r-head)}
.r-pub-link[aria-current=page]{color:var(--r-head);border-bottom-color:var(--r-orange)}
.r-pub-cta{min-height:48px;padding:0 22px;font-size:15px}
.r-menu-btn{display:none}
@media (max-width:900px){.r-pub-nav{gap:18px}.r-pub-link{font-size:14px}}
@media (max-width:760px){
  .r-pub-head .r-pub-inner{min-height:68px}
  .r-menu-btn{display:inline-flex;padding:0 10px}
  .r-pub-nav{display:none;position:absolute;top:100%;left:0;right:0;background:#fff;border-bottom:1px solid var(--r-rule);box-shadow:var(--r-shadow-2);flex-direction:column;align-items:stretch;padding:10px var(--r-gutter) 18px;gap:2px}
  .r-pub-nav.open{display:flex}
  .r-pub-link{padding:12px 4px;border-bottom:1px solid var(--r-rule)}
  .r-pub-link[aria-current=page]{border-bottom-color:var(--r-orange)}
  .r-pub-cta{margin-top:10px}
}
.r-pub-main{flex:1;outline:none}
.r-pub-foot{border-top:1px solid var(--r-rule);background:#fff;padding:40px 0 44px;margin-top:72px}
.r-pub-foot-inner{display:grid;grid-template-columns:minmax(0,1.3fr) minmax(0,1fr);gap:28px 48px;align-items:start}
.r-pub-foot-brand p{margin:14px 0 0;max-width:420px}
.r-pub-foot-nav{display:grid;grid-template-columns:repeat(4,auto);justify-content:end;gap:10px 28px;align-items:center}
.r-pub-foot-h{font-size:11px;font-weight:700;letter-spacing:.14em;text-transform:uppercase;color:var(--r-text-2)}
.r-pub-foot-nav a{color:var(--r-head);text-decoration:none}
.r-pub-foot-nav a:hover{color:var(--r-orange-ink);text-decoration:underline}
.r-pub-legal{grid-column:1/-1;border-top:1px solid var(--r-rule);padding-top:18px;margin:0}
@media (max-width:760px){.r-pub-foot-inner{grid-template-columns:minmax(0,1fr)}.r-pub-foot-nav{justify-content:start;grid-template-columns:repeat(4,auto);gap:10px 18px}}
</style>

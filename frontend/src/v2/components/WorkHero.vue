<script setup>
// Illustrated cream hero for MySpace and the workspace overview. Copy only,
// no numbers; the call to action is passed in (and hidden when not allowed).
import RLink from './RLink.vue';
import Icon from './Icon.vue';
import DocStack from './DocStack.vue';
defineProps({to: {type: String, default: ''}, cta: {type: String, default: ''}, back: {type: String, default: 'PAYROLL DATA'}, front: {type: String, default: 'REGISTER'}});
</script>
<template>
  <section class="r-work-hero" aria-labelledby="r-work-hero-h">
    <div class="r-work-hero-copy">
      <p class="r-eyebrow">From source file to reviewed record</p>
      <h2 id="r-work-hero-h">Less searching.<br>More clarity at every step.</h2>
      <p>Bring the payroll data you already have. Check what it says, resolve the gaps, then prepare the registers that apply to each location for your own review.</p>
      <slot />
      <RLink v-if="to && cta" :to="to" class="r-btn r-primary r-lg">{{ cta }} <Icon name="arrowRight" /></RLink>
    </div>
    <div class="r-work-hero-art"><DocStack :back="back" :front="front" /></div>
  </section>
</template>
<style>
.r-work-hero{display:flex;justify-content:space-between;align-items:center;gap:28px;background:var(--r-cream);border:1px solid var(--r-cream-line);border-radius:var(--r-radius);padding:34px 36px;margin-bottom:24px;overflow:hidden}
.r-work-hero-copy{max-width:560px;min-width:0}
.r-work-hero h2{font-size:clamp(24px,2.4vw,30px);font-weight:500;letter-spacing:-.03em;line-height:1.2;margin:4px 0 14px}
.r-work-hero p:not(.r-eyebrow){color:var(--r-text-2);font-size:16px;line-height:1.65;margin:0 0 20px}
.r-work-hero-art{flex:none;width:240px;margin-right:6px}
@media (max-width:860px){.r-work-hero-art{width:180px}}
@media (max-width:640px){.r-work-hero{padding:24px 20px}.r-work-hero-art{display:none}}
</style>

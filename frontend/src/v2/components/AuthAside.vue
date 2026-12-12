<script setup>
// Navy side panel for sign-in and sign-up. Decorative copy and illustration only.
import Icon from './Icon.vue';
import DocStack from './DocStack.vue';
defineProps({title: {type: String, required: true}, points: {type: Array, default: () => []}});
</script>
<template>
  <aside class="r-auth-aside" aria-label="About Records">
    <p class="r-auth-aside-eyebrow">ComplyMgmt.ai · Records</p>
    <p class="r-auth-aside-title">{{ title }}</p>
    <ul>
      <li v-for="p in points" :key="p"><Icon name="check" :size="18" /><span>{{ p }}</span></li>
    </ul>
    <div class="r-auth-art"><DocStack tone="dark" back="SOURCE FILE" front="REGISTER" /></div>
  </aside>
</template>
<style>
.r-auth-aside{background:var(--r-navy);color:#C4CBD4;border-radius:var(--r-radius);padding:40px 36px;display:flex;flex-direction:column;position:relative;overflow:hidden}
.r-auth-aside::after{content:"";position:absolute;right:-140px;bottom:-160px;width:420px;height:420px;border-radius:50%;background:radial-gradient(closest-side,rgba(223,87,57,.16),rgba(223,87,57,0));pointer-events:none}
.r-auth-aside-eyebrow{font-size:12px;font-weight:700;letter-spacing:.16em;text-transform:uppercase;color:#E9B9A9;margin:0 0 14px}
.r-auth-aside-title{font-family:var(--r-font-heading);color:#fff;font-size:clamp(26px,2.4vw,32px);font-weight:500;letter-spacing:-.03em;line-height:1.18;margin:0 0 22px}
.r-auth-aside ul{list-style:none;padding:0;margin:0 0 24px;display:flex;flex-direction:column;gap:12px}
.r-auth-aside li{display:flex;gap:10px;align-items:flex-start;font-size:15px;line-height:1.5}
.r-auth-aside li .r-ico{color:#F2A58F;margin-top:2px}
.r-auth-art{margin-top:auto;align-self:center;width:250px;position:relative;z-index:1}
@media (max-width:900px){.r-auth-aside{display:none}}
</style>

<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Accessible side drawer / dialog for the owner-sitemap screens: focus moves
// in on open, Escape closes, focus returns to the opener.
import {onMounted, onUnmounted, ref, nextTick} from 'vue';
const props = defineProps({title: {type: String, required: true}, wide: {type: Boolean, default: false}, modal: {type: Boolean, default: false}});
const emit = defineEmits(['close']);
const panel = ref(null);
let opener = null;
const onKey = e => { if (e.key === 'Escape') emit('close'); };
onMounted(async () => {
  opener = document.activeElement;
  window.addEventListener('keydown', onKey);
  await nextTick();
  panel.value?.querySelector('h2')?.focus();
});
onUnmounted(() => { window.removeEventListener('keydown', onKey); try { opener?.focus?.(); } catch { /* gone */ } });
</script>
<template>
  <div class="h-scrim" @click.self="emit('close')">
    <section ref="panel" class="h-drawer" :class="{wide: props.wide, modal: props.modal}" role="dialog" aria-modal="true" :aria-label="title">
      <header class="h-drawer-head">
        <h2 tabindex="-1">{{ title }}</h2>
        <button type="button" class="r-btn r-ghost r-sm" aria-label="Close" @click="emit('close')">Close</button>
      </header>
      <div class="h-drawer-body"><slot /></div>
      <footer v-if="$slots.actions" class="h-drawer-foot"><slot name="actions" /></footer>
    </section>
  </div>
</template>
<style>
.h-scrim{position:fixed;inset:0;background:rgba(32,39,53,.32);z-index:60;display:flex;justify-content:flex-end}
.h-drawer{background:#fff;width:min(520px,100vw);height:100%;display:flex;flex-direction:column;box-shadow:-8px 0 24px rgba(32,39,53,.12)}
.h-drawer.wide{width:min(760px,100vw)}
.h-drawer.modal{margin:auto;height:auto;max-height:92vh;border-radius:16px;width:min(560px,calc(100vw - 32px))}
.h-drawer-head{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:18px 22px;border-bottom:1px solid var(--r-rule)}
.h-drawer-head h2{margin:0;font-size:20px;outline:none}
.h-drawer-body{padding:18px 22px;overflow:auto;flex:1}
.h-drawer-foot{padding:14px 22px;border-top:1px solid var(--r-rule);display:flex;gap:10px;justify-content:flex-end;flex-wrap:wrap}
.h-kv{display:grid;grid-template-columns:minmax(120px,38%) 1fr;gap:6px 14px;margin:0 0 14px}
.h-kv dt{color:var(--r-text-2);font-size:14px}
.h-kv dd{margin:0;font-size:15px;overflow-wrap:anywhere}
.h-list{margin:4px 0 14px;padding-left:20px}
.h-list li{margin:3px 0}
.h-toolbar{display:flex;gap:12px;flex-wrap:wrap;align-items:end;margin-bottom:16px}
.h-toolbar .r-field{min-width:150px;flex:1 1 150px;margin:0}
.h-tiles{display:grid;grid-template-columns:repeat(auto-fit,minmax(170px,1fr));gap:14px;margin-bottom:18px}
.h-tile{background:#fff;border:1px solid var(--r-rule);border-radius:14px;padding:14px 16px}
.h-tile strong{display:block;font-size:26px;font-family:var(--r-font-head,inherit);color:var(--r-head)}
.h-tile span{font-size:14px;color:var(--r-text-2)}
.h-row-actions{display:flex;gap:6px;flex-wrap:wrap}
@media (max-width:560px){.h-kv{grid-template-columns:1fr}.h-drawer-body{padding:14px 16px}}
</style>

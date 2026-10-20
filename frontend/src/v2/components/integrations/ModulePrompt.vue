<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Where Records meets a need another ComplyMgmt.ai module owns (a challan for
// a returns pack, a licence renewal, an inspection notice): subscribed → open
// the module with a signed hand-off; not subscribed → what it does, the plan
// and price (or the pricing page), Subscribe and Request a demo.
import {onMounted, ref} from 'vue';
import {can} from '../../nav.js';
import {getPrompt, openModule, requestDemo} from '../../connectors.js';

const props = defineProps({need: {type: String, required: true}, compact: {type: Boolean, default: false}});
const mod = ref(null), err = ref(''), note = ref(''), busy = ref(false);
onMounted(async () => {
  if (!can('module.read')) return;
  try { mod.value = (await getPrompt(props.need)).module; } catch (e) { err.value = e.message; }
});
async function open() {
  busy.value = true; note.value = '';
  try { await openModule(mod.value.id, {context: props.need}); note.value = 'Opened in a new tab.'; } catch (e) { note.value = e.message; } finally { busy.value = false; }
}
async function demo() {
  busy.value = true; note.value = '';
  try { await requestDemo(mod.value.prompt, props.need); note.value = 'Demo requested: the Karma team will contact you.'; } catch (e) { note.value = e.message; } finally { busy.value = false; }
}
</script>

<template>
  <section v-if="mod" class="r-card r-section i-mp" :class="{'i-mp-compact': compact}" :data-test="'module-prompt-' + need" aria-label="Related ComplyMgmt.ai module">
    <template v-if="mod.state === 'subscribed'">
      <p class="i-mp-line"><strong>{{ mod.title }}</strong> is handled in {{ mod.product }}.
        <button v-if="mod.open?.available && can('module.open')" type="button" class="r-btn r-sm r-primary" :disabled="busy" data-test="module-open" @click="open">Open {{ mod.title }}</button>
        <a v-else-if="mod.open?.plain_url" class="r-btn r-sm" :href="mod.open.plain_url" target="_blank" rel="noopener noreferrer">Open {{ mod.product }}</a>
      </p>
      <p v-if="mod.open && !mod.open.available" class="r-xs r-muted">{{ mod.open.reason }}</p>
    </template>
    <template v-else>
      <p class="i-mp-line"><strong>{{ mod.prompt.title }}</strong><span v-if="mod.state === 'unknown'" class="r-badge r-warn">Subscription not checked</span></p>
      <ul v-if="!compact" class="i-mp-value"><li v-for="v in mod.prompt.value" :key="v">{{ v }}</li></ul>
      <p class="r-small" data-test="module-price"><template v-if="mod.prompt.plan">{{ mod.prompt.plan }}<template v-if="mod.prompt.price"> · {{ mod.prompt.price }}</template></template><template v-else>{{ mod.prompt.price_note }}</template></p>
      <div class="r-row">
        <a class="r-btn r-sm r-primary" :href="mod.prompt.subscribe_url" target="_blank" rel="noopener noreferrer" data-test="module-subscribe">Subscribe</a>
        <button v-if="can('service.request')" type="button" class="r-btn r-sm" :disabled="busy" data-test="module-demo" @click="demo">Request a demo</button>
        <a v-else class="r-btn r-sm" :href="mod.prompt.demo_url" target="_blank" rel="noopener noreferrer">Request a demo</a>
        <a class="r-link-btn r-xs" :href="mod.prompt.pricing_url" target="_blank" rel="noopener noreferrer">Plans and prices</a>
      </div>
    </template>
    <p v-if="note" class="r-xs" role="status">{{ note }}</p>
  </section>
  <p v-else-if="err" class="r-xs r-muted">Module information unavailable: {{ err }}</p>
</template>

<style scoped>
.i-mp { padding: 12px 16px; border-left: 3px solid var(--r-accent, #3b5bdb); }
.i-mp-line { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; margin: 0 0 6px; }
.i-mp-value { margin: 0 0 6px; padding-left: 18px; }
.i-mp-compact { padding: 8px 12px; }
</style>

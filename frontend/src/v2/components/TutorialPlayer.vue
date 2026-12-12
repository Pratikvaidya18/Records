<script setup>
// A screen-by-screen lesson. Play moves through the screens on a timer.
// This is not a recording of a live filing, and it does not submit anything.
import {computed, onUnmounted, ref, watch} from 'vue';

const props = defineProps({
  title: {type: String, required: true},
  steps: {type: Array, required: true},
});
const index = ref(0);
const playing = ref(false);
let timer = 0;
const step = computed(() => props.steps[index.value] || props.steps[0]);
const last = computed(() => index.value >= props.steps.length - 1);

function stop() {
  playing.value = false;
  if (timer) { clearInterval(timer); timer = 0; }
}
function tick() {
  if (last.value) { stop(); return; }
  index.value += 1;
}
function play() {
  if (last.value) index.value = 0;
  stop();
  playing.value = true;
  timer = setInterval(tick, 7000);
}
function go(n) {
  stop();
  index.value = Math.max(0, Math.min(props.steps.length - 1, n));
}
watch(() => props.title, () => { index.value = 0; stop(); });
onUnmounted(stop);
</script>

<template>
  <section class="r-card r-lesson" :aria-label="'Screen-by-screen tutorial: ' + title">
    <div class="r-card-head">
      <h2>Screen-by-screen tutorial</h2>
      <span class="r-xs r-muted">Screen {{ index + 1 }} of {{ steps.length }}</span>
    </div>
    <p class="r-xs r-muted">{{ title }}. Play walks the screens. Nothing is submitted.</p>
    <div class="r-lesson-bar" aria-hidden="true"><span :style="{width: ((index + 1) / steps.length * 100) + '%'}"></span></div>
    <article class="r-lesson-frame">
      <p class="r-eyebrow">{{ step.screen }}</p>
      <h3>What you see</h3>
      <p>{{ step.see }}</p>
      <h3>What you do</h3>
      <p>{{ step.do }}</p>
    </article>
    <div class="r-form-actions">
      <button type="button" class="r-btn r-primary" @click="playing ? stop() : play()">{{ playing ? 'Pause' : (last ? 'Play again' : 'Play') }}</button>
      <button type="button" class="r-btn" :disabled="index === 0" @click="go(index - 1)">Previous screen</button>
      <button type="button" class="r-btn" :disabled="last" @click="go(index + 1)">Next screen</button>
    </div>
  </section>
</template>

<style>
.r-lesson-bar{height:4px;background:var(--r-rule);border-radius:999px;margin:8px 0 14px}
.r-lesson-bar span{display:block;height:100%;background:var(--r-orange-ink);border-radius:999px}
.r-lesson-frame{border:1px solid var(--r-rule);border-radius:var(--r-radius);padding:16px 18px;background:var(--r-page);min-height:180px}
.r-lesson-frame h3{font-size:14px;margin:12px 0 4px}
.r-lesson-frame p{margin:0}
</style>

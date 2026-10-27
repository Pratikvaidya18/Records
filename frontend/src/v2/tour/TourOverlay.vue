<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Guided tour overlay: dims the page, cuts a spotlight around the step's
// anchor and shows the step in a dialog beside it (a bottom or top sheet on
// phones). Keyboard: Esc ends, Left/Right arrows go back and forward, Tab
// stays inside the dialog. Each step is announced to screen readers.
import {ref, computed, watch, nextTick, onMounted, onUnmounted} from 'vue';
import {tour, currentStep, next, back, skip, setTourUser} from './engine.js';
import {session} from '../api.js';

const pop = ref(null);
const box = ref(null); // spotlight rectangle (viewport coordinates)
const pos = ref({}); // dialog position style
const sheet = ref(''); // '' | 'bottom' | 'top' (phones)
const reduced = typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
let lastFocus = null, raf = 0;

const step = computed(() => currentStep());
const n = computed(() => tour.def?.steps?.length || 0);
const last = computed(() => tour.index >= n.value - 1);
const PAD = 8, GAP = 14, MARGIN = 16;

function headerBottom() {
  const h = document.querySelector('.r-topbar');
  const r = h?.getBoundingClientRect?.();
  return r && r.bottom > 0 ? Math.min(r.bottom, window.innerHeight / 3) : 0;
}

function place() {
  const vw = document.documentElement.clientWidth || window.innerWidth, vh = window.innerHeight;
  const el = tour.phase === 'shown' ? tour.target : null;
  const p = pop.value;
  const pw = Math.min(400, vw - 2 * MARGIN), ph = p?.offsetHeight || 220;
  if (!el || !el.isConnected) {
    box.value = null; sheet.value = vw < 640 ? 'bottom' : '';
    pos.value = vw < 640 ? {left: MARGIN + 'px', right: MARGIN + 'px', bottom: MARGIN + 'px'} : {left: Math.round((vw - pw) / 2) + 'px', top: Math.max(MARGIN, Math.round((vh - ph) / 2)) + 'px', width: pw + 'px'};
    return;
  }
  const r = el.getBoundingClientRect();
  const top = Math.max(r.top - PAD, 0), bottom = Math.min(r.bottom + PAD, vh);
  box.value = {left: Math.max(r.left - PAD, 0), top, width: Math.min(r.right + PAD, vw) - Math.max(r.left - PAD, 0), height: Math.max(bottom - top, 0)};
  if (vw < 640) {
    // phones: a sheet at the bottom, or at the top when the anchor is in the lower half
    sheet.value = (r.top + r.bottom) / 2 > vh * 0.55 ? 'top' : 'bottom';
    pos.value = sheet.value === 'top' ? {left: MARGIN + 'px', right: MARGIN + 'px', top: (headerBottom() ? 8 : MARGIN) + 'px'} : {left: MARGIN + 'px', right: MARGIN + 'px', bottom: MARGIN + 'px'};
    return;
  }
  sheet.value = '';
  const left = Math.min(Math.max(r.left, MARGIN), vw - pw - MARGIN);
  let y;
  if (bottom + GAP + ph <= vh - MARGIN) y = bottom + GAP; // below
  else if (top - GAP - ph >= MARGIN) y = top - GAP - ph; // above
  else if (r.right + GAP + pw <= vw - MARGIN) { pos.value = {left: Math.round(r.right + GAP) + 'px', top: Math.round(Math.min(Math.max(r.top, MARGIN), vh - ph - MARGIN)) + 'px', width: pw + 'px'}; return; }
  else if (r.left - GAP - pw >= MARGIN) { pos.value = {left: Math.round(r.left - GAP - pw) + 'px', top: Math.round(Math.min(Math.max(r.top, MARGIN), vh - ph - MARGIN)) + 'px', width: pw + 'px'}; return; }
  else y = vh - ph - MARGIN; // over a very large anchor: bottom of the screen
  // never outside the viewport, even while the page is still scrolling to the anchor
  pos.value = {left: Math.round(left) + 'px', top: Math.round(Math.max(MARGIN, Math.min(y, vh - ph - MARGIN))) + 'px', width: pw + 'px'};
}

function loop() { place(); raf = tour.active ? requestAnimationFrame(loop) : 0; }

function scrollToTarget(el) {
  if (!el?.getBoundingClientRect || /jsdom/i.test(navigator.userAgent || '')) return;
  const r = el.getBoundingClientRect(), vh = window.innerHeight, head = headerBottom();
  const tall = r.height > (vh - head) * 0.6;
  const y = window.scrollY + r.top - (tall ? head + 24 : (vh - r.height) / 2 + (window.innerWidth < 640 ? -vh * 0.15 : 0));
  try { window.scrollTo({top: Math.max(0, y), behavior: reduced ? 'auto' : 'smooth'}); } catch { window.scrollTo(0, Math.max(0, y)); }
}

function focusables() { return [...(pop.value?.querySelectorAll('button:not([disabled]),a[href],[tabindex]:not([tabindex="-1"])') || [])]; }
function focusDialog() { nextTick(() => { (pop.value?.querySelector('[data-tour-next]') || pop.value)?.focus?.({preventScroll: true}); }); }

function editable(t) { return t && (/^(INPUT|SELECT|TEXTAREA)$/.test(t.tagName) || t.isContentEditable); }
function onKey(e) {
  if (!tour.active) return;
  if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); skip(); return; }
  if (editable(e.target)) return;
  if (e.key === 'ArrowRight') { e.preventDefault(); next(); return; }
  if (e.key === 'ArrowLeft') { e.preventDefault(); back(); return; }
  if (e.key === 'Tab') {
    const f = focusables();
    if (!f.length) { e.preventDefault(); return; }
    const i = f.indexOf(document.activeElement);
    if (e.shiftKey && (i <= 0)) { e.preventDefault(); f[f.length - 1].focus(); }
    else if (!e.shiftKey && (i === -1 || i === f.length - 1)) { e.preventDefault(); f[0].focus(); }
  }
}
// focus never leaves the dialog while a tour runs
function onFocusIn(e) { if (tour.active && pop.value && !pop.value.contains(e.target)) focusDialog(); }

watch(() => tour.active, a => {
  if (a) {
    lastFocus = document.activeElement;
    document.documentElement.classList.add('r-touring');
    if (!raf && typeof requestAnimationFrame === 'function') raf = requestAnimationFrame(loop);
    focusDialog();
  } else {
    document.documentElement.classList.remove('r-touring');
    if (raf) cancelAnimationFrame(raf);
    raf = 0;
    if (lastFocus?.isConnected) lastFocus.focus?.({preventScroll: true});
  }
});
watch(() => [tour.phase, tour.index, tour.target], async () => {
  if (!tour.active) return;
  if (tour.phase === 'shown' && tour.target) scrollToTarget(tour.target);
  await nextTick();
  place();
  focusDialog();
});

// progress is recorded for the signed-in user, whichever screen starts a tour
watch(() => session.user?.id, id => setTourUser(id), {immediate: true});

onMounted(() => { window.addEventListener('keydown', onKey, true); document.addEventListener('focusin', onFocusIn); });
onUnmounted(() => { window.removeEventListener('keydown', onKey, true); document.removeEventListener('focusin', onFocusIn); if (raf) cancelAnimationFrame(raf); document.documentElement.classList.remove('r-touring'); });
</script>

<template>
  <div class="r-tour-root" data-layout-ignore>
    <div class="r-sr" aria-live="polite" aria-atomic="true" data-test="tour-live">{{ tour.announce }}</div>
    <div v-if="tour.active" class="r-tour" :class="{'r-tour-reduced': reduced}" data-test="tour">
      <div class="r-tour-dim" :class="{full: !box}" aria-hidden="true"></div>
      <div v-if="box" class="r-tour-spot" aria-hidden="true" :style="{left: box.left + 'px', top: box.top + 'px', width: box.width + 'px', height: box.height + 'px'}"></div>
      <div ref="pop" class="r-tour-pop" :class="sheet ? 'sheet-' + sheet : ''" :style="pos" role="dialog" aria-modal="true" aria-labelledby="r-tour-title" aria-describedby="r-tour-text" tabindex="-1" data-test="tour-pop" :data-step="step?.id" :data-phase="tour.phase">
        <p class="r-tour-meta"><span>{{ tour.preview ? 'Preview · ' : '' }}{{ tour.def?.title }}</span><span class="r-tour-count" data-test="tour-count">Step {{ tour.index + 1 }} of {{ n }}</span></p>
        <h2 id="r-tour-title" class="r-tour-title">{{ step?.title }}</h2>
        <div id="r-tour-text">
          <p v-if="tour.phase === 'navigating' || tour.phase === 'waiting'" class="r-tour-text r-muted" data-test="tour-wait"><span class="r-spinner" aria-hidden="true"></span> Opening this step…</p>
          <template v-else>
            <p class="r-tour-text">{{ step?.text }}</p>
            <p v-if="tour.phase === 'missing'" class="r-tour-note" data-test="tour-missing"><strong>Not on this screen right now.</strong> {{ step?.fallback || 'This part is not available to your role or has no data yet. Use Next to carry on with the tour.' }}</p>
          </template>
          <p v-if="step?.persona" class="r-tour-persona" data-test="tour-persona"><strong>Switch persona:</strong> {{ step.persona }}</p>
        </div>
        <div class="r-tour-dots" aria-hidden="true"><span v-for="i in n" :key="i" :class="{on: i - 1 === tour.index, done: i - 1 < tour.index}"></span></div>
        <div class="r-tour-actions">
          <button type="button" class="r-btn r-sm r-ghost" data-tour-skip @click="skip">{{ last ? 'Close' : 'Skip tour' }}</button>
          <span class="r-tour-gap"></span>
          <button type="button" class="r-btn r-sm" :disabled="tour.index === 0" data-tour-back @click="back">Back</button>
          <button type="button" class="r-btn r-sm r-primary" data-tour-next @click="next">{{ last ? 'Finish' : 'Next' }}</button>
        </div>
        <p class="r-tour-keys r-xs r-muted" aria-hidden="true">← → to move · Esc to close</p>
      </div>
    </div>
  </div>
</template>

<style>
.r-tour{position:fixed;inset:0;z-index:2000}
.r-tour-dim{position:fixed;inset:0;background:transparent}
.r-tour-dim.full{background:rgba(15,27,45,.58)}
.r-tour-spot{position:fixed;border-radius:12px;box-shadow:0 0 0 3px var(--r-orange,#E6671A),0 0 0 9999px rgba(15,27,45,.58);pointer-events:none;transition:left .22s ease,top .22s ease,width .22s ease,height .22s ease}
.r-tour-pop{position:fixed;z-index:2001;background:#fff;color:var(--r-head,#15283F);border-radius:14px;box-shadow:0 24px 60px rgba(15,27,45,.32),0 2px 8px rgba(15,27,45,.12);padding:18px 20px 12px;max-width:calc(100vw - 32px);max-height:calc(100vh - 32px);overflow:auto;outline:none;transition:left .22s ease,top .22s ease}
.r-tour-pop:focus-visible{outline:2px solid var(--r-orange,#E6671A);outline-offset:2px}
.r-tour-pop.sheet-bottom,.r-tour-pop.sheet-top{max-height:52vh}
.r-tour-meta{display:flex;justify-content:space-between;gap:10px;flex-wrap:wrap;margin:0 0 6px;font-size:12px;font-weight:600;letter-spacing:.02em;color:var(--r-text-2,#5B6878)}
.r-tour-count{color:var(--r-orange-deep,#B0441A);white-space:nowrap}
.r-tour-title{font-size:18px;line-height:1.3;margin:0 0 8px}
.r-tour-text{margin:0 0 10px;font-size:14.5px;line-height:1.55;white-space:pre-line}
.r-tour-note{margin:0 0 10px;padding:9px 11px;border-radius:10px;background:var(--r-notice,#FFF7E6);border:1px solid var(--r-notice-line,#F1D9A6);font-size:13.5px;line-height:1.5}
.r-tour-persona{margin:0 0 10px;padding:9px 11px;border-radius:10px;background:var(--r-orange-tint,#FFF1E8);font-size:13.5px;line-height:1.5;overflow-wrap:anywhere}
.r-tour-dots{display:flex;gap:5px;flex-wrap:wrap;margin:4px 0 12px}
.r-tour-dots span{width:7px;height:7px;border-radius:50%;background:#D6DCE4}
.r-tour-dots span.done{background:#F2B48E}
.r-tour-dots span.on{background:var(--r-orange,#E6671A);width:18px;border-radius:4px}
.r-tour-actions{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.r-tour-gap{flex:1}
.r-tour-keys{margin:8px 0 0}
@media (max-width:639px){.r-tour-keys{display:none}.r-tour-title{font-size:17px}}
.r-tour-reduced .r-tour-spot,.r-tour-reduced .r-tour-pop{transition:none}
@media (prefers-reduced-motion: reduce){.r-tour-spot,.r-tour-pop{transition:none}}
</style>

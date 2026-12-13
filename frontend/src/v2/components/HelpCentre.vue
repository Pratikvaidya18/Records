<script setup>
// Guided journeys, the manual for this role, and the screen-by-screen lesson.
// A system administrator (platform_admin) can open every manual.
import {computed, ref, watch} from 'vue';
import TutorialPlayer from './TutorialPlayer.vue';
import {access} from '../nav.js';
import {session} from '../api.js';
import {JOURNEYS, MANUALS, manualIdFor, seesAllManuals} from '../help/library.js';
import {route} from '../router.js';

const openJourney = ref(route.query.journey || JOURNEYS[0].id);
const journey = computed(() => JOURNEYS.find(j => j.id === openJourney.value) || JOURNEYS[0]);
// Spoken lessons exist only for these journeys; others show the written steps alone.
const SPOKEN_LESSONS = new Set(['start', 'locations', 'upload', 'checks', 'registers', 'returns', 'notices', 'inspection', 'access', 'editor', 'approvals', 'billing']);
const hasSpokenLesson = computed(() => SPOKEN_LESSONS.has(journey.value.id));
const all = computed(() => session.user && seesAllManuals(access.value.role));
const mineId = computed(() => manualIdFor(access.value.role, access.value.workspace));
const manuals = computed(() => all.value ? MANUALS : MANUALS.filter(m => m.id === mineId.value));
const openManual = ref(route.query.manual || mineId.value);
const manual = computed(() => manuals.value.find(m => m.id === openManual.value) || manuals.value[0]);
watch(() => route.query.journey, id => { if (id && JOURNEYS.some(j => j.id === id)) openJourney.value = id; });
watch(() => route.query.manual, id => { if (id && manuals.value.some(m => m.id === id)) openManual.value = id; });
watch(manuals, list => { if (!list.some(m => m.id === openManual.value)) openManual.value = list[0]?.id || ''; });
</script>

<template>
  <section class="r-section" aria-labelledby="h-journeys">
    <div class="r-page-head"><div>
      <p class="r-eyebrow">Guided</p>
      <h2 id="h-journeys">Guided journeys</h2>
      <p>Each journey says what the menu is for, then walks the screens. Follow them in order the first time. Locations come before the file.</p>
    </div></div>
    <div class="r-help-picks">
      <button v-for="j in JOURNEYS" :key="j.id" type="button" class="r-btn r-sm" :class="{ 'r-primary': j.id === journey.id }" :aria-pressed="j.id === journey.id" @click="openJourney = j.id">{{ j.title }}</button>
    </div>
    <article class="r-card r-section-sm">
      <p class="r-xs r-muted">{{ journey.menu }}</p>
      <h3>{{ journey.title }}</h3>
      <p>{{ journey.what }}</p>
      <p class="r-small"><strong>Who this is for.</strong> {{ journey.who }}</p>
    </article>
    <figure v-if="hasSpokenLesson" class="r-card r-section-sm">
      <figcaption class="r-xs r-muted">Spoken lesson for this journey. It is not a recording of a filing, and nothing is submitted.</figcaption>
      <video class="r-help-video" controls preload="metadata" :src="'/assets/help/' + journey.id + '.mp4'" :key="journey.id">
        Your browser cannot play this lesson. The written steps below say the same thing.
      </video>
    </figure>
    <TutorialPlayer :title="journey.title" :steps="journey.steps" />
  </section>

  <section v-if="session.user && manual" class="r-section" aria-labelledby="h-manual">
    <div class="r-page-head"><div>
      <p class="r-eyebrow">Manual</p>
      <h2 id="h-manual">{{ all ? 'All manuals' : 'Your manual' }}</h2>
      <p v-if="all">You are the system administrator. Every role’s manual is here. Other people see only their own.</p>
      <p v-else>This is the manual for your role. It does not include manuals for roles you do not hold.</p>
    </div></div>
    <div v-if="all" class="r-help-picks">
      <button v-for="m in manuals" :key="m.id" type="button" class="r-btn r-sm" :class="{ 'r-primary': m.id === manual.id }" :aria-pressed="m.id === manual.id" @click="openManual = m.id">{{ m.title }}</button>
    </div>
    <article class="r-card">
      <h3>{{ manual.title }}</h3>
      <p>{{ manual.audience }}</p>
      <section v-for="c in manual.chapters" :key="c.heading" class="r-section-sm">
        <h3>{{ c.heading }}</h3>
        <p v-for="(p, i) in c.paragraphs" :key="i">{{ p }}</p>
      </section>
    </article>
  </section>
  <section v-else class="r-card r-section" aria-labelledby="h-signin-manual">
    <h2 id="h-signin-manual">Manuals</h2>
    <p>Sign in to read the manual for your role. A system administrator, once signed in, can read every manual.</p>
  </section>
</template>

<style>
.r-help-picks{display:flex;flex-wrap:wrap;gap:8px;margin:8px 0 14px}
.r-help-picks .r-btn{text-align:left}
.r-help-video{display:block;width:100%;max-height:420px;margin-top:10px;background:var(--r-head);border-radius:var(--r-radius)}
</style>

<script setup>
// HOME01 MySpace Records: a conversation. The centre is a guided, rule-based
// assistant (assistant.js parses, chat.js answers from the real API) whose
// replies carry structured cards; menu work stays one click away in the
// shortcuts strip, and sidebar/right-rail clicks open inline here
// (inline.js). The transcript is kept on the server per user and
// organisation (GET/POST/DELETE /myspace/...). No AI service is connected.
import {ref, reactive, computed, onMounted, onUnmounted, nextTick, watch} from 'vue';
import RLink from '../components/RLink.vue';
import Icon from '../components/Icon.vue';
import ChatCard from '../components/ChatCard.vue';
import TemplateBuilder from '../components/TemplateBuilder.vue'; // workstream T
import ReadinessLedger from '../components/ReadinessLedger.vue'; // workstream T
import ReadinessChat from '../components/ReadinessChat.vue'; // workstream T
import QuickBundles from '../components/QuickBundles.vue'; // phase 2 Q
import {session} from '../api.js';
import {store, hasSampleData} from '../store.js';
import {MENUS, access, P, can} from '../nav.js';
import {chatBus} from '../inline.js';
import {understoodChips} from '../assistant.js';
import TourOffer from '../tour/TourOffer.vue'; // guided tours: first sign-in offer
import {startTour} from '../tour/engine.js';
import {tourCommand, findTour} from '../tour/tours.js';
import {summary, respond, resolveTyped, resolveChip, parseText, applicabilityFor, generateBundle, fitCard, suggestions, loadConversation, saveMessage, clearConversation, firstName, greeting, datasetPeriods} from '../chat.js';
import {periodLabel} from '../constants.js';
import {aiStatus} from '../ai.js'; // workstream AI: footnote says whether the self-hosted model may answer

const messages = ref([]);
const opening = reactive({loading: true, text: '', card: null, error: null});
const historyError = ref(null);
const pending = ref(0);
const draft = ref('');
const input = ref(null);
const busyGenerate = ref(false);
const confirmClear = ref(false);
const clearing = ref(false);
let seq = 0;

const wsLabel = computed(() => MENUS[access.value.workspace]?.label || 'Workspace');
const hello = computed(() => `${greeting()}${firstName() ? ', ' + firstName() : ''}`);
const latestPeriod = computed(() => datasetPeriods().at(-1) || '');
const chips = computed(() => (store.datasets ? suggestions() : []).slice(0, 6));
const reduced = typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

// ---- workspace shortcuts (menu work one click away), collapsible ----
const SHORTCUTS_KEY = 'records.myspace.shortcuts';
const shortcutsOpen = ref(true);
const templateOpen = ref(false); // workstream T: "download my template"
// ?complete=<dataset> (ledger) or ?readiness=<dataset>:<group> (reminder links)
const completeParams = new URLSearchParams(window.location.search);
const completeFor = completeParams.get('complete') || (completeParams.get('readiness') || '').split(':')[0];
const completeOpen = ref(Boolean(completeFor)); // workstream T: conversational completion
try { shortcutsOpen.value = localStorage.getItem(SHORTCUTS_KEY) !== 'closed'; } catch { /* storage unavailable */ }
function toggleShortcuts() {
  shortcutsOpen.value = !shortcutsOpen.value;
  try { localStorage.setItem(SHORTCUTS_KEY, shortcutsOpen.value ? 'open' : 'closed'); } catch { /* ignore */ }
}
const shortcuts = computed(() => [
  {label: 'New register run', to: P.run('context'), icon: 'sliders', cap: 'output.create'},
  {label: 'Prepare a return', to: P.returns, icon: 'calendar', cap: 'return.read'},
  {label: 'Upload data', to: P.data, icon: 'upload', cap: 'source.write'},
  {label: 'Repository', to: P.repository, icon: 'folder', cap: 'repository.read'},
].filter(s => can(s.cap)));

// ---- messages ----
function push(m) {
  const msg = reactive({key: 'm' + (++seq), role: 'assistant', text: '', card: null, source: '', at: new Date().toISOString(), error: null, retry: null, unsaved: false, ...m});
  messages.value.push(msg);
  scrollToEnd();
  return msg;
}
async function persist(m) {
  try { const s = await saveMessage({role: m.role, text: m.text, card: m.card, source: m.source}); if (s?.id) m.id = s.id; }
  catch { m.unsaved = true; }
}
function scrollToEnd() {
  nextTick(() => {
    const el = document.querySelector('.r-ms-thread > :last-child');
    el?.scrollIntoView?.({block: 'end', behavior: reduced ? 'auto' : 'smooth'});
  });
}
function focusInput() {
  const a = document.activeElement;
  if (a && a !== input.value && a !== document.body && /^(INPUT|SELECT|TEXTAREA)$/.test(a.tagName)) return; // the user is typing in a card form
  input.value?.focus({preventScroll: true});
}

/** One assistant answer: typing indicator while pending, the reply or an inline error with Retry. */
async function answer(run, after) {
  pending.value++;
  try {
    const r = await run();
    const a = push({role: 'assistant', text: r.text, card: r.card || null});
    after?.(a);
    persist(a);
  } catch (e) {
    const err = push({role: 'assistant', error: e});
    err.retry = () => { messages.value.splice(messages.value.indexOf(err), 1); answer(run, after); };
  } finally {
    pending.value--;
    scrollToEnd();
    nextTick(focusInput);
  }
}
function turn(userText, source, run, after) {
  const u = push({role: 'user', text: userText, source});
  persist(u);
  return answer(run, after);
}

/** The clarifying question still open: the latest assistant message, when it asks one. */
function lastPending() {
  const last = [...messages.value].reverse().find(m => m.role === 'assistant' && !m.error);
  return last?.card?.type === 'clarify' ? last.card.pending : null;
}

function send() {
  const text = draft.value.trim();
  if (!text) return;
  draft.value = '';
  autosize();
  const tid = lastPending() ? null : tourCommand(text);
  if (tid) { turn(text, 'typed', async () => ({text: findTour(tid) ? `Starting the guided tour “${findTour(tid).title}”. Use Next or the arrow keys; Esc ends it. You can restart any tour from Help.` : 'The guided tours are switched off in this workspace.'}), () => { if (findTour(tid)) startTour(tid); }); return; }
  const p = resolveTyped(text, lastPending());
  turn(text, 'typed', () => respond(p));
}
function onKey(e) {
  if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); send(); }
}
function autosize() {
  nextTick(() => { const el = input.value; if (!el) return; el.style.height = 'auto'; el.style.height = Math.min(el.scrollHeight, 140) + 'px'; });
}

// ---- card events ----
function onAsk({text, intent, entities, ref}) {
  const base = parseText(text);
  const p = intent ? {...base, intent, entities: entities || base.entities, ref, understood: understoodChips(intent, entities || base.entities)} : base;
  turn(text, 'typed', () => respond(p));
}
function onChip({pending: pend, patch, label}) {
  const p = resolveChip(pend, patch);
  turn(label, 'typed', () => respond(p));
}
function onEdit(text) { draft.value = text; autosize(); nextTick(() => { input.value?.focus(); input.value?.select(); }); }
function onNote(text) { const n = push({role: 'assistant', text}); persist(n); }
function onCheck(x) {
  turn(x.text, 'typed', async () => {
    const r = await applicabilityFor(x.request, x.scopeLabel, x.dataset);
    r.card.understood = x.text.split(' · ');
    r.card = fitCard(r.card);
    return r;
  });
}
// Generation needs the explicit click on "Generate bundle (N registers)".
const confirmations = computed(() => {
  const m = {};
  for (const x of messages.value) if (x.card?.type === 'progress' && x.card.fromMsg) m[x.card.fromMsg] = x.card.bundleId;
  return m;
});
const confirmedFor = msg => confirmations.value[msg.id] || confirmations.value[msg.key] || '';
function onGenerate(card, msg) {
  if (confirmedFor(msg) || busyGenerate.value) return;
  busyGenerate.value = true;
  turn(`Generate bundle (${card.applicable} register${card.applicable === 1 ? '' : 's'})`, 'typed', async () => {
    try {
      const r = await generateBundle(card.request);
      return {text: `Generating bundle ${r.id}: ${card.what}, ${card.scopeLabel}, ${card.periodLabel}. The counts below come from the server as each register is rendered.`,
        card: {type: 'progress', bundleId: r.id, fromMsg: msg.id || msg.key, href: P.processing(r.id)}};
    } finally { busyGenerate.value = false; }
  });
}

// phase 2 Q: a quick bundle started here is followed in the conversation.
function onQuickStarted({id, title, total}) {
  const a = push({role: 'assistant', text: `Generating ${title}: bundle ${id}${total ? ', ' + total + ' register' + (total === 1 ? '' : 's') : ''}. The counts below come from the server as each register is rendered.`,
    card: {type: 'progress', bundleId: id, href: P.processing(id)}});
  persist(a);
}

// ---- sidebar and right-rail clicks (inline.js) ----
function drainBus() {
  while (chatBus.queue.length) {
    const item = chatBus.queue.shift();
    const p = {intent: item.intent, text: item.text, entities: {}, understood: [], ref: item.ref || null};
    turn(item.text, item.source || 'menu', () => respond(p));
  }
}
watch(() => chatBus.seq, drainBus);

// ---- start ----
async function loadOpening() {
  opening.loading = true; opening.error = null;
  try { const r = await summary(); opening.text = r.text; opening.card = r.card; }
  catch (e) { opening.error = e; }
  finally { opening.loading = false; scrollToEnd(); }
}
const aiAssist = ref(false);
aiStatus().then(st => { aiAssist.value = Boolean(st?.on && st.features?.assistant?.on); });
onMounted(async () => {
  const [hist] = await Promise.allSettled([loadConversation(), loadOpening()]);
  if (hist.status === 'fulfilled') {
    const stored = hist.value.map(m => reactive({key: 'h' + (++seq), id: m.id, role: m.role, text: m.text, card: m.card || null, source: m.source || '', at: m.created_at, error: null, retry: null, unsaved: false, past: true}));
    messages.value = [...stored, ...messages.value];
  } else historyError.value = hist.reason;
  drainBus();
  scrollToEnd();
});
onUnmounted(() => { chatBus.queue.length = 0; });

async function clearAll() {
  clearing.value = true;
  try { await clearConversation(); messages.value = messages.value.filter(m => !m.id && !m.past); confirmClear.value = false; }
  catch (e) { historyError.value = e; }
  finally { clearing.value = false; }
}
const hasPast = computed(() => messages.value.some(m => m.past));
const pastMessages = computed(() => messages.value.filter(m => m.past));
const newMessages = computed(() => messages.value.filter(m => !m.past));
const when = iso => { const t = new Date(iso); return isNaN(t) ? '' : t.toLocaleTimeString('en-IN', {hour: 'numeric', minute: '2-digit'}); };
const day = iso => { const t = new Date(iso); return isNaN(t) ? '' : t.toLocaleDateString('en-IN', {day: 'numeric', month: 'short'}); };
const SOURCE = {menu: 'from the menu', rail: 'from the right rail'};
</script>

<template>
  <div class="r-ms">
    <header class="r-ms-head">
      <div class="r-ms-hello">
        <p class="r-eyebrow">MySpace · Records</p>
        <h1>{{ hello }}</h1>
        <p class="r-ms-ctx">
          <span>{{ session.org?.name || 'Your organisation' }}</span>
          <span data-test="ms-workspace">{{ wsLabel }}</span>
          <span>{{ access.roleLabel || '—' }}<template v-if="access.fallback"> (roles not reported by the server yet)</template></span>
          <span v-if="latestPeriod">Data to {{ periodLabel(latestPeriod) }}</span>
          <span v-if="access.locationIds.length">{{ access.locationIds.length }} location{{ access.locationIds.length === 1 ? '' : 's' }} in your scope</span>
          <span v-if="hasSampleData" class="r-demo-chip">Synthetic demo data</span>
        </p>
      </div>
      <div class="r-ms-head-actions">
        <button type="button" class="r-btn r-sm" data-tour="tour-start" data-test="ms-take-tour" @click="startTour('end-to-end')"><Icon name="sparkle" :size="15" /> Take the tour</button>
        <RLink :to="P.overview" class="r-btn r-sm">Workspace overview</RLink>
        <template v-if="hasPast">
          <button v-if="!confirmClear" type="button" class="r-btn r-sm r-ghost" @click="confirmClear = true">Clear history</button>
          <span v-else class="r-ms-confirm" role="group" aria-label="Confirm clearing your conversation history">
            <span class="r-xs">Delete your {{ pastMessages.length }} earlier messages?</span>
            <button type="button" class="r-btn r-sm r-danger" :disabled="clearing" @click="clearAll">{{ clearing ? 'Clearing…' : 'Delete' }}</button>
            <button type="button" class="r-btn r-sm r-ghost" @click="confirmClear = false">Keep</button>
          </span>
        </template>
      </div>
    </header>
    <TourOffer />

    <nav v-if="shortcuts.length" class="r-ms-shortcuts" aria-label="Workspace shortcuts">
      <button type="button" class="r-ms-sc-toggle" :aria-expanded="shortcutsOpen" aria-controls="ms-sc-list" @click="toggleShortcuts">
        <Icon name="grid" :size="16" /> Workspace shortcuts <Icon :name="shortcutsOpen ? 'chevronDown' : 'chevronRight'" :size="15" />
      </button>
      <ul v-show="shortcutsOpen" id="ms-sc-list" class="r-ms-sc-list">
        <li v-for="s in shortcuts" :key="s.label"><RLink :to="s.to" class="r-ms-sc"><Icon :name="s.icon" :size="16" />{{ s.label }}</RLink></li>
      </ul>
    </nav>
    <div v-if="can('source.read')" class="r-ms-tpl">
      <button type="button" class="r-btn r-sm" :aria-expanded="templateOpen" aria-controls="ms-tpl" data-test="ms-template-toggle" @click="templateOpen = !templateOpen">
        <Icon name="upload" :size="15" /> Download my template
      </button>
      <button v-if="store.datasets?.length" type="button" class="r-btn r-sm" :aria-expanded="completeOpen" aria-controls="ms-complete" data-test="ms-complete-toggle" @click="completeOpen = !completeOpen">
        <Icon name="approval" :size="15" /> Complete my data
      </button>
      <div v-if="templateOpen" id="ms-tpl" class="r-ms-tpl-panel"><TemplateBuilder heading="Your input template" /></div>
      <div v-if="completeOpen" id="ms-complete" class="r-ms-tpl-panel">
        <ReadinessLedger compact :dataset-id="completeFor" />
        <ReadinessChat :dataset-id="completeFor" class="r-section" />
      </div>
    </div>

    <QuickBundles v-if="can('output.read')" variant="compact" :navigate="false" @started="onQuickStarted" /><!-- phase 2 Q -->

    <p v-if="historyError" class="r-ms-histerr r-xs" role="status">Earlier messages could not be loaded ({{ historyError.message }}). New messages may not be saved.</p>

    <div class="r-ms-thread" role="log" aria-live="polite" aria-relevant="additions" aria-label="Conversation with Records">
      <template v-if="hasPast">
        <p class="r-ms-divider"><span>Earlier · {{ day(pastMessages[0].at) }}</span></p>
        <template v-for="m in pastMessages" :key="m.key">
          <div class="r-ms-msg" :class="'r-ms-' + m.role" :data-test="'msg-' + m.role">
            <span v-if="m.role === 'assistant'" class="r-ms-orb" aria-hidden="true">✧</span>
            <div class="r-ms-bubble">
              <span class="r-sr">{{ m.role === 'user' ? 'You' : 'Records' }}:</span>
              <p v-if="m.text" class="r-ms-text">{{ m.text }}</p>
              <ChatCard v-if="m.card" :card="m.card" :uid="m.key" :confirmed="confirmedFor(m)" :stale="!!m.past" :busy="busyGenerate" @ask="onAsk" @chip="onChip" @generate="c => onGenerate(c, m)" @check="onCheck" @note="onNote" @edit="onEdit" />
              <span class="r-ms-meta">{{ when(m.at) }}<template v-if="SOURCE[m.source]"> · {{ SOURCE[m.source] }}</template></span>
            </div>
          </div>
        </template>
        <p class="r-ms-divider"><span>Now</span></p>
      </template>

      <div class="r-ms-msg r-ms-assistant" data-test="ms-opening">
        <span class="r-ms-orb" aria-hidden="true">✧</span>
        <div class="r-ms-bubble">
          <span class="r-sr">Records:</span>
          <p v-if="opening.loading" class="r-ms-typing" role="status"><span class="r-sr">Records is reading your workspace</span><i></i><i></i><i></i></p>
          <div v-else-if="opening.error" class="r-cc-error" role="alert"><span>{{ opening.error.message }}</span><button type="button" class="r-btn r-sm" @click="loadOpening">Retry</button></div>
          <template v-else>
            <p class="r-ms-text">{{ opening.text }}</p>
            <ChatCard v-if="opening.card" :card="opening.card" uid="opening" @ask="onAsk" />
          </template>
        </div>
      </div>

      <div v-for="m in newMessages" :key="m.key" class="r-ms-msg" :class="'r-ms-' + m.role" :data-test="'msg-' + m.role">
        <span v-if="m.role === 'assistant'" class="r-ms-orb" aria-hidden="true">✧</span>
        <div class="r-ms-bubble">
          <span class="r-sr">{{ m.role === 'user' ? 'You' : 'Records' }}:</span>
          <p v-if="m.text" class="r-ms-text">{{ m.text }}</p>
          <div v-if="m.error" class="r-cc-error" role="alert"><span><strong>That did not work.</strong> {{ m.error.message }}</span><button type="button" class="r-btn r-sm" @click="m.retry && m.retry()">Retry</button></div>
          <ChatCard v-if="m.card" :card="m.card" :uid="m.key" :confirmed="confirmedFor(m)" :busy="busyGenerate" @ask="onAsk" @chip="onChip" @generate="c => onGenerate(c, m)" @check="onCheck" @note="onNote" @edit="onEdit" />
          <span class="r-ms-meta">{{ when(m.at) }}<template v-if="SOURCE[m.source]"> · {{ SOURCE[m.source] }}</template><template v-if="m.unsaved"> · not saved to your history</template></span>
        </div>
      </div>

      <div v-if="pending" class="r-ms-msg r-ms-assistant">
        <span class="r-ms-orb" aria-hidden="true">✧</span>
        <div class="r-ms-bubble"><p class="r-ms-typing" role="status"><span class="r-sr">Records is preparing an answer</span><i></i><i></i><i></i></p></div>
      </div>
    </div>

    <form class="r-ms-composer" @submit.prevent="send">
      <div v-if="chips.length" class="r-ms-sugg" role="group" aria-label="Suggestions">
        <button v-for="c in chips" :key="c" type="button" class="r-ms-chip" @click="onAsk({text: c})">{{ c }}</button>
      </div>
      <div class="r-ms-prompt" data-tour="myspace-ask">
        <span class="r-ms-orb" aria-hidden="true">✧</span>
        <label for="ms-ask" class="r-sr">Ask Records</label>
        <textarea id="ms-ask" ref="input" v-model="draft" rows="1" placeholder="Ask about a return, a missing field or the next step…" autocomplete="off" aria-describedby="ms-foot" @keydown="onKey" @input="autosize"></textarea>
        <button type="submit" class="r-ms-send" :disabled="!draft.trim()" aria-label="Send"><span aria-hidden="true">↑</span></button>
      </div>
      <p v-if="aiAssist" id="ms-foot" class="r-ms-foot" data-test="ms-foot-ai">Guided assistant: rule-based first. When it does not recognise a question, a self-hosted AI model drafts an answer from Records' help, rules and the data your role can see, labelled and with its sources. Nothing leaves this deployment, and the AI never changes your data.</p>
      <p v-else id="ms-foot" class="r-ms-foot">Guided assistant: rule-based and scripted for this build. No AI service is connected; every answer comes from your workspace data.</p>
    </form>
  </div>
</template>

<style>
.r-ms{display:flex;flex-direction:column;min-height:calc(100vh - var(--r-head-h) - 150px);max-width:920px;margin:0 auto}
/* greeting */
.r-ms-head{display:flex;justify-content:space-between;align-items:flex-start;gap:12px 16px;flex-wrap:wrap;margin-bottom:12px}
.r-ms-hello{flex:1 1 460px;min-width:0}
.r-ms-hello h1{margin:2px 0 6px;font-size:clamp(26px,2.3vw,31px)}
.r-ms-hello .r-eyebrow{margin:0}
.r-ms-ctx{display:flex;flex-wrap:wrap;gap:4px 0;margin:0;color:var(--r-text-2);font-size:14px;align-items:center}
.r-ms-ctx>span+span:not(.r-demo-chip)::before{content:"·";margin:0 8px;color:#A7B1BE}
.r-ms-ctx .r-demo-chip{margin-left:10px}
.r-ms-head-actions{display:flex;gap:8px;align-items:center;flex-wrap:wrap;flex:0 1 auto;min-width:0;max-width:100%;padding-top:18px}
.r-ms-confirm{display:inline-flex;gap:6px;align-items:center;flex-wrap:wrap}
/* shortcuts */
.r-ms-shortcuts{display:flex;align-items:center;gap:6px 8px;flex-wrap:wrap;padding:0 0 14px;margin-bottom:18px;border-bottom:1px solid var(--r-rule)}
.r-ms-sc-toggle{display:inline-flex;align-items:center;gap:6px;background:none;border:0;min-height:32px;padding:0 6px 0 0;font-size:11.5px;font-weight:700;letter-spacing:.08em;text-transform:uppercase;color:#6A7686;border-radius:8px}
.r-ms-sc-toggle:hover{color:var(--r-head);background:var(--r-surface)}
.r-ms-sc-list{display:flex;flex-wrap:wrap;gap:6px;list-style:none;margin:0;padding:0}
.r-ms-sc{display:inline-flex;align-items:center;gap:6px;min-height:32px;padding:0 11px;border-radius:999px;border:1px solid var(--r-rule);background:#fff;color:var(--r-head);font-size:13px;font-weight:600;text-decoration:none}
.r-ms-sc:hover{border-color:#C9D1DC;background:#fff;color:var(--r-head)}
.r-ms-sc .r-ico{color:#7D8A9C}
.r-ms-histerr{color:var(--r-warn);background:var(--r-warn-bg);border-radius:10px;padding:8px 12px}
/* thread */
.r-ms-thread{flex:1;display:flex;flex-direction:column;gap:18px;padding:4px 0 18px}
.r-ms-msg{display:flex;gap:12px;align-items:flex-start;scroll-margin-bottom:190px}
.r-ms-orb{flex-shrink:0;width:32px;height:32px;border-radius:10px;background:var(--r-orange-tint);color:var(--r-orange-ink);display:grid;place-items:center;font-size:16px;line-height:1;border:1px solid var(--r-orange-line)}
.r-ms-bubble{min-width:0;max-width:100%;flex:1;background:#fff;border:1px solid var(--r-rule);border-radius:6px 16px 16px 16px;padding:14px 18px 10px;box-shadow:var(--r-shadow-1)}
.r-ms-user{justify-content:flex-end}
.r-ms-user .r-ms-bubble{flex:0 1 auto;max-width:min(560px,85%);background:var(--r-navy);border-color:var(--r-navy);color:#fff;border-radius:16px 6px 16px 16px;padding:10px 16px 8px}
.r-ms-user .r-ms-meta{color:#B9C4D2}
.r-ms-text{margin:0 0 4px;white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.55}
.r-ms-meta{display:block;font-size:11.5px;color:var(--r-text-3);margin-top:6px}
.r-ms-divider{display:flex;align-items:center;gap:12px;margin:2px 0;color:var(--r-text-3);font-size:12px;font-weight:600;letter-spacing:.06em;text-transform:uppercase}
.r-ms-divider::before,.r-ms-divider::after{content:"";flex:1;height:1px;background:var(--r-rule)}
.r-ms-typing{display:inline-flex;gap:5px;align-items:center;margin:4px 0 6px;min-height:20px}
.r-ms-typing i{width:7px;height:7px;border-radius:50%;background:#B8C2CF;animation:r-ms-dot 1s infinite ease-in-out}
.r-ms-typing i:nth-of-type(2){animation-delay:.15s}
.r-ms-typing i:nth-of-type(3){animation-delay:.3s}
@keyframes r-ms-dot{0%,80%,100%{opacity:.35;transform:translateY(0)}40%{opacity:1;transform:translateY(-3px)}}
@media (prefers-reduced-motion: reduce){.r-ms-typing i{animation:none;opacity:.7}}
/* composer */
.r-ms-composer{position:sticky;bottom:0;z-index:5;padding:14px 0 10px;background:linear-gradient(to bottom,rgba(245,247,250,0),var(--r-surface) 22px)}
.r-ms-sugg{display:flex;gap:8px;overflow-x:auto;padding:2px 2px 10px;scrollbar-width:thin;scroll-snap-type:x proximity}
.r-ms-chip{flex-shrink:0;scroll-snap-align:start;min-height:34px;padding:0 13px;border-radius:999px;border:1px solid #DCE2EB;background:#fff;color:var(--r-head);font-size:13.5px;font-weight:600;white-space:nowrap;transition:border-color var(--r-dur) var(--r-ease),background var(--r-dur) var(--r-ease)}
.r-ms-chip:hover{border-color:var(--r-orange-line);background:var(--r-orange-tint);color:var(--r-orange-deep)}
.r-ms-prompt{display:flex;align-items:flex-end;gap:10px;border:1px solid #DCE2EB;border-radius:14px;padding:10px 10px 10px 12px;background:#fff;box-shadow:var(--r-shadow-2)}
.r-ms-prompt:focus-within{border-color:var(--r-orange);box-shadow:0 0 0 3px var(--r-orange-tint),var(--r-shadow-2)}
.r-ms-prompt .r-ms-orb{width:30px;height:30px;font-size:15px;margin-bottom:2px}
.r-ms-prompt textarea{flex:1;min-width:0;border:0;outline:none;resize:none;background:transparent;font:inherit;font-size:16px;line-height:1.5;color:var(--r-text);padding:5px 2px;min-height:34px;max-height:140px;box-shadow:none}
.r-ms-prompt textarea:focus{box-shadow:none;outline:none}
.r-ms-prompt textarea::placeholder{color:#8794A6}
.r-ms-send{flex-shrink:0;width:38px;height:38px;border-radius:11px;border:0;background:var(--r-orange-btn);color:#fff;font-size:19px;font-weight:700;display:grid;place-items:center;transition:background var(--r-dur) var(--r-ease)}
.r-ms-send:hover{background:var(--r-orange-hover)}
.r-ms-send:disabled{background:#EEF1F5;color:#8C98A8;cursor:not-allowed}
.r-ms-foot{margin:8px 2px 0;font-size:12px;color:var(--r-text-3);text-align:center}
/* cards */
.r-cc{display:flex;flex-direction:column;gap:10px;margin-top:8px}
.r-cc-understood{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.r-cc-tags{display:inline-flex;flex-wrap:wrap;gap:4px}
.r-cc-tag{display:inline-flex;align-items:center;min-height:24px;padding:0 9px;border-radius:999px;background:var(--r-info-bg);color:var(--r-info);font-size:12px;font-weight:600}
.r-cc-tag-soft{background:var(--r-surface-2);color:var(--r-neutral)}
.r-cc-understood .r-cc-tag+.r-cc-tag::before{content:none}
.r-cc-row{display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap}
.r-cc-title{font-size:15px;color:var(--r-head)}
.r-cc-actions{display:flex;gap:8px;flex-wrap:wrap;align-items:center}
.r-cc-full{align-self:flex-start;font-size:13px;font-weight:600;text-decoration:none;color:var(--r-orange-ink)}
.r-cc-full:hover{text-decoration:underline}
.r-cc-error{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;padding:10px 12px;border-radius:10px;background:var(--r-err-bg);color:var(--r-err);font-size:14px;margin-top:6px}
.r-cc-list{list-style:none;margin:0;padding:0;display:flex;flex-direction:column}
.r-cc-list>li{padding:10px 0;border-top:1px solid var(--r-rule)}
.r-cc-list>li:first-child{border-top:0;padding-top:2px}
.r-cc-tiles{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:10px}
.r-cc-tile{display:flex;flex-direction:column;align-items:flex-start;gap:3px;padding:12px 14px;border:1px solid var(--r-rule);border-radius:12px;background:var(--r-surface);min-width:0;overflow-wrap:anywhere}
.r-cc-tile>*{max-width:100%}
.r-cc-tile-k{font-size:11px;font-weight:700;letter-spacing:.12em;text-transform:uppercase;color:#7B8696}
.r-cc-tile-v{font-family:var(--r-font-heading);font-size:16px;line-height:1.3;color:var(--r-head)}
.r-cc-tile .r-link-btn{margin-top:auto;font-size:13.5px;min-height:28px}
.r-cc-stats{display:flex;flex-wrap:wrap;gap:8px}
.r-cc-stats>div{display:flex;flex-direction:column;padding:8px 14px;border-radius:12px;background:var(--r-surface);min-width:92px}
.r-cc-stats strong{font-family:var(--r-font-heading);font-size:22px;line-height:1.15;color:var(--r-head)}
.r-cc-stats strong.r-cc-bad{color:var(--r-err)}
.r-cc-stats span{font-size:12.5px;color:var(--r-text-2)}
.r-cc-code{font-family:var(--r-font-mono);font-size:12px;background:var(--r-surface-2);border-radius:6px;padding:1px 6px;color:var(--r-head)}
.r-cc-findings li{font-size:14px}
.r-cc-note{margin:0;padding:8px 12px;border-radius:10px;background:var(--r-notice);color:var(--r-notice-ink)}
.r-cc-table{border:1px solid var(--r-rule);border-radius:10px;max-height:300px;overflow:auto}
.r-cc-table .r-table th,.r-cc-table .r-table td{padding:7px 10px;vertical-align:top}
.r-cc-fmt{overflow-wrap:anywhere;min-width:200px}
.r-cc-why{display:block;font-size:12px;line-height:1.45;color:var(--r-text-2);margin-top:2px}
.r-cc-reasons{display:flex;flex-wrap:wrap;gap:4px;margin:6px 0 0}
.r-cc-change{display:flex;flex-wrap:wrap;gap:6px 12px;align-items:baseline;margin:4px 0}
.r-cc-old{color:var(--r-text-2);font-weight:600}
.r-cc-more{align-self:flex-start}
.r-cc .r-link-btn{font-size:13.5px;min-height:28px}
.r-cc-confirmed{white-space:normal;overflow-wrap:anywhere;height:auto;max-width:100%}
.r-cc-val{font-family:var(--r-font-heading);font-size:17px;color:var(--r-head)}
.r-cc-note-txt{color:var(--r-notice-ink)}
.r-cc-regime{padding:10px 12px;border-radius:10px;background:var(--r-surface)}
.r-cc-regime .r-badge{margin-left:6px}
.r-cc-legal{margin:0;padding-top:8px;border-top:1px dashed var(--r-rule);color:var(--r-text-2)}
.r-cc-chips{display:flex;flex-wrap:wrap;gap:8px}
.r-cc-chips .r-chip{min-height:36px;font-size:13.5px}
.r-cc-ret{display:flex;gap:12px;align-items:flex-start}
.r-cc-ret-body{min-width:0;flex:1;display:flex;flex-direction:column;gap:4px}
.r-cc-ret-body strong{color:var(--r-head);font-size:14.5px}
.r-cc-date{flex-shrink:0;width:44px;height:50px;border:1px solid var(--r-rule);border-radius:9px;display:flex;flex-direction:column;align-items:center;justify-content:center;font-family:var(--r-font-heading);font-weight:600;font-size:18px;color:var(--r-head);background:#fff;line-height:1.1}
.r-cc-date small{font-family:var(--r-font);font-size:10px;font-weight:700;text-transform:uppercase;color:var(--r-orange-ink);letter-spacing:.1em;margin-bottom:2px}
.r-cc-mark{display:flex;flex-direction:column;gap:8px;padding:10px 12px;border-radius:10px;background:var(--r-surface);margin-top:4px}
.r-cc-mark .r-field input{max-width:320px}
.r-cc-bar{height:8px;border-radius:999px;background:var(--r-surface-2);overflow:hidden}
.r-cc-bar span{display:block;height:100%;background:var(--r-orange);border-radius:999px;transition:width var(--r-dur) var(--r-ease)}
.r-cc-progress{display:flex;flex-direction:column;gap:8px}
.r-cc-run{display:flex;flex-direction:column;gap:12px}
.r-cc-run-grid{display:grid;grid-template-columns:minmax(0,1.4fr) minmax(0,.8fr) minmax(0,1fr);gap:10px}
.r-cc-types{border:0;padding:0;margin:0}
.r-cc-types legend{margin-bottom:6px}
@media (max-width:760px){
  .r-ms{min-height:calc(100vh - 230px)}
  .r-ms-head{align-items:flex-start}
  .r-ms-msg{gap:8px}
  .r-ms-thread>.r-ms-assistant .r-ms-orb{width:28px;height:28px;font-size:14px}
  .r-ms-bubble{padding:12px 13px 9px}
  .r-ms-user .r-ms-bubble{max-width:88%}
  .r-cc-tiles{grid-template-columns:minmax(0,1fr)}
  .r-cc-run-grid{grid-template-columns:minmax(0,1fr)}
  .r-ms-head-actions{padding-top:0}
  .r-ms-foot{font-size:11.5px;text-align:left}
}
.r-ms-tpl{margin:8px 0}
.r-ms-tpl-panel{margin-top:8px}
</style>

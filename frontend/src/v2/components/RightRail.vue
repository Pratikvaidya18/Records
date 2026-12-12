<script setup>
// Right rail (desktop ≥1200px): upcoming returns and missing information,
// from real data, with honest empty states. On MySpace a plain click on a
// return, the latest bundle's missing facts or a job opens it in the
// conversation (inline.js); everywhere else these links navigate.
import {onMounted, watch, computed} from 'vue';
import RLink from './RLink.vue';
import Icon from './Icon.vue';
import {store, byNewest} from '../store.js';
import {P, can} from '../nav.js';
import {useUpcomingReturns, useMissingInfo} from '../insights.js';
import {RETURN_STATUS, periodLabel} from '../constants.js';

defineProps({mini: {type: Boolean, default: false}});
defineEmits(['collapse', 'expand']);

const returns = useUpcomingReturns();
const missing = useMissingInfo();
onMounted(() => { returns.load(); missing.load(); });
watch(() => store.returnsVersion, () => returns.load());
watch(missing.latestId, id => { if (id) missing.load(); });

const next3 = computed(() => returns.items.value.slice(0, 3));
const monShort = d => periodLabel(String(d || '').slice(0, 7)).split(' ')[0];
const day = d => Number(String(d || '').slice(8, 10)) || '—';
const v = computed(() => missing.validation.value);
const retInline = i => ({intent: 'return', source: 'rail', text: `${i.obligation} · ${i.location_name} · ${periodLabel(i.period)}`, ref: {...i}});
const missInline = b => ({intent: 'missing', source: 'rail', text: `Missing information in bundle ${b.id}`, ref: {bundleId: b.id}});
const jobInline = b => ({intent: 'job', source: 'rail', text: `Processing job ${b.id}`, ref: {bundleId: b.id}});
const jobs = computed(() => byNewest(store.bundles).filter(b => b.status === 'queued' || b.status === 'running').slice(0, 3));
</script>

<template>
  <aside class="r-rail" :class="{mini}" aria-label="Upcoming returns and missing information">
    <div v-if="mini" class="r-rail-icons">
      <button type="button" class="r-rail-icon" aria-label="Show upcoming returns, missing information and jobs" @click="$emit('expand')"><Icon name="arrowLeft" :size="16" /></button>
      <button type="button" class="r-rail-icon" aria-label="Upcoming returns" :title="'Upcoming returns' + (returns.items.value.length ? ': ' + returns.items.value.length : '')" @click="$emit('expand')"><Icon name="calendar" :size="18" /><span v-if="returns.items.value.length" class="r-rail-dot">{{ returns.items.value.length }}</span></button>
      <button type="button" class="r-rail-icon" aria-label="Missing information" title="Missing information" @click="$emit('expand')"><Icon name="alert" :size="18" /></button>
      <button type="button" class="r-rail-icon" aria-label="Processing jobs" :title="'Processing jobs' + (jobs.length ? ': ' + jobs.length : '')" @click="$emit('expand')"><Icon name="clock" :size="18" /><span v-if="jobs.length" class="r-rail-dot">{{ jobs.length }}</span></button>
      <button type="button" class="r-rail-icon" aria-label="Approvals" title="Approvals" @click="$emit('expand')"><Icon name="approval" :size="18" /></button>
    </div>
    <template v-else>
    <button type="button" class="r-rail-toggle" aria-label="Hide this panel" @click="$emit('collapse')"><Icon name="chevronRight" :size="16" /><span>Hide</span></button>
    <section class="r-rail-sec" aria-labelledby="rail-ret-h">
      <h2 id="rail-ret-h">Upcoming returns <span v-if="returns.items.value.length" class="r-badge">{{ returns.items.value.length }}</span></h2>
      <p class="r-xs r-muted r-rail-sub">Open items this month and next</p>
      <p v-if="!returns.loaded.value" class="r-xs r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <p v-else-if="returns.error.value" class="r-small r-rail-empty" data-test="rail-returns-empty">The returns calendar is not available right now ({{ returns.error.value.message }}).</p>
      <p v-else-if="!next3.length" class="r-small r-rail-empty" data-test="rail-returns-empty">Nothing due or overdue this month or next{{ returns.total.value ? '' : ' for your locations' }}.</p>
      <ul v-else class="r-rail-list">
        <li v-for="i in next3" :key="i.id" class="r-rail-date">
          <div class="r-date-sq" aria-hidden="true"><small>{{ monShort(i.due_date) }}</small>{{ day(i.due_date) }}</div>
          <div class="r-rail-date-txt"><RLink :to="P.reminders" :inline="retInline(i)" class="r-rail-item-link" data-test="rail-return"><strong>{{ i.obligation }}</strong></RLink><p class="r-m0">{{ i.location_name }} · {{ periodLabel(i.period) }}</p><span class="r-badge" :class="RETURN_STATUS[i.status]?.cls">{{ RETURN_STATUS[i.status]?.label || i.status }}</span></div>
        </li>
      </ul>
      <RLink to="/records/workspace/returns/reminders" class="r-rail-link">View returns <Icon name="arrowRight" :size="15" /></RLink>
    </section>

    <section class="r-rail-sec" aria-labelledby="rail-miss-h">
      <h2 id="rail-miss-h">Missing information</h2>
      <ul class="r-rail-list">
        <li class="r-rail-flag" data-test="rail-missing-bundle">
          <i aria-hidden="true" :class="{ok: missing.latest.value && !missing.missing.value}"></i>
          <div v-if="!missing.loaded.value" class="r-xs r-muted">Loading…</div>
          <div v-else-if="missing.error.value" class="r-small">Latest bundle could not be read.<p class="r-xs r-muted r-m0">{{ missing.error.value.message }}</p></div>
          <div v-else-if="!missing.latest.value" class="r-small">No bundle generated yet<p class="r-xs r-muted r-m0">Missing facts are counted when registers are generated.</p></div>
          <div v-else class="r-small"><RLink :to="P.bundle(missing.latest.value.id)" :inline="missInline(missing.latest.value)" class="r-rail-item-link"><template v-if="missing.missing.value">{{ missing.missing.value }} missing facts</template><template v-else>No missing facts</template> in bundle <span class="r-mono">{{ missing.latest.value.id }}</span></RLink>
            <p class="r-xs r-m0"><RLink :to="'/records/workspace/runs/' + encodeURIComponent(missing.latest.value.id) + '/preview'">Open Preview</RLink></p></div>
        </li>
        <li class="r-rail-flag" data-test="rail-missing-validation">
          <i aria-hidden="true" :class="{ok: v && !v.blocking}"></i>
          <div v-if="!v" class="r-small">No validation run in this session<p v-if="can('validation.run')" class="r-xs r-m0"><RLink to="/records/workspace/runs/new/validation">Run validation</RLink></p></div>
          <div v-else class="r-small">{{ v.blocking ? v.blocking + ' blocking findings' : 'No blocking findings' }} in the latest validation<p class="r-xs r-muted r-m0">{{ v.periods.map(periodLabel).join(', ') }} · {{ v.findings }} findings · {{ v.unchecked }} not checked</p>
            <p class="r-xs r-m0"><RLink to="/records/workspace/runs/new/validation">Review the gaps →</RLink></p></div>
        </li>
      </ul>
    </section>
    <section class="r-rail-sec" aria-labelledby="rail-job-h">
      <h2 id="rail-job-h">Processing jobs <span v-if="jobs.length" class="r-badge r-accent">{{ jobs.length }}</span></h2>
      <p v-if="!jobs.length" class="r-small r-rail-empty" data-test="rail-jobs-empty">Nothing generating now.</p>
      <ul v-else class="r-rail-list"><li v-for="b in jobs" :key="b.id" class="r-small"><RLink :to="P.processing(b.id)" :inline="jobInline(b)" class="r-mono">{{ b.id }}</RLink> · {{ b.done ?? 0 }} of {{ b.total ?? '?' }} registers</li></ul>
    </section>
    <section class="r-rail-sec" aria-labelledby="rail-apr-h">
      <h2 id="rail-apr-h">Approvals</h2>
      <p class="r-small r-rail-empty" data-test="rail-approvals">Unavailable: exact-version approvals are not built yet.</p>
    </section>
    <p class="r-xs r-muted r-rail-foot">Outputs are prepared from your data. A downloaded file is not a filed return; legal certification remains with your compliance reviewer.</p>
    </template>
  </aside>
</template>

<style>
.r-rail-toggle{display:inline-flex;align-items:center;gap:6px;margin:0 0 14px;padding:6px 10px;border:1px solid var(--r-rule);border-radius:999px;background:#fff;color:var(--r-text-2);font:inherit;font-size:12px;font-weight:600;cursor:pointer}
.r-rail.r-rail-below .r-rail-toggle{display:none}
.r-rail-toggle:hover{color:var(--r-head);border-color:var(--r-rule-strong)}
.r-rail.mini{padding:14px 8px;align-items:center}
.r-rail-icons{display:flex;flex-direction:column;gap:8px;width:100%}
.r-rail-icon{position:relative;display:grid;place-items:center;width:100%;min-height:44px;border:0;border-radius:12px;background:transparent;color:var(--r-head);cursor:pointer}
.r-rail-icon:hover{background:#fff}
.r-rail-dot{position:absolute;top:4px;right:6px;min-width:16px;height:16px;padding:0 4px;border-radius:999px;background:var(--r-orange-btn);color:#fff;font-size:10px;font-weight:700;display:grid;place-items:center}
.r-rail{border-left:1px solid var(--r-rule);background:#FBFCFD;padding:28px 22px;display:flex;flex-direction:column;position:sticky;top:var(--r-head-h);height:calc(100vh - var(--r-head-h));overflow-y:auto;scrollbar-width:thin}
.r-rail-sec{padding-bottom:22px;margin-bottom:22px;border-bottom:1px solid var(--r-rule)}
.r-rail h2{font-size:15px;font-weight:700;color:var(--r-head);display:flex;align-items:center;justify-content:space-between;gap:8px;margin:0 0 2px;letter-spacing:-.01em}
.r-rail-sub{margin:0}
.r-rail-list{list-style:none;padding:0;margin:14px 0 12px;display:flex;flex-direction:column;gap:14px}
.r-rail-date{display:flex;gap:12px;align-items:flex-start}
.r-rail-date .r-date-sq{width:44px;height:50px;font-size:18px}
.r-rail-date-txt{min-width:0;display:flex;flex-direction:column;align-items:flex-start;gap:2px}
.r-rail-item-link{color:inherit;text-decoration:none}
.r-rail-item-link:hover strong,.r-rail-item-link:hover{text-decoration:underline;text-underline-offset:3px}
.r-rail-date-txt strong{font-size:13.5px;font-weight:600;color:var(--r-head);line-height:1.35}
.r-rail-date-txt p{font-size:12.5px;color:var(--r-text-2)}
.r-rail-date-txt .r-badge{font-size:11.5px;margin-top:4px}
.r-date-sq{flex-shrink:0;border:1px solid var(--r-rule);border-radius:9px;display:flex;flex-direction:column;align-items:center;justify-content:center;font-family:var(--r-font-heading);font-weight:600;color:var(--r-head);background:#fff;line-height:1.1;box-shadow:var(--r-shadow-1)}
.r-date-sq small{font-family:var(--r-font);font-size:10px;font-weight:700;text-transform:uppercase;color:var(--r-orange-ink);letter-spacing:.1em;margin-bottom:2px}
.r-rail-flag{display:flex;gap:10px;align-items:flex-start;color:var(--r-head)}
.r-rail-flag i{width:7px;height:7px;border-radius:50%;background:#C39146;margin-top:8px;flex-shrink:0}
.r-rail-flag i.ok{background:var(--r-ok)}
.r-rail-flag p{margin-top:2px}
.r-rail-empty{margin:12px 0 4px;padding:11px 13px;border:1px solid var(--r-rule);border-radius:12px;background:#fff;color:var(--r-text-2)}
.r-rail-link{display:inline-flex;align-items:center;gap:6px;font-weight:600;font-size:var(--r-fs-sm);text-decoration:none}
.r-rail-link:hover{text-decoration:underline}
.r-rail-foot{margin-top:auto;padding-top:4px;line-height:1.5}
.r-m0{margin:0}
/* narrower than 1200px: the rail sits below the content */
.r-rail.r-rail-below{position:static;height:auto;border-left:0;border-top:1px solid var(--r-rule);display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:0 28px;padding:28px 36px 36px}
.r-rail.r-rail-below .r-rail-foot{grid-column:1/-1}
@media (max-width:760px){.r-rail.r-rail-below{grid-template-columns:minmax(0,1fr);padding:24px var(--r-gutter) 32px}}
</style>

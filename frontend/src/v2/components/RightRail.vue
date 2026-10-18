<script setup>
// Right rail (desktop ≥1200px): upcoming returns and missing information,
// from real data, with honest empty states.
import {onMounted, watch, computed} from 'vue';
import RLink from './RLink.vue';
import {store, byNewest} from '../store.js';
import {P, can} from '../nav.js';
import {useUpcomingReturns, useMissingInfo} from '../insights.js';
import {RETURN_STATUS, periodLabel} from '../constants.js';

const returns = useUpcomingReturns();
const missing = useMissingInfo();
onMounted(() => { returns.load(); missing.load(); });
watch(() => store.returnsVersion, () => returns.load());
watch(missing.latestId, id => { if (id) missing.load(); });

const next3 = computed(() => returns.items.value.slice(0, 3));
const monShort = d => periodLabel(String(d || '').slice(0, 7)).split(' ')[0];
const day = d => Number(String(d || '').slice(8, 10)) || '—';
const v = computed(() => missing.validation.value);
const jobs = computed(() => byNewest(store.bundles).filter(b => b.status === 'queued' || b.status === 'running').slice(0, 3));
</script>

<template>
  <aside class="r-rail" aria-label="Upcoming returns and missing information">
    <section class="r-rail-sec" aria-labelledby="rail-ret-h">
      <h2 id="rail-ret-h">Upcoming returns <span v-if="returns.items.value.length" class="r-badge">{{ returns.items.value.length }}</span></h2>
      <p class="r-xs r-muted">Open items this month and next</p>
      <p v-if="!returns.loaded.value" class="r-xs r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <p v-else-if="returns.error.value" class="r-small r-rail-empty" data-test="rail-returns-empty">The returns calendar is not available right now ({{ returns.error.value.message }}).</p>
      <p v-else-if="!next3.length" class="r-small r-rail-empty" data-test="rail-returns-empty">Nothing due or overdue this month or next{{ returns.total.value ? '' : ' for your locations' }}.</p>
      <ul v-else class="r-rail-list">
        <li v-for="i in next3" :key="i.id" class="r-rail-date">
          <div class="r-date-sq" aria-hidden="true"><small>{{ monShort(i.due_date) }}</small>{{ day(i.due_date) }}</div>
          <div><strong class="r-small">{{ i.obligation }}</strong><p class="r-xs r-muted r-m0">{{ i.location_name }} · {{ periodLabel(i.period) }}</p><span class="r-badge" :class="RETURN_STATUS[i.status]?.cls">{{ RETURN_STATUS[i.status]?.label || i.status }}</span></div>
        </li>
      </ul>
      <RLink to="/records/workspace/returns/reminders" class="r-rail-link">View returns →</RLink>
    </section>

    <section class="r-rail-sec" aria-labelledby="rail-miss-h">
      <h2 id="rail-miss-h">Missing information</h2>
      <ul class="r-rail-list">
        <li class="r-rail-flag" data-test="rail-missing-bundle">
          <i aria-hidden="true" :class="{ok: missing.latest.value && !missing.missing.value}"></i>
          <div v-if="!missing.loaded.value" class="r-xs r-muted">Loading…</div>
          <div v-else-if="missing.error.value" class="r-small">Latest bundle could not be read.<p class="r-xs r-muted r-m0">{{ missing.error.value.message }}</p></div>
          <div v-else-if="!missing.latest.value" class="r-small">No bundle generated yet<p class="r-xs r-muted r-m0">Missing facts are counted when registers are generated.</p></div>
          <div v-else class="r-small"><template v-if="missing.missing.value">{{ missing.missing.value }} missing facts</template><template v-else>No missing facts</template> in bundle <span class="r-mono">{{ missing.latest.value.id }}</span>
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
      <ul v-else class="r-rail-list"><li v-for="b in jobs" :key="b.id" class="r-small"><RLink :to="P.processing(b.id)" class="r-mono">{{ b.id }}</RLink> · {{ b.done ?? 0 }} of {{ b.total ?? '?' }} registers</li></ul>
    </section>
    <section class="r-rail-sec" aria-labelledby="rail-apr-h">
      <h2 id="rail-apr-h">Approvals</h2>
      <p class="r-small r-rail-empty" data-test="rail-approvals">Unavailable: exact-version approvals are not built yet.</p>
    </section>
    <p class="r-xs r-muted r-rail-foot">Outputs are prepared from your data. A downloaded file is not a filed return; legal certification remains with your compliance reviewer.</p>
  </aside>
</template>

<style>
.r-rail{border-left:1px solid var(--r-rule);background:#fff;padding:24px 20px;display:flex;flex-direction:column;gap:26px;position:sticky;top:60px;height:calc(100vh - 60px);overflow-y:auto}
.r-rail h2{font-size:var(--r-fs-base);display:flex;align-items:center;gap:8px;margin:0 0 2px}
.r-rail-list{list-style:none;padding:0;margin:12px 0 10px;display:flex;flex-direction:column;gap:12px}
.r-rail-date{display:flex;gap:12px;align-items:flex-start}
.r-rail-date .r-date-sq{width:46px;height:50px;font-size:18px}
.r-date-sq{flex-shrink:0;border:1px solid var(--r-rule);border-radius:var(--r-radius-sm);display:flex;flex-direction:column;align-items:center;justify-content:center;font-weight:700;background:#fff}
.r-date-sq small{font-size:11px;font-weight:700;text-transform:uppercase;color:var(--r-orange-ink);letter-spacing:.06em}
.r-rail-flag{display:flex;gap:10px;align-items:flex-start}
.r-rail-flag i{width:9px;height:9px;border-radius:50%;background:var(--r-orange);margin-top:7px;flex-shrink:0}
.r-rail-flag i.ok{background:var(--r-ok)}
.r-rail-empty{margin:12px 0 10px;padding:10px 12px;border:1px dashed var(--r-rule-strong);border-radius:var(--r-radius-sm);background:var(--r-surface)}
.r-rail-link{font-weight:700;font-size:var(--r-fs-sm)}
.r-rail-foot{margin-top:auto;border-top:1px solid var(--r-rule);padding-top:12px}
.r-m0{margin:0}
</style>

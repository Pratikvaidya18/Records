<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Wage month for the client portfolio. Stages, next actions and reminders
// on that page read portfolioMonth. The choice is not saved as the work
// context, so looking at another month does not move the open client.
import {computed, onMounted, onUnmounted, watch} from 'vue';
import {wctx} from '../workContext.js';
import {periodLabel, monthOf} from '../constants.js';
import {portfolioMonth, portfolioMonthActive, portfolioMonthTouched, portfolioDataMonths, setPortfolioMonth, latestDataMonth} from '../journey.js';

const monthRe = /^\d{4}-\d{2}$/;

const options = computed(() => {
  const set = new Set();
  for (const p of wctx.periods || []) if (monthRe.test(p)) set.add(p);
  if (monthRe.test(wctx.context.period || '')) set.add(wctx.context.period);
  if (monthRe.test(portfolioMonth.value || '')) set.add(portfolioMonth.value);
  for (let i = 0; i < 18; i++) set.add(monthOf(new Date(), -i));
  return [...set].sort().reverse();
});

function pickDefault() {
  if (portfolioMonthTouched.value || !wctx.loaded) return;
  // A saved workspace month (often September 2026) must not hide the latest
  // month that actually has payroll (often September 2025).
  const next = latestDataMonth(portfolioDataMonths.value)
    || latestDataMonth(wctx.periods)
    || (monthRe.test(wctx.context.period || '') ? wctx.context.period : '')
    || monthOf();
  if (portfolioMonth.value !== next) portfolioMonth.value = next;
}

watch([
  () => wctx.loaded,
  () => wctx.context.period,
  () => (wctx.periods || []).join('|'),
  () => (portfolioDataMonths.value || []).join('|'),
], pickDefault, {immediate: true});
onMounted(() => { portfolioMonthActive.value = true; pickDefault(); });
onUnmounted(() => { portfolioMonthActive.value = false; });
</script>

<template>
  <div class="r-portfolio-month" data-test="portfolio-month">
    <label class="r-field">
      <span>Wage month</span>
      <select :value="portfolioMonth" aria-label="Wage month" data-test="portfolio-month-select" @change="setPortfolioMonth($event.target.value)">
        <option v-for="p in options" :key="p" :value="p">{{ periodLabel(p) }}</option>
      </select>
    </label>
    <p class="r-xs r-muted" data-test="portfolio-month-note">Stages, next actions and reminders on this page are for <strong>{{ periodLabel(portfolioMonth) }}</strong>.</p>
  </div>
</template>

<style>
.r-portfolio-month{display:flex;flex-wrap:wrap;align-items:flex-end;gap:12px 18px;margin:0 0 16px}
.r-portfolio-month .r-field{min-width:220px;margin:0}
.r-portfolio-month p{margin:0 0 8px}
</style>

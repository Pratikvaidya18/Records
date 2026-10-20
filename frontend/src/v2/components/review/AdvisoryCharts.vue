<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// RUN10 advisory summary charts: rating split, score trend, findings by
// statute and the location by statute heat map. Each chart prints its values
// as words and numbers, so nothing relies on colour alone.
import {computed} from 'vue';

const props = defineProps({summary: {type: Object, required: true}});
const RAG = {Red: '#B42318', Amber: '#B54708', Green: '#067647', R: '#B42318', A: '#B54708', G: '#067647'};
const TINT = {R: '#FDE4E1', A: '#FDEBD3', G: '#DDF3E6', '': '#F4F6F8'};
const NAVY = '#15283F';

const donut = computed(() => {
  const c = props.summary.rag_counts || {};
  const total = (c.Red || 0) + (c.Amber || 0) + (c.Green || 0);
  const circ = 2 * Math.PI * 40;
  let off = 0;
  const segs = ['Red', 'Amber', 'Green'].filter(k => c[k] && total).map(k => {
    const len = circ * c[k] / total;
    const s = {k, dash: `${len.toFixed(2)} ${(circ - len).toFixed(2)}`, off: (-off).toFixed(2)};
    off += len;
    return s;
  });
  return {total, segs, c};
});
const trend = computed(() => {
  const pts = props.summary.trend || [];
  const w = 214, h = 72, left = 30, top = 12;
  const step = pts.length > 1 ? w / (pts.length - 1) : 0;
  return pts.map((p, i) => ({x: pts.length > 1 ? left + step * i : left + w / 2, y: top + h - h * (p.score || 0) / 100, ...p}));
});
const bars = computed(() => {
  const rows = props.summary.by_statute || [];
  const max = Math.max(1, ...rows.map(r => r.findings || 0));
  return rows.map((r, i) => ({...r, y: 4 + 22 * i, w: Math.max(2, 480 * (r.findings || 0) / max)}));
});
</script>

<template>
  <div class="adv-charts">
    <figure class="adv-fig">
      <figcaption>Findings by rating</figcaption>
      <svg viewBox="0 0 260 110" role="img" :aria-label="`Red ${donut.c.Red || 0}, amber ${donut.c.Amber || 0}, green ${donut.c.Green || 0}`">
        <circle v-if="!donut.total" cx="55" cy="55" r="40" fill="none" stroke="#DDE3EA" stroke-width="16" />
        <circle v-for="s in donut.segs" :key="s.k" cx="55" cy="55" r="40" fill="none" :stroke="RAG[s.k]" stroke-width="16" :stroke-dasharray="s.dash" :stroke-dashoffset="s.off" transform="rotate(-90 55 55)" />
        <text x="55" y="59" text-anchor="middle" class="adv-big">{{ donut.total }}</text>
        <text x="55" y="72" text-anchor="middle" class="adv-sm">paragraphs</text>
        <g v-for="(k, i) in ['Red', 'Amber', 'Green']" :key="k"><rect x="122" :y="28 + i * 24" width="12" height="12" :fill="RAG[k]" /><text x="142" :y="38 + i * 24" class="adv-t">{{ k }}: {{ donut.c[k] || 0 }}</text></g>
      </svg>
    </figure>
    <figure class="adv-fig">
      <figcaption>Compliance score trend</figcaption>
      <svg viewBox="0 0 260 110" role="img" :aria-label="trend.length ? trend.map(p => `${p.period}: ${p.score}`).join(', ') : 'Score not computed yet'">
        <g v-for="v in [0, 50, 100]" :key="v"><line x1="30" :y1="84 - 72 * v / 100" x2="244" :y2="84 - 72 * v / 100" stroke="#DDE3EA" stroke-width="0.6" /><text x="26" :y="87 - 72 * v / 100" text-anchor="end" class="adv-sm">{{ v }}</text></g>
        <text v-if="!trend.length" x="137" y="50" text-anchor="middle" class="adv-t">Score not computed yet</text>
        <polyline v-if="trend.length" :points="trend.map(p => `${p.x},${p.y}`).join(' ')" fill="none" :stroke="NAVY" stroke-width="1.6" />
        <g v-for="p in trend" :key="p.period"><circle :cx="p.x" :cy="p.y" r="3" :fill="NAVY" /><text :x="p.x" :y="p.y - 6" text-anchor="middle" class="adv-sm">{{ p.score }}</text><text :x="p.x" y="100" text-anchor="middle" class="adv-sm">{{ p.period }}</text></g>
      </svg>
    </figure>
    <figure class="adv-fig adv-wide">
      <figcaption>Findings by statute</figcaption>
      <svg :viewBox="`0 0 700 ${12 + 22 * bars.length}`" role="img" :aria-label="bars.map(b => `${b.code}: ${b.findings} ${b.rag}`).join(', ')">
        <g v-for="b in bars" :key="b.code"><text x="70" :y="b.y + 11" text-anchor="end" class="adv-t">{{ b.code }}</text><rect x="78" :y="b.y" :width="b.w" height="14" :fill="NAVY" rx="2" /><text :x="84 + b.w" :y="b.y + 11" class="adv-t">{{ b.findings }} · {{ b.rag }}</text></g>
      </svg>
    </figure>
    <figure class="adv-fig adv-wide">
      <figcaption>Heat map: location by statute</figcaption>
      <div class="r-table-wrap">
        <table class="r-table adv-heat">
          <thead><tr><th scope="col">Location</th><th v-for="s in summary.heat.statutes" :key="s" scope="col">{{ s }}</th></tr></thead>
          <tbody><tr v-for="r in summary.heat.rows" :key="r.location"><th scope="row">{{ r.location }}</th>
            <td v-for="c in r.cells" :key="c.statute" :style="{background: TINT[c.rag], color: RAG[c.rag] || '#5A6676'}">{{ c.rag ? `${c.rag} ${c.count}` : '–' }}</td></tr></tbody>
        </table>
      </div>
      <p class="r-xs r-muted">R red, A amber, G green, then the number of findings; – nothing found.</p>
    </figure>
  </div>
</template>

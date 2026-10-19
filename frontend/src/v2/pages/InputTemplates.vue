<script setup>
// RUN06 Input templates and synonyms: the Records input template (real) and
// the classic mapping workspace, which keeps saved client mapping templates
// and synonyms. Governed sharing of synonyms is not built.
import RLink from '../components/RLink.vue';
import {P} from '../nav.js';
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Prepare</p><h1>Input templates and synonyms</h1><p>Start from the Records template, or map a client file in its own layout.</p></div>
    </div>
    <div class="r-grid-2">
      <section class="r-card r-raised" aria-labelledby="it-t">
        <h2 id="it-t">Records input template</h2>
        <p class="r-small">One workbook with sheets for Locations, Employees, Monthly wages, Attendance and Events, optional Accidents and Maternity, plus a README sheet that describes every column. Leave a cell blank when a fact is not known — blank is never treated as zero.</p>
        <div class="r-row"><a class="r-btn r-primary" href="/api/v2/templates/input.xlsx" download>Download template (.xlsx)</a><RLink :to="P.run('sources')" class="r-btn">Upload in a run</RLink></div>
      </section>
      <section class="r-card" aria-labelledby="it-c">
        <h2 id="it-c">Client mappings and synonyms <span class="r-badge r-warn">Partly available</span></h2>
        <p class="r-small">The classic mapping workspace maps a client workbook column by column, keeps saved client mapping templates and synonyms on the classic pilot service, and shows findings. It is a separate pilot workspace: its mappings do not yet feed a register run here.</p>
        <p class="r-small r-muted">Server-side versioned templates, drift comparison and governed sharing of synonyms are not available in this build.</p>
        <RLink :to="P.classic" class="r-btn">Open classic mapping workspace</RLink>
      </section>
    </div>
  </div>
</template>

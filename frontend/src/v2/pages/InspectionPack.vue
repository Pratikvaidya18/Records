<script setup>
// REP02 Inspection pack builder: the bundle builder with an inspection preset
// (labour, PF, ESI, PT, LWF, factory, BOCW) for chosen locations and periods.
import ModulePrompt from '../components/integrations/ModulePrompt.vue'; // workstream I
import {onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import BundleBuilder from '../components/BundleBuilder.vue';
import NoticesSection from '../components/NoticesSection.vue';
import RegistersOfRecord from '../components/RegistersOfRecord.vue'; // workstream O1: signed registers kept with the employer
import {route} from '../router.js';
import {seedRun, run, refreshDatasets, refreshLocations} from '../store.js';
import {REGISTER_INSPECTIONS} from '../quickBundles.js'; // phase 2 Q: PT and LWF are returns (PG-18)
import {P} from '../nav.js';

seedRun(route.query);
if (typeof route.query.inspection === 'string' && REGISTER_INSPECTIONS.some(i => i.value === route.query.inspection)) run.inspection = route.query.inspection;
onMounted(() => { Promise.allSettled([refreshDatasets(), refreshLocations()]); });
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Records</p><h1>Inspection pack builder</h1><p>Prepare the registers an inspector asks for, for the locations and periods in scope. Each register is filled from your data; missing facts are listed, never invented.</p></div>
      <RLink :to="P.repository" class="r-btn">Earlier packs in the repository</RLink>
    </div>
    <p class="r-alert r-warn r-small" role="note"><span class="r-alert-icon" aria-hidden="true">!</span><span>Supporting documents beyond registers and display notices (licences, challans), redaction and sharing with an inspector are not available in this build. The pack is the ZIP of generated registers with its README and index; statutory display notices and abstracts are generated separately below.</span></p>
    <ModulePrompt need="inspection" /><!-- workstream I -->
    <BundleBuilder mode="inspection" />
    <NoticesSection />
    <RegistersOfRecord />
  </div>
</template>

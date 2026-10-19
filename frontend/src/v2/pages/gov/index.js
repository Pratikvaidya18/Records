// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream D page registry: screen id → [component, props] for Root.vue.
import '../../gov.css';
import GovBuilder from './GovBuilder.vue';
import GovLegalRules from './GovLegalRules.vue';
import GovSandbox from './GovSandbox.vue';
import GovReleases from './GovReleases.vue';
import GovConfig from './GovConfig.vue';
import GovObligations from './GovObligations.vue';
import GovObligationEditor from './GovObligationEditor.vue';
import GovVariants from './GovVariants.vue';
import GovScope from './GovScope.vue';
import GovAssets from './GovAssets.vue';
import GovMatching from './GovMatching.vue';
import GovVersions from './GovVersions.vue';
import GovQueue from './GovQueue.vue';
import TemplateResolver from './TemplateResolver.vue';

export const D_PAGES = {
  GOV01: [GovBuilder], GOV02: [GovLegalRules], GOV03: [GovSandbox], GOV04: [GovReleases], GOV05: [GovConfig],
  'ADM-LIB-01': [GovObligations], 'ADM-LIB-02': [GovObligationEditor], 'ADM-VAR-01': [GovVariants], 'ADM-SCOPE-01': [GovScope],
  'ADM-TPL-01': [GovAssets], 'ADM-TPL-02': [GovMatching], 'ADM-TPL-03': [GovBuilder, {studio: true}], 'ADM-TPL-04': [GovSandbox, {bench: true}],
  'ADM-TPL-05': [GovVersions], 'ADM-REL-01': [GovReleases, {manager: true}], 'OPS-TPL-01': [GovQueue], 'CL-RUN-04': [TemplateResolver],
};

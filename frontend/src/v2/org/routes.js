// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream A routes for the owner sitemap onboarding screens (CL-TEN,
// CL-COMP, CL-LOC, CL-PROF, CL-POL). Pure data: router.js spreads these into
// its route table and redirects; Root.vue maps the names to pages
// (org/pages.js). Names are the owner's sitemap ids.
const O = '/records/workspace/organizations';
export const ORG_ROUTES = [
  [O + '/new', 'CL-COMP-02', true],
  [O + '/:organizationId/edit', 'CL-COMP-02', true],
  [O + '/:organizationId/settings', 'CL-COMP-03', true],
  [O + '/:organizationId/compliance-profile', 'CL-PROF-01', true],
  [O + '/:organizationId/thresholds', 'CL-PROF-02', true],
  [O + '/:organizationId/policies', 'CL-POL-01', true],
  [O + '/:organizationId/wage-structure', 'CL-POL-02', true],
  [O + '/:organizationId/locations', 'CL-LOC-01', true],
  [O + '/:organizationId/applicability', 'CL-APP-01', true], // workstream P
  [O + '/:organizationId/locations/upload', 'CL-LOC-02', true],
  [O + '/:organizationId/locations/:locationId', 'CL-LOC-03', true],
  ['/records/workspace/jurisdictions', 'CL-LOC-04', true],
  ['/records/workspace/location-resolver', 'CL-LOC-05', true],
  ['/records/workspace/groups', 'CL-TEN-01', true],
  ['/records/workspace/groups/new', 'CL-TEN-02', true],
  ['/records/workspace/audience', 'CTR03', true], // R04.05: principal-employer audience copies
  ['/records/workspace/transfers', 'EMP-TR-01', true], // R07.14: employee transfer history
  ['/records/workspace/contractor-compliance', 'CTR04', true], // workstream Y: contractor compliance status
  ['/records/workspace/contractor-compliance/:contractId', 'CTR05', true], // workstream Y: one contract in detail
  ['/records/workspace/contractor-portal', 'CTR06', true], // workstream Y: contractor uploads
  ['/records/workspace/contractors-linked', 'CTR07', true], // workstream Y: principal employer across contractor tenants
];
export const ORG_TITLES = {
  'CL-COMP-02': 'Add or edit company', 'CL-COMP-03': 'Company settings', 'CL-PROF-01': 'Compliance profile', 'CL-PROF-02': 'Thresholds and applicability inputs',
  'CL-POL-01': 'Policies', 'CL-POL-02': 'Wage structure notes', 'CL-LOC-01': 'Company locations', 'CL-LOC-02': 'Bulk upload locations',
  'CL-LOC-03': 'Location detail', 'CL-LOC-04': 'Jurisdiction mapping', 'CL-LOC-05': 'Location mapping resolver',
  'CL-TEN-01': 'Groups', 'CL-TEN-02': 'Create group', CTR03: 'Audience copies', 'EMP-TR-01': 'Employee transfers', CTR04: 'Contractor compliance', CTR05: 'Contract compliance', CTR06: 'Contractor portal', CTR07: 'Contractors across tenants', 'CL-APP-01': 'Applicability by level',
};
// Which sidebar item each belongs under (AppShell highlights it).
export const ORG_PARENT = {
  'CL-COMP-02': 'ORG01', 'CL-COMP-03': 'ORG01', 'CL-PROF-01': 'ORG01', 'CL-PROF-02': 'ORG01', 'CL-POL-01': 'ORG01', 'CL-POL-02': 'ORG01',
  'CL-LOC-01': 'ORG03', 'CL-LOC-02': 'ORG03', 'CL-LOC-03': 'ORG03', 'CL-LOC-04': 'ORG03', 'CL-LOC-05': 'ORG03', 'CL-TEN-01': 'ORG01', 'CL-TEN-02': 'ORG01', 'CL-APP-01': 'ORG01', CTR05: 'CTR04',
};
// The owner's sitemap paths (/app/...) open the same screens.
const c = p => O + '/' + encodeURIComponent(p.companyId);
export const ORG_REDIRECTS = [
  ['/app/tenant/select', () => '/records/workspace/groups'],
  ['/app/tenant/create', () => '/records/workspace/groups/new'],
  ['/app/companies', () => O],
  ['/app/companies/new', () => O + '/new'],
  ['/app/companies/:companyId/edit', p => c(p) + '/edit'],
  ['/app/companies/:companyId/locations', p => c(p) + '/locations'],
  ['/app/companies/:companyId/locations/upload', p => c(p) + '/locations/upload'],
  ['/app/companies/:companyId/locations/:locId', p => c(p) + '/locations/' + encodeURIComponent(p.locId)],
  ['/app/companies/:companyId/profile', p => c(p) + '/compliance-profile'],
  ['/app/companies/:companyId/policies', p => c(p) + '/policies'],
];

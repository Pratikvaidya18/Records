// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream P: shared words for the layered applicability screens.
export const SOURCE_LABEL = {
  location_override: 'Overridden here', location_record: 'Set on this location', company_default: 'Inherited from company',
  company_profile: 'Inherited from company (compliance profile)', derived: 'Derived', not_set: 'Not set',
  contractor_engagement: 'Contractor engagement', employee: 'Employee record', location_industry: 'From the location industry',
};
export const isInherited = s => s === 'company_default' || s === 'company_profile';
export const STATUS_LABEL = {
  applicable: 'Applies', to_confirm: 'To confirm', not_applicable: 'Does not apply', superseded: 'Superseded by a Labour Code', format_not_supplied: 'Format not in library',
};
export const STATUS_CLASS = {applicable: 'r-ok', to_confirm: 'r-warn', not_applicable: 'r-outline', superseded: 'r-outline', format_not_supplied: 'r-err'};
export const OUTCOME_LABEL = {met: 'Met', not_met: 'Not met', unknown: 'Not verified', info: 'Note', superseded: 'Superseded'};
export const FACTOR_LABEL = {
  establishment_type: 'Establishment type', industry: 'Industry', threshold: 'Headcount threshold', appropriate_government: 'Appropriate government',
  regime: 'Regime by date', level: 'Kept by', format: 'Format', scenario: 'Scenario',
};
export const EST_TYPES = {shop: 'Shop', commercial: 'Commercial establishment', factory: 'Factory', contractor_site: 'Contract labour site (CLRA)',
  bocw_site: 'Building / construction (BOCW)', ismw: 'Inter-state migrant workmen', plantation: 'Plantation', mine: 'Mine', motor_transport: 'Motor transport',
  beedi_cigar: 'Beedi and cigar', other: 'Other'};
export const HC_KEYS = [['direct', 'Direct employees'], ['contract', 'Contract labour'], ['migrant', 'Inter-state migrant workmen'], ['women', 'Women employees']];
export const AG_LABEL = {derived: 'Decide per Act from the industry', state: 'State', central: 'Central'};

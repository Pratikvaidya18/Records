// Team gaps item 10: the "Minimum-wage rates" screen copy (requirements
// UI copy, word for word).
export const MW_TITLE = 'Minimum-wage rates';
export const MW_LEAD = 'Rates your registers and checks use. Add a new row when a state revises the rate or the variable dearness allowance; keep the old row so earlier months still check correctly.';
export const MW_COLUMNS = [
  ['state', 'State'], ['zone', 'Zone'], ['scheduled_employment', 'Scheduled employment'], ['skill_category', 'Skill category'],
  ['effective_from', 'Effective from'], ['effective_to', 'Effective to'], ['mw_rate_daily', 'Rate per day'], ['mw_rate_monthly', 'Rate per month'], ['source_ref', 'Source reference'],
];
export const MW_RATE_HELPER = 'Enter the daily rate, the monthly rate, or both. If you enter only one, the other is worked out on 26 days and marked "derived".';
export const MW_ZONE_HELPER = "Use the zone name exactly as the state's notification writes it (for example Zone I, Zone A).";
export const MW_UPLOAD = 'Upload rates (XLSX)';
export const MW_EMPTY = 'No rates entered. Registers use the built-in table where one exists; otherwise rate tables print blank and the checklist says why.';
export const MW_SKILLS = ['unskilled', 'semi_skilled', 'skilled', 'highly_skilled'];
export const mwSaved = n => `${n} rate row(s) saved.`;

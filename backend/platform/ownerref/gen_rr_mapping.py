#!/usr/bin/env python3
# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Encode the owner's mapping reference (workstream B) into rr_mapping.v1.json.

Reads (read-only, not committed): "Registers Returns Engine Complete Repository.xlsx"
(INPUT_SCHEMA, SYNONYM_DICTIONARY, RECOGNITION_SCHEMA) and "Validation_Rule_Library.xlsx"
(Component_Mapping_Master column definitions). Every row keeps the owner's text; the
crosswalk to the Records input template column is ours and is marked as such.
Provenance: owner_supplied_unverified.

Usage: python3 -I gen_rr_mapping.py <repository.xlsx> <validation_rule_library.xlsx> <out.json>
"""
import hashlib, json, sys
import openpyxl

repo, vrl, out = sys.argv[1:4]

def sha(p):
    return hashlib.sha256(open(p, 'rb').read()).hexdigest()

# Owner INPUT_SCHEMA canonical field -> Records input template column (our crosswalk).
# None = no Records field yet (shown, not mappable). Special values are documented in notes.
X = {
 'emp_code': 'employee_code', 'loc_code': 'location_name', 'month': None, 'year': None,
 'first_name': None, 'sur_name': 'surname', 'full_name': 'name', 'gender': 'gender',
 'mark_of_identification': 'identification_marks', 'emp_father_or_spouse_name': 'father_or_spouse',
 'nationality': 'nationality', 'education_level': 'education_level', 'designation_category': 'designation',
 'skill_type': 'skill_category', 'emp_type': 'nature', 'department': 'department', 'nature_of_work': 'nature_of_work',
 'curr_address': 'address', 'permanent_address': 'permanent_address', 'dob': 'dob', 'doj': 'doj',
 'doe_discharge': 'dol', 'reason_of_exit': 'termination_reason', 'pan_no': 'pan', 'uan_no': 'uan', 'pf_no': 'pf_no',
 'esic_no': 'esi_no', 'aadhar_no': 'aadhaar_masked', 'mobile_no': 'mobile', 'salary_bank_name': 'bank_name',
 'salary_bank_acc_no': 'bank_account_masked', 'ifsc': 'bank_ifsc', 'service_book_no': 'service_book_no',
 'nom_name': 'nominee',
 'total_days_worked': 'days_worked', 'trans_id': 'payment_ref', 'date_of_pay': 'payment_date', 'pay_days': 'days_payable',
 'actual_rates_of_wages_payable': 'rate_of_wages', 'basic': 'earn_basic', 'da': 'earn_da', 'hra': 'earn_hra',
 'conveyance_travelling_allowance': 'earn_conveyance', 'special_allowance': 'earn_special',
 'other_allowance': 'earn_other_allowance', 'overtime_paid': 'earn_ot_wages', 'overtime_hours_worked': 'ot_hours',
 'leave_encashment_paid': 'earn_leave_encashment', 'gross_earning': 'gross', 'income_tax': 'deduct_tds',
 'provident_fund': 'deduct_pf', 'esic': 'deduct_esi', 'pt': 'deduct_pt', 'lwd_fund': 'deduct_lwf', 'fines': 'deduct_fines',
 'total_ded': 'total_deductions', 'net_wages_paid_salary': 'net_paid', 'statutory_bonus': 'earn_bonus',
 'medical_allowance': 'earn_medical_allowance',
 'total_wo': 'weekly_offs', 'el_pl_hl_opening_bal': 'leave_opening', 'el_pl_hl_credit': 'leave_earned',
 'el_pl_hl_closing_bal': 'leave_closing', 'el_pl_hl_count_availed': 'leave_el', 'cl_count_availed': 'leave_cl',
 'sl_count_availed': 'leave_sl', 'total_worked_days_mnth': 'days_worked', 'ot_dates': 'ot_dates',
 'total_ml': 'leave_ml', 'day_1 to day_31': 'd1..d31',
 'Acd_notice_dt': 'acc_notice_date', 'Acd_notice_tm': 'acc_notice_time', 'Acd_inj_dt': 'acc_date', 'Acd_inj_tm': 'acc_time',
 'Acd_inj_place': 'acc_place', 'Acd_inj_cause': 'acc_cause', 'Acd_inj_nature': 'acc_nature',
 'Acd_inj_cause_det': 'acc_activity', 'Acd_notice_nam_occ_sign': 'acc_notice_by', 'Acd_nam_add_occ_wit': 'acc_witnesses',
 'Acd_sft_dept_occ': 'acc_shift',
}
NOTES = {
 'month': 'Combine with year into the wage period (YYYY-MM): use the Merge transform "month + year".',
 'year': 'Combine with month into the wage period (YYYY-MM).',
 'first_name': 'Records keeps one full name: merge first and last name with the Merge transform.',
 'loc_code': 'Records identifies a location by its name; the value must match a location in Records.',
 'aadhar_no': 'Records stores Aadhaar MASKED only (XXXX XXXX 1234); unmasked numbers are rejected.',
 'salary_bank_acc_no': 'Records stores the account number MASKED only.',
 'gender': 'Records accepts M, F or T; use a lookup transform for other codes.',
 'esic_no': 'Records accepts the 10-digit IP number.',
 'total_worked_days_mnth': 'Same Records field as total_days_worked.',
}

wb = openpyxl.load_workbook(repo, read_only=True)
def rows(name):
    r = list(wb[name].iter_rows(values_only=True))
    return r[0], r[1:]
h, rs = rows('INPUT_SCHEMA')
schema = []
for r in rs:
    if not r[2]:
        continue
    d = dict(zip(h, r))
    f = str(d['canonical_field']).strip()
    schema.append({'domain': d['data_domain'], 'seq': d['field_seq'], 'field': f, 'mandatory': d['is_mandatory'] == 'Y',
                   'data_type': d['data_type'], 'format_pattern': d['format_pattern'], 'validation_rule': d['validation_rule'],
                   'description': d['description'], 'used_in_registers': d['used_in_registers'], 'used_in_returns': d['used_in_returns'],
                   'records_target': X.get(f), 'crosswalk_note': NOTES.get(f)})
h, rs = rows('SYNONYM_DICTIONARY')
syn = []
for r in rs:
    if not r[0]:
        continue
    d = dict(zip(h, r))
    syn.append({'canonical_field': d['canonical_field'], 'synonym_header': d['synonym_header'], 'domain': d['data_domain'],
                'confidence': d['confidence'], 'notes': d['notes'], 'records_target': X.get(d['canonical_field'])})
h, rs = rows('RECOGNITION_SCHEMA')
rec = []
for r in rs:
    if not r[0]:
        continue
    d = dict(zip(h, r))
    rec.append({'id': d['recognition_id'], 'act_category': d['act_category'], 'register_type': d['register_type'],
                'keywords': [x.strip() for x in str(d['primary_keywords'] or '').split('|') if x.strip()],
                'required': [x.strip() for x in str(d['column_fingerprint_required'] or '').split('|') if x.strip()],
                'optional': [x.strip() for x in str(d['column_fingerprint_optional'] or '').split('|') if x.strip()],
                'min_column_match_pct': float(d['min_column_match_pct'] or 0), 'confidence_threshold': float(d['confidence_threshold'] or 0),
                'header_row_expected': d['header_row_expected'], 'notes': d['notes']})
wb2 = openpyxl.load_workbook(vrl, read_only=True)
cm = list(wb2['Component_Mapping_Master'].iter_rows(values_only=True))
master = [{'column': r[0].rstrip('*'), 'required': str(r[0]).endswith('*'), 'type': r[1], 'description': r[2]} for r in cm[1:] if r[0]]
doc = {
 'version': 'rr-mapping-v1',
 'provenance': 'owner_supplied_unverified',
 'sources': [
  {'file': 'Registers Returns Engine Complete Repository.xlsx', 'sha256': sha(repo), 'sheets': ['INPUT_SCHEMA', 'SYNONYM_DICTIONARY', 'RECOGNITION_SCHEMA']},
  {'file': 'Validation_Rule_Library.xlsx', 'sha256': sha(vrl), 'sheets': ['Component_Mapping_Master']},
 ],
 'note': 'Owner reference data, unverified. records_target is the Records crosswalk (workstream B), not owner data.',
 'input_schema': schema, 'synonyms': syn, 'recognition': rec, 'component_master_columns': master,
}
json.dump(doc, open(out, 'w'), indent=1, ensure_ascii=False, default=str)
print(len(schema), len(syn), len(rec), len(master))

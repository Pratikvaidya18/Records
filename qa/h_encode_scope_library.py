# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
# Usage: python3 -I qa/h_encode_scope_library.py "<owner workbook.xlsx>" backend/platform/scope_library.v1.json
# Encodes the owner's obligation reference (REGISTER_MASTER, APPLICABILITY_MATRIX,
# STATE_ACT_COVERAGE, INPUT_SCHEMA) into backend/platform/scope_library.v1.json.
# Reads the workbook with openpyxl only (values, no formulas evaluated, nothing executed).
import sys, json, hashlib, openpyxl
src, out = sys.argv[1], sys.argv[2]
sha = hashlib.sha256(open(src, 'rb').read()).hexdigest()
wb = openpyxl.load_workbook(src, read_only=True, data_only=True)
def rows(name):
    it = wb[name].iter_rows(values_only=True)
    hdr = [str(h).strip() if h is not None else '' for h in next(it)]
    for r in it:
        if r and r[0] not in (None, ''):
            yield {h: ('' if v is None else (v if isinstance(v, (int, float)) else str(v).strip())) for h, v in zip(hdr, r)}
def s(v): return '' if v in (None, '-') else str(v)
regs = []
for i, d in enumerate(rows('REGISTER_MASTER'), start=2):
    hc = d['headcount_threshold']
    try: hc = int(hc)
    except: hc = 0
    sla = d['sla_days']
    try: sla = int(sla)
    except: sla = 0
    regs.append({'key': d['register_key'], 'row': i, 'state_scope': d['state_scope'], 'act': d['applicable_act'], 'state_rules': s(d['state_rules_reference']),
        'name': d['register_name'], 'form_id': s(d['form_id']), 'rule_ref': s(d['rule_reference']), 'gov': d['appropriate_government'],
        'est': d['establishment_type'], 'scenario': d['scenario_type'], 'industry': s(d['industry_applicability']), 'headcount': hc,
        'frequency': d['frequency'], 'format_type': d['format_type'], 'maintained_by': d['maintained_by'], 'retention': s(d['retention_period']),
        'sla_days': sla, 'penalty': s(d['penalty_for_non_maintenance']), 'lc_mapping': s(d['labour_code_mapping']), 'lc_ready': d['labour_code_ready'],
        'domains': [x.strip() for x in str(d['data_domains_required']).split(',') if x.strip()], 'template': d['template_status'],
        'auto_gen': d['auto_generation'], 'priority': d['priority_tier'], 'remarks': s(d['remarks'])})
matrix = [dict(d, row=i) for i, d in enumerate(rows('APPLICABILITY_MATRIX'), start=2)]
cov_rows = list(rows('STATE_ACT_COVERAGE'))
coverage = {}
for d in cov_rows:
    st = d['State/UT']
    coverage[st] = {k: v == '✓' for k, v in d.items() if k not in ('State/UT', 'Template Count', 'Coverage %')}
schema = []
for i, d in enumerate(rows('INPUT_SCHEMA'), start=2):
    schema.append({'domain': d['data_domain'], 'seq': d['field_seq'], 'field': d['canonical_field'], 'mandatory': d['is_mandatory'] == 'Y',
        'type': s(d['data_type']), 'description': s(d['description']), 'registers': s(d['used_in_registers']), 'returns': s(d['used_in_returns'])})
doc = {'version': 1, 'release': 'owner-rr-2026-10-19', 'source': {'file': 'Registers Returns Engine Complete Repository.xlsx', 'sha256': sha,
    'sheets': ['REGISTER_MASTER', 'APPLICABILITY_MATRIX', 'STATE_ACT_COVERAGE', 'INPUT_SCHEMA'], 'status': 'owner_supplied_unverified',
    'note': 'Derived reference table encoded by workstream H; the owner workbook itself is not committed.'},
    'registers': regs, 'matrix': matrix, 'coverage': coverage, 'input_schema': schema}
json.dump(doc, open(out, 'w', encoding='utf-8'), ensure_ascii=False, separators=(',', ':'))
print(len(regs), len(matrix), len(coverage), len(schema), sha)

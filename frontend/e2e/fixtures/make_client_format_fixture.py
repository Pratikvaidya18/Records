#!/usr/bin/env python3
# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Synthetic client-format payroll export for PR-15 (map your own file).
Headers deliberately differ from the Records input template. Invented people;
location name matches the synthetic demo company's Bengaluru HQ office."""
import openpyxl
wb = openpyxl.Workbook()
ws = wb.active
ws.title = 'Salary Sep-26'
ws.append(['Emp No', 'Employee Name', "Father's Name", 'Sex', 'Date of Birth', 'Date of Joining', 'Designation', 'Branch', 'Salary Month',
           'Basic Pay', 'HRA', 'Special Allowance', 'Paid Days', 'Gross Salary', 'PF Deduction', 'Prof Tax', 'Total Deductions', 'Net Pay', 'UAN No'])
rows = [
    ('CF201', 'Meera Iyer (synthetic)', 'Raman Iyer', 'F', '1991-03-14', '2022-06-01', 'Accounts executive', 18000, 7200, 2800),
    ('CF202', 'Arjun Rao (synthetic)', 'Venkat Rao', 'M', '1988-11-02', '2019-01-15', 'Store supervisor', 21000, 8400, 3600),
    ('CF203', 'Fatima Sheikh (synthetic)', 'Imran Sheikh', 'F', '1995-07-21', '2024-02-05', 'Sales associate', 15000, 6000, 1500),
]
for i, (code, name, father, sex, dob, doj, desig, basic, hra, spl) in enumerate(rows):
    gross = basic + hra + spl
    pf = round(basic * 0.12)
    pt = 200
    ws.append([code, name, father, sex, dob, doj, desig, 'Bengaluru HQ office', '2026-09', f'{basic:.2f}', f'{hra:.2f}', f'{spl:.2f}', '30',
               f'{gross:.2f}', f'{pf:.2f}', f'{pt:.2f}', f'{pf + pt:.2f}', f'{gross - pf - pt:.2f}', f'1000000002{i:02d}'])
wb.save('client-format-payroll-2026-09.xlsx')
print('ok')

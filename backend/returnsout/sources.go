package returnsout

import "interim-registers/workforce"

// Sources found by web search on 19 Oct 2026. epfindia.gov.in and esic.in
// could not be fetched from the build environment (proxy 403 / DNS), so
// official documents are known only from search-engine excerpts and are
// never marked official_verified.

const officialNotFetched = "Official document listed by search but not fetched (blocked from the build environment); content known from search excerpts."

var (
	provECRLayout = workforce.Provenance{
		Source: "EPFO 'Electronic Challan cum Return (ECR) file format (for employers)': plain text, one detailed line per member, fields separated by #~#, numeric fields as numbers only (no special characters, no decimals) — https://www.epfindia.gov.in/site_docs/PDFs/OnlineECR_PDFs/ECR_ForEmployers_FileStructure.pdf ; https://www.epfindia.gov.in/site_docs/PDFs/OnlineECR_PDFs/ECR_ForEmployers_FileStructure---2.pdf . Field order of ECR 2.0 (11 fields: UAN, member name, gross wages, EPF wages, EPS wages, EDLI wages, EPF contribution remitted, EPS contribution remitted, EPF-EPS difference remitted, NCP days, refund of advances) — https://www.scribd.com/document/411212314/Ecr-Help-File ; https://www.laabam.one/in/en/resources/compliance/india-payroll-compliance/epf-ecr-filing-guide ; https://www.peoplevio.in/blog/how-to-file-pf-ecr-online-in-2026-step-by-step ; EDLI wages added as the sixth field in ECR II: https://www.epfindia.gov.in/site_docs/PDFs/EPFOUnifiedPortal/Introduction_ECR2.0.pdf",
		Status: "corroborated_secondary",
		Note:   officialNotFetched + " The file has no header row (secondary). Line ending LF is an engineering default.",
	}
	provECREDLI = workforce.Provenance{
		Source: "EPFO ECR 2.0 FAQ: EDLI wages equal EPF wages but not more than the ceiling, and not less than EPF wages when those are below the ceiling — https://www.epfindia.gov.in/site_docs/PDFs/EPFOUnifiedPortal/FAQs_ECR2.0.pdf ; https://www.scribd.com/document/350295472/Introduction-ECR2-0",
		Status: "corroborated_secondary",
		Note:   officialNotFetched + " The FAQ names Rs 15,000; the ceiling in force for the wage month (epf.wage_ceiling) is applied instead. Wholly or partly EDLI-exempt establishments (EDLI wages 0) are not modelled.",
	}
	provECRNCP = workforce.Provenance{
		Source: "NCP days = days in the wage month for which wages are not due, including days before joining and after leaving, never more than the days in the month — https://www.laabam.one/in/en/resources/compliance/india-payroll-compliance/epf-ecr-filing-guide ; https://www.peoplevio.in/blog/how-to-file-pf-ecr-online-in-2026-step-by-step",
		Status: "corroborated_secondary",
		Note:   "Computed as calendar days in the month − days payable (the dataset's days payable excludes days outside employment).",
	}
	provECRSplit = workforce.Provenance{
		Source: "Employer share split: EPS 8.33% of EPS wages (capped at the ceiling); the employer's EPF share is the balance of 12%, i.e. EPF contribution (EE) − EPS contribution — https://www.wintwealth.com/blog/?p=8918 ; https://www.pensionbazaar.com/epf/employer-epf-contribution/ ; https://docs.frappe.io/hr/india-payroll/employee-provident-fund.md ; rates and nearest-rupee rounding: params epf.employer_rate / epf.eps_rate (EPF Scheme para 29(4))",
		Status: "corroborated_secondary",
		Note:   "Sources differ on whether the EPF balance is computed directly as 3.67% or as the residual after the rounded EPS amount; the residual is used so EE = EPS + difference on every line.",
	}
	provECRAge = workforce.Provenance{
		Source: "EPFO ECR file format: EPS wages are 0 for a member above 58 years even when there are PF wages — https://www.epfindia.gov.in/site_docs/PDFs/OnlineECR_PDFs/ECR_ForEmployers_FileStructure.pdf ; EPS 1995 para 3",
		Status: "corroborated_secondary",
		Note:   officialNotFetched + " A member who reaches 58 inside the wage month is withheld (the part-month EPS basis is not decided here).",
	}
	provECRStraddle = workforce.Provenance{
		Source: "Ceiling change 17 Sep 2026 (params epf.wage_ceiling). Reported EPFO FAQ for September 2026: one ECR, contributions for 1–16 Sep on Rs 15,000 and 17–30 Sep on Rs 25,000 apportioned 16/30 and 14/30 — https://kpmg.com/xx/en/our-insights/gms-flash-alert/2026/flash-alert-2026-253.html ; https://www.staffnews.in/2026/10/revision-of-epfo-statutory-wage-ceiling.html ; https://www.psuconnect.in/news/epfo-explains-september-2026-ecr-calculation-after-new-25-000-wage-ceiling",
		Status: "corroborated_secondary",
		Note:   "Worked examples in the secondary sources conflict, so the apportioned method is not implemented. As in the compliance validator (BASIC_PF_BASE), the straddle month is not decided silently: one file per ceiling basis is produced with a warning, or the caller chooses the basis with epf_ceiling.",
	}
	provECRWageRounding = workforce.Provenance{
		Source: "Wage fields are whole rupees (ECR numeric fields have no decimals: provECRLayout). Wages are rounded half-up to the rupee, then capped; contributions are computed on the rounded wage so each line is internally consistent.",
		Status: "engineering_default",
		Note:   "May differ by Re 1 from a payroll that computed PF on paise-exact wages; such differences are reported as warnings.",
	}
	provECRName = workforce.Provenance{
		Source: "Member name as in the UAN records; the ECR is a plain-text upload. Names outside A–Z, space and '.' are withheld rather than transliterated.",
		Status: "engineering_default",
	}
	provECRRefund = workforce.Provenance{
		Source: "Refund of advances = member's refund of an EPF advance in the month, read from deductions.pf_advance_refund. When no record of the wage month carries that key, the dataset is taken to have no refunds (0), as the validator does for DA.",
		Status: "engineering_default",
		Note:   "Enter any refund of EPF advance on the portal if it is not in the payroll data.",
	}

	provESICColumns = workforce.Provenance{
		Source: "ESIC monthly contribution upload: IP number (10 digits), IP name, number of days for which wages paid/payable, total monthly wages, reason code for zero working days, last working day — https://docs.pockethrms.com/report-generation/esi-return-file ; https://www.zoho.com/en-in/erp/help/analytic-reports/payroll-reports/statutory-reports/esic-return-report.html ; http://esic-employerportal.blogspot.com/2011/12/how-to-solve-contribution-of-employees.html ; ESIC 'Instructions & Reason Codes' MC template: http://www.esic.in/InsuranceGlobalWebV4/App_Themes/Help/MC_Template1.xls",
		Status: "corroborated_secondary",
		Note:   officialNotFetched + " Exact header wording follows the commonly distributed template and is an engineering default; compare with the portal's current sample template.",
	}
	provESICDays = workforce.Provenance{
		Source: "Days must be a whole number; fractions are rounded up to the next integer — https://docs.pockethrms.com/report-generation/esi-return-file",
		Status: "corroborated_secondary",
		Note:   "Single secondary source. Days = days payable from the dataset.",
	}
	provESICFile = workforce.Provenance{
		Source: "All columns as Text; the portal expects an Excel 97-2003 (.xls) workbook — https://docs.pockethrms.com/report-generation/esi-return-file",
		Status: "corroborated_secondary",
		Note:   "Records writes .xlsx with every cell as text; open it and save as Excel 97-2003 (.xls) before upload.",
	}
	provESICReason = workforce.Provenance{
		Source: "Reason code is numeric, 0 for all other cases; listed reasons: On Leave, Left Service, Retired, Out of Coverage, Expired, Non Implemented area, Compliance by Immediate Employer, Suspension of work, Strike/Lockout, Retrenchment, Without Reason, Doesn't Belong To This Employer — http://www.esic.in/InsuranceGlobalWebV4/App_Themes/Help/MC_Template1.xls ; http://esic-employerportal.blogspot.com/2011/12/how-to-solve-contribution-of-employees.html",
		Status: "corroborated_secondary",
		Note:   officialNotFetched,
	}
	provESICReasonNumbers = workforce.Provenance{
		Source: "Numeric mapping used: 0 = without reason / all other cases, 2 = left service (with last working day). The full numbering (1 on leave, 3 retired, 4 out of coverage, 5 expired, 6 non-implemented area, 10 retrenchment, …) is the commonly distributed template mapping; this research did not confirm it.",
		Status: "engineering_default",
		Note:   "A member with zero days and no date of leaving is withheld: the reason is not in the data.",
	}
	provESICLWD = workforce.Provenance{
		Source: "Last working day in DD/MM/YYYY or DD-MM-YYYY, given when the member left service — https://docs.pockethrms.com/report-generation/esi-return-file",
		Status: "corroborated_secondary",
		Note:   "Records writes DD/MM/YYYY from the employee's date of leaving when it falls in the wage month, with reason code 2 (engineering default also for members with days paid in the month of leaving).",
	}
	provESICWages = workforce.Provenance{
		Source: "Total monthly wages = gross wages for the month (ESI contributions are on total wages including overtime); eligibility compares gross less ot_wages, bonus, arrears and leave_encashment with the ESI wage ceiling, as the compliance validator does (params esi.wage_ceiling). Coverage continues to the end of the contribution period (Apr–Sep / Oct–Mar).",
		Status: "corroborated_secondary",
		Note:   "Written with two decimals as in the payroll (engineering default).",
	}

	provPTStatement = workforce.Provenance{
		Source: "Statement layout designed by Records (no prescribed form used); amounts from params pt.slabs for the state.",
		Status: "engineering_default",
		Note:   "A monthly working statement for the employer's PT payment and return; not the state's return form.",
	}
	provPTStateStatement = workforce.Provenance{
		Source: "Statement layout designed by Records (no prescribed form used); amounts are the PT deductions in the client's wage rows (deductions.pt) as supplied.",
		Status: "engineering_default",
		Note:   "A PT deduction statement prepared from client data for states without a researched PT rule; not a government form. Records holds no sourced slab for these states, so no amount is computed or checked.",
	}
)

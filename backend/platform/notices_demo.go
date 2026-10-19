package platform

import (
	"interim-registers/notices"
)

// demoNoticeData is SYNTHETIC notice data for the demo locations (names are
// the stable keys). Authorities, rates and members are invented and marked
// "(synthetic)"; rates are illustrative, not notified rates. The holiday list
// comes from the pack's 2026 calendar, labelled owner_supplied_unverified.
var demoNoticeData = map[string]notices.Data{
	"Bengaluru HQ office": {
		Fields: map[string]string{
			"sphere": "State", "district": "Bengaluru Urban", "lin": "SYN-LIN-KA-0001",
			"hours_of_work": "09:30 to 18:30", "rest_interval": "13:30 to 14:00", "weekly_holiday": "Sunday",
			"wage_period": "Monthly", "pay_day_date_time": "On or before the 7th of the following month, by 11:00",
			"place_of_disbursement": "Bank transfer to the employee's account", "unpaid_wages_payment_date": "Within 2 working days of separation",
			"inspector_cum_facilitator_name_address": "Inspector-cum-Facilitator (synthetic), Office of the Labour Officer, Demo Circle 3, Bengaluru 560001, phone 080-00000000",
			"officer_name":                           "Neha Rao (synthetic)", "officer_designation": "HR Manager", "officer_contact": "hr.blr@records.example",
			"accidents_last_5_years": "Nil", "holidays_source": notices.HolidaySourceCalendar,
			"date_first_displayed": "2026-10-19", "notice_date": "2026-10-19",
		},
		Lists: map[string][]map[string]string{
			"wage_rates": {
				{"category": "Unskilled (illustrative)", "basic": "16,400", "vda": "1,450", "total_day": "687", "total_month": "17,850"},
				{"category": "Semi-skilled (illustrative)", "basic": "17,300", "vda": "1,450", "total_day": "721", "total_month": "18,750"},
				{"category": "Skilled (illustrative)", "basic": "18,400", "vda": "1,450", "total_day": "763", "total_month": "19,850"},
				{"category": "Highly skilled (illustrative)", "basic": "19,700", "vda": "1,450", "total_day": "813", "total_month": "21,150"},
			},
			"shifts":    {{"shift": "General", "from": "09:30", "to": "18:30", "rest_interval": "13:30 to 14:00", "weekly_holiday": "Sunday"}},
			"rest_days": {{"employee_group": "All office staff", "rest_day": "Sunday", "effective_from": "2026-01-01"}},
		},
	},
	"Pune plant": {
		Fields: map[string]string{
			"sphere": "State", "district": "Pune", "shift_working": "Yes", "licence_limits": "Up to 50 workers; 40 HP (synthetic)",
			"hours_of_work": "08:00 to 16:30", "rest_interval": "12:00 to 12:30", "weekly_holiday": "Thursday",
			"period_from": "2026-10-01", "period_to": "2026-12-31",
			"wage_period": "Monthly", "pay_day_date_time": "On or before the 7th of the following month, by 12:00",
			"place_of_disbursement": "Bank transfer; plant office for advances", "unpaid_wages_payment_date": "Within 2 working days of separation",
			"inspector_cum_facilitator_name_address": "Inspector-cum-Facilitator (synthetic), Office of the Deputy Director, Industrial Safety and Health, Demo Road, Pune 411001",
			"officer_name":                           "Sachin Patil (synthetic)", "officer_designation": "Plant HR Officer", "officer_contact": "hr.pune@records.example",
			"accidents_last_5_years": "One minor injury (2026-08-12), first aid given; no dangerous occurrence (synthetic)",
			"holidays_source":        notices.HolidaySourceCalendar, "date_first_displayed": "2026-10-19", "notice_date": "2026-10-19",
		},
		Lists: map[string][]map[string]string{
			"wage_rates": {
				{"category": "Unskilled (illustrative)", "basic": "14,200", "vda": "4,134", "total_day": "705", "total_month": "18,334"},
				{"category": "Semi-skilled (illustrative)", "basic": "14,900", "vda": "4,134", "total_day": "732", "total_month": "19,034"},
				{"category": "Skilled (illustrative)", "basic": "15,800", "vda": "4,134", "total_day": "767", "total_month": "19,934"},
			},
			"shifts": {
				{"shift": "General", "from": "08:00", "to": "16:30", "rest_interval": "12:00 to 12:30", "weekly_holiday": "Thursday"},
				{"shift": "Second", "from": "16:30", "to": "01:00", "rest_interval": "20:30 to 21:00", "weekly_holiday": "Thursday"},
			},
			"rest_days": {{"employee_group": "Assembly line (relay A)", "rest_day": "Thursday", "effective_from": "2026-10-01"}},
		},
	},
}

// seedDemoNotices stores the synthetic notice data for the demo locations
// that have none yet. locIDs maps demo location name → id.
func (s *Server) seedDemoNotices(orgID string, locIDs map[string]string) error {
	st, e := s.noticeStore()
	if e != nil {
		return e
	}
	for name, d := range demoNoticeData {
		id, ok := locIDs[name]
		if !ok {
			continue
		}
		if _, exists := st.data(orgID, id); exists {
			continue
		}
		clean, errs := notices.Normalise(d)
		if len(errs) > 0 {
			return &apiError{Status: 500, Code: "internal", Msg: "demo notice data is invalid: " + errs[0]}
		}
		if err := st.putData(NoticeDataRecord{OrgID: orgID, LocationID: id, Data: clean, Origin: "demo_seed", UpdatedAt: s.now()}); err != nil {
			return err
		}
	}
	return nil
}

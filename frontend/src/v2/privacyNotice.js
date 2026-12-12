// Privacy notice shown on sign-up and on the dataset upload screen.
// NOTICE_VERSION must equal PrivacyNoticeVersion in
// backend/platform/privacy_notice.go; change both when the wording changes.
export const NOTICE_VERSION = 'records-privacy-notice-2026-12-v1';

// The appointed Grievance Officer (confirmed by the owner, 10 Dec 2026).
// No postal address, phone number or response time is stated: none has been supplied.
export const GRIEVANCE_OFFICER = {name: 'Mithun Dutta', email: 'mithun@karmamgmt.com'};
export const GRIEVANCE_CONTACT = `Grievance Officer: ${GRIEVANCE_OFFICER.name}, ${GRIEVANCE_OFFICER.email}`;

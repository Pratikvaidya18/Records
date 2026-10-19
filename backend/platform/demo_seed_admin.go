// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Administration personas (phase 2, workstream E; synthetic-only demo). They
// are members of the kind "platform" org "Records platform (synthetic)",
// which workstream D seeds (seed_platform.go: SeedPlatform creates the org
// and every PlatformPersonas account). Every persona uses the public demo
// password; never use these accounts for real data. Listed in
// docs/project/PRODUCT_WALKTHROUGH.md.

// AdminPersonas are the administration personas, one per role.
var AdminPersonas = []DemoPersona{
	{Email: "platform_admin.demo@records.example", Name: "Pallavi Platform Admin (synthetic)", Role: "platform_admin"},
	{Email: "cms_editor.demo@records.example", Name: "Chirag CMS Editor (synthetic)", Role: "cms_editor"},
	{Email: "pricing_editor.demo@records.example", Name: "Priti Pricing Editor (synthetic)", Role: "pricing_editor"},
	{Email: "billing_admin.demo@records.example", Name: "Bharat Billing Admin (synthetic)", Role: "billing_admin"},
	{Email: "privacy_admin.demo@records.example", Name: "Prakash Privacy Admin (synthetic)", Role: "privacy_admin"},
	{Email: "support_operator.demo@records.example", Name: "Sunil Support Operator (synthetic)", Role: "support_operator"},
}

func init() { PlatformPersonas = append(PlatformPersonas, AdminPersonas...) }

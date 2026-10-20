// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Connector settings in the settings registry (workstream K): the sister
// module and platform addresses are platform / environment settings (UAT
// may point at test modules), and "setting:<key>" secret references resolve
// through the registry. A secret is never a registry value: the setting must
// hold an env reference (env:RECORDS_CONN_<ORGTAG>_<NAME>) for the
// organisation, which is then read from the environment. Any other value
// resolves to nothing, so the connector reads "not configured".

import "strings"

var connSettingDefs = []settingDef{
	{Key: "integrations.module_platform_url", Area: "Integrations", Label: "ComplyMgmt.ai experience platform address",
		Description: "Inspections and licences open here (signed hand-off). Replaces RECORDS_MODULE_PLATFORM_URL; a published CMS block module.platform.url still wins.",
		Kind:        settingKindEditable, Class: "business", Type: "url", MaxLen: 200, Default: func() any { return "https://complymgmt.ai" },
		Cap: settingsEditCap, Scopes: settingsPlatformEnv, ReadBy: "platform/connectors_modules.go moduleURL"},
	{Key: "integrations.module_payroll_url", Area: "Integrations", Label: "Payroll Compliance module address",
		Description: "Challans and statutory payments open here. Replaces RECORDS_MODULE_PAYROLL_URL.",
		Kind:        settingKindEditable, Class: "business", Type: "url", MaxLen: 200, Default: func() any { return "" },
		Cap: settingsEditCap, Scopes: settingsPlatformEnv, ReadBy: "platform/connectors_modules.go moduleURL"},
	{Key: "integrations.platform_entitlements_url", Area: "Integrations", Label: "Platform entitlement API",
		Description: "When set, module subscriptions are read from the platform instead of local plan data. Replaces RECORDS_PLATFORM_ENTITLEMENTS_URL.",
		Kind:        settingKindEditable, Class: "business", Type: "url", MaxLen: 200, Default: func() any { return "" },
		Cap: settingsEditCap, Scopes: settingsPlatformEnv, Sensitive: true, ReadBy: "platform/connectors_modules.go entitlements"},
	{Key: "integrations.platform_pricing_url", Area: "Integrations", Label: "Platform pricing page",
		Description: "Linked from subscribe prompts when no module price is published. Replaces RECORDS_PLATFORM_PRICING_URL.",
		Kind:        settingKindEditable, Class: "business", Type: "url", MaxLen: 200, Default: func() any { return "" },
		Cap: settingsEditCap, Scopes: settingsPlatformEnv, ReadBy: "platform/connectors_modules.go pricingURL"},
	{Key: "integrations.platform_subscribe_url", Area: "Integrations", Label: "Platform subscribe page",
		Description: "The Subscribe button of module prompts. Replaces RECORDS_PLATFORM_SUBSCRIBE_URL.",
		Kind:        settingKindEditable, Class: "business", Type: "url", MaxLen: 200, Default: func() any { return "" },
		Cap: settingsEditCap, Scopes: settingsPlatformEnv, ReadBy: "platform/connectors_modules.go modulePrompt"},
	{Key: "integrations.hrms_secret_ref", Area: "Integrations", Label: "HRMS connector secret (reference)",
		Description: "A connector secret given as setting:integrations.hrms_secret_ref. The value is an env reference (env:RECORDS_CONN_<ORGTAG>_<NAME>), never the secret itself.",
		Kind:        settingKindEditable, Class: "org_preference", Type: "text", MaxLen: 120, Default: func() any { return "" },
		Cap: settingsEditCap, OrgCap: "connector.manage", Scopes: []string{settingScopeOrg}, ReadBy: "platform/connectors_settings.go connectorSettingLookup"},
}

func init() {
	n := len(settingDefs)
	settingDefs = append(settingDefs, connSettingDefs...)
	for i := n; i < len(settingDefs); i++ {
		settingByKey[settingDefs[i].Key] = &settingDefs[i]
	}
	connectorSettingLookup = func(s *Server, orgID, key string) (string, bool) {
		var ref string
		if !s.settingIfSet(orgID, key, &ref) {
			return "", false
		}
		ref = strings.TrimSpace(ref)
		if !connEnvRefRe.MatchString(ref) || connCheckRef(orgID, ref) != "" {
			return "", false // a plain value is never used as a secret
		}
		v := s.connResolveRef(orgID, ref)
		return v, v != ""
	}
}

// connSettingURL is a registry URL setting when one is stored ("" otherwise).
func (s *Server) connSettingURL(key string) string {
	var v string
	if s.settingIfSet("", key, &v) && cmsSafeLink(v) {
		return strings.TrimRight(v, "/")
	}
	return ""
}

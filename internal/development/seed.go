// Package development provides deterministic local development data.
package development

import "dappy/internal/management"

type ManagementSeed struct {
	Roots     []management.ManagedRoot
	Revisions []management.PolicyRevision
}

func NewManagementSeed(baseDN, primaryRootID string) ManagementSeed {
	primaryRoot := management.ManagedRoot{ID: primaryRootID, Name: "Primary directory root", BaseDN: baseDN}
	nordicRoot := management.ManagedRoot{ID: "development-nordic-devices", Name: "Nordic Devices", BaseDN: "ou=nordics,ou=computers," + baseDN}
	firstPersonDN := "uid=person0001,ou=crew,ou=day-shift,ou=red-team,ou=platform,ou=technology,ou=nordics,ou=people," + baseDN
	firstDeviceDN := "cn=hot-box-0001,ou=machines,ou=day-shift,ou=red-team,ou=platform,ou=technology,ou=nordics,ou=computers," + baseDN
	nordicAfterDarkDN := "ou=after-dark,ou=red-team,ou=platform,ou=technology,ou=nordics,ou=computers," + baseDN
	americasDN := "ou=americas,ou=computers," + baseDN

	return ManagementSeed{
		Roots: []management.ManagedRoot{primaryRoot, nordicRoot},
		Revisions: []management.PolicyRevision{
			policyRevision(primaryRoot, "directory-baseline", "Directory baseline", management.ScopeRoot, baseDN, true,
				shared(management.SettingPasscode, "required"),
				shared(management.SettingEncryption, "required"),
				platformValues(management.SettingMinimumOSVersion, map[management.Platform][]string{
					management.PlatformApple: {"17"}, management.PlatformAndroid: {"12"},
				}),
				variantValues(management.SettingRequiredApp, []management.SettingVariant{
					{Values: []string{"org.example.authenticator", "org.example.vpn"}},
					{Platform: management.PlatformApple, Values: []string{"com.example.authenticator", "com.example.vpn"}},
				}),
			),
			policyRevision(primaryRoot, "americas-device-controls", "Americas Device controls", management.ScopeContainer, americasDN, true,
				shared(management.SettingBlockScreenshots, "true"),
			),
			policyRevision(nordicRoot, "nordic-baseline", "Nordic baseline", management.ScopeRoot, nordicRoot.BaseDN, true,
				shared(management.SettingPasscode, "required"),
				shared(management.SettingEncryption, "required"),
				platformValues(management.SettingMinimumOSVersion, map[management.Platform][]string{
					management.PlatformApple: {"18"}, management.PlatformAndroid: {"14"},
				}),
			),
			policyRevision(nordicRoot, "nordic-after-dark", "Nordic after-dark controls", management.ScopeContainer, nordicAfterDarkDN, true,
				shared(management.SettingBlockScreenshots, "true"),
				variantValues(management.SettingRequiredApp, []management.SettingVariant{
					{Values: []string{"org.example.nightwatch"}},
					{Platform: management.PlatformAndroid, Values: []string{"org.example.android.nightwatch", "org.example.android.support"}},
				}),
			),
			policyRevision(nordicRoot, "first-device-policy", "First Device policy", management.ScopeDevice, firstDeviceDN, true,
				shared(management.SettingBlockScreenshots, "true"),
				variantValues(management.SettingRequiredApp, []management.SettingVariant{{Values: []string{"org.example.device-diagnostics"}}}),
			),
			policyRevision(nordicRoot, "first-person-policy", "First Person policy", management.ScopePerson, firstPersonDN, true,
				shared(management.SettingBlockScreenshots, "false"),
				platformValues(management.SettingMinimumOSVersion, map[management.Platform][]string{
					management.PlatformApple: {"18.4"}, management.PlatformAndroid: {"15"},
				}),
			),
			policyRevision(nordicRoot, "first-device-temporary-exception", "First Device temporary exception", management.ScopeException, firstDeviceDN, false,
				shared(management.SettingPasscode, "not-required"),
			),
		},
	}
}

func policyRevision(root management.ManagedRoot, id, name string, scope management.ScopeKind, scopeDN string, enabled bool, settings ...management.Setting) management.PolicyRevision {
	return management.PolicyRevision{
		Policy:   management.Policy{ID: id, Name: name, RootDN: root.BaseDN, Scope: scope, ScopeDN: scopeDN, Settings: settings},
		Revision: 1, RootID: root.ID, Enabled: enabled, CreatedBy: "development seed",
	}
}

func shared(key management.SettingKey, values ...string) management.Setting {
	return variantValues(key, []management.SettingVariant{{Values: values}})
}

func platformValues(key management.SettingKey, values map[management.Platform][]string) management.Setting {
	variants := make([]management.SettingVariant, 0, len(values))
	for _, platform := range []management.Platform{management.PlatformApple, management.PlatformAndroid, management.PlatformWindows, management.PlatformLinux} {
		if platformValues, exists := values[platform]; exists {
			variants = append(variants, management.SettingVariant{Platform: platform, Values: platformValues})
		}
	}
	return variantValues(key, variants)
}

func variantValues(key management.SettingKey, variants []management.SettingVariant) management.Setting {
	return management.Setting{Key: key, Variants: variants}
}

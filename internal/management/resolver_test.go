package management

import (
	"errors"
	"testing"
)

func TestResolveUsesTheMatchingRootAndPrecedence(t *testing.T) {
	device := Device{
		ID:      "device-1",
		DN:      "cn=device-1,ou=ManagedDevices,ou=Engineering,dc=example,dc=test",
		OwnerDN: "uid=alex,ou=People,dc=example,dc=test",
		Groups:  []string{"field-team"},
	}
	policies := []Policy{
		{ID: "other-root", Name: "Other root", RootDN: "dc=other,dc=test", Scope: ScopeRoot, ScopeDN: "dc=other,dc=test", Settings: []Setting{{Key: SettingPasscode, Value: "other"}}},
		{ID: "root", Name: "Directory baseline", RootDN: "dc=example,dc=test", Scope: ScopeRoot, ScopeDN: "dc=example,dc=test", Settings: []Setting{{Key: SettingPasscode, Value: "required"}, {Key: SettingEncryption, Value: "required"}}},
		{ID: "engineering", Name: "Engineering", RootDN: "dc=example,dc=test", Scope: ScopeContainer, ScopeDN: "ou=Engineering,dc=example,dc=test", Settings: []Setting{{Key: SettingMinimumOSVersion, Value: "17.0"}}},
		{ID: "managed-devices", Name: "Managed Devices", RootDN: "dc=example,dc=test", Scope: ScopeContainer, ScopeDN: "ou=ManagedDevices,ou=Engineering,dc=example,dc=test", Settings: []Setting{{Key: SettingPasscode, Value: "strong"}}},
		{ID: "group", Name: "Field team", RootDN: "dc=example,dc=test", Scope: ScopeGroup, ScopeID: "field-team", Settings: []Setting{{Key: SettingBlockScreenshots, Value: "true"}}},
		{ID: "person", Name: "Alex", RootDN: "dc=example,dc=test", Scope: ScopePerson, ScopeDN: device.OwnerDN, Settings: []Setting{{Key: SettingPasscode, Value: "owner strong"}, {Key: SettingRequiredApp, Value: "org.example.auth"}}},
		{ID: "device", Name: "Device exception", RootDN: "dc=example,dc=test", Scope: ScopeDevice, ScopeDN: device.DN, Settings: []Setting{{Key: SettingPasscode, Value: "very strong"}}},
	}

	effective, err := Resolve([]string{"dc=example,dc=test", "dc=other,dc=test"}, device, policies)
	if err != nil {
		t.Fatal(err)
	}
	if effective.RootDN != "dc=example,dc=test" || len(effective.Settings) != 5 {
		t.Fatalf("effective policy = %#v", effective)
	}
	for _, setting := range effective.Settings {
		if setting.Key == SettingPasscode && (setting.Value != "owner strong" || setting.Policy != "Alex") {
			t.Fatalf("passcode setting = %#v", setting)
		}
	}
}

func TestResolveUsesDevicePolicyWhenDeviceHasNoOwner(t *testing.T) {
	device := Device{ID: "device-1", DN: "cn=device-1,ou=Devices,dc=example,dc=test"}
	policies := []Policy{
		{ID: "root", Name: "Directory baseline", RootDN: "dc=example,dc=test", Scope: ScopeRoot, ScopeDN: "dc=example,dc=test", Settings: []Setting{{Key: SettingPasscode, Value: "required"}}},
		{ID: "person", Name: "Alex", RootDN: "dc=example,dc=test", Scope: ScopePerson, ScopeDN: "uid=alex,ou=People,dc=example,dc=test", Settings: []Setting{{Key: SettingPasscode, Value: "owner strong"}}},
		{ID: "device", Name: "Device policy", RootDN: "dc=example,dc=test", Scope: ScopeDevice, ScopeDN: device.DN, Settings: []Setting{{Key: SettingPasscode, Value: "device strong"}}},
	}

	effective, err := Resolve([]string{"dc=example,dc=test"}, device, policies)
	if err != nil {
		t.Fatal(err)
	}
	if len(effective.Settings) != 1 || effective.Settings[0].Value != "device strong" || effective.Settings[0].Policy != "Device policy" {
		t.Fatalf("effective policy = %#v", effective)
	}
}

func TestResolvePreservesLowerValuesForOtherPlatforms(t *testing.T) {
	device := Device{ID: "device-1", DN: "cn=device-1,ou=Devices,dc=example,dc=test", OwnerDN: "uid=alex,ou=People,dc=example,dc=test"}
	policies := []Policy{
		{ID: "root", Name: "Root", RootDN: "dc=example,dc=test", Scope: ScopeRoot, ScopeDN: "dc=example,dc=test", Settings: []Setting{{Key: SettingMinimumOSVersion, Variants: []SettingVariant{{Platform: PlatformApple, Values: []string{"16"}}, {Platform: PlatformAndroid, Values: []string{"12"}}}}}},
		{ID: "person", Name: "Alex", RootDN: "dc=example,dc=test", Scope: ScopePerson, ScopeDN: device.OwnerDN, Settings: []Setting{{Key: SettingMinimumOSVersion, Variants: []SettingVariant{{Platform: PlatformApple, Values: []string{"17"}}}}}},
	}
	effective, err := Resolve([]string{"dc=example,dc=test"}, device, policies)
	if err != nil {
		t.Fatal(err)
	}
	setting := effective.Settings[0]
	if got := setting.ValuesFor(PlatformApple); len(got) != 1 || got[0] != "17" {
		t.Fatalf("Apple values = %q, want 17", got)
	}
	if got := setting.ValuesFor(PlatformAndroid); len(got) != 1 || got[0] != "12" {
		t.Fatalf("Android values = %q, want 12", got)
	}
}

func TestResolveSelectsTheMostSpecificManagedRoot(t *testing.T) {
	device := Device{ID: "device-1", DN: "cn=device-1,ou=Sweden,dc=example,dc=test"}
	policies := []Policy{
		{ID: "global", Name: "Global", RootDN: "dc=example,dc=test", Scope: ScopeRoot, ScopeDN: "dc=example,dc=test", Settings: []Setting{{Key: SettingPasscode, Value: "global"}}},
		{ID: "sweden", Name: "Sweden", RootDN: "ou=Sweden,dc=example,dc=test", Scope: ScopeRoot, ScopeDN: "ou=Sweden,dc=example,dc=test", Settings: []Setting{{Key: SettingPasscode, Value: "sweden"}}},
	}

	effective, err := Resolve([]string{"dc=example,dc=test", "ou=Sweden,dc=example,dc=test"}, device, policies)
	if err != nil {
		t.Fatal(err)
	}
	if effective.RootDN != "ou=Sweden,dc=example,dc=test" || effective.Settings[0].Value != "sweden" {
		t.Fatalf("effective policy = %#v", effective)
	}
}

func TestResolveRejectsADeviceOutsideManagedRoots(t *testing.T) {
	_, err := Resolve([]string{"dc=example,dc=test"}, Device{DN: "cn=device,dc=other,dc=test"}, nil)
	if !errors.Is(err, ErrOutsideManagedRoots) {
		t.Fatalf("error = %v, want ErrOutsideManagedRoots", err)
	}
}

package development

import (
	"testing"

	"dappy/internal/management"
)

func TestNewManagementSeedProvidesRepresentativePolicies(t *testing.T) {
	seed := NewManagementSeed("dc=example,dc=test", "primary")
	if len(seed.Roots) != 2 || len(seed.Revisions) != 7 {
		t.Fatalf("seed has %d roots and %d revisions", len(seed.Roots), len(seed.Revisions))
	}
	var person, device management.PolicyRevision
	for _, revision := range seed.Revisions {
		switch revision.Policy.Scope {
		case management.ScopePerson:
			person = revision
		case management.ScopeDevice:
			device = revision
		}
	}
	if person.Policy.ID == "" || device.Policy.ID == "" {
		t.Fatalf("seed does not contain Person and Device policies: %#v", seed.Revisions)
	}
	if person.Policy.Settings[0].ValuesFor(management.PlatformApple)[0] != "false" || device.Policy.Settings[0].ValuesFor(management.PlatformApple)[0] != "true" {
		t.Fatalf("Person and Device overrides are not distinct: Person %#v; Device %#v", person, device)
	}
	baseline := seed.Revisions[0]
	if got := baseline.Policy.Settings[2].ValuesFor(management.PlatformAndroid); len(got) != 1 || got[0] != "12" {
		t.Fatalf("Android baseline value = %q", got)
	}
	if got := baseline.Policy.Settings[3].ValuesFor(management.PlatformApple); len(got) != 2 {
		t.Fatalf("Apple application values = %q", got)
	}
}

func TestNewManagementSeedResolvesPersonOverDevice(t *testing.T) {
	seed := NewManagementSeed("dc=example,dc=test", "primary")
	device := management.Device{
		ID:      "hot-box-0001",
		DN:      "cn=hot-box-0001,ou=machines,ou=day-shift,ou=red-team,ou=platform,ou=technology,ou=nordics,ou=computers,dc=example,dc=test",
		OwnerDN: "uid=person0001,ou=crew,ou=day-shift,ou=red-team,ou=platform,ou=technology,ou=nordics,ou=people,dc=example,dc=test",
	}
	rootDNs := make([]string, 0, len(seed.Roots))
	for _, root := range seed.Roots {
		rootDNs = append(rootDNs, root.BaseDN)
	}
	policies := []management.Policy{}
	for _, revision := range seed.Revisions {
		if revision.Enabled {
			policies = append(policies, revision.Policy)
		}
	}
	effective, err := management.Resolve(rootDNs, device, policies)
	if err != nil {
		t.Fatal(err)
	}
	if effective.RootDN != seed.Roots[1].BaseDN {
		t.Fatalf("effective root = %q", effective.RootDN)
	}
	for _, setting := range effective.Settings {
		if setting.Key == management.SettingBlockScreenshots {
			if setting.ValuesFor(management.PlatformApple)[0] != "false" || setting.Policy != "First Person policy" {
				t.Fatalf("screenshot setting = %#v", setting)
			}
			return
		}
	}
	t.Fatal("effective policy does not contain the screenshot setting")
}

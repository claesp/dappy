package management

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestCatalogRoundTripAndDynamicTranslation(t *testing.T) {
	catalog := BuiltInCatalog()
	document, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseCatalog(document)
	if err != nil {
		t.Fatal(err)
	}
	translation := parsed.Translate(EffectivePolicy{Settings: []ResolvedSetting{{Key: SettingBlockScreenshots, Value: "true"}}}, PlatformApple)
	if len(translation.Items) != 1 || translation.Items[0].Value != "false" || !strings.Contains(translation.Items[0].Name, "restrictions") {
		t.Fatalf("Translate() = %#v", translation)
	}
}

func TestCatalogTranslatesEachValueInAList(t *testing.T) {
	catalog := BuiltInCatalog()
	translation := catalog.Translate(EffectivePolicy{Settings: []ResolvedSetting{{
		Key: SettingRequiredApp, Values: []string{"org.example.auth", "org.example.vpn"},
	}}}, PlatformAndroid)
	if len(translation.Items) != 2 || translation.Items[0].Value != "org.example.auth" || translation.Items[1].Value != "org.example.vpn" {
		t.Fatalf("Translate() = %#v", translation)
	}
}

func TestCatalogTranslatesTheSelectedPlatformValue(t *testing.T) {
	catalog := BuiltInCatalog()
	effective := EffectivePolicy{Settings: []ResolvedSetting{{
		Key: SettingMinimumOSVersion,
		Variants: []SettingVariant{
			{Platform: PlatformApple, Values: []string{"17"}},
			{Platform: PlatformAndroid, Values: []string{"12"}},
		},
	}}}
	apple := catalog.Translate(effective, PlatformApple)
	android := catalog.Translate(effective, PlatformAndroid)
	if len(apple.Items) != 1 || apple.Items[0].Value != "17" || len(android.Items) != 1 || android.Items[0].Value != "12" {
		t.Fatalf("Apple = %#v; Android = %#v", apple, android)
	}
}

func TestCatalogRequiresMappingForPlatformRequiredSetting(t *testing.T) {
	catalog := BuiltInCatalog()
	catalog.Settings = append(catalog.Settings, SettingDefinition{
		Key: "minimum_example_version", Label: "Minimum example version", ValueType: ValueVersion, ValueMode: ValuePlatformRequired,
	})
	if err := catalog.Validate(); err == nil {
		t.Fatal("Validate() accepted a platform-required setting without a mapping")
	}
}

func TestCatalogRejectsMappingForUndefinedPlatform(t *testing.T) {
	catalog := BuiltInCatalog()
	catalog.Settings = append(catalog.Settings, SettingDefinition{
		Key: "require_example", Label: "Require example", ValueType: ValueString,
		Mappings: []PlatformMapping{{Platform: "undefined", Target: "example.target"}},
	})
	if err := catalog.Validate(); err == nil {
		t.Fatal("Validate() accepted a mapping for an undefined platform")
	}
}

func TestParseCatalogDerivesPlatformsFromAnOlderDocument(t *testing.T) {
	catalog := BuiltInCatalog()
	catalog.Platforms = nil
	document, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseCatalog(document)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := parsed.Platform(PlatformApple); !exists {
		t.Fatalf("derived platforms = %#v", parsed.Platforms)
	}
}

func TestPolicyBundleIsPortableJSON(t *testing.T) {
	bundle := PolicyBundle{FormatVersion: ExchangeFormatVersion, CatalogID: "dappy-core", ExportedAt: time.Now(), Policy: PolicyRevision{Policy: Policy{ID: "test", Name: "Test"}, Revision: 1, RootID: "root", Enabled: true}}
	document, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	var decoded PolicyBundle
	if err := json.Unmarshal(document, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Policy.Policy.Name != bundle.Policy.Policy.Name {
		t.Fatalf("decoded bundle = %#v", decoded)
	}
}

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

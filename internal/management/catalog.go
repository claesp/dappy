package management

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const ExchangeFormatVersion = 1

type ValueType string

const (
	ValueBoolean ValueType = "boolean"
	ValueString  ValueType = "string"
	ValueVersion ValueType = "version"
	ValueAppID   ValueType = "application-id"
)

type CatalogSource struct {
	Name, URL, Version string
}

type PlatformMapping struct {
	Platform  Platform          `json:"platform"`
	Target    string            `json:"target"`
	ValueMap  map[string]string `json:"value_map,omitempty"`
	MinimumOS string            `json:"minimum_os,omitempty"`
}

type SettingDefinition struct {
	Key           SettingKey        `json:"key"`
	Label         string            `json:"label"`
	Description   string            `json:"description,omitempty"`
	ValueType     ValueType         `json:"value_type"`
	AllowedValues []string          `json:"allowed_values,omitempty"`
	Mappings      []PlatformMapping `json:"mappings"`
}

type Catalog struct {
	FormatVersion int                 `json:"format_version"`
	ID            string              `json:"id"`
	Revision      string              `json:"revision"`
	GeneratedAt   time.Time           `json:"generated_at"`
	Source        CatalogSource       `json:"source"`
	Settings      []SettingDefinition `json:"settings"`
}

type PolicyBundle struct {
	FormatVersion int            `json:"format_version"`
	CatalogID     string         `json:"catalog_id"`
	ExportedAt    time.Time      `json:"exported_at"`
	Policy        PolicyRevision `json:"policy"`
}

type TranslationItem struct {
	Name, Value string
}

type Translation struct {
	Platform Platform
	Status   string
	Items    []TranslationItem
	Warnings []string
}

func BuiltInCatalog() Catalog {
	return Catalog{
		FormatVersion: ExchangeFormatVersion, ID: "dappy-core", Revision: "2026-08-09",
		GeneratedAt: time.Date(2026, 8, 9, 0, 0, 0, 0, time.UTC),
		Source:      CatalogSource{Name: "Dappy maintained mappings", Version: "2026-08-09"},
		Settings: []SettingDefinition{
			{Key: SettingPasscode, Label: "Require a device passcode", ValueType: ValueBoolean, AllowedValues: []string{"required", "not-required"}, Mappings: []PlatformMapping{{Platform: PlatformApple, Target: "com.apple.configuration.passcode.required", ValueMap: map[string]string{"required": "true", "not-required": "false"}}, {Platform: PlatformAndroid, Target: "passwordPolicies.requirePassword", ValueMap: map[string]string{"required": "true", "not-required": "false"}}}},
			{Key: SettingEncryption, Label: "Require storage encryption", ValueType: ValueBoolean, AllowedValues: []string{"required", "not-required"}, Mappings: []PlatformMapping{{Platform: PlatformApple, Target: "com.apple.configuration.security.fileVault", ValueMap: map[string]string{"required": "enabled", "not-required": "disabled"}}, {Platform: PlatformAndroid, Target: "encryptionPolicy", ValueMap: map[string]string{"required": "ENABLED_WITH_PASSWORD", "not-required": "ENCRYPTION_POLICY_UNSPECIFIED"}}}},
			{Key: SettingMinimumOSVersion, Label: "Minimum operating system version", ValueType: ValueVersion, Mappings: []PlatformMapping{{Platform: PlatformApple, Target: "com.apple.configuration.softwareupdate.enforcement.specific.version"}, {Platform: PlatformAndroid, Target: "minimumVersionCode"}}},
			{Key: SettingBlockScreenshots, Label: "Block screenshots", ValueType: ValueBoolean, AllowedValues: []string{"true", "false"}, Mappings: []PlatformMapping{{Platform: PlatformApple, Target: "com.apple.configuration.restrictions.allowScreenShot", ValueMap: map[string]string{"true": "false", "false": "true"}}, {Platform: PlatformAndroid, Target: "screenCaptureDisabled"}}},
			{Key: SettingRequiredApp, Label: "Required application", ValueType: ValueAppID, Mappings: []PlatformMapping{{Platform: PlatformApple, Target: "com.apple.configuration.app.managed"}, {Platform: PlatformAndroid, Target: "applications[].packageName"}}},
		},
	}
}

func ParseCatalog(data []byte) (Catalog, error) {
	var catalog Catalog
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&catalog); err != nil {
		return Catalog{}, fmt.Errorf("decode policy catalog: %w", err)
	}
	if err := catalog.Validate(); err != nil {
		return Catalog{}, err
	}
	return catalog, nil
}

func (c Catalog) Validate() error {
	if c.FormatVersion != ExchangeFormatVersion || c.ID == "" || c.Revision == "" || len(c.Settings) == 0 {
		return errors.New("policy catalog header is not valid")
	}
	seen := map[SettingKey]bool{}
	for _, setting := range c.Settings {
		if setting.Key == "" || setting.Label == "" || seen[setting.Key] {
			return errors.New("policy catalog contains an invalid or duplicate setting")
		}
		seen[setting.Key] = true
		if setting.ValueType != ValueBoolean && setting.ValueType != ValueString && setting.ValueType != ValueVersion && setting.ValueType != ValueAppID {
			return fmt.Errorf("policy setting %s has an unsupported value type", setting.Key)
		}
		for _, mapping := range setting.Mappings {
			if strings.TrimSpace(string(mapping.Platform)) == "" || mapping.Target == "" {
				return fmt.Errorf("policy setting %s has an invalid platform mapping", setting.Key)
			}
		}
	}
	return nil
}

func (c Catalog) Definition(key SettingKey) (SettingDefinition, bool) {
	for _, definition := range c.Settings {
		if definition.Key == key {
			return definition, true
		}
	}
	return SettingDefinition{}, false
}

func (c Catalog) Translate(policy EffectivePolicy, platform Platform) Translation {
	translation := Translation{Platform: platform, Status: "Preview only", Items: []TranslationItem{}, Warnings: []string{}}
	for _, setting := range policy.Settings {
		definition, ok := c.Definition(setting.Key)
		if !ok {
			translation.Warnings = append(translation.Warnings, string(setting.Key)+" is not present in the policy catalog.")
			continue
		}
		mappingIndex := slices.IndexFunc(definition.Mappings, func(mapping PlatformMapping) bool { return mapping.Platform == platform })
		if mappingIndex < 0 {
			translation.Warnings = append(translation.Warnings, definition.Label+" is not available for this platform.")
			continue
		}
		mapping := definition.Mappings[mappingIndex]
		value := setting.Value
		if mapped, ok := mapping.ValueMap[value]; ok {
			value = mapped
		}
		translation.Items = append(translation.Items, TranslationItem{Name: mapping.Target, Value: value})
	}
	slices.SortFunc(translation.Items, func(a, b TranslationItem) int { return strings.Compare(a.Name, b.Name) })
	return translation
}

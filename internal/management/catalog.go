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
	ValueBoolean  ValueType = "boolean"
	ValueString   ValueType = "string"
	ValueInteger  ValueType = "integer"
	ValueDecimal  ValueType = "decimal"
	ValueVersion  ValueType = "version"
	ValueAppID    ValueType = "application-id"
	ValueURL      ValueType = "url"
	ValueDate     ValueType = "date"
	ValueDateTime ValueType = "date-time"
	ValueDuration ValueType = "duration"
)

func ValueTypes() []ValueType {
	return []ValueType{ValueBoolean, ValueString, ValueInteger, ValueDecimal, ValueVersion, ValueAppID, ValueURL, ValueDate, ValueDateTime, ValueDuration}
}

func (v ValueType) Label() string {
	switch v {
	case ValueBoolean:
		return "True or false"
	case ValueString:
		return "Text"
	case ValueInteger:
		return "Whole number"
	case ValueDecimal:
		return "Decimal number"
	case ValueVersion:
		return "Version"
	case ValueAppID:
		return "Application identifier"
	case ValueURL:
		return "Web address"
	case ValueDate:
		return "Date"
	case ValueDateTime:
		return "Date and time"
	case ValueDuration:
		return "Duration"
	default:
		return string(v)
	}
}

type ValueMode string

const (
	ValueShared              ValueMode = "shared"
	ValuePlatformOverridable ValueMode = "platform-overridable"
	ValuePlatformRequired    ValueMode = "platform-required"
)

func ValueModes() []ValueMode {
	return []ValueMode{ValueShared, ValuePlatformOverridable, ValuePlatformRequired}
}

func (v ValueMode) Label() string {
	switch v {
	case ValueShared, "":
		return "Shared value"
	case ValuePlatformOverridable:
		return "Shared value with platform overrides"
	case ValuePlatformRequired:
		return "Value required for each platform"
	default:
		return string(v)
	}
}

type CatalogSource struct {
	Name    string `json:"name"`
	URL     string `json:"url,omitempty"`
	Version string `json:"version,omitempty"`
}

type PlatformDefinition struct {
	Key         Platform `json:"key"`
	DisplayName string   `json:"display_name"`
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
	ValueMode     ValueMode         `json:"value_mode,omitempty"`
	Multiple      bool              `json:"multiple,omitempty"`
	AllowedValues []string          `json:"allowed_values,omitempty"`
	Mappings      []PlatformMapping `json:"mappings"`
}

type Catalog struct {
	FormatVersion int                  `json:"format_version"`
	ID            string               `json:"id"`
	Revision      string               `json:"revision"`
	GeneratedAt   time.Time            `json:"generated_at"`
	Source        CatalogSource        `json:"source"`
	Platforms     []PlatformDefinition `json:"platforms"`
	Settings      []SettingDefinition  `json:"settings"`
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
		Platforms: []PlatformDefinition{
			{Key: PlatformApple, DisplayName: "Apple"},
			{Key: PlatformAndroid, DisplayName: "Android"},
			{Key: PlatformWindows, DisplayName: "Microsoft"},
			{Key: PlatformLinux, DisplayName: "Linux"},
		},
		Settings: []SettingDefinition{
			{Key: SettingPasscode, Label: "Require a device passcode", ValueType: ValueBoolean, ValueMode: ValueShared, AllowedValues: []string{"required", "not-required"}, Mappings: []PlatformMapping{{Platform: PlatformApple, Target: "com.apple.configuration.passcode.required", ValueMap: map[string]string{"required": "true", "not-required": "false"}}, {Platform: PlatformAndroid, Target: "passwordPolicies.requirePassword", ValueMap: map[string]string{"required": "true", "not-required": "false"}}}},
			{Key: SettingEncryption, Label: "Require storage encryption", ValueType: ValueBoolean, ValueMode: ValueShared, AllowedValues: []string{"required", "not-required"}, Mappings: []PlatformMapping{{Platform: PlatformApple, Target: "com.apple.configuration.security.fileVault", ValueMap: map[string]string{"required": "enabled", "not-required": "disabled"}}, {Platform: PlatformAndroid, Target: "encryptionPolicy", ValueMap: map[string]string{"required": "ENABLED_WITH_PASSWORD", "not-required": "ENCRYPTION_POLICY_UNSPECIFIED"}}}},
			{Key: SettingMinimumOSVersion, Label: "Minimum operating system version", ValueType: ValueVersion, ValueMode: ValuePlatformRequired, Mappings: []PlatformMapping{{Platform: PlatformApple, Target: "com.apple.configuration.softwareupdate.enforcement.specific.version"}, {Platform: PlatformAndroid, Target: "minimumVersionCode"}}},
			{Key: SettingBlockScreenshots, Label: "Block screenshots", ValueType: ValueBoolean, ValueMode: ValueShared, AllowedValues: []string{"true", "false"}, Mappings: []PlatformMapping{{Platform: PlatformApple, Target: "com.apple.configuration.restrictions.allowScreenShot", ValueMap: map[string]string{"true": "false", "false": "true"}}, {Platform: PlatformAndroid, Target: "screenCaptureDisabled"}}},
			{Key: SettingRequiredApp, Label: "Required applications", ValueType: ValueAppID, ValueMode: ValuePlatformOverridable, Multiple: true, Mappings: []PlatformMapping{{Platform: PlatformApple, Target: "com.apple.configuration.app.managed"}, {Platform: PlatformAndroid, Target: "applications[].packageName"}}},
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
	if len(catalog.Platforms) == 0 {
		catalog.Platforms = platformsFromMappings(catalog.Settings)
	}
	for index := range catalog.Settings {
		if catalog.Settings[index].ValueMode == "" {
			catalog.Settings[index].ValueMode = ValueShared
		}
	}
	if err := catalog.Validate(); err != nil {
		return Catalog{}, err
	}
	return catalog, nil
}

func (c Catalog) Validate() error {
	if c.FormatVersion != ExchangeFormatVersion || c.ID == "" || c.Revision == "" {
		return errors.New("policy catalog header is not valid")
	}
	platforms := map[Platform]bool{}
	for _, platform := range c.Platforms {
		if !validKey(string(platform.Key), 64) || strings.TrimSpace(platform.DisplayName) == "" || platforms[platform.Key] {
			return errors.New("policy catalog contains an invalid or duplicate platform")
		}
		platforms[platform.Key] = true
	}
	seen := map[SettingKey]bool{}
	for _, setting := range c.Settings {
		if !validKey(string(setting.Key), 100) || setting.Label == "" || seen[setting.Key] {
			return errors.New("policy catalog contains an invalid or duplicate setting")
		}
		seen[setting.Key] = true
		if !slices.Contains(ValueTypes(), setting.ValueType) {
			return fmt.Errorf("policy setting %s has an unsupported value type", setting.Key)
		}
		valueMode := setting.ValueMode
		if valueMode == "" {
			valueMode = ValueShared
		}
		if !slices.Contains(ValueModes(), valueMode) {
			return fmt.Errorf("policy setting %s has an unsupported value mode", setting.Key)
		}
		allowedValues := map[string]bool{}
		for _, value := range setting.AllowedValues {
			if strings.TrimSpace(value) == "" || allowedValues[value] {
				return fmt.Errorf("policy setting %s has an invalid or duplicate allowed value", setting.Key)
			}
			allowedValues[value] = true
		}
		mappedPlatforms := map[Platform]bool{}
		for _, mapping := range setting.Mappings {
			if strings.TrimSpace(string(mapping.Platform)) == "" || mapping.Target == "" || !platforms[mapping.Platform] {
				return fmt.Errorf("policy setting %s has an invalid platform mapping", setting.Key)
			}
			if mappedPlatforms[mapping.Platform] {
				return fmt.Errorf("policy setting %s has a duplicate platform mapping", setting.Key)
			}
			mappedPlatforms[mapping.Platform] = true
			for source, target := range mapping.ValueMap {
				if strings.TrimSpace(source) == "" || strings.TrimSpace(target) == "" {
					return fmt.Errorf("policy setting %s has an invalid value mapping", setting.Key)
				}
			}
		}
		if valueMode == ValuePlatformRequired && len(mappedPlatforms) == 0 {
			return fmt.Errorf("policy setting %s requires at least one platform mapping", setting.Key)
		}
	}
	return nil
}

func validKey(value string, maximum int) bool {
	if len(value) < 1 || len(value) > maximum {
		return false
	}
	for _, character := range value {
		if (character >= 'a' && character <= 'z') || (character >= '0' && character <= '9') || character == '.' || character == '-' || character == '_' {
			continue
		}
		return false
	}
	return true
}

func (c Catalog) Platform(key Platform) (PlatformDefinition, bool) {
	for _, platform := range c.Platforms {
		if platform.Key == key {
			return platform, true
		}
	}
	return PlatformDefinition{}, false
}

func platformsFromMappings(settings []SettingDefinition) []PlatformDefinition {
	platforms := []PlatformDefinition{}
	seen := map[Platform]bool{}
	for _, setting := range settings {
		for _, mapping := range setting.Mappings {
			if mapping.Platform == "" || seen[mapping.Platform] {
				continue
			}
			seen[mapping.Platform] = true
			platforms = append(platforms, PlatformDefinition{Key: mapping.Platform, DisplayName: strings.ToUpper(string(mapping.Platform[:1])) + string(mapping.Platform[1:])})
		}
	}
	return platforms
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
		values := setting.ValuesFor(platform)
		for _, value := range values {
			if mapped, ok := mapping.ValueMap[value]; ok {
				value = mapped
			}
			translation.Items = append(translation.Items, TranslationItem{Name: mapping.Target, Value: value})
		}
	}
	slices.SortFunc(translation.Items, func(a, b TranslationItem) int { return strings.Compare(a.Name, b.Name) })
	return translation
}

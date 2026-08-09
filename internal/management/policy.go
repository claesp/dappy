package management

import (
	"fmt"
	"strings"
)

type Platform string

const (
	PlatformApple   Platform = "apple"
	PlatformAndroid Platform = "android"
	PlatformWindows Platform = "windows"
	PlatformLinux   Platform = "linux"
)

type ScopeKind string

const (
	ScopeRoot      ScopeKind = "root"
	ScopeContainer ScopeKind = "container"
	ScopeGroup     ScopeKind = "group"
	ScopePerson    ScopeKind = "person"
	ScopeDevice    ScopeKind = "device"
	ScopeException ScopeKind = "exception"
)

func (s ScopeKind) Label() string {
	switch s {
	case ScopeRoot:
		return "Managed root"
	case ScopeContainer:
		return "Directory container"
	case ScopeGroup:
		return "Group"
	case ScopePerson:
		return "Person"
	case ScopeDevice:
		return "Device"
	case ScopeException:
		return "Temporary exception"
	default:
		return string(s)
	}
}

type SettingKey string

const (
	SettingPasscode         SettingKey = "require_passcode"
	SettingEncryption       SettingKey = "require_encryption"
	SettingMinimumOSVersion SettingKey = "minimum_os_version"
	SettingBlockScreenshots SettingKey = "block_screenshots"
	SettingRequiredApp      SettingKey = "required_app"
)

type Setting struct {
	Key      SettingKey       `json:"key"`
	Value    string           `json:"value,omitempty"`
	Values   []string         `json:"values,omitempty"`
	Variants []SettingVariant `json:"variants,omitempty"`
}

type SettingVariant struct {
	Platform Platform `json:"platform,omitempty"`
	Values   []string `json:"values"`
}

func NewSetting(key SettingKey, values []string, multiple bool) Setting {
	if !multiple && len(values) > 0 {
		return Setting{Key: key, Value: values[0]}
	}
	return Setting{Key: key, Values: append([]string(nil), values...)}
}

func (s Setting) ValuesList() []string {
	if len(s.Variants) > 0 {
		for _, variant := range s.Variants {
			if variant.Platform == "" {
				return append([]string(nil), variant.Values...)
			}
		}
		return nil
	}
	if s.Values != nil {
		return append([]string(nil), s.Values...)
	}
	if s.Value == "" {
		return nil
	}
	return []string{s.Value}
}

func (s Setting) ValuesFor(platform Platform) []string {
	for _, variant := range s.Variants {
		if variant.Platform == platform {
			return append([]string(nil), variant.Values...)
		}
	}
	return s.ValuesList()
}

func (s Setting) VariantValues(platform Platform) []string {
	for _, variant := range s.Variants {
		if variant.Platform == platform {
			return append([]string(nil), variant.Values...)
		}
	}
	if platform == "" && len(s.Variants) == 0 {
		return s.ValuesList()
	}
	return nil
}

func (s Setting) DisplayValue() string {
	if len(s.Variants) == 0 {
		return strings.Join(s.ValuesList(), ", ")
	}
	parts := make([]string, 0, len(s.Variants))
	for _, variant := range s.Variants {
		label := "Shared"
		if variant.Platform != "" {
			label = string(variant.Platform)
		}
		parts = append(parts, label+": "+strings.Join(variant.Values, ", "))
	}
	return strings.Join(parts, "; ")
}

type Policy struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	RootDN   string    `json:"root_dn"`
	ScopeID  string    `json:"scope_id,omitempty"`
	ScopeDN  string    `json:"scope_dn,omitempty"`
	Scope    ScopeKind `json:"scope"`
	Settings []Setting `json:"settings"`
}

type Device struct {
	ID, DN, OwnerDN string
	Groups          []string
	Type            DeviceType
	Platform        Platform
}

type DeviceType string

const (
	DeviceTypeUnknown DeviceType = "unknown"
	DeviceTypeTablet  DeviceType = "tablet"
	DeviceTypeLaptop  DeviceType = "laptop"
	DeviceTypeDesktop DeviceType = "desktop"
	DeviceTypeServer  DeviceType = "server"
	DeviceTypeOther   DeviceType = "other"
)

type ResolvedSetting struct {
	Key                     SettingKey
	Value, PolicyID, Policy string
	Values                  []string
	Variants                []SettingVariant
	Scope                   ScopeKind
	ScopeDN                 string
}

func (s ResolvedSetting) ValuesList() []string {
	if len(s.Variants) > 0 {
		for _, variant := range s.Variants {
			if variant.Platform == "" {
				return append([]string(nil), variant.Values...)
			}
		}
		return nil
	}
	if s.Values != nil {
		return append([]string(nil), s.Values...)
	}
	if s.Value == "" {
		return nil
	}
	return []string{s.Value}
}

func (s ResolvedSetting) ValuesFor(platform Platform) []string {
	for _, variant := range s.Variants {
		if variant.Platform == platform {
			return append([]string(nil), variant.Values...)
		}
	}
	return s.ValuesList()
}

func (s ResolvedSetting) DisplayValue() string {
	return Setting{Key: s.Key, Value: s.Value, Values: s.Values, Variants: s.Variants}.DisplayValue()
}

type EffectivePolicy struct {
	RootDN, DeviceID string
	Settings         []ResolvedSetting
}

func (s ResolvedSetting) Label() string {
	switch s.Key {
	case SettingPasscode:
		return "Require a device passcode"
	case SettingEncryption:
		return "Require storage encryption"
	case SettingMinimumOSVersion:
		return "Minimum operating system version"
	case SettingBlockScreenshots:
		return "Block screenshots"
	case SettingRequiredApp:
		return "Required application"
	default:
		return fmt.Sprint(s.Key)
	}
}

package management

import "fmt"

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
	Key   SettingKey `json:"key"`
	Value string     `json:"value"`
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
	Scope                   ScopeKind
	ScopeDN                 string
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

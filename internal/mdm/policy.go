package mdm

import "fmt"

type Platform string

const (
	PlatformApple   Platform = "apple"
	PlatformAndroid Platform = "android"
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

type SettingKey string

const (
	SettingPasscode         SettingKey = "require_passcode"
	SettingEncryption       SettingKey = "require_encryption"
	SettingMinimumOSVersion SettingKey = "minimum_os_version"
	SettingBlockScreenshots SettingKey = "block_screenshots"
	SettingRequiredApp      SettingKey = "required_app"
)

type Setting struct {
	Key   SettingKey
	Value string
}

type Policy struct {
	ID, Name, RootDN, ScopeID string
	ScopeDN                   string
	Scope                     ScopeKind
	Settings                  []Setting
}

type Device struct {
	ID, DN, OwnerDN string
	Groups          []string
}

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

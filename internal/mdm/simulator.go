package mdm

import "slices"

type TranslationItem struct {
	Name, Value string
}

type Translation struct {
	Platform Platform
	Status   string
	Items    []TranslationItem
	Warnings []string
}

func Simulate(policy EffectivePolicy, platform Platform) Translation {
	translation := Translation{
		Platform: platform,
		Status:   "Preview only",
		Items:    []TranslationItem{},
		Warnings: []string{},
	}
	for _, setting := range policy.Settings {
		name, supported := platformName(platform, setting.Key)
		if !supported {
			translation.Warnings = append(translation.Warnings, setting.Label()+" is not available for this platform.")
			continue
		}
		translation.Items = append(translation.Items, TranslationItem{Name: name, Value: setting.Value})
	}
	slices.SortFunc(translation.Items, func(a, b TranslationItem) int { return a.NameCompare(b) })
	return translation
}

func (i TranslationItem) NameCompare(other TranslationItem) int {
	if i.Name < other.Name {
		return -1
	}
	if i.Name > other.Name {
		return 1
	}
	return 0
}

func platformName(platform Platform, key SettingKey) (string, bool) {
	switch platform {
	case PlatformApple:
		switch key {
		case SettingPasscode:
			return "Passcode declaration", true
		case SettingEncryption:
			return "Data protection requirement", true
		case SettingMinimumOSVersion:
			return "Minimum iOS version", true
		case SettingBlockScreenshots:
			return "Screen capture restriction", true
		case SettingRequiredApp:
			return "Managed application", true
		}
	case PlatformAndroid:
		switch key {
		case SettingPasscode:
			return "Password requirements", true
		case SettingEncryption:
			return "Encryption policy", true
		case SettingMinimumOSVersion:
			return "Minimum Android version", true
		case SettingBlockScreenshots:
			return "Screen capture disabled", true
		case SettingRequiredApp:
			return "Application install policy", true
		}
	}
	return "", false
}

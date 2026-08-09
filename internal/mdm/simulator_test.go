package mdm

import "testing"

func TestSimulateTranslatesCommonSettings(t *testing.T) {
	policy := EffectivePolicy{Settings: []ResolvedSetting{
		{Key: SettingPasscode, Value: "required"},
		{Key: SettingMinimumOSVersion, Value: "17.0"},
	}}
	tests := []struct {
		name     string
		platform Platform
		wantName string
	}{
		{name: "apple", platform: PlatformApple, wantName: "Minimum iOS version"},
		{name: "android", platform: PlatformAndroid, wantName: "Minimum Android version"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			translation := Simulate(policy, test.platform)
			if len(translation.Items) != 2 || translation.Items[0].Name != test.wantName || translation.Status != "Preview only" {
				t.Fatalf("translation = %#v", translation)
			}
		})
	}
}

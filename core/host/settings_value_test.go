package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestSettingValuesAreCheckedAgainstTheirKind(t *testing.T) {
	choices := []contracts.SettingChoice{{Value: "fast"}, {Value: "slow"}}
	cases := []struct {
		name    string
		setting contracts.Setting
		value   string
		want    error
	}{
		{"url keeps an absolute https URL", contracts.Setting{Kind: contracts.SettingURL}, "https://example.org/hook", nil},
		{"url refuses a scheme that is not http", contracts.Setting{Kind: contracts.SettingURL}, "ftp://example.org", errSettingURL},
		{"url refuses a host-less value", contracts.Setting{Kind: contracts.SettingURL}, "https:///path", errSettingURL},
		{"number keeps a decimal", contracts.Setting{Kind: contracts.SettingNumber}, "3.5", nil},
		{"number refuses a word", contracts.Setting{Kind: contracts.SettingNumber}, "abc", errSettingNumber},
		{"number refuses NaN", contracts.Setting{Kind: contracts.SettingNumber}, "NaN", errSettingNumber},
		{"number refuses infinity", contracts.Setting{Kind: contracts.SettingNumber}, "Inf", errSettingNumber},
		{"duration keeps 30s", contracts.Setting{Kind: contracts.SettingDuration}, "30s", nil},
		{"duration refuses a word", contracts.Setting{Kind: contracts.SettingDuration}, "soon", errSettingDuration},
		{"bool keeps true", contracts.Setting{Kind: contracts.SettingBool}, "true", nil},
		{"bool refuses yes", contracts.Setting{Kind: contracts.SettingBool}, "yes", errSettingBool},
		{"choice keeps a declared value", contracts.Setting{Kind: contracts.SettingChoose, Choices: choices}, "slow", nil},
		{"choice refuses an undeclared value", contracts.Setting{Kind: contracts.SettingChoose, Choices: choices}, "medium", errSettingChoice},
		{"multi keeps declared values", contracts.Setting{Kind: contracts.SettingMulti, Choices: choices}, "fast,slow", nil},
		{"multi refuses a repeat", contracts.Setting{Kind: contracts.SettingMulti, Choices: choices}, "fast,fast", errSettingChoice},
		{"multi refuses an undeclared part", contracts.Setting{Kind: contracts.SettingMulti, Choices: choices}, "fast,medium", errSettingChoice},
		{"text takes anything on one line", contracts.Setting{}, "any text at all", nil},
		{"path takes anything on one line", contracts.Setting{Kind: contracts.SettingPath}, "/var/lib/x", nil},
		{"secret takes anything on one line", contracts.Setting{Kind: contracts.SettingSecret}, "s3cret", nil},
		{"a line break is refused whatever the kind", contracts.Setting{}, "first\nsecond", errEnvValue},
		{"empty clears an optional setting", contracts.Setting{Kind: contracts.SettingNumber}, "", nil},
		{"empty refuses a required setting with no default", contracts.Setting{Kind: contracts.SettingNumber, Required: true}, "", errSettingRequired},
		{"empty allows a required setting that has a default", contracts.Setting{Kind: contracts.SettingNumber, Required: true, Default: "1"}, "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := checkSettingValue(&tc.setting, tc.value)
			if !errors.Is(got, tc.want) {
				t.Fatalf("checkSettingValue(%q) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}

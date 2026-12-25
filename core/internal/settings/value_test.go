package settings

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
		{"url refuses a scheme that is not http", contracts.Setting{Kind: contracts.SettingURL}, "ftp://example.org", ErrURL},
		{"url refuses a host-less value", contracts.Setting{Kind: contracts.SettingURL}, "https:///path", ErrURL},
		{"number keeps a decimal", contracts.Setting{Kind: contracts.SettingNumber}, "3.5", nil},
		{"number refuses a word", contracts.Setting{Kind: contracts.SettingNumber}, "abc", ErrNumber},
		{"number refuses NaN", contracts.Setting{Kind: contracts.SettingNumber}, "NaN", ErrNumber},
		{"number refuses infinity", contracts.Setting{Kind: contracts.SettingNumber}, "Inf", ErrNumber},
		{"duration keeps 30s", contracts.Setting{Kind: contracts.SettingDuration}, "30s", nil},
		{"duration refuses a word", contracts.Setting{Kind: contracts.SettingDuration}, "soon", ErrDuration},
		{"bool keeps true", contracts.Setting{Kind: contracts.SettingBool}, "true", nil},
		{"bool refuses yes", contracts.Setting{Kind: contracts.SettingBool}, "yes", ErrBool},
		{"choice keeps a declared value", contracts.Setting{Kind: contracts.SettingChoose, Choices: choices}, "slow", nil},
		{"choice refuses an undeclared value", contracts.Setting{Kind: contracts.SettingChoose, Choices: choices}, "medium", ErrChoice},
		{"multi keeps declared values", contracts.Setting{Kind: contracts.SettingMulti, Choices: choices}, "fast,slow", nil},
		{"multi refuses a repeat", contracts.Setting{Kind: contracts.SettingMulti, Choices: choices}, "fast,fast", ErrChoice},
		{"multi refuses an undeclared part", contracts.Setting{Kind: contracts.SettingMulti, Choices: choices}, "fast,medium", ErrChoice},
		{"text takes anything on one line", contracts.Setting{}, "any text at all", nil},
		{"path takes anything on one line", contracts.Setting{Kind: contracts.SettingPath}, "/var/lib/x", nil},
		{"secret takes anything on one line", contracts.Setting{Kind: contracts.SettingSecret}, "s3cret", nil},
		{"empty clears an optional setting", contracts.Setting{Kind: contracts.SettingNumber}, "", nil},
		{"empty refuses a required setting with no default", contracts.Setting{Kind: contracts.SettingNumber, Required: true}, "", ErrRequired},
		{"empty allows a required setting that has a default", contracts.Setting{Kind: contracts.SettingNumber, Required: true, Default: "1"}, "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := checkValue(&tc.setting, tc.value)
			if !errors.Is(got, tc.want) {
				t.Fatalf("checkValue(%q) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}

package host

import (
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errSettingRequired = localized.NewSentinel(clitext.HostFaultSettingRequired, "this setting is required and has no default, so it cannot be cleared")
	errSettingURL      = localized.NewSentinel(clitext.HostFaultSettingUrl, "a url setting takes an absolute http or https URL with a host")
	errSettingNumber   = localized.NewSentinel(clitext.HostFaultSettingNumber, "a number setting takes a finite decimal number")
	errSettingDuration = localized.NewSentinel(clitext.HostFaultSettingDuration, "a duration setting takes a duration such as 30s or 5m")
	errSettingBool     = localized.NewSentinel(clitext.HostFaultSettingBool, "a bool setting takes true or false")
	errSettingChoice   = localized.NewSentinel(clitext.HostFaultSettingChoice, "a choice setting takes one of its declared values, a multi setting a comma-separated list of them without repeats")
)

func checkSettingValue(setting *contracts.Setting, value string) error {
	if value == "" {
		if setting.Required && setting.Default == "" {
			return errSettingRequired
		}
		return nil
	}
	switch setting.Kind {
	case contracts.SettingURL:
		return checkSettingURL(value)
	case contracts.SettingNumber:
		return checkSettingNumber(value)
	case contracts.SettingDuration:
		return checkSettingDuration(value)
	case contracts.SettingBool:
		return checkSettingBool(value)
	case contracts.SettingChoose:
		return checkSettingChoice(setting.Choices, value)
	case contracts.SettingMulti:
		return checkSettingMulti(setting.Choices, value)
	case contracts.SettingText, contracts.SettingPath, contracts.SettingSecret:
	}
	return nil
}

func checkSettingURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errSettingURL
	}
	return nil
}

func checkSettingNumber(value string) error {
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsInf(number, 0) || math.IsNaN(number) {
		return errSettingNumber
	}
	return nil
}

func checkSettingDuration(value string) error {
	if _, err := time.ParseDuration(value); err != nil {
		return errSettingDuration
	}
	return nil
}

func checkSettingBool(value string) error {
	if value != valueTrue && value != "false" {
		return errSettingBool
	}
	return nil
}

func checkSettingChoice(choices []contracts.SettingChoice, value string) error {
	if !slices.ContainsFunc(choices, func(choice contracts.SettingChoice) bool { return choice.Value == value }) {
		return errSettingChoice
	}
	return nil
}

func checkSettingMulti(choices []contracts.SettingChoice, value string) error {
	var picked []string
	for _, part := range strings.Split(value, ",") {
		if slices.Contains(picked, part) {
			return errSettingChoice
		}
		if err := checkSettingChoice(choices, part); err != nil {
			return err
		}
		picked = append(picked, part)
	}
	return nil
}

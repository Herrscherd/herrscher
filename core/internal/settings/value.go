package settings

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
	// ErrRequired reports a required setting cleared with no default to fall back on.
	ErrRequired = localized.NewSentinel(clitext.HostFaultSettingRequired, "this setting is required and has no default, so it cannot be cleared")
	// ErrURL reports a url setting given something else.
	ErrURL = localized.NewSentinel(clitext.HostFaultSettingURL, "a url setting takes an absolute http or https URL with a host")
	// ErrNumber reports a number setting given something else.
	ErrNumber = localized.NewSentinel(clitext.HostFaultSettingNumber, "a number setting takes a finite decimal number")
	// ErrDuration reports a duration setting given something else.
	ErrDuration = localized.NewSentinel(clitext.HostFaultSettingDuration, "a duration setting takes a duration such as 30s or 5m")
	// ErrBool reports a bool setting given something else.
	ErrBool = localized.NewSentinel(clitext.HostFaultSettingBool, "a bool setting takes true or false")
	// ErrChoice reports a choice the setting does not declare, or a repeated one.
	ErrChoice = localized.NewSentinel(clitext.HostFaultSettingChoice, "a choice setting takes one of its declared values, a multi setting a comma-separated list of them without repeats")
)

func checkValue(setting *contracts.Setting, value string) error {
	if value == "" {
		if setting.Required && setting.Default == "" {
			return ErrRequired
		}
		return nil
	}
	switch setting.Kind {
	case contracts.SettingURL:
		return checkURL(value)
	case contracts.SettingNumber:
		return checkNumber(value)
	case contracts.SettingDuration:
		return checkDuration(value)
	case contracts.SettingBool:
		return checkBool(value)
	case contracts.SettingChoose:
		return checkChoice(setting.Choices, value)
	case contracts.SettingMulti:
		return checkMulti(setting.Choices, value)
	case contracts.SettingText, contracts.SettingPath, contracts.SettingSecret:
	}
	return nil
}

func checkURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ErrURL
	}
	return nil
}

func checkNumber(value string) error {
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsInf(number, 0) || math.IsNaN(number) {
		return ErrNumber
	}
	return nil
}

func checkDuration(value string) error {
	if _, err := time.ParseDuration(value); err != nil {
		return ErrDuration
	}
	return nil
}

func checkBool(value string) error {
	if value != "true" && value != "false" {
		return ErrBool
	}
	return nil
}

func checkChoice(choices []contracts.SettingChoice, value string) error {
	if !slices.ContainsFunc(choices, func(choice contracts.SettingChoice) bool { return choice.Value == value }) {
		return ErrChoice
	}
	return nil
}

func checkMulti(choices []contracts.SettingChoice, value string) error {
	var picked []string
	for _, part := range strings.Split(value, ",") {
		if slices.Contains(picked, part) {
			return ErrChoice
		}
		if err := checkChoice(choices, part); err != nil {
			return err
		}
		picked = append(picked, part)
	}
	return nil
}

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
)

var (
	errSettingRequired = clitext.NewMessageError(clitext.HostFaultSettingRequired)
	errSettingURL      = clitext.NewMessageError(clitext.HostFaultSettingURL)
	errSettingNumber   = clitext.NewMessageError(clitext.HostFaultSettingNumber)
	errSettingDuration = clitext.NewMessageError(clitext.HostFaultSettingDuration)
	errSettingBool     = clitext.NewMessageError(clitext.HostFaultSettingBool)
	errSettingChoice   = clitext.NewMessageError(clitext.HostFaultSettingChoice)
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

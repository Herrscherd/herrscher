package host

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	bytesPerGiB = 1 << 30

	paramHostKey      = "host-key"
	paramAllowProject = "allow-project"
	paramAllowAll     = "allow-all-projects"
	paramMaxSessions  = "max-sessions"
	paramWhenFull     = "when-full"
	paramEphemeral    = "ephemeral"
	paramHourlyPrice  = "hourly-price"
	paramCurrency     = "currency"
	paramStartAt      = "start-at"
	sha256Prefix      = "SHA256:"
)

func trustHost(ctx context.Context, messages *clitext.Messages, lang languageSource, sshVersion *runner.SSHVersion, store *state.State, input contracts.Input) (string, error) {
	name := targetHostName(store, input)
	host, ok := store.FindHost(name)
	if !ok {
		return "", unknownHost(store, name, "trust")
	}
	key, err := runner.ScanHostKey(ctx, host.SSH, sshVersion)
	if err != nil {
		return "", err
	}
	given := strings.TrimSpace(input.Get(paramHostKey))
	if given == "" {
		return presentedKey(messages, lang(), name, key), nil
	}
	if checkErr := checkGivenKey(given, key); checkErr != nil {
		return "", checkErr
	}
	knownHosts := store.KnownHostsFile(name)
	staged, err := runner.StagePinHostKey(knownHosts, key)
	if err != nil {
		return "", err
	}
	if commitErr := staged.Commit(); commitErr != nil {
		return "", errors.Join(commitErr, staged.Abort())
	}
	if _, updateErr := store.UpdateHost(name, pinKey(key.Fingerprint, knownHosts)); updateErr != nil {
		return "", hostLookupError(store, name, "trust", updateErr)
	}
	return messages.Text(lang(), clitext.HostKeyTrusted, clitext.Params{clitext.ParamHost: name, clitext.ParamFingerprint: key.Fingerprint})
}

func pinKey(fingerprint, knownHosts string) func(*fleet.Host) error {
	return func(host *fleet.Host) error {
		host.HostKey, host.KnownHosts, host.KeyChanged = fingerprint, knownHosts, ""
		return nil
	}
}

func checkGivenKey(given string, key runner.HostKey) error {
	if !strings.HasPrefix(given, sha256Prefix) {
		return errHostKeyFormat
	}
	if given != key.Fingerprint {
		return errHostKeyMismatch
	}
	return nil
}

func hostLookupError(store *state.State, name, verb string, err error) error {
	if errors.Is(err, fleet.ErrUnknown) {
		return unknownHost(store, name, verb)
	}
	return err
}

func setHost(messages *clitext.Messages, lang languageSource, store *state.State, input contracts.Input) (string, error) {
	name := targetHostName(store, input)
	if _, ok := store.FindHost(name); !ok {
		return "", unknownHost(store, name, "set")
	}
	if !settingsRequested(input) {
		return "", errSetNothing
	}
	if _, err := store.UpdateHost(name, func(host *fleet.Host) error { return applySettings(host, input) }); err != nil {
		return "", hostLookupError(store, name, "set", err)
	}
	return messages.Text(lang(), clitext.HostSetDone, clitext.Params{clitext.ParamHost: name})
}

func presentedKey(messages *clitext.Messages, lang i18n.Language, name string, key runner.HostKey) string {
	text, err := messages.Text(lang, clitext.HostKeyPresented, clitext.Params{clitext.ParamHost: name, clitext.ParamFingerprint: key.Fingerprint})
	if err != nil {
		return err.Error()
	}
	return text
}

func settingsRequested(input contracts.Input) bool {
	for _, name := range []string{paramAllowProject, paramMaxSessions, paramWhenFull, paramEphemeral, paramHourlyPrice, paramCurrency, paramStartAt} {
		if _, ok := input.Lookup(name); ok {
			return true
		}
	}
	return input.Bool(paramAllowAll)
}

func applySettings(host *fleet.Host, input contracts.Input) error {
	projects, hasProjects := input.Lookup(paramAllowProject)
	allProjects := input.Bool(paramAllowAll)
	if hasProjects && allProjects {
		return fieldRefusalError{field: paramAllowAll, cause: errSetConflict}
	}
	if hasProjects {
		list, err := parseProjects(projects)
		if err != nil {
			return fieldRefusalError{field: paramAllowProject, value: projects, cause: err}
		}
		host.Projects, host.AllProjects = list, false
	}
	if allProjects {
		host.Projects, host.AllProjects = nil, true
	}
	if raw, ok := input.Lookup(paramMaxSessions); ok {
		limit, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || limit < 0 {
			return fieldRefusalError{field: paramMaxSessions, value: raw, cause: errMaxSessionsInvalid}
		}
		host.MaxSessions = limit
	}
	if raw, ok := input.Lookup(paramWhenFull); ok {
		policy, err := fleet.ParseFullPolicy(strings.TrimSpace(raw))
		if err != nil {
			return fieldRefusalError{field: paramWhenFull, value: raw, cause: err}
		}
		host.WhenFull = policy
	}
	return applyEphemeral(host, input)
}

func applyEphemeral(host *fleet.Host, input contracts.Input) error {
	if raw, ok := input.Lookup(paramEphemeral); ok {
		flag, err := parseEphemeralFlag(raw)
		if err != nil {
			return err
		}
		host.Ephemeral = flag
	}
	if err := applyHourlyPrice(host, input); err != nil {
		return err
	}
	if raw, ok := input.Lookup(paramStartAt); ok {
		if strings.TrimSpace(raw) == "" {
			host.StartAt = nil
		} else {
			startAt, err := parseStartAt(raw)
			if err != nil {
				return err
			}
			host.StartAt = &startAt
		}
	}
	if !host.Ephemeral && (host.HourlyPrice != nil || host.StartAt != nil) {
		return fieldRefusalError{field: paramEphemeral, value: strconv.FormatBool(host.Ephemeral), cause: errEphemeralNeeded}
	}
	return nil
}

func parseEphemeralFlag(raw string) (bool, error) {
	switch strings.TrimSpace(raw) {
	case "true":
		return true, nil
	case valueFalse:
		return false, nil
	}
	return false, fieldRefusalError{field: paramEphemeral, value: raw, cause: errEphemeralInvalid}
}

func applyHourlyPrice(host *fleet.Host, input contracts.Input) error {
	amount, hasAmount := input.Lookup(paramHourlyPrice)
	currency, hasCurrency := input.Lookup(paramCurrency)
	amount, currency = strings.TrimSpace(amount), strings.TrimSpace(currency)
	switch {
	case hasAmount && amount == "":
		if hasCurrency {
			return fieldRefusalError{field: paramCurrency, value: currency, cause: errCurrencyWithoutPrice}
		}
		host.HourlyPrice = nil
	case hasAmount:
		if !hasCurrency && host.HourlyPrice != nil {
			currency = host.HourlyPrice.Currency
		}
		return setHourlyPrice(host, amount, currency)
	case hasCurrency:
		if host.HourlyPrice == nil {
			return fieldRefusalError{field: paramCurrency, value: currency, cause: errCurrencyWithoutPrice}
		}
		return setHourlyPrice(host, host.HourlyPrice.Amount, currency)
	}
	return nil
}

func setHourlyPrice(host *fleet.Host, amount, currency string) error {
	price, err := fleet.NewPrice(amount, currency)
	if err != nil {
		field := paramHourlyPrice
		value := amount
		if errors.Is(err, fleet.ErrPriceCurrency) {
			field, value = paramCurrency, currency
		}
		return fieldRefusalError{field: field, value: value, cause: err}
	}
	host.HourlyPrice = price
	return nil
}

func parseStartAt(raw string) (time.Time, error) {
	startAt, err := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, fieldRefusalError{field: paramStartAt, value: raw, cause: errStartAtInvalid}
	}
	return startAt.UTC(), nil
}

var projectNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

func parseProjects(raw string) ([]string, error) {
	var projects []string
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if !projectNamePattern.MatchString(name) {
			return nil, withDetail(errProjectName, fmt.Sprintf("%q", name))
		}
		projects = append(projects, name)
	}
	if len(projects) == 0 {
		return nil, errProjectsEmpty
	}
	return projects, nil
}

func projectsDeclared(input contracts.Input) bool {
	_, hasProjects := input.Lookup(paramAllowProject)
	return hasProjects || input.Bool(paramAllowAll)
}

func hostKeyStateKey(host fleet.Host) clitext.Key {
	switch {
	case host.KeyChanged != "":
		return clitext.HostKeyStateBlocked
	default:
		return clitext.HostKeyStatePinned
	}
}

func hostKeyLine(messages *clitext.Messages, lang i18n.Language, host fleet.Host, running int) string {
	keyState, err := messages.Text(lang, hostKeyStateKey(host), nil)
	if err != nil {
		return err.Error()
	}
	sessions, err := sessionsText(messages, lang, host, running)
	if err != nil {
		return err.Error()
	}
	load, err := loadText(messages, lang, host)
	if err != nil {
		return err.Error()
	}
	text, err := messages.Text(lang, clitext.HostListDetail, clitext.Params{clitext.ParamKey: keyState, clitext.ParamSessions: sessions, clitext.ParamLoad: load})
	if err != nil {
		return err.Error()
	}
	return text
}

func sessionsText(messages *clitext.Messages, lang i18n.Language, host fleet.Host, running int) (string, error) {
	maxText := strconv.Itoa(host.MaxSessions)
	if host.MaxSessions == 0 {
		text, err := messages.Text(lang, clitext.HostSessionsUnlimited, nil)
		if err != nil {
			return "", err
		}
		maxText = text
	}
	return messages.Text(lang, clitext.HostSessionsLine, clitext.Params{clitext.ParamSessions: running, clitext.ParamMax: maxText})
}

func resourcesText(messages *clitext.Messages, lang i18n.Language, cores int, memoryBytes uint64) string {
	if cores == 0 {
		return textOrError(messages.Text(lang, clitext.HostResourcesUnknown, nil))
	}
	params := clitext.Params{clitext.ParamCores: strconv.Itoa(cores), clitext.ParamMemory: fmt.Sprintf("%.1f", float64(memoryBytes)/bytesPerGiB)}
	return textOrError(messages.Text(lang, clitext.HostResourcesLine, params))
}

func loadText(messages *clitext.Messages, lang i18n.Language, host fleet.Host) (string, error) {
	if host.Load == nil {
		return messages.Text(lang, clitext.HostLoadUnknown, nil)
	}
	return messages.Text(lang, clitext.HostLoadLine, clitext.Params{clitext.ParamLoad: fmt.Sprintf("%.2f", *host.Load)})
}

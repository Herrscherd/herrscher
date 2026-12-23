package host

import (
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/localized"
)

//go:embed locales/en.json locales/fr.json
var hostLocales embed.FS

const (
	detailParam   = "Detail"
	nameParam     = "Name"
	channelParam  = "Channel"
	approvalParam = "Approval"
	knownParam    = "Known"
	pathParam     = "Path"
	familiesParam = "Families"
	numberParam   = "Number"
	subjectParam  = "Subject"
	graceParam    = "Grace"
	roleParam     = "Role"
	agentParam    = "Agent"
	lineParam     = "Line"
	ruleParam     = "Rule"
	countParam    = "Count"
	sourceParam   = "Source"
	vendorParam   = "Vendor"
)

const nilErrorText = "<nil>"

type messageKey string

type hostMessages struct {
	catalog     func() (*i18n.Catalog, error)
	sshVersion  *runner.SSHVersion
	cliMessages *clitext.Messages
}

var embeddedHostCatalog = sync.OnceValues(buildHostCatalog)

func newHostMessages() *hostMessages {
	return &hostMessages{catalog: embeddedHostCatalog, sshVersion: runner.NewSSHVersion(), cliMessages: clitext.NewMessages()}
}

// Messages is the catalogue owner a caller keeps for as long as it renders host errors.
type Messages struct {
	owner *hostMessages
}

// NewMessages returns a Messages whose catalogue is built on first use.
func NewMessages() *Messages {
	return &Messages{owner: newHostMessages()}
}

// Localize renders err for an operator boundary in lang through this owner's catalogue.
func (m *Messages) Localize(cliMessages *clitext.Messages, lang i18n.Language, err error) error {
	return localizeHostError(m.owner, cliMessages, lang, err)
}

func buildHostCatalog() (*i18n.Catalog, error) {
	return language.LoadCatalog(slog.Default(), hostLocales)
}

func (m *hostMessages) Text(lang i18n.Language, key localized.Key, params localized.Params) (string, error) {
	lang = language.Effective(lang)
	phrase, causes := splitCauses(params)
	catalog, err := m.catalog()
	if err != nil {
		return "", err
	}
	rendered := lang
	text, err := catalog.Message(lang, string(key), phrase)
	if err != nil && lang != i18n.English {
		slog.Error("host message does not render, using english", "key", key, "lang", lang.String(), "err", err)
		rendered = i18n.English
		text, err = catalog.Message(rendered, string(key), phrase)
	}
	if err != nil {
		return text, err
	}
	return text + m.causesDetail(rendered, lang, causes), nil
}

func splitCauses(params localized.Params) (localized.Params, []any) {
	phrase := make(localized.Params, len(params))
	var causes []any
	for _, name := range slices.Sorted(maps.Keys(params)) {
		value := params[name]
		if isCauseValue(name, value) {
			causes = append(causes, value)
			continue
		}
		phrase[name] = value
	}
	return phrase, causes
}

func isCauseValue(name string, value any) bool {
	switch typed := value.(type) {
	case error:
		return true
	case string:
		return name == detailParam && typed != ""
	}
	return false
}

func (m *hostMessages) causesDetail(phraseLang, causeLang i18n.Language, causes []any) string {
	var detail strings.Builder
	for _, cause := range causes {
		detail.WriteString(m.causeSeparator(phraseLang))
		detail.WriteString(causeDetailText(m, causeLang, cause))
	}
	return detail.String()
}

func causeDetailText(messages *hostMessages, lang i18n.Language, cause any) string {
	switch typed := cause.(type) {
	case string:
		return typed
	case error:
		return errorTextIn(messages, lang, typed)
	}
	return ""
}

func (m *hostMessages) causeSeparator(lang i18n.Language) string {
	text, err := m.cliMessages.Text(lang, clitext.DetailCause, nil)
	if err != nil {
		return ": "
	}
	return text
}

func (m *hostMessages) text(lang i18n.Language, key messageKey, params map[string]any) string {
	text, err := m.Text(lang, catalogKey(key), params)
	if err != nil {
		slog.Error("host message does not render in english", "key", key, "err", err)
		return err.Error()
	}
	return text
}

func (m *hostMessages) plain(lang i18n.Language, key messageKey) (string, error) {
	catalog, err := m.catalog()
	if err != nil {
		return "", err
	}
	text, err := catalog.Message(language.Effective(lang), string(key), nil)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(text) == "" || text == string(key) {
		return "", errAccessRefusalTextUnavailable
	}
	return text, nil
}

func (d *sessionDriver) hostText(key messageKey, params map[string]any) string {
	return d.messages.text(d.textLanguage()(), key, params)
}

type hostWrapError struct {
	failure *localized.Error
}

func (w *hostWrapError) Error() string {
	if w == nil {
		return nilErrorText
	}
	return w.failure.Error()
}

func (w *hostWrapError) Unwrap() error {
	if w == nil {
		return nil
	}
	return w.failure.Unwrap()
}

func (w *hostWrapError) Key() localized.Key {
	return w.failure.Key()
}

func (w *hostWrapError) render(_ *hostMessages, lang i18n.Language) string {
	text, err := w.failure.Render(lang)
	if err != nil {
		return err.Error()
	}
	return text
}

type localizableError interface {
	error
	render(messages *hostMessages, lang i18n.Language) string
}

func errorTextIn(messages *hostMessages, lang i18n.Language, err error) string {
	if err == nil {
		return ""
	}
	text := fmt.Sprint(err)
	if lang == i18n.English {
		return text
	}
	english, local, found := localizedPart(messages, lang, err)
	if !found {
		return text
	}
	if strings.HasSuffix(text, english) {
		return strings.TrimSuffix(text, english) + local
	}
	return strings.Replace(text, english, local, 1)
}

func localizedPart(messages *hostMessages, lang i18n.Language, err error) (string, string, bool) {
	if localizable := firstLocalizable(err); localizable != nil {
		return localizable.Error(), localizable.render(messages, lang), true
	}
	if failure, found := errors.AsType[worktree.FailureError](err); found {
		return failure.Error(), failure.Text(lang), true
	}
	if english, local, found := messages.cliMessages.GitRefusal(lang, err); found {
		return english, local, true
	}
	return "", "", false
}

func isNilLocalizable(localizable localizableError) bool {
	switch typed := localizable.(type) {
	case *hostWrapError:
		return typed == nil
	case *hostRefusalError:
		return typed == nil
	case *sessionNotCheckpointableError:
		return typed == nil
	case *hostNameRequiredError:
		return typed == nil
	case *hostNotFoundError:
		return typed == nil
	case *hostCarriesError:
		return typed == nil
	case *pluginKindReservedError:
		return typed == nil
	case *pluginKindClaimedError:
		return typed == nil
	case *pluginPathOverlapError:
		return typed == nil
	case *pluginMemoryFamilyError:
		return typed == nil
	case *RemoteResolveError:
		return typed == nil
	case *gatewayEnvUnsupportedError:
		return typed == nil
	case *unsafeTarMemberError:
		return typed == nil
	case *instanceIDMismatchError:
		return typed == nil
	case *requestedInstanceInvalidError:
		return typed == nil
	case *remoteAccountError:
		return typed == nil
	case *orphanedSessionError:
		return typed == nil
	case *seedTimedOutError:
		return typed == nil
	case *orphanReportError:
		return typed == nil
	}
	return false
}

func firstLocalizable(err error) localizableError {
	if err == nil {
		return nil
	}
	if localizable, found := errors.AsType[localizableError](err); found && !isNilLocalizable(localizable) {
		return localizable
	}
	if joined, isJoin := err.(interface{ Unwrap() []error }); isJoin {
		for _, branch := range joined.Unwrap() {
			if localizable := firstLocalizable(branch); localizable != nil {
				return localizable
			}
		}
		return nil
	}
	return firstLocalizable(errors.Unwrap(err))
}

func isLocalized(err error) bool {
	if firstLocalizable(err) != nil {
		return true
	}
	_, found := errors.AsType[worktree.FailureError](err)
	return found
}

func wrapHost(messages *hostMessages, cause error, key messageKey, params localized.Params) error {
	detailed := make(localized.Params, len(params)+1)
	maps.Copy(detailed, params)
	if cause == nil {
		detailed[detailParam] = ""
	} else {
		detailed[detailParam] = cause
	}
	return &hostWrapError{failure: localized.Wrap(messages, i18n.English, cause, catalogKey(key), detailed)}
}

func catalogKey(key messageKey) localized.Key {
	return localized.Key(key)
}

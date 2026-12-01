package tui

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"strings"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
)

const (
	tplArgAction  = "Action"
	tplArgCount   = "Count"
	tplArgHint    = "Hint"
	tplArgKey     = "Key"
	tplArgLabel   = "Label"
	tplArgName    = "Name"
	tplArgOptions = "Options"
	tplArgPath    = "Path"
	tplArgReason  = "Reason"
	tplArgSha     = "Sha"
	tplArgResult  = "Result"
	tplArgSpec    = "Spec"
	tplArgText    = "Text"
	tplArgTotal   = "Total"
	tplArgValue   = "Value"
	tplArgWhen    = "When"
)

//go:embed locales
var localeFiles embed.FS

type catalogText struct {
	lang    i18n.Language
	catalog func() (*i18n.Catalog, error)
	log     *slog.Logger
}

type translator struct {
	catalogText

	messages *clitext.Messages
	cliOnce  *sync.Once
}

func newTranslator(messages *clitext.Messages) translator {
	return translator{catalogText: catalogText{lang: i18n.English, catalog: sync.OnceValues(loadLocales), log: slog.Default()}, messages: messages, cliOnce: new(sync.Once)}
}

func loadLocales() (*i18n.Catalog, error) {
	sources, err := fs.Sub(localeFiles, "locales")
	if err != nil {
		return nil, err
	}
	return i18n.NewCatalog(nil, sources)
}

func (trans translator) in(lang i18n.Language) translator {
	trans.lang = lang
	trans.cliOnce = new(sync.Once)
	return trans
}

func (trans catalogText) logger() *slog.Logger {
	if trans.log == nil {
		return slog.Default()
	}
	return trans.log
}

func (trans catalogText) t(key string, params map[string]any) string {
	catalog, err := trans.catalog()
	if err != nil {
		trans.logger().Error("tui catalog unavailable", "key", key, "err", err)
		return key
	}
	text, err := catalog.Message(i18n.Resolve(trans.lang), key, params)
	if err != nil {
		trans.logger().Error("tui message not rendered", "key", key, "err", err)
		return key
	}
	return text
}

func (trans translator) shared(key clitext.Key) string {
	text, err := trans.messages.Text(trans.lang, key, nil)
	if err != nil {
		trans.cliOnce.Do(func() {
			trans.logger().Error("tui shared message not rendered", "key", key, "err", err)
		})
		return string(key)
	}
	return text
}

type reasonKey struct {
	sentinel error
	key      string
}

func reasonKeys() []reasonKey {
	return []reasonKey{
		{errNotRepo, "tui.diffgit.not_repo"},
		{errNoBase, "tui.diffgit.no_base"},
		{errOnBase, "tui.diffgit.on_base"},
		{errNoArguments, "tui.diffgit.no_arguments"},
		{errUnknownTool, "tui.diffgit.unknown_tool"},
		{errUnknownScope, "tui.diffgit.unknown_scope"},
		{errUnknownChange, "tui.diffgit.unknown_change"},
		{errMalformedStat, "tui.diffgit.malformed_stat"},
		{contracts.ErrForgeNotConnected, "tui.diffgit.forge_not_connected"},
		{contracts.ErrForgeUnauthorized, "tui.diffgit.forge_unauthorized"},
		{errForgeRateLimited, "tui.diffgit.forge_rate_limited"},
		{errForgeUnreachable, "tui.diffgit.forge_unreachable"},
		{errForgeRepoUnreadable, "tui.diffgit.forge_repo_unreadable"},
		{context.DeadlineExceeded, "tui.diffgit.timed_out"},
		{contracts.ErrForgeWrongHost, "tui.diffgit.wrong_host"},
		{contracts.ErrInvalidRepoRef, "tui.diffgit.invalid_remote"},
		{errThemeCycle, "tui.reason.theme_cycle"},
		{errUnknownKey, "tui.reason.unknown_key"},
		{errInvalidColor, "tui.reason.invalid_color"},
		{errUnknownBase, "tui.reason.unknown_base"},
		{errUnknownOption, "tui.reason.unknown_option"},
		{errUnsafeDraftDir, "tui.reason.unsafe_draft_dir"},
		{errDuplicateBinding, "tui.reason.duplicate_binding"},
		{errNoEditor, "tui.reason.no_editor"},
		{errKeyEmpty, "tui.reason.key_empty"},
		{errKeyModifier, "tui.reason.key_modifier"},
		{errKeyUnknown, "tui.reason.key_unknown"},
		{errKeyUnreliable, "tui.reason.key_unreliable"},
		{errKeyReserved, "tui.reason.key_reserved"},
		{errKeyChordLength, "tui.reason.key_chord_empty"},
		{errKeyUnknownCtx, "tui.reason.key_unknown_context"},
		{errKeyUnknownAction, "tui.reason.key_unknown_action"},
		{errKeyDuplicate, "tui.reason.key_duplicate"},
		{errKeyBadValue, "tui.reason.key_bad_value"},
		{errEmptyClipboard, "tui.reason.clipboard_empty"},
		{errSizeLimit, "tui.reason.attachment_too_large"},
		{errUsage, "tui.reason.usage_attach"},
		{errNotRegularFile, "tui.reason.not_regular_file"},
		{errNotImageType, "tui.reason.not_image_type"},
		{errRefusedTarget, "tui.reason.refused_scheme"},
		{errOptionTarget, "tui.reason.option_target"},
		{errControlByte, "tui.reason.control_byte"},
		{errNoEditorLauncher, "tui.reason.no_editor_launcher"},
		{errNoSystemLauncher, "tui.reason.no_system_launcher"},
		{errUnparsableTarget, "tui.reason.unparsable_target"},
	}
}

type reasonError struct {
	sentinel error
	text     string
	render   func(translator) string
}

func (reason reasonError) Error() string {
	return reason.text
}

func (reason reasonError) Unwrap() error {
	return reason.sentinel
}

func localizedReason(trans translator, err error) string {
	if keyed, ok := errors.AsType[keyedError](err); ok {
		return trans.t(keyed.key, keyed.params)
	}
	if switchErr, ok := errors.AsType[config.SwitchValueError](err); ok {
		return switchReason(trans, switchErr)
	}
	message := err.Error()
	var detailed reasonError
	if errors.As(err, &detailed) {
		return strings.Replace(message, detailed.text, detailed.render(trans), 1)
	}
	for _, known := range reasonKeys() {
		if errors.Is(err, known.sentinel) {
			return strings.Replace(message, known.sentinel.Error(), trans.t(known.key, nil), 1)
		}
	}
	return message
}

func switchReason(trans translator, switchErr config.SwitchValueError) string {
	switch switchErr.Source {
	case config.ContextDeltaFromEnv, config.StablePrefixFromEnv:
		return trans.t("tui.reason.switch_env", map[string]any{tplArgName: switchErr.Key, tplArgValue: switchErr.Shown()})
	case config.ContextDeltaFromAgentFile, config.StablePrefixFromAgentFile:
		return trans.t("tui.reason.switch_agent", map[string]any{tplArgName: switchErr.Key, tplArgValue: switchErr.Shown()})
	case config.ContextDeltaFromConfig, config.StablePrefixFromConfig:
		return trans.t("tui.reason.switch_config", map[string]any{tplArgName: switchErr.Key, tplArgValue: switchErr.Shown()})
	}
	return trans.t("tui.reason.switch_config", map[string]any{tplArgName: switchErr.Key, tplArgValue: switchErr.Shown()})
}

// Language sets the language the TUI renders its texts in. The zero value
// resolves to English.
func Language(lang i18n.Language) Option {
	return func(m *model) { m.localize(lang) }
}

func (m *model) localize(lang i18n.Language) {
	m.tr = m.tr.in(lang)
	m.input.Placeholder = idlePlaceholder(m.tr)
	m.bindings = loadKeyBindings(m.tr, "", "", keysSection{}).table
	m.cmds = localCommands(m.tr)
	m.syncComposerKeys()
	m.installTables()
	if m.tm != nil {
		m.cmds = mergeCommands(m.cmds, m.tm.Commands())
	}
}

func idlePlaceholder(trans translator) string {
	return trans.t("tui.compose.placeholder_idle", nil)
}

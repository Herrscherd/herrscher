package plugincmd

import (
	"fmt"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// RefusedError reports a plugin whose commands cannot be read or mounted.
type RefusedError struct {
	Kind   string
	Reason error
}

func (e *RefusedError) Error() string {
	return fmt.Sprintf("plugin %q refused: %v", e.Kind, e.Reason)
}

func (e *RefusedError) Unwrap() error {
	return e.Reason
}

// Phrase says in lang which plugin is left out, and why.
func (e *RefusedError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	reason, _ := messages.ErrorText(lang, e.Reason)
	return messages.For(lang).Text(clitext.PluginRefused, clitext.Params{clitext.ParamName: e.Kind, clitext.ParamReason: reason})
}

// KindReservedError reports a plugin whose Kind is a command family of herrscher itself.
type KindReservedError struct {
	Kind string
}

func (e *KindReservedError) Error() string {
	return fmt.Sprintf("plugin kind %q reuses a core command family", e.Kind)
}

// Phrase says in lang which Kind is refused.
func (e *KindReservedError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.PluginKindReserved, clitext.Params{clitext.ParamName: e.Kind})
}

// KindClaimedError reports a gateway whose Kind is the family of a hosted connector, which keeps it.
type KindClaimedError struct {
	Kind string
}

func (e *KindClaimedError) Error() string {
	return fmt.Sprintf("plugin kind %q is the family of a connector", e.Kind)
}

// Phrase says in lang which Kind is set aside.
func (e *KindClaimedError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.PluginKindClaimedByConnector, clitext.Params{clitext.ParamName: e.Kind})
}

// MemoryFamilyError reports a memory command outside the families open to plugins.
type MemoryFamilyError struct {
	Path     string
	Families []string
}

func (e *MemoryFamilyError) Error() string {
	return fmt.Sprintf("plugin memory verb %q is outside the families %s", e.Path, e.families())
}

// Phrase says in lang which command is left out, and which families are open.
func (e *MemoryFamilyError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.PluginMemoryFamilyClosed, clitext.Params{clitext.ParamVaultPath: e.Path, clitext.ParamFamilies: e.families()})
}

func (e *MemoryFamilyError) families() string {
	return strings.Join(e.Families, ", ")
}

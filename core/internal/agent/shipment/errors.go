package shipment

import (
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// StageError reports that the files of Agent could not be generated for the other machine.
type StageError struct {
	Agent string
	Cause error
}

func (e *StageError) Error() string { return fmt.Sprintf("stage agent %q: %v", e.Agent, e.Cause) }

func (e *StageError) Unwrap() error { return e.Cause }

// Phrase says the failure in lang, followed by its cause.
func (e *StageError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, e.Cause, clitext.RemoteStageAgent, clitext.Params{clitext.ParamName: e.Agent})
}

// PackError reports that the files of Agent could not be put in an archive.
type PackError struct {
	Agent string
	Cause error
}

func (e *PackError) Error() string { return fmt.Sprintf("pack agent %q: %v", e.Agent, e.Cause) }

func (e *PackError) Unwrap() error { return e.Cause }

// Phrase says the failure in lang, followed by its cause.
func (e *PackError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, e.Cause, clitext.RemotePackAgent, clitext.Params{clitext.ParamName: e.Agent})
}

// UnpackError reports that an archive could not be unpacked into Worktree. Member names the file that stopped it, and is empty when the archive itself did.
type UnpackError struct {
	Worktree string
	Member   string
	Cause    error
}

func (e *UnpackError) Error() string {
	if e.Member != "" {
		return fmt.Sprintf("cannot extract %s: %v", e.Member, e.Cause)
	}
	return fmt.Sprintf("cannot unpack the agent archive into %s: %v", e.Worktree, e.Cause)
}

func (e *UnpackError) Unwrap() error { return e.Cause }

// Phrase says the failure in lang, followed by its cause.
func (e *UnpackError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	if e.Member != "" {
		return messages.CausedText(lang, e.Cause, clitext.RemoteExtractMember, clitext.Params{clitext.ParamMember: e.Member})
	}
	return messages.CausedText(lang, e.Cause, clitext.RemoteExtractArchive, clitext.Params{clitext.ParamVaultPath: e.Worktree})
}

// UnsafeMemberError refuses an archive member that would land outside Root.
type UnsafeMemberError struct {
	Member string
	Root   string
	Cause  error
}

func (e *UnsafeMemberError) Error() string {
	return fmt.Sprintf("refusing archive member %s: it lands outside %s", e.Member, e.Root)
}

func (e *UnsafeMemberError) Unwrap() error { return e.Cause }

// Phrase says the refusal in lang.
func (e *UnsafeMemberError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.RemoteUnsafeMember, clitext.Params{clitext.ParamMember: e.Member, clitext.ParamRoot: e.Root})
}

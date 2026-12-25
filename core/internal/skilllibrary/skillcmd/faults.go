package skillcmd

import (
	"errors"
	"log/slog"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/skills"
)

func (c commands) failure(cause error, key clitext.Key, params clitext.Params) error {
	return c.Messages.Failure(i18n.English, cause, key, clitext.Printable(params))
}

func (c commands) unreadableSource(dir string, cause error) error {
	return c.failure(cause, clitext.HostFaultSkillFromRead, clitext.Params{clitext.ParamName: dir})
}

type faultText struct {
	cause error
	key   clitext.Key
	named bool
}

func skillFaults() []faultText {
	return []faultText{
		{skilllibrary.ErrUnknownSkill, clitext.HostFaultSkillUnknown, true},
		{skilllibrary.ErrSkillExists, clitext.HostFaultSkillExists, true},
		{skilllibrary.ErrDenied, clitext.HostFaultSkillDenied, true},
		{skilllibrary.ErrReadOnly, clitext.HostFaultSkillReadOnly, true},
		{skilllibrary.ErrSameContent, clitext.HostFaultSkillUnchanged, true},
		{skilllibrary.ErrInvalidName, clitext.HostFaultSkillNameInvalid, false},
		{skilllibrary.ErrInvalidOwner, clitext.HostFaultSkillOwnerBad, false},
		{skills.ErrRefused, clitext.HostFaultSkillRefused, true},
		{skilllibrary.ErrSymlink, clitext.HostFaultSkillRefused, true},
		{skilllibrary.ErrNotRegular, clitext.HostFaultSkillRefused, true},
		{skilllibrary.ErrNoSkillFile, clitext.HostFaultSkillRefused, true},
	}
}

func (c commands) fault(name string, version int, err error) error {
	for _, known := range skillFaults() {
		if !errors.Is(err, known.cause) {
			continue
		}
		if known.named {
			return c.failure(err, known.key, clitext.Params{clitext.ParamName: name})
		}
		return c.failure(err, known.key, nil)
	}
	var moved *skilllibrary.VersionMovedError
	var limit *skilllibrary.LimitError
	var corrupt *skilllibrary.CorruptError
	var source *skilllibrary.UnreadableSourceError
	switch {
	case errors.As(err, &moved):
		return c.failure(err, clitext.HostFaultSkillMoved, clitext.Params{clitext.ParamName: name, clitext.ParamCurrent: moved.Current, clitext.ParamExpected: moved.Expected})
	case errors.Is(err, skilllibrary.ErrUnknownVersion):
		return c.failure(err, clitext.HostFaultSkillVersion, clitext.Params{clitext.ParamName: name, clitext.ParamVersion: version})
	case errors.Is(err, skilllibrary.ErrNoteTooLong):
		return c.failure(err, clitext.HostFaultSkillNoteTooLong, clitext.Params{clitext.ParamLimit: skilllibrary.MaxNoteBytes})
	case errors.As(err, &limit):
		return c.failure(err, clitext.HostFaultSkillLimit, nil)
	case errors.As(err, &corrupt):
		return c.failure(err, clitext.HostFaultSkillCorrupt, clitext.Params{clitext.ParamName: name})
	case errors.As(err, &source):
		return c.unreadableSource(source.Dir, source.Err)
	}
	return c.storageFault(name, err)
}

func (c commands) storageFault(name string, err error) error {
	var worded *localized.Error
	if errors.As(err, &worded) {
		return err
	}
	slog.Error("the skill library failed", "skill", name, "cause", err)
	return c.failure(err, clitext.HostFaultSkillStorage, nil)
}

func (c commands) proposalFault(name string, proposalID int, err error) error {
	named := clitext.Params{clitext.ParamName: name, clitext.ParamID: proposalID}
	var partial *skilllibrary.PartialAcceptanceError
	switch {
	case errors.Is(err, skilllibrary.ErrUnknownProposal):
		return c.failure(err, clitext.HostFaultSkillProposalUnknown, named)
	case errors.Is(err, skilllibrary.ErrProposalClosed):
		return c.failure(err, clitext.HostFaultSkillProposalClosed, named)
	case errors.Is(err, skilllibrary.ErrTooManyProposals):
		return c.failure(err, clitext.HostFaultSkillProposalLimit, nil)
	case errors.As(err, &partial):
		slog.Error("skill acceptance left the proposal open", "skill", name, "proposal", proposalID, "version", partial.Version, "cause", partial.Err)
		return c.failure(err, clitext.HostFaultSkillAcceptedOpen, clitext.Params{clitext.ParamName: name, clitext.ParamID: proposalID, clitext.ParamVersion: partial.Version})
	}
	return c.fault(name, 0, err)
}

func (c commands) promotionFault(promotion skilllibrary.Promotion, err error) error {
	keyed := clitext.Params{clitext.ParamKey: promotion.Key}
	switch {
	case errors.Is(err, skilllibrary.ErrNotLearned):
		return c.failure(nil, clitext.HostFaultSkillPromoteNotSkill, keyed)
	case errors.Is(err, skilllibrary.ErrArchivedLearned):
		return c.failure(nil, clitext.HostFaultSkillPromoteArchived, keyed)
	case errors.Is(err, skilllibrary.ErrEmptyLearned):
		return c.failure(nil, clitext.HostFaultSkillPromoteEmpty, keyed)
	case errors.Is(err, skilllibrary.ErrInactiveLearned):
		return c.failure(nil, clitext.HostFaultSkillPromoteInactive, keyed)
	case errors.Is(err, skilllibrary.ErrUnusableName):
		return c.failure(nil, clitext.HostFaultSkillPromoteName, clitext.Params{clitext.ParamName: promotion.Target()})
	}
	return c.fault(promotion.Target(), 0, err)
}

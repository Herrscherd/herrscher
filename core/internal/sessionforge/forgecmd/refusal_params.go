package forgecmd

import (
	"errors"

	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
)

func name(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamName: refused.facts.Session}, nil
}

func number(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamNumber: refused.facts.Number}, nil
}

func nameAndSession(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamName: refused.facts.Session, clitext.ParamSession: refused.facts.Value}, nil
}

func nameAndNumber(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamName: refused.facts.Session, clitext.ParamNumber: refused.facts.Number}, nil
}

func opened(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{
		clitext.ParamName:   refused.facts.Session,
		clitext.ParamNumber: refused.facts.Number,
		clitext.ParamURL:    refused.facts.URL,
	}, nil
}

func branch(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamBranch: refused.facts.Branch}, nil
}

func path(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamPath: refused.facts.Path}, nil
}

func pathAndLine(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamPath: refused.facts.Path, clitext.ParamLine: refused.facts.Line}, nil
}

func value(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamValue: refused.facts.Value}, nil
}

func agentName(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamAgent: refused.facts.Value}, nil
}

func rawNumber(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamNumber: refused.facts.Value}, nil
}

func issueState(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{
		clitext.ParamState:   refused.facts.Value,
		clitext.ParamChoices: clitext.Choices(sessionforge.IssueStates()),
	}, nil
}

func issueLimit(commands, refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamCount: sessionforge.MaxIssues}, nil
}

func issueOfRepository(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamNumber: refused.facts.Number, clitext.ParamRepo: refused.facts.Repo}, nil
}

func numberAndHead(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamNumber: refused.facts.Number, clitext.ParamHead: refused.facts.Head}, nil
}

func changedHead(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{
		clitext.ParamNumber: refused.facts.Number,
		clitext.ParamHead:   refused.facts.Head,
		clitext.ParamLive:   refused.facts.Live,
	}, nil
}

func reviewedHead(_ commands, refused refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamHead: refused.facts.Head, clitext.ParamReviewed: refused.facts.Reviewed}, nil
}

func endedState(commander commands, refused refusal) (clitext.Params, error) {
	word, err := commander.stateWord(refused.language, refused.facts.State)
	if err != nil {
		return nil, err
	}
	return clitext.Params{clitext.ParamNumber: refused.facts.Number, clitext.ParamState: word}, nil
}

func summaryLimit(commands, refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamLimit: sessionforge.MaxReviewSummary}, nil
}

func forgeName(commands, refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamForge: forgeport.Name()}, nil
}

func forgeAsName(commands, refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamName: forgeport.Name()}, nil
}

func forgeHost(commands, refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamHost: forgeport.DefaultHost()}, nil
}

func pages(commands, refusal) (clitext.Params, error) {
	return clitext.Params{clitext.ParamPages: forge.MaxPages}, nil
}

func refusedMerge(commander commands, refused refusal) (clitext.Params, error) {
	merge, _ := errors.AsType[*contractsforge.MergeRefusedError](refused.err)
	word, err := commander.mergeWord(refused.language, merge.State)
	if err != nil {
		return nil, err
	}
	return clitext.Params{clitext.ParamNumber: refused.facts.Number, clitext.ParamMerge: word}, nil
}

func rateReset(commander commands, refused refusal) (clitext.Params, error) {
	limited, _ := errors.AsType[*contractsforge.RateLimitedError](refused.err)
	word, err := commander.resetWord(refused.language, limited.Reset)
	if err != nil {
		return nil, err
	}
	return clitext.Params{clitext.ParamReset: word}, nil
}

func originPath(_ commands, refused refusal) (clitext.Params, error) {
	origin, found := errors.AsType[*sessionforge.OriginError](refused.err)
	if !found {
		return clitext.Params{clitext.ParamPath: ""}, nil
	}
	return clitext.Params{clitext.ParamPath: origin.Dir}, nil
}

func gitCode(_ commands, refused refusal) (clitext.Params, error) {
	failed, _ := errors.AsType[checkout.FailedError](refused.err)
	return clitext.Params{clitext.ParamCode: failed.Code}, nil
}

func detail(refused refusal) error {
	known, found := errors.AsType[*sessionforge.RefusalError](refused.err)
	if !found || known.Detail == nil {
		return refused.err
	}
	return known.Detail
}

func originReason(refused refusal) error {
	origin, _ := errors.AsType[*sessionforge.OriginError](refused.err)
	return detailError(origin.Reason())
}

func gitReason(refused refusal) error { return checkout.Reason(refused.err) }

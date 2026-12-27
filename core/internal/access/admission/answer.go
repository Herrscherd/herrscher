package admission

import (
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const (
	paramValue  = "value"
	paramAlways = "always"
	paramID     = "id"
	approvePath = 2
)

func (g *Gate) isPick(value string) bool {
	return approvalview.IsPick(value) || g.Questions.IsPick(value)
}

func (g *Gate) answersPlainChoice(principal authz.Principal, args []string) bool {
	if !actsForSomeone(principal) || strings.HasPrefix(principal.ID, authz.DevicePrefix) || principal.OnlyClaimed() {
		return false
	}
	path, input, mounted := g.Commands.Index().Resolve(args)
	return mounted && g.isPlainChoice(path, input) && g.GuestMayReach(g.sessionNamed(path, input))
}

func (g *Gate) refuseUnsafeAnswer(call Call, holder authz.Holder) error {
	if call.Principal.ID == authz.LocalPrincipal || len(call.Path) != approvePath {
		return nil
	}
	requestID, scope, answers, err := g.answeredApproval(call)
	if err != nil || !answers {
		return err
	}
	answerer := approval.Answerer{Holder: holder, Person: g.People.Acting(call.Principal)}
	if (scope == approvaldesk.ForSession || scope == approvaldesk.Always) && !answerer.Stands() {
		return ErrScopedAnswerRole
	}
	if g.Waiting == nil {
		return nil
	}
	waiting, found := g.Waiting.Find(requestID)
	if !found {
		return nil
	}
	if !answerer.Suffices(waiting.Request, g.Commands.Index()) {
		return ErrHumanAnswerRole
	}
	if !answerer.IsAsked(waiting.Request) {
		return &PersonError{Person: waiting.Request.Person}
	}
	return nil
}

func (g *Gate) answeredApproval(call Call) (string, approvaldesk.Scope, bool, error) {
	facts, answers := g.answeringLeaf(call.Path)
	switch {
	case !answers:
		return "", 0, false, nil
	case declaresParam(facts, paramValue):
		requestID, answer, ok := approvalview.ParsePick(call.Input.Get(paramValue))
		return requestID, answer.Scope, ok, nil
	case declaresParam(facts, paramAlways):
		requestID, scope, err := approvalview.AllowOperands(call.Input)
		return requestID, scope, err == nil, err
	}
	return cli.FirstOperand(call.Input.Get(paramID), call.Input.Rest), approvaldesk.Refused, true, nil
}

func (g *Gate) answersQuestion(call Call) bool {
	questionID, answers := g.answeredQuestion(call)
	return answers && g.Questions.Asked(questionID)
}

func (g *Gate) answeredQuestion(call Call) (string, bool) {
	facts, answers := g.answeringLeaf(call.Path)
	switch {
	case !answers:
		return "", false
	case declaresParam(facts, paramValue):
		return g.Questions.Picked(call.Input.Get(paramValue))
	case declaresParam(facts, paramAlways):
		questionID, _, err := approvalview.AllowOperands(call.Input)
		return questionID, err == nil
	}
	return cli.FirstOperand(call.Input.Get(paramID), call.Input.Rest), true
}

func (g *Gate) answeringLeaf(path []string) (contracts.Facts, bool) {
	facts, mounted := g.Commands.Index().Mounted(path)
	return facts, mounted && facts.Answers
}

func declaresParam(facts contracts.Facts, name string) bool {
	return slices.ContainsFunc(facts.Params, func(param contracts.Param) bool { return param.Name == name })
}

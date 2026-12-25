package approval

import "github.com/Herrscherd/herrscher/core/internal/authz"

// Answerer is someone who answers requests: what they hold, and the person they are when that is known.
type Answerer struct {
	Holder authz.Holder
	Person string
}

// Stands reports whether the answerer holds a role that answers requests, and gives answers that outlive one call.
func (a Answerer) Stands() bool {
	return a.owns() || a.Holder == authz.Human(authz.RoleOperator)
}

// Suffices reports whether the role of the answerer is enough for request, since the owner alone answers one that only a human may decide.
func (a Answerer) Suffices(request Request, tree Tree) bool {
	return a.owns() || !RequiresHuman(request, tree)
}

// IsAsked reports whether request may be answered by this person: it names nobody, it names them, or they are the owner.
func (a Answerer) IsAsked(request Request) bool {
	return a.owns() || request.Person == "" || a.Person == request.Person
}

// MayAnswer reports whether the answerer may answer request in every respect.
func (a Answerer) MayAnswer(request Request, tree Tree) bool {
	return a.Stands() && a.Suffices(request, tree) && a.IsAsked(request)
}

func (a Answerer) owns() bool {
	return a.Holder == authz.Human(authz.RoleOwner)
}

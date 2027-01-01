package accessview

import (
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

// Approvers lists the people holding an identity who may answer requests, with the holder their identities give them.
func (p People) Approvers() ([]authz.Approver, error) {
	if p.store == nil {
		return []authz.Approver{}, nil
	}
	assignments, err := p.Assignments()
	if err != nil {
		return nil, err
	}
	people := p.store.SnapshotPeople()
	approvers := make([]authz.Approver, 0, len(people))
	for index := range people {
		person := &people[index]
		if len(person.Identities) == 0 {
			continue
		}
		approver := authz.Approver{Person: person.ID, Name: nameOf(person), Holder: holderOfPerson(person, assignments)}
		if (approval.Answerer{Holder: approver.Holder, Person: approver.Person}).Stands() {
			approvers = append(approvers, approver)
		}
	}
	return approvers, nil
}

func nameOf(person *organisation.Person) string {
	if person.Name != "" {
		return person.Name
	}
	return person.ID
}

func holderOfPerson(person *organisation.Person, assignments map[string]authz.Holder) authz.Holder {
	if person.ID == authz.LocalPersonID {
		return authz.Human(authz.RoleOwner)
	}
	holder := authz.Human(authz.RoleNone)
	for _, identity := range person.Identities {
		candidate := authz.HolderOf(authz.Principal{ID: identity}, assignments)
		if candidate == authz.Human(authz.RoleOwner) {
			return candidate
		}
		if candidate == authz.Human(authz.RoleOperator) {
			holder = candidate
		}
	}
	return holder
}

package connection

import "slices"

// Holdings is what each person holds: the connections marked, the default of an owner for a type, the right of a person on a connection, and the organisations that own connections on behalf of a person.
type Holdings interface {
	SnapshotConnectionMarks() []Mark
	DefaultConnection(owner, connectionType string, live map[string]bool) string
	RightOn(connID, person string) Right
	OrgOwnersOf(person string) []string
}

// Choose picks the live connection of a type a person runs on: the default they set, then one shared with them, then one of their organisations. It returns an empty identifier when there is none.
func Choose(holdings Holdings, person, connectionType string, live map[string]bool) string {
	if connID := holdings.DefaultConnection(person, connectionType, live); connID != "" {
		return connID
	}
	if connID := sharedWith(holdings, person, connectionType, live); connID != "" {
		return connID
	}
	for _, owner := range holdings.OrgOwnersOf(person) {
		if connID := ownedByOrg(holdings, owner, connectionType, live); connID != "" {
			return connID
		}
	}
	return ""
}

// ChooseDeclared picks among the connections declared by hand only, without reading any other store.
func ChooseDeclared(holdings Holdings, person, connectionType string) string {
	declared := make(map[string]bool)
	for _, mark := range holdings.SnapshotConnectionMarks() {
		if mark.Declared {
			declared[mark.ID] = true
		}
	}
	return Choose(holdings, person, connectionType, declared)
}

func sharedWith(holdings Holdings, person, connectionType string, live map[string]bool) string {
	return firstMark(holdings, func(mark Mark) bool {
		return mark.Type == connectionType && live[mark.ID] && holdings.RightOn(mark.ID, person).Shared
	})
}

func ownedByOrg(holdings Holdings, owner, connectionType string, live map[string]bool) string {
	if connID := holdings.DefaultConnection(owner, connectionType, live); connID != "" {
		return connID
	}
	return firstMark(holdings, func(mark Mark) bool {
		return mark.Owner == owner && mark.Type == connectionType && live[mark.ID]
	})
}

func firstMark(holdings Holdings, accepts func(Mark) bool) string {
	marks := holdings.SnapshotConnectionMarks()
	idx := slices.IndexFunc(marks, accepts)
	if idx < 0 {
		return ""
	}
	return marks[idx].ID
}

package tui

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func actionSet(actions []keyAction) map[keyAction]bool {
	set := make(map[keyAction]bool, len(actions))
	for _, action := range actions {
		set[action] = true
	}
	return set
}

func notYetActionNames(line string) []keyAction {
	var names []keyAction
	for _, match := range regexp.MustCompile("`([a-zA-Z]+:[a-zA-Z]+)`").FindAllStringSubmatch(line, -1) {
		names = append(names, keyAction(match[1]))
	}
	return names
}

func notYetSectionLines(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "terminal-ui.md"))
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	inSection := false
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "### Not yet" {
			inSection = true
			continue
		}
		if !inSection {
			continue
		}
		if strings.HasPrefix(line, "#") {
			break
		}
		lines = append(lines, line)
	}
	return lines
}

func notYetSection(t *testing.T) ([]keyAction, []keyAction) {
	t.Helper()
	var table, all []keyAction
	for _, line := range notYetSectionLines(t) {
		names := notYetActionNames(line)
		if strings.HasPrefix(line, "|") {
			table = append(table, names...)
		}
		all = append(all, names...)
	}
	return table, all
}

func TestNotYetNamesTheKeysThatHaveNoEffect(t *testing.T) {
	var table []string
	for _, line := range notYetSectionLines(t) {
		if strings.HasPrefix(line, "|") {
			table = append(table, line)
		}
	}
	for _, key := range []string{"⌃X ⌃A", "⌃X ⇥", "⌃⇧B", "⌃]", "⌥P", "⌥O", "⌥W", "⌘K"} {
		if !slices.ContainsFunc(table, func(row string) bool { return strings.Contains(row, "`"+key+"`") }) {
			t.Errorf("the Not yet table must name the key %s", key)
		}
	}
}

func TestNotYetTableListsTheFourteenSilentActions(t *testing.T) {
	table, _ := notYetSection(t)
	want := defaultsWithoutEffect()
	if len(table) != len(want) || !maps.Equal(actionSet(table), actionSet(want)) {
		t.Fatalf("the Not yet table must list exactly defaultsWithoutEffect: got %v, want %v", table, want)
	}
}

func TestNotYetListsNoActionThatRuns(t *testing.T) {
	tables, err := newDispatchTables()
	if err != nil {
		t.Fatal(err)
	}
	handled := actionSet(boundActions(tables))
	_, listed := notYetSection(t)
	if len(listed) != len(actionSet(listed)) {
		t.Fatal("the Not yet list repeats an action name")
	}
	for _, action := range listed {
		if handled[action] {
			t.Errorf("the Not yet list names %s, which runs", action)
		}
	}
}

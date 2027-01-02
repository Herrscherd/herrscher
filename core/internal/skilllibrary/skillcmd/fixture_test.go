package skillcmd

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/skillopening"
	"github.com/Herrscherd/herrscher/core/skills"
)

const (
	local       = authz.LocalPrincipal
	alice       = "chat:a"
	bob         = "chat:b"
	carol       = "chat:c"
	aliceOwner  = "person-chat:a"
	bobOwner    = "person-chat:b"
	carolOwner  = "person-chat:c"
	leadSession = authz.SessionPrefix + "lead"
	opsSession  = authz.SessionPrefix + "ops"
	acme        = "acme"
	benchHost   = "daemon-host"
)

type circle struct {
	writers []string
	readers []string
}

type circles map[skilllibrary.Owner]circle

func (c circles) Reads(actor authz.Actor, owner skilllibrary.Owner) bool {
	return c.Writes(actor, owner) || slices.Contains(c[owner].readers, actor.Person)
}

func (c circles) Writes(actor authz.Actor, owner skilllibrary.Owner) bool {
	return slices.Contains(c[owner].writers, actor.Person)
}

type projects []string

func projectID(name string) string {
	return "id-" + name
}

func (p projects) ProjectID(name string) (string, bool) {
	return projectID(name), slices.Contains(p, name)
}

func (p projects) ProjectName(id string) (string, bool) {
	name := strings.TrimPrefix(id, projectID(""))
	return name, slices.Contains(p, name)
}

type uses struct {
	byDefault map[string]skilllibrary.Activation
	byAgent   map[string]map[string]skilllibrary.Activation
}

func (u uses) SkillAgentUseHas(agent, name string) bool {
	_, held := u.byAgent[agent][name]
	return held
}

func (u uses) SkillDefaultUseHas(name string) bool {
	_, held := u.byDefault[name]
	return held
}

func (u uses) SetSkillAgentUse(agent string, activation skilllibrary.Activation, use bool) (bool, error) {
	kept := u.byAgent[agent]
	if kept == nil {
		kept = make(map[string]skilllibrary.Activation)
		u.byAgent[agent] = kept
	}
	turn(kept, activation, use)
	return !use && len(kept) == 0, nil
}

func (u uses) SetSkillDefaultUse(activation skilllibrary.Activation, use bool) error {
	turn(u.byDefault, activation, use)
	return nil
}

func (u uses) SkillUsesAll() map[string][]skilllibrary.SkillUse {
	byName := make(map[string][]skilllibrary.SkillUse)
	for agent, kept := range u.byAgent {
		for name, activation := range kept {
			byName[name] = append(byName[name], skilllibrary.SkillUse{Agent: agent, Condition: activation.Condition})
		}
	}
	for name, activation := range u.byDefault {
		byName[name] = append(byName[name], skilllibrary.SkillUse{Condition: activation.Condition})
	}
	return byName
}

func turn(kept map[string]skilllibrary.Activation, activation skilllibrary.Activation, use bool) {
	if use {
		kept[activation.Name] = activation
		return
	}
	delete(kept, activation.Name)
}

type agents []string

func (a agents) Has(name string) bool {
	return slices.Contains(a, name)
}

type sessions struct {
	byName map[string]skilllibrary.SessionSkills
	agents map[string]string
	err    error
}

func (s *sessions) AgentOf(name string) (string, error) {
	return s.agents[name], s.err
}

func (s *sessions) SessionSkills(name string) (skilllibrary.SessionSkills, bool, error) {
	found, known := s.byName[name]
	return found, known, s.err
}

type memoryVerbs struct {
	memory.Memory

	nodes     map[string]memory.Node
	recallErr error
}

func (m memoryVerbs) Recall(_ context.Context, key string, _ int) (memory.Subgraph, error) {
	if m.recallErr != nil {
		return memory.Subgraph{}, m.recallErr
	}
	node, known := m.nodes[key]
	if !known {
		return memory.Subgraph{}, fmt.Errorf("no node at key %q: %w", key, fs.ErrNotExist)
	}
	return memory.Subgraph{Root: node}, nil
}

func (m memoryVerbs) Search(context.Context, memory.Query) ([]memory.Node, error) {
	found := make([]memory.Node, 0, len(m.nodes))
	for _, node := range m.nodes {
		found = append(found, node)
	}
	slices.SortFunc(found, func(left, right memory.Node) int {
		return cmp.Compare(left.Key, right.Key)
	})
	return found, nil
}

func holding(nodes ...memory.Node) memoryVerbs {
	kept := make(map[string]memory.Node, len(nodes))
	for _, node := range nodes {
		kept[node.Key] = node
	}
	return memoryVerbs{nodes: kept}
}

type bench struct {
	root           string
	home           string
	registry       *cli.Registry
	library        *skilllibrary.Library
	circles        circles
	projects       projects
	uses           uses
	sessions       *sessions
	memory         memoryVerbs
	settings       Settings
	openings       []skillopening.Opening
	unreadableDays []string
	budgets        map[string]skills.Budget
	budgetErrs     map[string]error
	now            time.Time
	hostErr        error
	folders        []ProjectFolder
	engines        []AgentEngine
}

func (b *bench) ProjectID(name string) (string, bool) {
	return b.projects.ProjectID(name)
}

func (b *bench) ProjectName(id string) (string, bool) {
	return b.projects.ProjectName(id)
}

func newBench(t *testing.T) *bench {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := filepath.Join(t.TempDir(), "skill-library")
	b := &bench{
		root:       root,
		home:       home,
		registry:   cli.NewRegistry(clitext.NewMessages()),
		library:    skilllibrary.Open(root, nil),
		circles:    make(circles),
		uses:       uses{byDefault: make(map[string]skilllibrary.Activation), byAgent: make(map[string]map[string]skilllibrary.Activation)},
		sessions:   &sessions{byName: make(map[string]skilllibrary.SessionSkills)},
		memory:     holding(),
		settings:   Settings{Offered: true},
		budgets:    make(map[string]skills.Budget),
		budgetErrs: make(map[string]error),
		now:        time.Date(2026, time.December, 26, 12, 0, 0, 0, time.UTC),
	}
	family, err := Family(Needs{
		Messages: clitext.NewMessages(),
		Language: func() i18n.Language { return i18n.English },
		Desk: skilllibrary.NewDesk(skilllibrary.Needs{
			Library: b.library,
			Circles: b.circles,
			Uses:    b.uses,
			Agents:  agents{"writer"},
		}),
		Acting: acting,
		Lend: func(_ context.Context, use func(memory.Memory) (contracts.Result, error)) (contracts.Result, error) {
			return use(b.memory)
		},
		Settings: func() Settings { return b.settings },
		Projects: b,
		Sessions: b.sessions,
		Openings: b.openingsBetween,
		Budgets:  func(agent string) (skills.Budget, error) { return b.budgets[agent], b.budgetErrs[agent] },
		Clock:    func() time.Time { return b.now },
		Hostname: func() (string, error) { return benchHost, b.hostErr },
		Folders:  func() []ProjectFolder { return b.folders },
		Engines:  func() []AgentEngine { return b.engines },
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.registry.MountNative(family); err != nil {
		t.Fatal(err)
	}
	return b
}

func (b *bench) openingsBetween(since, now time.Time) ([]skillopening.Opening, []string, error) {
	var found []skillopening.Opening
	for _, opening := range b.openings {
		if !opening.Time.Before(since) && !opening.Time.After(now) {
			found = append(found, opening)
		}
	}
	return found, b.unreadableDays, nil
}

func acting(ctx context.Context) (authz.Actor, error) {
	people := map[string]string{
		local:       authz.LocalPersonID,
		opsSession:  authz.LocalPersonID,
		leadSession: aliceOwner,
		alice:       aliceOwner,
		bob:         bobOwner,
		carol:       carolOwner,
	}
	id := authz.PrincipalFrom(ctx).ID
	return authz.Actor{Principal: id, Person: people[id]}, nil
}

func calledBy(ctx context.Context, principal string) context.Context {
	if session, inSession := strings.CutPrefix(principal, authz.SessionPrefix); inSession {
		return authz.WithPrincipal(ctx, authz.SessionPrincipal(session))
	}
	return authz.WithPrincipal(ctx, authz.Principal{ID: principal})
}

func (b *bench) run(t *testing.T, principal, verb string, args ...string) (string, error) {
	t.Helper()
	argv := append([]string{FamilyName, verb}, args...)
	result, err := b.registry.Dispatch(calledBy(t.Context(), principal), argv)
	return cli.Render(clitext.NewMessages(), result, err, b.registry.WantsJSON(argv), i18n.English)
}

func (b *bench) mustRun(t *testing.T, principal, verb string, args ...string) string {
	t.Helper()
	text, err := b.run(t, principal, verb, args...)
	if err != nil {
		t.Fatalf("%s %v as %s: %v", verb, args, principal, err)
	}
	return text
}

func (b *bench) mustRunJSON(t *testing.T, principal, verb string, args ...string) string {
	t.Helper()
	return b.mustRun(t, principal, verb, append(args, "--json")...)
}

func (b *bench) decode(t *testing.T, into any, principal, verb string, args ...string) {
	t.Helper()
	encoded := b.mustRunJSON(t, principal, verb, args...)
	if err := json.Unmarshal([]byte(encoded), into); err != nil {
		t.Fatalf("%s does not decode: %v", encoded, err)
	}
}

func (b *bench) rows(t *testing.T, principal string, args ...string) []row {
	t.Helper()
	var rows []row
	b.decode(t, &rows, principal, "list", args...)
	return rows
}

func (b *bench) org(t *testing.T, name string, people circle) {
	t.Helper()
	b.circles[owner(t, skilllibrary.OwnerOrg, name)] = people
}

func (b *bench) project(t *testing.T, name string, people circle) {
	t.Helper()
	b.projects = append(b.projects, name)
	b.circles[owner(t, skilllibrary.OwnerProject, projectID(name))] = people
}

func owner(t *testing.T, kind skilllibrary.OwnerKind, id string) skilllibrary.Owner {
	t.Helper()
	made, err := skilllibrary.NewOwner(kind, id)
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func (b *bench) ship(t *testing.T, name string) {
	t.Helper()
	author, err := skilllibrary.NewAuthor(aliceOwner)
	if err != nil {
		t.Fatal(err)
	}
	spec := skilllibrary.Spec{Name: name, Owner: owner(t, skilllibrary.OwnerPerson, aliceOwner), Source: skilllibrary.SourcePlugin}
	folder := t.TempDir()
	writeFile(t, filepath.Join(folder, skilllibrary.MarkdownFile), markdown(name, "shipped"), 0o600)
	if _, _, err := b.library.Create(t.Context(), spec, author, os.DirFS(folder), "", nil); err != nil {
		t.Fatal(err)
	}
}

func (b *bench) install(t *testing.T, name, text string) string {
	t.Helper()
	folder := filepath.Join(b.home, filepath.FromSlash(backendfixture.SkillsDir), name)
	writeFile(t, filepath.Join(folder, skilllibrary.MarkdownFile), text, 0o600)
	return folder
}

func (b *bench) corruptRecord(t *testing.T, name string) {
	t.Helper()
	writeFile(t, b.record(name), "{", 0o600)
}

func (b *bench) replaceRecordByFolder(t *testing.T, name string) {
	t.Helper()
	if err := os.Remove(b.record(name)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(b.record(name), 0o700); err != nil {
		t.Fatal(err)
	}
}

func (b *bench) record(name string) string {
	return filepath.Join(b.root, name, "skill.json")
}

func (b *bench) loseContent(t *testing.T, name string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(b.root, name, "versions", "1")); err != nil {
		t.Fatal(err)
	}
}

func markdown(name, text string) string {
	return "---\nname: " + name + "\ndescription: a test skill\n---\n" + text
}

func writeFile(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

func snapshot(t *testing.T, folder string) map[string]string {
	t.Helper()
	entries := make(map[string]string)
	err := filepath.WalkDir(folder, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(folder, path)
		if err != nil {
			return err
		}
		entries[rel], err = snapshotEntry(path)
		return err
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return entries
}

func snapshotEntry(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	var held string
	switch {
	case info.Mode().IsRegular():
		payload, readErr := os.ReadFile(path)
		if readErr != nil {
			return "", readErr
		}
		held = string(payload)
	case info.Mode()&fs.ModeSymlink != 0:
		if held, err = os.Readlink(path); err != nil {
			return "", err
		}
	}
	return info.Mode().String() + "|" + held, nil
}

func lists(rows []row, name string) bool {
	return slices.ContainsFunc(rows, func(listed row) bool { return listed.Name == name })
}

func rowNamed(t *testing.T, rows []row, name string) row {
	t.Helper()
	at := slices.IndexFunc(rows, func(listed row) bool { return listed.Name == name })
	if at < 0 {
		t.Fatalf("the skill list %+v has no row named %q", rows, name)
	}
	return rows[at]
}

func assertPrintable(t *testing.T, what, text string) {
	t.Helper()
	if strings.ContainsAny(text, "\x1b\r") {
		t.Fatalf("%s = %q, a raw escape or carriage return reached the terminal", what, text)
	}
}

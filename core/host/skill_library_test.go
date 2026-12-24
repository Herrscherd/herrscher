package host

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
)

const (
	skillTestAlice      = "chat:a"
	skillTestBob        = "chat:b"
	skillTestCarol      = "chat:c"
	skillTestAliceOwner = "person-chat:a"
	skillTestBobOwner   = "person-chat:b"
	skillTestCarolOwner = "person-chat:c"
	skillTestOrg        = "acme"
)

func skillTestStore(t *testing.T) *state.State {
	t.Helper()
	return authzState(t, nil, map[string]string{skillTestAlice: "member", skillTestBob: "member", skillTestCarol: "member"})
}

func skillTestHub(t *testing.T, st *state.State) *hub {
	t.Helper()
	lang := func() i18n.Language { return i18n.English }
	verbs, err := skillLibraryCommands(newHostMessages(), clitext.NewMessages(), lang, st)
	if err != nil {
		t.Fatal(err)
	}
	node, err := skillFamilyNode(newHostMessages(), clitext.NewMessages(), lang, st, verbs...)
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountNative(reg, node); err != nil {
		t.Fatal(err)
	}
	return testHub(t, &hub{messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})
}

func skillTestRun(t *testing.T, h *hub, principal string, args ...string) (string, error) {
	t.Helper()
	ctx := principalCtx(t, principal)
	if _, err := h.authorize(ctx, args); err != nil {
		return "", err
	}
	result, err := h.reg.Dispatch(ctx, args)
	if err != nil {
		return "", err
	}
	text, ok := result.Data().(string)
	if !ok {
		t.Fatalf("the skill result is %T, not text", result.Data())
	}
	return text, nil
}

func skillTestBody(name, text string) string {
	return "---\nname: " + name + "\ndescription: a test skill\n---\n" + text
}

func skillTestMustRun(t *testing.T, h *hub, principal string, args ...string) string {
	t.Helper()
	text, err := skillTestRun(t, h, principal, args...)
	if err != nil {
		t.Fatalf("%v as %s: %v", args, principal, err)
	}
	return text
}

func skillTestTree(t *testing.T, st *state.State) []string {
	t.Helper()
	var entries []string
	root := skillLibraryRoot(st.Path())
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		entries = append(entries, rel+" "+info.Mode().String())
		if !entry.IsDir() {
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			entries = append(entries, string(body))
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return entries
}

func skillTestJoinOrg(t *testing.T, st *state.State, person string) {
	t.Helper()
	token := "token-" + person
	if err := st.IssueInvite(skillTestOrg, state.OrgRoleMember, skillTestAliceOwner, state.InviteDigest(token), time.Now().Add(time.Hour), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(state.InviteDigest(token), person, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func skillTestLocal() state.Actor {
	return state.Actor{Principal: authz.LocalPrincipal, Person: state.LocalPersonID}
}

func TestASkillCreatedFromBodyIsShownToItsOwner(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "write things down"))
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "show", "notes")
	for _, want := range []string{"notes", "version 1", "a test skill", "write things down"} {
		if !strings.Contains(text, want) {
			t.Fatalf("show = %q, want it to contain %q", text, want)
		}
	}
}

func TestAStrangerSeesAPrivateSkillAsAnUnknownOne(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "private"))
	_, hidden := skillTestRun(t, h, skillTestBob, "skill", "show", "notes")
	_, missing := skillTestRun(t, h, skillTestBob, "skill", "show", "ghost")
	if hidden == nil || missing == nil {
		t.Fatalf("hidden = %v, missing = %v: both must be refused", hidden, missing)
	}
	if strings.ReplaceAll(hidden.Error(), "notes", "ghost") != missing.Error() {
		t.Fatalf("hidden skill error %q differs from unknown skill error %q", hidden, missing)
	}
	_, versions := skillTestRun(t, h, skillTestBob, "skill", "versions", "notes")
	if versions == nil {
		t.Fatal("versions of a hidden skill were listed")
	}
}

func TestAStrangerCannotWriteAPrivateSkill(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	if _, err := skillTestRun(t, h, skillTestBob, "skill", "edit", "notes", "--body="+skillTestBody("notes", "two")); err == nil {
		t.Fatal("a stranger edited a private skill")
	}
	if _, err := skillTestRun(t, h, skillTestBob, "skill", "revert", "notes", "--to", "1"); err == nil {
		t.Fatal("a stranger reverted a private skill")
	}
	if _, err := skillTestRun(t, h, skillTestBob, "skill", "share", "notes", "--owner", "me"); err == nil {
		t.Fatal("a stranger shared a private skill")
	}
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "versions", "notes")
	if strings.Count(text, "version") != 1 {
		t.Fatalf("versions = %q, want only version 1", text)
	}
}

func TestAnEditMakesAVersionAndExpectRefusesAMovedSkill(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "edit", "notes", "--body="+skillTestBody("notes", "two"), "--expect", "1")
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "edit", "notes", "--body="+skillTestBody("notes", "three"), "--expect", "1"); err == nil {
		t.Fatal("an edit expecting version 1 ran on version 2")
	}
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "show", "notes")
	if !strings.Contains(text, "version 2") || !strings.Contains(text, "two") {
		t.Fatalf("show after edit = %q, want version 2 with the new body", text)
	}
}

func TestARevertBringsBackAnOlderVersionAsANewOne(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "edit", "notes", "--body="+skillTestBody("notes", "two"))
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "revert", "notes", "--to", "1")
	if !strings.Contains(text, "version 3") {
		t.Fatalf("revert reply = %q, want version 3", text)
	}
	content, err := skilllibrary.Open(skillLibraryRoot(st.Path()), nil).OpenVersion("notes", 3)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { logCleanup(content.Close()) }()
	body, err := fs.ReadFile(content.FS(), skillMarkdownFile)
	if err != nil || !strings.HasSuffix(string(body), "one") {
		t.Fatalf("version 3 body = %q (%v), want the content of version 1", body, err)
	}
}

func TestAnOrgMemberReadsAnOrgSkillAndOnlyAnAdminWritesIt(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	skillTestJoinOrg(t, st, skillTestBobOwner)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "shared"))
	skillTestMustRun(t, h, skillTestBob, "skill", "show", "team")
	if _, err := skillTestRun(t, h, skillTestBob, "skill", "edit", "team", "--body="+skillTestBody("team", "bob"), "--expect", "1"); err == nil {
		t.Fatal("an org member edited the org skill")
	}
	skillTestMustRun(t, h, skillTestAlice, "skill", "edit", "team", "--body="+skillTestBody("team", "alice"), "--expect", "1")
}

func TestAProjectReaderSeesButCannotWriteAndAWriterCan(t *testing.T) {
	st := skillTestStore(t)
	if err := st.AddProject(state.Project{Name: "atlas"}); err != nil {
		t.Fatal(err)
	}
	local := skillTestLocal()
	for person, role := range map[string]state.ProjectRole{skillTestAliceOwner: state.ProjectRoleWrite, skillTestBobOwner: state.ProjectRoleRead, skillTestCarolOwner: state.ProjectRoleWrite} {
		if err := st.AddProjectMember("atlas", person, role, local, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "plan", "--owner", "project:atlas", "--body="+skillTestBody("plan", "one"))
	skillTestMustRun(t, h, skillTestBob, "skill", "show", "plan")
	if _, err := skillTestRun(t, h, skillTestBob, "skill", "edit", "plan", "--body="+skillTestBody("plan", "bob"), "--expect", "1"); err == nil {
		t.Fatal("a project reader edited the project skill")
	}
	skillTestMustRun(t, h, skillTestCarol, "skill", "edit", "plan", "--body="+skillTestBody("plan", "carol"), "--expect", "1")
}

func TestAPluginSkillIsReadOnly(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	author, err := skilllibrary.NewAuthor(skillTestAliceOwner)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := skilllibrary.NewOwner(skilllibrary.OwnerPerson, skillTestAliceOwner)
	if err != nil {
		t.Fatal(err)
	}
	spec := skilllibrary.Spec{Name: "core", Owner: owner, Source: skilllibrary.SourcePlugin}
	content := skillTestContent(t, skillTestBody("core", "shipped"))
	if _, _, err := skilllibrary.Open(skillLibraryRoot(st.Path()), nil).Create(t.Context(), spec, author, content, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "edit", "core", "--body="+skillTestBody("core", "mine"), "--expect", "1"); err == nil {
		t.Fatal("a plugin skill was edited")
	}
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "show", "core")
	if !strings.Contains(text, "plugin") {
		t.Fatalf("show = %q, want the plugin source", text)
	}
}

func skillTestContent(t *testing.T, body string) fs.FS {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, skillMarkdownFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return os.DirFS(dir)
}

func TestARefusedWriteLeavesNoTrace(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	before := skillTestTree(t, st)
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "create", "broken", "--body=no frontmatter at all"); err == nil {
		t.Fatal("a refused create succeeded")
	}
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "edit", "notes", "--body=still no frontmatter", "--expect", "1"); err == nil {
		t.Fatal("a refused edit succeeded")
	}
	if after := skillTestTree(t, st); strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatalf("a refused write changed the library:\nbefore %q\nafter %q", before, after)
	}
}

func TestAShareNeedsTheRightOnBothOwners(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	skillTestJoinOrg(t, st, skillTestBobOwner)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "share", "notes", "--owner", "org:"+skillTestOrg); err != nil {
		t.Fatalf("an org admin could not share into the org: %v", err)
	}
	if _, err := skillTestRun(t, h, skillTestBob, "skill", "share", "notes", "--owner", "me"); err == nil {
		t.Fatal("a plain org member took an org skill out of the org")
	}
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "show", "notes")
	if !strings.Contains(text, "org:"+skillTestOrg) {
		t.Fatalf("show = %q, want the org owner", text)
	}
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "share", "notes", "--owner", "project:ghost"); err == nil {
		t.Fatal("a share to an unknown project succeeded")
	}
}

func TestAShareIntoAnOrgNeedsTheAdminRightThere(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg("other", skillTestBobOwner); err != nil {
		t.Fatal(err)
	}
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "share", "notes", "--owner", "org:other"); err == nil {
		t.Fatal("a caller who is not an admin of the target organisation shared a skill into it")
	}
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "show", "notes")
	if !strings.Contains(text, "person-chat:a") {
		t.Fatalf("show = %q, want the owner unchanged after a refused share", text)
	}
}

func TestAMemberRemovedFromTheOrgNoLongerSeesItsSkill(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	skillTestJoinOrg(t, st, skillTestBobOwner)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "shared"))
	skillTestMustRun(t, h, skillTestBob, "skill", "show", "team")
	if err := st.RemoveOrgMember(skillTestOrg, skillTestBobOwner); err != nil {
		t.Fatal(err)
	}
	if _, err := skillTestRun(t, h, skillTestBob, "skill", "show", "team"); err == nil {
		t.Fatal("a removed member still reads the org skill")
	}
}

func TestAWriterLosesTheRightOnceTheSkillIsShared(t *testing.T) {
	st := skillTestStore(t)
	if err := st.AddProject(state.Project{Name: "atlas"}); err != nil {
		t.Fatal(err)
	}
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "share", "notes", "--owner", "project:atlas")
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "edit", "notes", "--body="+skillTestBody("notes", "two"), "--expect", "2"); err == nil {
		t.Fatal("the former owner still edited the skill after it was shared")
	}
}

func TestFromIsRefusedToANonLocalPerson(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, skillMarkdownFile), []byte(skillTestBody("disk", "x")), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "create", "disk", "--from", dir); err == nil {
		t.Fatal("a non-local person read the daemon disk with --from")
	}
}

func TestFromRoundTripsTheBytesOfTheFolder(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	dir := t.TempDir()
	script := []byte("#!/bin/sh\necho hi\n")
	if err := os.WriteFile(filepath.Join(dir, skillMarkdownFile), []byte(skillTestBody("disk", "x")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "scripts"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scripts", "run.sh"), script, 0o700); err != nil {
		t.Fatal(err)
	}
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "create", "disk", "--from", dir)
	content, err := skilllibrary.Open(skillLibraryRoot(st.Path()), nil).OpenVersion("disk", 1)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { logCleanup(content.Close()) }()
	got, err := fs.ReadFile(content.FS(), "scripts/run.sh")
	if err != nil || !bytes.Equal(got, script) {
		t.Fatalf("round trip script = %q (%v), want %q", got, err, script)
	}
}

func TestFromRefusesASymlinkLeavingTheFolder(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, skillMarkdownFile), []byte(skillTestBody("link", "x")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "leak.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "create", "link", "--from", dir); err == nil {
		t.Fatal("a symbolic link leaving the folder was copied into the library")
	}
}

func TestASessionNeverWritesAndReadsOnlyWhatItsPersonSees(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	ctx := withSessionPrincipal(context.Background(), "s1")
	if _, err := h.authorize(ctx, []string{"skill", "create", "other", "--body=" + skillTestBody("other", "x")}); err == nil {
		t.Fatal("a session may create a skill")
	}
	if _, err := h.authorize(ctx, []string{"skill", "edit", "notes", "--body=x"}); err == nil {
		t.Fatal("a session may edit a skill")
	}
	if _, err := h.authorize(ctx, []string{"skill", "revert", "notes", "--to", "1"}); err == nil {
		t.Fatal("a session may revert a skill")
	}
	if _, err := h.authorize(ctx, []string{"skill", "share", "notes", "--owner", "me"}); err == nil {
		t.Fatal("a session may share a skill")
	}
}

func TestTheSkillListShowsLibraryRowsOnlyToTheirViewers(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	if !skillTestListHas(t, st, skillTestAlice, "notes") {
		t.Fatal("the owner's skill list hides its library skill")
	}
	if skillTestListHas(t, st, skillTestBob, "notes") {
		t.Fatal("a stranger's skill list shows a private library skill")
	}
}

func skillTestListHas(t *testing.T, st *state.State, principal, name string) bool {
	t.Helper()
	ctx := principalCtx(t, principal)
	memory := &fakeMemory{nodes: make(map[string]contracts.Node)}
	result, err := skillListingResult(ctx, clitext.NewMessages(), i18n.English, memory, contracts.Input{}, st)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := json.Marshal(result.Data())
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(string(rows), `"name":"`+name+`"`)
}

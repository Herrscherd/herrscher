package skillcmd

import (
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func TestASkillCreatedFromBodyIsShownToItsOwner(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "write things down"))
	text := b.mustRun(t, alice, "show", "notes")
	for _, want := range []string{"notes", "version 1", "a test skill", "write things down"} {
		if !strings.Contains(text, want) {
			t.Fatalf("show = %q, want it to contain %q", text, want)
		}
	}
}

func TestAStrangerSeesAPrivateSkillAsAnUnknownOne(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "private"))
	_, hidden := b.run(t, bob, "show", "notes")
	_, missing := b.run(t, bob, "show", "ghost")
	if hidden == nil || missing == nil {
		t.Fatalf("hidden = %v, missing = %v: both must be refused", hidden, missing)
	}
	if strings.ReplaceAll(hidden.Error(), "notes", "ghost") != missing.Error() {
		t.Fatalf("hidden skill error %q differs from unknown skill error %q", hidden, missing)
	}
	_, versions := b.run(t, bob, "versions", "notes")
	if versions == nil {
		t.Fatal("versions of a hidden skill were listed")
	}
}

func TestAStrangerCannotWriteAPrivateSkill(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	if _, err := b.run(t, bob, "edit", "notes", "--body="+markdown("notes", "two")); err == nil {
		t.Fatal("a stranger edited a private skill")
	}
	if _, err := b.run(t, bob, "revert", "notes", "--to", "1"); err == nil {
		t.Fatal("a stranger reverted a private skill")
	}
	if _, err := b.run(t, bob, "share", "notes", "--owner", "me"); err == nil {
		t.Fatal("a stranger shared a private skill")
	}
	text := b.mustRun(t, alice, "versions", "notes")
	if strings.Count(text, "version") != 1 {
		t.Fatalf("versions = %q, want only version 1", text)
	}
}

func TestAnEditMakesAVersionAndExpectRefusesAMovedSkill(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "edit", "notes", "--body="+markdown("notes", "two"), "--expect", "1")
	if _, err := b.run(t, alice, "edit", "notes", "--body="+markdown("notes", "three"), "--expect", "1"); err == nil {
		t.Fatal("an edit expecting version 1 ran on version 2")
	}
	text := b.mustRun(t, alice, "show", "notes")
	if !strings.Contains(text, "version 2") || !strings.Contains(text, "two") {
		t.Fatalf("show after edit = %q, want version 2 with the new body", text)
	}
}

func TestARevertBringsBackAnOlderVersionAsANewOne(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "edit", "notes", "--body="+markdown("notes", "two"))
	text := b.mustRun(t, alice, "revert", "notes", "--to", "1")
	if !strings.Contains(text, "version 3") {
		t.Fatalf("revert reply = %q, want version 3", text)
	}
	content, err := b.library.OpenVersion("notes", 3)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { obs.LogCleanup(content.Close()) }()
	body, err := fs.ReadFile(content.FS(), skilllibrary.MarkdownFile)
	if err != nil || !strings.HasSuffix(string(body), "one") {
		t.Fatalf("version 3 body = %q (%v), want the content of version 1", body, err)
	}
}

func TestAPluginSkillIsReadOnly(t *testing.T) {
	b := newBench(t)
	b.ship(t, "core")
	if _, err := b.run(t, alice, "edit", "core", "--body="+markdown("core", "mine"), "--expect", "1"); err == nil {
		t.Fatal("a plugin skill was edited")
	}
	text := b.mustRun(t, alice, "show", "core")
	if !strings.Contains(text, "plugin") {
		t.Fatalf("show = %q, want the plugin source", text)
	}
}

func TestARefusedWriteLeavesNoTrace(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	before := snapshot(t, b.root)
	if _, err := b.run(t, alice, "create", "broken", "--body=no frontmatter at all"); err == nil {
		t.Fatal("a refused create succeeded")
	}
	if _, err := b.run(t, alice, "edit", "notes", "--body=still no frontmatter", "--expect", "1"); err == nil {
		t.Fatal("a refused edit succeeded")
	}
	if after := snapshot(t, b.root); !maps.Equal(before, after) {
		t.Fatalf("a refused write changed the library:\nbefore %q\nafter %q", before, after)
	}
}

func TestAShareNeedsTheRightOnBothOwners(t *testing.T) {
	b := newBench(t)
	b.org(t, acme, circle{writers: []string{aliceOwner}, readers: []string{bobOwner}})
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	if _, err := b.run(t, alice, "share", "notes", "--owner", "org:"+acme); err != nil {
		t.Fatalf("an org admin could not share into the org: %v", err)
	}
	if _, err := b.run(t, bob, "share", "notes", "--owner", "me"); err == nil {
		t.Fatal("a plain org member took an org skill out of the org")
	}
	text := b.mustRun(t, alice, "show", "notes")
	if !strings.Contains(text, "org:"+acme) {
		t.Fatalf("show = %q, want the org owner", text)
	}
	if _, err := b.run(t, alice, "share", "notes", "--owner", "project:ghost"); err == nil {
		t.Fatal("a share to an unknown project succeeded")
	}
}

func TestAShareIntoAnOrgNeedsTheAdminRightThere(t *testing.T) {
	b := newBench(t)
	b.org(t, "other", circle{writers: []string{bobOwner}})
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	if _, err := b.run(t, alice, "share", "notes", "--owner", "org:other"); err == nil {
		t.Fatal("a caller who is not an admin of the target organisation shared a skill into it")
	}
	text := b.mustRun(t, alice, "show", "notes")
	if !strings.Contains(text, "person-chat:a") {
		t.Fatalf("show = %q, want the owner unchanged after a refused share", text)
	}
}

func TestAWriterLosesTheRightOnceTheSkillIsShared(t *testing.T) {
	b := newBench(t)
	b.project(t, "pool", circle{writers: []string{aliceOwner, carolOwner}})
	b.project(t, "atlas", circle{writers: []string{carolOwner}, readers: []string{aliceOwner}})
	b.mustRun(t, alice, "create", "notes", "--owner", "project:pool", "--body="+markdown("notes", "one"))
	b.mustRun(t, carol, "share", "notes", "--owner", "project:atlas")
	if _, err := b.run(t, alice, "edit", "notes", "--body="+markdown("notes", "two")); err == nil {
		t.Fatal("the former owner still edited the skill after it was shared to a project she only reads")
	}
	b.mustRun(t, alice, "show", "notes")
	text := b.mustRun(t, alice, "versions", "notes")
	if strings.Count(text, "version") != 1 {
		t.Fatalf("versions = %q, want only version 1", text)
	}
}

func TestFromIsRefusedToANonLocalPerson(t *testing.T) {
	b := newBench(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, skilllibrary.MarkdownFile), markdown("disk", "x"), 0o600)
	if _, err := b.run(t, alice, "create", "disk", "--from", dir); err == nil {
		t.Fatal("a non-local person read the daemon disk with --from")
	}
}

func TestFromRoundTripsTheBytesOfTheFolder(t *testing.T) {
	b := newBench(t)
	dir := t.TempDir()
	script := []byte("#!/bin/sh\necho hi\n")
	writeFile(t, filepath.Join(dir, skilllibrary.MarkdownFile), markdown("disk", "x"), 0o600)
	if err := os.Mkdir(filepath.Join(dir, "scripts"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scripts", "run.sh"), script, 0o700); err != nil {
		t.Fatal(err)
	}
	b.mustRun(t, local, "create", "disk", "--from", dir)
	content, err := b.library.OpenVersion("disk", 1)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { obs.LogCleanup(content.Close()) }()
	got, err := fs.ReadFile(content.FS(), "scripts/run.sh")
	if err != nil || !bytes.Equal(got, script) {
		t.Fatalf("round trip script = %q (%v), want %q", got, err, script)
	}
}

func TestFromRefusesEverySymbolicLink(t *testing.T) {
	b := newBench(t)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		target func(dir string) string
	}{
		{name: "outside", target: func(string) string { return outside }},
		{name: "inside", target: func(dir string) string { return filepath.Join(dir, "scripts", "run.sh") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := b.createFromLink(t, "link-"+tc.name, tc.target)
			if !errors.Is(err, skilllibrary.ErrSymlink) {
				t.Fatalf("create with a %s symbolic link = %v, want ErrSymlink", tc.name, err)
			}
		})
	}
}

func (b *bench) createFromLink(t *testing.T, skill string, target func(dir string) string) error {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, skilllibrary.MarkdownFile), markdown(skill, "x"), 0o600)
	if err := os.Mkdir(filepath.Join(dir, "scripts"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scripts", "run.sh"), []byte("echo"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target(dir), filepath.Join(dir, "leak.txt")); err != nil {
		t.Fatal(err)
	}
	_, err := b.run(t, local, "create", skill, "--from", dir)
	return err
}

func TestTheSkillListShowsLibraryRowsOnlyToTheirViewers(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	if !lists(b.rows(t, alice), "notes") {
		t.Fatal("the owner's skill list hides its library skill")
	}
	if lists(b.rows(t, bob), "notes") {
		t.Fatal("a stranger's skill list shows a private library skill")
	}
}

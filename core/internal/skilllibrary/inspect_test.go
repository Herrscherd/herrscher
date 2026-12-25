package skilllibrary

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/skills"
)

func TestInspectDigestIsTheDigestACopyRecords(t *testing.T) {
	src := t.TempDir()
	writeSource(t, src, "---\nname: notes\ndescription: a test skill\n---\nwrite things down")
	if err := os.MkdirAll(filepath.Join(src, "scripts"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "scripts", "run.sh"), []byte("echo hi\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	lib := Open(t.TempDir(), nil)
	owner := mustOwner(t, OwnerPerson, "ana")
	author := mustAuthor(t)
	created, _, err := lib.Create(t.Context(), Spec{Name: "notes", Owner: owner, Source: SourceImported}, author, os.DirFS(src), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	inspection, err := Inspect("notes", os.DirFS(src))
	if err != nil {
		t.Fatal(err)
	}
	if inspection.Digest != created.Current().Digest {
		t.Fatalf("Inspect digest %s, copy records %s", inspection.Digest, created.Current().Digest)
	}
}

func TestInspectRefusesWhatCreateRefuses(t *testing.T) {
	cases := map[string]struct {
		setup func(t *testing.T, dir string)
		want  error
	}{
		"a link": {
			setup: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.Symlink("/etc/hostname", filepath.Join(dir, "leak")); err != nil {
					t.Fatal(err)
				}
			},
			want: ErrSymlink,
		},
		"no SKILL.md": {
			setup: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			want: ErrNoSkillFile,
		},
		"a blocking finding": {
			setup: func(t *testing.T, dir string) {
				t.Helper()
				writeSource(t, dir, "no frontmatter at all")
			},
			want: skills.ErrRefused,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			tc.setup(t, dir)
			if _, err := Inspect("notes", os.DirFS(dir)); !errors.Is(err, tc.want) {
				t.Fatalf("Inspect error = %v, want %v", err, tc.want)
			}
		})
	}
}

func writeSource(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

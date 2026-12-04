//go:build unix

package host

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteTarMemberRefusesASymlinkPlantedAfterTheCheck(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer closeRead(root)
	outside := filepath.Join(t.TempDir(), "outside")
	if err = os.WriteFile(outside, []byte("KEEP"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(outside, filepath.Join(root.Name(), "member")); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)
	if werr := tw.WriteHeader(&tar.Header{Name: "member", Mode: 0o600, Size: 4, Typeflag: tar.TypeReg}); werr != nil {
		t.Fatal(werr)
	}
	if _, werr := tw.Write([]byte("TOKN")); werr != nil {
		t.Fatal(werr)
	}
	if werr := tw.Close(); werr != nil {
		t.Fatal(werr)
	}
	tr := tar.NewReader(&archive)
	hdr, nerr := tr.Next()
	if nerr != nil {
		t.Fatal(nerr)
	}
	if err = writeTarMember(tr, hdr, root, "member"); err == nil {
		t.Fatal("a member written through a symbolic link planted after the check must be refused")
	}
	got, err := os.ReadFile(outside)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "KEEP" {
		t.Fatalf("the file outside the worktree was written through the link: %q", got)
	}
}

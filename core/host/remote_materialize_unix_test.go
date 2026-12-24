//go:build unix

package host

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func TestWriteTarMemberNeverWritesThroughALinkToAFileOfTheRoot(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(root)
	if err = os.WriteFile(filepath.Join(root.Name(), "hook"), []byte("KEEP"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink("hook", filepath.Join(root.Name(), "member")); err != nil {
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
		t.Fatal("a member whose path is a link must be refused or replaced, not written")
	}
	got, err := os.ReadFile(filepath.Join(root.Name(), "hook"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "KEEP" {
		t.Fatalf("the file the link points to was written through it: %q", got)
	}
}

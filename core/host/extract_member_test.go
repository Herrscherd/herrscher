package host

import (
	"archive/tar"
	"errors"
	"os"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/internal/localname"
)

func TestExtractRefusesAMemberOutsideItsRootAsNotLocal(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { obs.CloseRead(root) })
	err = extractRegularMember(nil, nil, &tar.Header{Name: "../escape", Typeflag: tar.TypeReg}, root)
	if _, ok := errors.AsType[*unsafeTarMemberError](err); !ok {
		t.Fatalf("extractRegularMember = %v, want *unsafeTarMemberError", err)
	}
	if !errors.Is(err, localname.ErrNotLocal) {
		t.Fatalf("extractRegularMember = %v, want localname.ErrNotLocal wrapped", err)
	}
}

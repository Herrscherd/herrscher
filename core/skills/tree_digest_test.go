package skills

import (
	"testing"
	"testing/fstest"
)

func TestTreeDigestKeepsTheDotOfRootFiles(t *testing.T) {
	hidden, err := TreeDigest(fstest.MapFS{".gitkeep": {Data: []byte("x")}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := TreeDigest(fstest.MapFS{"gitkeep": {Data: []byte("x")}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	if hidden == plain {
		t.Fatal("a root file named .gitkeep has the digest of a file named gitkeep")
	}
}

func TestTreeDigestChangesWithAnyByte(t *testing.T) {
	before, err := TreeDigest(fstest.MapFS{"SKILL.md": {Data: []byte("a")}, "scripts/run.sh": {Data: []byte("b")}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	after, err := TreeDigest(fstest.MapFS{"SKILL.md": {Data: []byte("a")}, "scripts/run.sh": {Data: []byte("c")}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Fatal("editing a nested file left the tree digest unchanged")
	}
}

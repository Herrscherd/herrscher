package manager

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestSessionCreateNeedsWriteAccessLikeFollow(t *testing.T) {
	cmds, err := (&Handler{}).Commands()
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(cmds, func(cmd contracts.Cmd) bool {
		return slices.Equal(cmd.Path, []string{"session", "create"})
	})
	if index < 0 {
		t.Fatal("session create is not declared")
	}
	if level := cmds[index].Access.Level; level != contracts.LevelWrite {
		t.Fatalf("session create needs %v, want write access like session follow", level)
	}
}

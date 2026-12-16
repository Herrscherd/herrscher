package cli

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declare"
)

func TestAHostCommandOverlappingAContributedOneIsRefusedWhateverTheOrder(t *testing.T) {
	plugin := declare.Cmd(contracts.New("alpha", "keyed", "--key").Do(nil))
	host := declare.Cmd(contracts.New("alpha", "keyed").Do(nil))
	reg := NewRegistry(clitext.NewMessages())
	if err := reg.Add(plugin); err != nil {
		t.Fatalf("Add(plugin): %v", err)
	}
	reg.MarkContributed(plugin.Path)
	var clash *ContributedClashError
	if err := reg.Add(host); !errors.As(err, &clash) {
		t.Fatalf("a host command overlapping a contributed one was accepted: err = %v", err)
	}
}

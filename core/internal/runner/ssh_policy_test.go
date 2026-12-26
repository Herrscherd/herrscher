package runner

import (
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/sshpolicy"
)

func policyOptionsOf(args []string) []string {
	var found []string
	for index, arg := range args {
		if index > 0 && args[index-1] == "-o" && (strings.HasPrefix(arg, "BatchMode=") || strings.HasPrefix(arg, "ConnectTimeout=")) {
			found = append(found, "-o", arg)
		}
	}
	return found
}

func TestEverySSHCallCarriesTheSamePolicy(t *testing.T) {
	ctx := t.Context()
	host := SSH{Version: testVersion(), Target: "me@build1", Forwards: []Forward{{Remote: "/tmp/far.sock", Local: "/tmp/near.sock"}}}
	scan, err := scanArgs(ctx, "/tmp/known_hosts", testVersion())
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string][]string{
		"command":        host.Command(ctx, "", "true").Args,
		"own connection": host.OwnConnection().Command(ctx, "", "true").Args,
		"terminal":       host.Terminal(ctx, "true").Args,
		"clear forwards": host.ClearForwards(ctx).Args,
		"copy":           host.Copy(ctx, "/tmp/near", "/tmp/far").Args,
		"host key scan":  scan,
	}
	for name, args := range calls {
		t.Run(name, func(t *testing.T) {
			if got, want := policyOptionsOf(args), sshpolicy.Options(); !slices.Equal(got, want) {
				t.Errorf("policy options = %q, want %q", got, want)
			}
		})
	}
}

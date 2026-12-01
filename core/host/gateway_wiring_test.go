package host

import (
	"io"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func TestWireGatewayHandlerTellsSessionGatewaysWhichKindsRun(t *testing.T) {
	for _, tc := range []struct {
		name    string
		running bool
		warns   bool
	}{
		{"the daemon passes the kinds it built", true, true},
		{"a one-shot command knows no running daemon", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			st := state.NewState(t.TempDir() + "/s.json")
			if err := st.AddSession(state.Session{Name: "s1", ChannelID: "c1", Gateways: []string{"chat"}}); err != nil {
				t.Fatal(err)
			}
			sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
			kinds := []string{"chat", "forum"}
			options := Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "claude", Language: i18n.English, GatewayKinds: kinds}
			reg, deps, err := buildRegistry(ctx, Deps{}, options, st, sup, "", nil, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
			if err != nil {
				t.Fatal(err)
			}
			wireGatewayHandler(deps.handler, []Deps{{Gateway: kindGateway{kind: "chat"}}}, kinds, tc.running)

			out, err := cli.Plain(reg.Dispatch(ctx, []string{"session", "gateways", "s1", "forum"}))
			if err != nil {
				t.Fatal(err)
			}
			if warned := strings.Contains(out, "does not serve forum"); warned != tc.warns {
				t.Fatalf("warned about forum = %t, want %t:\n%s", warned, tc.warns, out)
			}
		})
	}
}

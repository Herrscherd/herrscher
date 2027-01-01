package host

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/commandregistry"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	followProbeKind  = "followprobe"
	followTargetKind = "followtarget"
)

type salonAdmin struct {
	labeledAdmin

	onArchive func(salon string)
}

func (salonAdmin) Kind(_ context.Context, id string) (string, error) {
	if id == "ROOT" {
		return "category", nil
	}
	return "text", nil
}

func (a salonAdmin) CreateUnder(context.Context, string, string) (string, error) {
	return a.id + "-salon", nil
}

func (a salonAdmin) Archive(_ context.Context, salon string) error {
	a.onArchive(salon)
	return nil
}

type salonReader struct {
	gateway.ChannelReader
}

func (salonReader) DefaultChannel() string { return "ROOT" }

func followedRegistry(t *testing.T, recorded state.Session, onArchive func(sessions *sessionTable, salon string)) (*cli.Registry, *state.State) {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	sessions := idleTable()
	for _, kind := range []string{followProbeKind, followTargetKind} {
		plugin.Default.Register(plugin.Plugin{Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryGateway}})
		admin := salonAdmin{labeledAdmin: labeledAdmin{kind}, onArchive: func(salon string) { onArchive(sessions, salon) }}
		sessions.gateways = append(sessions.gateways, Deps{Gateway: kindedGateway{kind: kind}, Reader: salonReader{}, Admin: admin})
	}
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(recorded, nil); err != nil {
		t.Fatal(err)
	}
	sessions.register(testDriver(driverNeeds{name: recorded.Name}))
	options := Options{Runtime: testRuntime(t), StatePath: filepath.Join(t.TempDir(), "state.json"), DefaultCmd: "banyan"}
	giveLocalSources(sessions, options)
	reg := commandregistry.New(clitext.NewMessages())
	err := buildRegistry(t.Context(), registryAssembly{
		admins:    channelAdminsOf(sessions.gateways, home.Ref{}, nil),
		options:   options,
		store:     st,
		registry:  reg,
		approvals: testApprovals(t),
		sessions:  sessions,
		line:      offlineLine{},
		bridges:   idleBridges(options.Runtime),
	})
	if err != nil {
		t.Fatal(err)
	}
	return reg, st
}

func appliesAt(t *testing.T, reg *cli.Registry, args ...string) string {
	t.Helper()
	text, err := runSessionVerb(t, reg, args...)
	if err != nil {
		t.Fatalf("session %v: %v", args, err)
	}
	var reply struct {
		AppliesAt string `json:"appliesAt"`
	}
	if err := json.Unmarshal([]byte(text), &reply); err != nil {
		t.Fatalf("session %v: %v", args, err)
	}
	return reply.AppliesAt
}

func TestARunningSessionOnAnotherHostChangesItsGatewaysFromTheRegistry(t *testing.T) {
	var archived []string
	recorded := state.Session{Person: authz.LocalPersonID, Name: "alpha", Host: "build1"}
	reg, st := followedRegistry(t, recorded, func(sessions *sessionTable, salon string) {
		archived = append(archived, salon)
		if !sessions.Lookup("alpha").Audience.Released(followProbeKind) {
			t.Errorf("%s is archived while the running session still writes to it", salon)
		}
	})

	for _, step := range []struct {
		args []string
		want string
	}{
		{[]string{"follow", "--name=alpha", "--gateway=" + followProbeKind}, followProbeKind + "-salon"},
		{[]string{"follow", "--name=alpha", "--gateway=" + followTargetKind, "--mode=transfer"}, followTargetKind + "-salon"},
		{[]string{"unfollow", "--name=alpha", "--gateway=" + followTargetKind}, ""},
		{[]string{"adopt-salon", "--name=alpha", "--gateway=" + followProbeKind, "--salon=EXISTING"}, "EXISTING"},
	} {
		if got := appliesAt(t, reg, step.args...); got != "live" {
			t.Fatalf("session %v applies at %q, want live", step.args, got)
		}
		session, _ := st.FindSession("alpha")
		var salons []string
		for _, salon := range session.Salons {
			salons = append(salons, salon)
		}
		if step.want == "" && len(salons) != 0 || step.want != "" && !slices.Equal(salons, []string{step.want}) {
			t.Fatalf("salons after session %v = %v, want %q", step.args, salons, step.want)
		}
	}
	if want := []string{followProbeKind + "-salon", followTargetKind + "-salon"}; !slices.Equal(archived, want) {
		t.Fatalf("salons archived = %v, want %v and never the adopted one", archived, want)
	}
}

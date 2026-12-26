package health_test

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/health"
)

func TestTheRemoteMemoryIsToldInBothLanguagesOnceDecoded(t *testing.T) {
	const instance, addr = "memory-far", "127.0.0.1:7000"
	served := clitext.Params{clitext.ParamInstance: instance, clitext.ParamListen: addr}
	cases := map[string]struct {
		facts           health.RemoteMemory
		english, french string
	}{
		"served": {
			health.RemoteMemory{Instance: instance, Addr: addr},
			"served by memory-far at 127.0.0.1:7000", "servie par memory-far à 127.0.0.1:7000",
		},
		"silent": {
			health.RemoteMemory{Reason: &health.Reason{Key: clitext.RemoteSilent, Params: served}},
			"memory-far at 127.0.0.1:7000 does not answer", "memory-far à 127.0.0.1:7000 ne répond pas",
		},
		"new sessions refused": {
			health.RemoteMemory{Instance: instance, Addr: addr, Reason: &health.Reason{
				Key: clitext.RemoteRivalMemories, Params: clitext.Params{clitext.ParamFirst: instance, clitext.ParamSecond: "memory-near"},
			}},
			"served by memory-far at 127.0.0.1:7000 · resolver: two memories announce themselves at the same time, memory-far and memory-near",
			"servie par memory-far à 127.0.0.1:7000 · résolveur : deux mémoires s'annoncent en même temps, memory-far et memory-near",
		},
		"unreachable": {
			health.RemoteMemory{Reason: &health.Reason{Key: clitext.HealthRemoteUnreachable, Cause: "connection refused"}},
			"remote memory unreachable: connection refused", "mémoire distante injoignable",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			raw, err := health.Encode(health.Snapshot{Checks: []health.Check{{
				Group:  health.GroupMemory,
				Name:   health.ServiceRemoteMemory,
				Report: contracts.ProbeReport{State: contracts.HealthOK},
				Facts:  health.Facts{RemoteMemory: &tc.facts},
			}}})
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := health.Decode(raw)
			if err != nil {
				t.Fatal(err)
			}
			for lang, want := range map[i18n.Language]string{i18n.English: tc.english, i18n.French: tc.french} {
				if out := tableIn(t, lang, decoded); !strings.Contains(out, want) {
					t.Errorf("table in %v:\n%s\nwant %q", lang, out, want)
				}
			}
		})
	}
}

package uicmd

import (
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/internal/schematest"
)

func TestTheInterfacesMatchTheirSchema(t *testing.T) {
	built := newRig(t)
	built.answer(t, map[string]string{paramAppID: "chess", paramApp: chessBoard}, groupApps, verbSet)

	contributions := built.answer(t, nil, verbContributions)
	schematest.Validate(t, "UIContributions", []byte(contributions))
	var drawn []string
	for _, bundle := range decoded[protocol.UIContributions](t, contributions) {
		drawn = append(drawn, bundle.Kind)
	}
	if !slices.Equal(drawn, []string{"album", "chess"}) {
		t.Fatalf("contributions = %v, want album and the chess app", drawn)
	}

	catalog := built.answer(t, nil, verbCatalog)
	schematest.Validate(t, "UICatalog", []byte(catalog))
	if !strings.Contains(catalog, "Albums fr") {
		t.Fatalf("catalog = %s, want the language of the operator for a caller that names none", catalog)
	}
}

func TestTheRevisionFlagsAreDeclaredOnTheirCommands(t *testing.T) {
	built := newRig(t)
	for _, tc := range []struct {
		path  []string
		param string
	}{
		{[]string{family, groupProfile, verbGet}, paramRevision},
		{[]string{family, groupProfile, verbSet}, paramIfRevision},
		{[]string{family, groupProfile, verbReset}, paramIfRevision},
		{[]string{family, groupApps, verbSet}, paramIfRevision},
		{[]string{family, groupApps, verbDelete}, paramIfRevision},
	} {
		facts, mounted := built.registry.Index().Mounted(tc.path)
		if !mounted {
			t.Fatalf("%v is not mounted", tc.path)
		}
		var declared []string
		for _, param := range facts.Params {
			declared = append(declared, param.Name)
		}
		if !slices.Contains(declared, tc.param) {
			t.Fatalf("%v params = %v, want %s", tc.path, declared, tc.param)
		}
	}
}

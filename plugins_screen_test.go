package main

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestEveryRegisteredScreenLabelsEachField(t *testing.T) {
	screened := 0
	for _, plugin := range contracts.Default.Plugins() {
		if plugin.Setup == nil || plugin.Setup.Screen == nil {
			continue
		}
		screened++
		for _, mode := range plugin.Setup.Screen.Modes {
			for _, field := range mode.Fields {
				if field.Label == "" && mode.Form != contracts.LoginKey {
					t.Fatalf("%s has a field %q without label", plugin.Manifest.Kind, field.Key)
				}
			}
		}
	}
	if screened == 0 {
		t.Fatal("no registered plugin declares a setup screen")
	}
}

package main

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func TestEveryRegisteredScreenLabelsEachField(t *testing.T) {
	screened := 0
	for _, declared := range plugin.Default.Plugins() {
		if declared.Setup == nil || declared.Setup.Screen == nil {
			continue
		}
		screened++
		for _, mode := range declared.Setup.Screen.Modes {
			for _, field := range mode.Fields {
				if field.Label == "" && mode.Form != backend.LoginKey {
					t.Fatalf("%s has a field %q without label", declared.Manifest.Kind, field.Key)
				}
			}
		}
	}
	if screened == 0 {
		t.Fatal("no registered plugin declares a setup screen")
	}
}

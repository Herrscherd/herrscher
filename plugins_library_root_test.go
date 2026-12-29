package main

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func TestANativeSkillBackendDeclaresTheLibraryRootSetting(t *testing.T) {
	var native []plugin.Plugin
	for _, declared := range plugin.Default.Plugins() {
		if declared.Manifest.Category != contracts.CategoryBackend {
			continue
		}
		if declared.Declaration == nil || declared.Declaration.SkillsDir == "" {
			continue
		}
		native = append(native, declared)
	}
	if len(native) == 0 {
		t.Fatal("no backend declares a skills directory, so no session can receive the library")
	}
	for _, declared := range native {
		hasRoot := slices.ContainsFunc(declared.Manifest.Config, func(s contracts.Setting) bool {
			return s.Key == "library-root"
		})
		if !hasRoot {
			t.Fatalf("backend %s declares a skills directory but no library-root setting: its sessions cannot be handed the skill library", declared.Manifest.Kind)
		}
	}
}

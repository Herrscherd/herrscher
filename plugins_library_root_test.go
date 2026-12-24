package main

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestANativeSkillBackendDeclaresTheLibraryRootSetting(t *testing.T) {
	var native []contracts.Plugin
	for _, plugin := range contracts.Default.Plugins() {
		if plugin.Manifest.Category != contracts.CategoryBackend {
			continue
		}
		if plugin.Declaration == nil || plugin.Declaration.SkillsDir == "" {
			continue
		}
		native = append(native, plugin)
	}
	if len(native) == 0 {
		t.Fatal("no backend declares a skills directory, so no session can receive the library")
	}
	for _, plugin := range native {
		hasRoot := slices.ContainsFunc(plugin.Manifest.Config, func(s contracts.Setting) bool {
			return s.Key == "library-root"
		})
		if !hasRoot {
			t.Fatalf("backend %s declares a skills directory but no library-root setting: its sessions cannot be handed the skill library", plugin.Manifest.Kind)
		}
	}
}

package main

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/manage"
)

type installableModule struct {
	Module      string `json:"module"`
	Category    string `json:"category"`
	Kind        string `json:"kind"`
	Display     string `json:"display"`
	Order       int    `json:"order"`
	Recommended bool   `json:"recommended"`
}

func TestTheInstallableModulesMatchWhatTheirPluginsDeclare(t *testing.T) {
	data, err := os.ReadFile("manage/modules.json")
	if err != nil {
		t.Fatal(err)
	}
	var listed []installableModule
	if err := json.Unmarshal(data, &listed); err != nil {
		t.Fatal(err)
	}
	expected := make(map[string]installableModule)
	plugins := plugin.Default.Plugins()
	for index := range plugins {
		if setup := plugins[index].Setup; setup != nil {
			expected[setup.Module] = installableModule{Module: setup.Module, Category: string(plugins[index].Manifest.Category), Kind: plugins[index].Manifest.Kind, Display: plugins[index].Manifest.DisplayName, Order: setup.Order, Recommended: setup.Recommended}
		}
	}
	for _, module := range listed {
		if module != expected[module.Module] {
			t.Errorf("modules.json lists %+v, its plugin declares %+v", module, expected[module.Module])
		}
		delete(expected, module.Module)
	}
	if len(expected) != 0 {
		t.Errorf("modules.json lacks %v", expected)
	}
}

func TestEveryPluginOfThisBuildDeclaresAValidSetup(t *testing.T) {
	if err := manage.ValidateSetups(plugin.Default.Plugins()); err != nil {
		t.Fatal(err)
	}
}

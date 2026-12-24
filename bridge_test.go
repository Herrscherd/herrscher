package main

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/skills"
)

type recordingOrchestrator struct {
	contracts.Orchestrator

	config contracts.PluginConfig
	memory contracts.Memory
}

type quietMemory struct{ contracts.Memory }

func (quietMemory) Recall(context.Context, string, int) (contracts.Subgraph, error) {
	return contracts.Subgraph{Nodes: []contracts.Node{
		{Key: "agents/bishop/skills/empty", Kind: contracts.KindSkill, Title: "Empty"},
		{Key: "projects/alpha", Kind: contracts.KindProject, Title: "alpha"},
	}}, nil
}

func TestBuildOrchestratorHandsThePluginItsScopeAndMemory(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "fake", Category: contracts.CategoryOrchestrator},
		Orchestrator: func(_ context.Context, cfg contracts.PluginConfig, mem contracts.Memory) (contracts.Orchestrator, error) {
			return recordingOrchestrator{config: cfg, memory: mem}, nil
		},
	})
	mem := quietMemory{}
	orch := buildOrchestrator(context.Background(), testMessages(), clitext.NewMessages(), mem, "sess", "alpha", "bishop",
		learnConfig{extractor: "distil", journal: "calls.log", consolidateEvery: 3}, host.Logger(false))
	built, ok := orch.(recordingOrchestrator)
	if !ok {
		t.Fatalf("orchestrator = %T, want the registered plugin's", orch)
	}
	sg, err := built.memory.Recall(context.Background(), "agents/bishop", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(sg.Nodes) != 1 || sg.Nodes[0].Key != "projects/alpha" {
		t.Fatalf("recall through the memory the plugin got = %+v, want the project node alone", sg.Nodes)
	}
	for key, want := range map[string]string{
		"memory.project": "alpha", "memory.agent": "bishop",
		"memory.extractor": "distil", "memory.journal": "calls.log", "memory.consolidate-every": "3",
	} {
		if got := built.config.Get(key); got != want {
			t.Errorf("setting %s = %q, want %q", key, got, want)
		}
	}
}

type sharedTwinMemory struct {
	contracts.Memory
}

func (sharedTwinMemory) Recall(_ context.Context, key string, _ int) (contracts.Subgraph, error) {
	switch key {
	case "projects/p":
		return contracts.Subgraph{Nodes: []contracts.Node{{Key: "projects/p/skills/deploy", Kind: contracts.KindSkill, Title: "Shared", Body: "Run make ship."}}}, nil
	case "agents/alpha":
		return contracts.Subgraph{Nodes: []contracts.Node{{Key: "agents/alpha/skills/deploy", Kind: contracts.KindSkill, Title: "Private"}}}, nil
	}
	return contracts.Subgraph{}, nil
}

func TestLearnedSkillsProjectTheSharedTwinWhenTheAgentsPrivateOneIsEmpty(t *testing.T) {
	t.Setenv("MEMORY_LEARNED_SKILLS", "true")
	cwd := t.TempDir()
	orch := buildOrchestrator(context.Background(), testMessages(), clitext.NewMessages(), sharedTwinMemory{}, "sess", "p", "alpha", learnConfig{}, host.Logger(false))
	bridge.ProjectLearnedSkills(context.Background(), host.Logger(false), orch, cwd)
	root := skills.LearnedRoots(cwd)[0]
	if _, err := os.Stat(filepath.Join(root, skills.LearnedDirName("agents/alpha/skills/deploy"), "SKILL.md")); err == nil {
		t.Fatal("the private skill with an empty body was projected")
	}
	body, err := os.ReadFile(filepath.Join(root, skills.LearnedDirName("projects/p/skills/deploy"), "SKILL.md"))
	if err != nil {
		t.Fatalf("the shared skill is not projected: %v", err)
	}
	if !strings.Contains(string(body), "Run make ship.") {
		t.Fatalf("projected body = %q", body)
	}
}

func TestBuildOrchestratorMarksOnlyAGovernedProjectExplicit(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "fake", Category: contracts.CategoryOrchestrator},
		Orchestrator: func(_ context.Context, cfg contracts.PluginConfig, mem contracts.Memory) (contracts.Orchestrator, error) {
			return recordingOrchestrator{config: cfg, memory: mem}, nil
		},
	})
	for _, tc := range []struct {
		name     string
		explicit bool
		want     string
	}{
		{name: "governed project", explicit: true, want: "true"},
		{name: "personal project", explicit: false, want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			orch := buildOrchestrator(context.Background(), testMessages(), clitext.NewMessages(), quietMemory{}, "sess", "alpha", "",
				learnConfig{explicitProject: tc.explicit}, host.Logger(false))
			built, ok := orch.(recordingOrchestrator)
			if !ok {
				t.Fatalf("orchestrator = %T, want the registered plugin's", orch)
			}
			if got := built.config.Get("memory.project-explicit"); got != tc.want {
				t.Fatalf("memory.project-explicit = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBackendFlagsCarryModelID(t *testing.T) {
	fs := flag.NewFlagSet("bridge", flag.ContinueOnError)
	f := declareBackendFlags(fs, testMessages().For(i18n.English))
	if err := fs.Parse([]string{"--cmd", "banyan", "--vendor", "banyan", "--model", "gw-banyan-opal-5"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	req := f.request(nil, "")
	if req.ModelID != "gw-banyan-opal-5" {
		t.Fatalf("BackendRequest.ModelID = %q, want the --model value", req.ModelID)
	}
	if req.Cmd != "banyan" || req.Vendor != "banyan" {
		t.Fatalf("other backend flags regressed: %+v", req)
	}

	fs = flag.NewFlagSet("bridge", flag.ContinueOnError)
	f = declareBackendFlags(fs, testMessages().For(i18n.English))
	if err := fs.Parse([]string{"--cmd", "banyan"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := f.request(nil, "").ModelID; got != "" {
		t.Fatalf("a call with no --model produced ModelID %q", got)
	}
}

type remoteStub struct{}

func (remoteStub) Backend(context.Context, []contracts.Plugin, ...string) (contracts.Backend, bool, error) {
	return stubBackend{}, true, nil
}

type stubBackend struct{}

func (stubBackend) Respond(context.Context, contracts.Prompt, func(contracts.BackendEvent)) (string, error) {
	return "", nil
}
func (stubBackend) Close() error { return nil }

func TestNewBackendForRefusesModelWithRemoteBackend(t *testing.T) {
	_, err := newBackendFor(context.Background(), testMessages(), clitext.NewMessages(), remoteStub{}, host.BackendRequest{
		Cmd: "banyan", ModelID: "gw-banyan-opal-5",
	})
	if err == nil {
		t.Fatal("remote backend + catalog model must be refused")
	}
	if !strings.Contains(err.Error(), "gw-banyan-opal-5") {
		t.Fatalf("error does not name the model: %v", err)
	}
}

func TestNewBackendForKeepsRemoteBackendWithoutModel(t *testing.T) {
	be, err := newBackendFor(context.Background(), testMessages(), clitext.NewMessages(), remoteStub{}, host.BackendRequest{Cmd: "banyan"})
	if err != nil {
		t.Fatalf("newBackendFor: %v", err)
	}
	if be == nil {
		t.Fatal("remote backend not returned")
	}
}

func TestNewBackendForRefusesAccountWithRemoteBackend(t *testing.T) {
	_, err := newBackendFor(context.Background(), testMessages(), clitext.NewMessages(), remoteStub{}, host.BackendRequest{Cmd: "banyan", Account: "perso"})
	if err == nil {
		t.Fatal("remote backend + account must be refused")
	}
	if !strings.Contains(err.Error(), "perso") {
		t.Fatalf("error does not name the account: %v", err)
	}
}

func TestBridgeRequestsNameTheLearnedSkillHomeOfTheWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	fs := flag.NewFlagSet("bridge", flag.ContinueOnError)
	f := declareBackendFlags(fs, testMessages().For(i18n.English))
	if err := fs.Parse([]string{"--cmd", "banyan"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got, want := f.request(nil, workingSkillRoot()).SkillRoot, skills.LearnedHome(dir); got != want {
		t.Fatalf("SkillRoot = %q, want %q so the vendor loads the skills the bridge projects there", got, want)
	}
}

func TestBuildOrchestratorHandsThePluginTheDaemonLearnedSkills(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Register(contracts.Plugin{
		Manifest: contracts.Manifest{
			Kind:     "fake",
			Category: contracts.CategoryOrchestrator,
			Config:   []contracts.Setting{{Key: "learned-skills", Env: "MEMORY_LEARNED_SKILLS"}},
		},
		Orchestrator: func(_ context.Context, cfg contracts.PluginConfig, mem contracts.Memory) (contracts.Orchestrator, error) {
			return recordingOrchestrator{config: cfg, memory: mem}, nil
		},
	})
	for _, tc := range []struct {
		name    string
		env     string
		learned string
		want    string
	}{
		{name: "daemon on", learned: "on", want: "true"},
		{name: "daemon off", learned: "off", want: "false"},
		{name: "no daemon default", want: ""},
		{name: "environment beats the daemon", env: "false", learned: "on", want: "false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("MEMORY_LEARNED_SKILLS", tc.env)
			orch := buildOrchestrator(context.Background(), testMessages(), clitext.NewMessages(), quietMemory{}, "sess", "alpha", "",
				learnConfig{learnedSkills: tc.learned}, host.Logger(false))
			built, ok := orch.(recordingOrchestrator)
			if !ok {
				t.Fatalf("orchestrator = %T, want the registered plugin's", orch)
			}
			if got := built.config.Get("learned-skills"); got != tc.want {
				t.Fatalf("learned-skills = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLearnedSkillsDefaultIsReadFromTheStateFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte(`{"learnedSkills":"on"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := learnedSkillsDefault(path, host.Logger(false)); got != "on" {
		t.Fatalf("learnedSkillsDefault = %q, want on", got)
	}
	if got := learnedSkillsDefault(filepath.Join(dir, "absent.json"), host.Logger(false)); got != "" {
		t.Fatalf("learnedSkillsDefault without a state file = %q, want empty", got)
	}
	if got := learnedSkillsDefault("", host.Logger(false)); got != "" {
		t.Fatalf("learnedSkillsDefault without a path = %q, want empty", got)
	}
}

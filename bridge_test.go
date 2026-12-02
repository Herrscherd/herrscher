package main

import (
	"context"
	"flag"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	orchestrator "github.com/Herrscherd/herrscher-orchestrator"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/skills"
)

var _ contracts.MessageContext = (*orchestrator.Curator)(nil)

type fakeExtractor struct{}

func (fakeExtractor) Extract(_ context.Context, _, _ string) ([]orchestrator.Candidate, error) {
	return nil, nil
}

func TestBuildOrchestratorLearnerWhenExtractorConfigured(t *testing.T) {
	orchestrator.RegisterExtractor("b2-fake", fakeExtractor{})
	orch := buildOrchestrator(context.Background(), testMessages(), host.NewMessages(), nil, "sess", "", "",
		learnConfig{extractor: "b2-fake", journal: ".neublox/calls.log", consolidateEvery: 3}, host.Logger(false))
	if _, ok := orch.(*orchestrator.Learner); !ok {
		t.Fatalf("want *orchestrator.Learner when an extractor is configured, got %T", orch)
	}
}

func TestBuildOrchestratorCuratorWhenNoExtractor(t *testing.T) {
	orch := buildOrchestrator(context.Background(), testMessages(), host.NewMessages(), nil, "sess", "", "",
		learnConfig{}, host.Logger(false))
	if _, ok := orch.(*orchestrator.Curator); !ok {
		t.Fatalf("want plain *orchestrator.Curator with no extractor, got %T", orch)
	}
}

func TestBackendFlagsCarryModelID(t *testing.T) {
	fs := flag.NewFlagSet("bridge", flag.ContinueOnError)
	f := declareBackendFlags(fs, testMessages().For(i18n.English))
	if err := fs.Parse([]string{"--cmd", "claude", "--vendor", "claude", "--model", "gw-claude-opus-5"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	req := f.request(nil, "")
	if req.ModelID != "gw-claude-opus-5" {
		t.Fatalf("BackendRequest.ModelID = %q, want the --model value", req.ModelID)
	}
	if req.Cmd != "claude" || req.Vendor != "claude" {
		t.Fatalf("other backend flags regressed: %+v", req)
	}

	fs = flag.NewFlagSet("bridge", flag.ContinueOnError)
	f = declareBackendFlags(fs, testMessages().For(i18n.English))
	if err := fs.Parse([]string{"--cmd", "claude"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := f.request(nil, "").ModelID; got != "" {
		t.Fatalf("legacy call with no --model produced ModelID %q", got)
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
	_, err := newBackendFor(context.Background(), testMessages(), host.NewMessages(), remoteStub{}, host.BackendRequest{
		Cmd: "claude", ModelID: "gw-claude-opus-5",
	})
	if err == nil {
		t.Fatal("remote backend + catalog model must be refused")
	}
	if !strings.Contains(err.Error(), "gw-claude-opus-5") {
		t.Fatalf("error does not name the model: %v", err)
	}
}

func TestNewBackendForKeepsRemoteBackendWithoutModel(t *testing.T) {
	be, err := newBackendFor(context.Background(), testMessages(), host.NewMessages(), remoteStub{}, host.BackendRequest{Cmd: "claude"})
	if err != nil {
		t.Fatalf("newBackendFor: %v", err)
	}
	if be == nil {
		t.Fatal("remote backend not returned")
	}
}

func TestNewBackendForRefusesAccountWithRemoteBackend(t *testing.T) {
	_, err := newBackendFor(context.Background(), testMessages(), host.NewMessages(), remoteStub{}, host.BackendRequest{Cmd: "claude", Account: "perso"})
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
	if err := fs.Parse([]string{"--cmd", "claude"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got, want := f.request(nil, workingSkillRoot()).SkillRoot, skills.LearnedHome(dir); got != want {
		t.Fatalf("SkillRoot = %q, want %q so the vendor loads the skills the bridge projects there", got, want)
	}
}

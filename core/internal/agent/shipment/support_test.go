package shipment_test

import (
	"archive/tar"
	"bytes"
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/shipment"
)

const (
	remoteWorktree = "/srv/work/proj/.herrscher-sessions/inst/s1"
	remoteBin      = "/far/bin/herrscher"
)

func TestMain(m *testing.M) {
	backendfixture.Declare(&contracts.Default)
	backendfixture.DeclareVendors(&contracts.Default)
	os.Exit(gitenvtest.RunMain(m))
}

func workspaceAgent(t *testing.T, servers ...agent.MCPServer) agent.Agent {
	t.Helper()
	assigned, err := agent.NewStore(t.TempDir()).Create(agent.CreateSpec{Name: "roblox", Soul: "at {{WORKTREE}}"})
	if err != nil {
		t.Fatal(err)
	}
	assigned.Backend = backendfixture.Kind
	assigned.MCPSource = func() ([]agent.MCPServer, error) { return servers, nil }
	return assigned
}

func unpackAgent(t *testing.T, dst string) error {
	t.Helper()
	archive, err := shipment.Pack(t.Context(), agent.Workspaces{}, workspaceAgent(t), dst, remoteBin)
	if err != nil {
		t.Fatal(err)
	}
	return shipment.Unpack(t.Context(), dst, archive)
}

type archiveMember struct {
	name string
	body string
}

func archiveOf(t *testing.T, members ...archiveMember) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	writer := tar.NewWriter(&buf)
	for _, member := range members {
		if err := writer.WriteHeader(&tar.Header{Name: member.name, Mode: 0o600, Size: int64(len(member.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(member.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

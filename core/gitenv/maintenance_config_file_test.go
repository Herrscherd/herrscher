package gitenv_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestRawGitWritesTheMaintenanceSectionToTheConfigFile(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := threeCommitRepo(t)
	cfg := filepath.Join(t.TempDir(), "maintenance.cfg")
	rawGit(t, repo, "maintenance", "register", "--config-file", cfg)
	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatalf("control: raw git wrote no config file: %v", err)
	}
	if !strings.Contains(string(data), "[maintenance]") {
		t.Fatalf("control: raw git did not write a [maintenance] section into %s:\n%s", cfg, data)
	}
}

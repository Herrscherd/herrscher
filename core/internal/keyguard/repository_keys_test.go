package keyguard_test

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/keyguard"
)

func TestRepositoryMessagesFollowTheirDeclaration(t *testing.T) {
	sources, err := keyguard.Load("../../..", "./...")
	if err != nil {
		t.Fatal(err)
	}
	key := keyguard.KeyType{Package: "github.com/Herrscherd/herrscher/core/localized", Name: "Key"}
	t.Run("keys are declared constants", func(t *testing.T) {
		requireNoFinding(t)(sources.KeyViolations(key, []string{
			"github.com/Herrscherd/herrscher/core/clitext.ExternalKey",
			"github.com/Herrscherd/herrscher/core/clitext.DeclaredKey",
			"github.com/Herrscherd/herrscher/core/clitext.CommandHelpKey",
		}))
	})
	t.Run("parameters are the declared ones", func(t *testing.T) {
		requireNoFinding(t)(sources.ParamViolations(key, []string{
			"github.com/Herrscherd/herrscher/core/host.denial",
		}))
	})
}

func requireNoFinding(t *testing.T) func(found []string, err error) {
	t.Helper()
	return func(found []string, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		for _, finding := range found {
			t.Error(finding)
		}
	}
}

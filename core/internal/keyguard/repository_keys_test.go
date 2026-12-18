package keyguard_test

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/keyguard"
)

func TestRepositoryKeysAreDeclaredConstants(t *testing.T) {
	found, err := keyguard.Violations("../../..", "./...", []keyguard.KeyType{
		{Package: "github.com/Herrscherd/herrscher/core/localized", Name: "Key"},
		{Package: "github.com/Herrscherd/herrscher/core/host", Name: "messageKey"},
	}, []string{
		"github.com/Herrscherd/herrscher/core/clitext.ExternalKey",
		"github.com/Herrscherd/herrscher/core/clitext.DeclaredKey",
		"github.com/Herrscherd/herrscher/core/clitext.CommandHelpKey",
		"github.com/Herrscherd/herrscher/core/host.catalogKey",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range found {
		t.Error(finding)
	}
}

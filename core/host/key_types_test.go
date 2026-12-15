package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/keyguard"
)

const hostPackagePath = "github.com/Herrscherd/herrscher/core/host"

func TestHostKeyExpressionsAreDeclaredConstants(t *testing.T) {
	found, err := keyguard.Violations(".", ".", hostPackagePath, messageKeyTypeName, hostPackagePath+".catalogKey")
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range found {
		t.Error(finding)
	}
}

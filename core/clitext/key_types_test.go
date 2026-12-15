package clitext

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/keyguard"
)

const (
	localizedPackagePath = "github.com/Herrscherd/herrscher/core/localized"
	clitextPackagePath   = "github.com/Herrscherd/herrscher/core/clitext"
	hostPackagePath      = "github.com/Herrscherd/herrscher/core/host"
)

func TestKeyExpressionsAreDeclaredConstants(t *testing.T) {
	found, err := keyguard.Violations("../..", "./core/...", localizedPackagePath, "Key", clitextPackagePath+".ExternalKey", clitextPackagePath+".DeclaredKey", hostPackagePath+".catalogKey")
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range found {
		t.Error(finding)
	}
}

func TestDeclaredKeyAcceptsOnlyDeclaredKeys(t *testing.T) {
	if _, err := DeclaredKey(CmdHelpHealth); err != nil {
		t.Fatalf("DeclaredKey(CmdHelpHealth) = %v, want the key", err)
	}
	if _, err := DeclaredKey("cli.help.cmd.not.declared"); !errors.Is(err, ErrUndeclaredKey) {
		t.Fatalf("DeclaredKey(undeclared) = %v, want ErrUndeclaredKey", err)
	}
}

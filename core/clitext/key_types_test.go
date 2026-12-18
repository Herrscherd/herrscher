package clitext

import (
	"errors"
	"testing"
)

func TestDeclaredKeyAcceptsOnlyDeclaredKeys(t *testing.T) {
	if _, err := DeclaredKey(string(CommandHelpKey([]string{"health"}))); err != nil {
		t.Fatalf("DeclaredKey(health) = %v, want the key", err)
	}
	if _, err := DeclaredKey("cli.help.cmd.not.declared"); !errors.Is(err, ErrUndeclaredKey) {
		t.Fatalf("DeclaredKey(undeclared) = %v, want ErrUndeclaredKey", err)
	}
}

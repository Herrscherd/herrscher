package cli

import (
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
)

func mustRedactedName(t *testing.T, text string) command.Name {
	t.Helper()
	name, err := command.ParseName(text)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func mountRedactedLeaf(t *testing.T, reg *Registry, family, name string, leaf func(command.Name) command.LeafNode) {
	t.Helper()
	node := command.Family(mustRedactedName(t, family), contracts.RoleOperator, leaf(mustRedactedName(t, name)))
	if err := reg.Mount(command.Native(), node); err != nil {
		t.Fatalf("Mount %s %s: %v", family, name, err)
	}
}

func TestRedactedHidesABarePositionalTokenOfAMarkedCommand(t *testing.T) {
	reg := NewRegistry(nil)
	mountRedactedLeaf(t, reg, "session", "create", func(name command.Name) command.LeafNode {
		return command.Leaf(name, contracts.EffectRead, noopHandler).Param("clone", "", false).CredentialURL()
	})
	mountRedactedLeaf(t, reg, "agent", "create", func(name command.Name) command.LeafNode {
		return command.Leaf(name, contracts.EffectRead, noopHandler).Param("mcp", "", false).Secret()
	})
	tests := []struct {
		name  string
		path  []string
		input command.Input
		want  []string
	}{
		{
			name:  "session create",
			path:  []string{"session", "create"},
			input: command.Input{Args: map[string]string{"name": "s2"}, Rest: []string{"hunter2"}},
			want:  []string{"session", "create", "--name", "s2", RedactedValue},
		},
		{
			name:  "agent create",
			path:  []string{"agent", "create"},
			input: command.Input{Args: map[string]string{"name": "a1"}, Rest: []string{"hunter2"}},
			want:  []string{"agent", "create", "--name", "a1", RedactedValue},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := reg.Redacted(tt.path, tt.input)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("Redacted = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRedactedKeepsTheHostOfAPositionalCloneURLAndDropsItsToken(t *testing.T) {
	reg := NewRegistry(nil)
	mountRedactedLeaf(t, reg, "session", "create", func(name command.Name) command.LeafNode {
		return command.Leaf(name, contracts.EffectRead, noopHandler).Param("clone", "", false).CredentialURL()
	})
	input := command.Input{Args: map[string]string{"name": "s2"}, Rest: []string{"https://u:hunter2@host.example/r.git"}}
	got := strings.Join(reg.Redacted([]string{"session", "create"}, input), " ")
	if !strings.Contains(got, "host.example/r.git") {
		t.Fatalf("Redacted = %q, want the host and path shown", got)
	}
	if strings.Contains(got, "hunter2") || strings.Contains(got, "u:") {
		t.Fatalf("Redacted = %q, want the user and password dropped", got)
	}
}

func TestRedactedDropsTheUserPasswordAndQueryOfANamedCredentialURL(t *testing.T) {
	reg := NewRegistry(nil)
	mountRedactedLeaf(t, reg, "mcp", "add", func(name command.Name) command.LeafNode {
		return command.Leaf(name, contracts.EffectRead, noopHandler).Param("url", "", true).CredentialURL()
	})
	input := command.Input{Args: map[string]string{"url": "https://user:hunter2@host.example/r.git?token=hunter3"}}
	got := strings.Join(reg.Redacted([]string{"mcp", "add"}, input), " ")
	if !strings.Contains(got, "host.example/r.git") {
		t.Fatalf("Redacted = %q, want the host and path shown", got)
	}
	for _, secret := range []string{"user", "hunter2", "hunter3"} {
		if strings.Contains(got, secret) {
			t.Fatalf("Redacted = %q, want %q dropped", got, secret)
		}
	}
}

func TestRedactedLeavesAPositionalTokenOfAnUnmarkedCommandAsItIs(t *testing.T) {
	reg := NewRegistry(nil)
	input := command.Input{Rest: []string{"hunter2"}}
	got := reg.Redacted([]string{"notes", "write"}, input)
	if !slices.Equal(got, []string{"notes", "write", "hunter2"}) {
		t.Fatalf("Redacted = %q, want the token whole", got)
	}
}

func TestRedactedMasksAKnownTokenInAPositionalOfAnUnmarkedCommand(t *testing.T) {
	registerSecretShapes(t, "zqtk_")
	reg := NewRegistry(nil)
	input := command.Input{Rest: []string{"zqtk_abcdefghijklmnopqrstuvwx"}}
	got := reg.Redacted([]string{"notes", "write"}, input)
	if !slices.Equal(got, []string{"notes", "write", RedactedValue}) {
		t.Fatalf("Redacted = %q, want the known token masked", got)
	}
}

func TestRedactedLeavesProseAboutAnOptionInAPositionalAsItIs(t *testing.T) {
	reg := NewRegistry(nil)
	input := command.Input{Rest: []string{"use --token to auth", "the --password flag is documented"}}
	got := reg.Redacted([]string{"notes", "write"}, input)
	want := []string{"notes", "write", "use --token to auth", "the --password flag is documented"}
	if !slices.Equal(got, want) {
		t.Fatalf("Redacted = %q, want the prose whole", got)
	}
}

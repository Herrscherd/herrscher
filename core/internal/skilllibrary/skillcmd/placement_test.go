package skillcmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func shareWithOperator(t *testing.T, b *bench) {
	t.Helper()
	b.org(t, acme, circle{writers: []string{aliceOwner, authz.LocalPersonID}, readers: []string{aliceOwner, authz.LocalPersonID}})
}

func TestACopyOutsideTheLibraryIsShownToTheOperatorAndNotToAnyoneElse(t *testing.T) {
	b := newBench(t)
	shareWithOperator(t, b)
	b.mustRun(t, alice, "create", "notes", "--owner", "org:"+acme, "--body="+markdown("notes", "library"))
	root := t.TempDir()
	copied := filepath.Join(root, "notes", skilllibrary.MarkdownFile)
	writeFile(t, copied, markdown("notes", "copy"), 0o600)
	b.settings.Roots = []string{root}
	before, err := os.ReadFile(copied)
	if err != nil {
		t.Fatal(err)
	}

	shown := b.mustRun(t, local, "show", "notes")
	if !strings.Contains(shown, root) {
		t.Fatalf("operator show = %q, want the copy in %s", shown, root)
	}
	if strings.Contains(b.mustRun(t, alice, "show", "notes"), root) {
		t.Fatalf("show for alice names the root %s", root)
	}
	if encoded := b.mustRunJSON(t, alice, "show", "notes"); strings.Contains(encoded, `"copies"`) || strings.Contains(encoded, root) {
		t.Fatalf("show JSON for alice = %s, want no copies", encoded)
	}
	after, err := os.ReadFile(copied)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, before) {
		t.Fatalf("the copy changed to %q", after)
	}
}

func TestTheActivationOfASkillIsShownToTheOperatorOnly(t *testing.T) {
	b := newBench(t)
	shareWithOperator(t, b)
	b.mustRun(t, alice, "create", "notes", "--owner", "org:"+acme, "--body="+markdown("notes", "library"))
	if err := b.uses.SetSkillDefaultUse(skilllibrary.Activation{Name: "notes"}, true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.mustRunJSON(t, local, "show", "notes"), `"uses"`) {
		t.Fatal("operator show has no uses")
	}
	if encoded := b.mustRunJSON(t, alice, "show", "notes"); strings.Contains(encoded, `"uses"`) {
		t.Fatalf("show JSON for alice = %s, want no uses", encoded)
	}
}

func TestAHiddenAgentIsNeitherNamedNorCounted(t *testing.T) {
	b := newBench(t)
	shareWithOperator(t, b)
	b.mustRun(t, alice, "create", "notes", "--owner", "org:"+acme, "--body="+markdown("notes", "library"))
	if _, err := b.uses.SetSkillAgentUse("writer", skilllibrary.Activation{Name: "notes"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := b.uses.SetSkillAgentUse(hiddenAgent, skilllibrary.Activation{Name: "notes"}, true); err != nil {
		t.Fatal(err)
	}
	shown := b.mustRun(t, local, "show", "notes")
	if strings.Contains(shown, hiddenAgent) {
		t.Fatalf("show = %q names the hidden agent", shown)
	}
	if strings.Count(shown, "used by") != 1 {
		t.Fatalf("show = %q, want one agent counted", shown)
	}
}

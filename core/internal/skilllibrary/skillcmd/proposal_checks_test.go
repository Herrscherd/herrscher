package skillcmd

import (
	"strings"
	"testing"
)

func TestAProposalDetailListsTheChecksItPasses(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", "two"))
	encoded := b.mustRunJSON(t, alice, "proposal", "notes", "1")
	if !strings.Contains(encoded, `"checks":["frontmatter","secrets","links"]`) {
		t.Fatalf("proposal json = %s, want every check passed", encoded)
	}
}

func TestAProposalWithAPossibleSecretDoesNotListTheSecretsCheck(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", "export DB_PASSWORD=\"$(printf 'S3cr3tPassw0rdValue1')\""))
	encoded := b.mustRunJSON(t, alice, "proposal", "notes", "1")
	if strings.Contains(encoded, `"secrets"`) || !strings.Contains(encoded, `"checks":["frontmatter"`) {
		t.Fatalf("proposal json = %s, want frontmatter only", encoded)
	}
}

func TestAProposalWithANewLinkDoesNotListTheLinksCheck(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", "see https://new.test/x"))
	encoded := b.mustRunJSON(t, alice, "proposal", "notes", "1")
	if strings.Contains(encoded, `"links"`) {
		t.Fatalf("proposal json = %s, want no links check for a new host", encoded)
	}
}

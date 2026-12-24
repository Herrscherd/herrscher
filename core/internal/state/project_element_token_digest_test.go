package state

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestAPublicLinkTokenIsStoredAsADigest(t *testing.T) {
	st := newElementState(t)
	token, err := st.SetProjectElementVisibility("herrscher", projects.ElementSession, "lead", projects.VisibilityPublic, authz.PersonActor("alice"), orgNow())
	if err != nil {
		t.Fatal(err)
	}
	project, _ := st.FindProject("herrscher")
	if len(project.Elements) != 1 {
		t.Fatalf("elements = %+v, want the session alone", project.Elements)
	}
	if stored := project.Elements[0].Token; stored != hashOf(token) {
		t.Fatalf("stored token = %q, want the digest of the presented token", stored)
	}
	if !st.ElementVisibleTo("herrscher", projects.ElementSession, "lead", "carol", token) {
		t.Fatal("the presented token no longer opens the element")
	}
}

func hashOf(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

package state

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestAPublicLinkTokenIsStoredAsADigest(t *testing.T) {
	st := newElementState(t)
	token, err := st.SetProjectElementVisibility("herrscher", ElementSession, "lead", VisibilityPublic, PersonActor("alice"), orgNow())
	if err != nil {
		t.Fatal(err)
	}
	project, _ := st.FindProject("herrscher")
	stored := elementOf(project, ElementSession, "lead")
	if stored == nil || stored.Token == token {
		t.Fatal("the link token is stored in clear")
	}
	if stored.Token != hashOf(token) {
		t.Fatalf("stored token = %q, want the digest of the presented token", stored.Token)
	}
	if !st.ElementVisibleTo("herrscher", ElementSession, "lead", "carol", token) {
		t.Fatal("the presented token no longer opens the element")
	}
}

func hashOf(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

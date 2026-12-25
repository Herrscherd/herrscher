package organisationcmd_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

func TestAPersonIsAddedOnceAndHoldsTheirIdentities(t *testing.T) {
	opened := newDesk(t)
	opened.must(t, admin, "person", "add", "sam")
	opened.must(t, admin, "person", "link", "sam", "chat:1", "wireless:5521")
	if _, err := opened.as(t, admin, "person", "add", "sam"); !errors.Is(err, organisation.ErrPersonExists) {
		t.Errorf("a second sam = %v, want ErrPersonExists", err)
	}
	if text := opened.must(t, admin, "person", "list"); !strings.Contains(text, "sam") || !strings.Contains(text, "chat:1, wireless:5521") {
		t.Errorf("people = %q, want sam with both identities", text)
	}
}

func TestAnIdentityIsHeldByOnePerson(t *testing.T) {
	opened := newDesk(t)
	opened.must(t, admin, "person", "add", "sam")
	opened.must(t, admin, "person", "add", "alex")
	opened.must(t, admin, "person", "link", "--id", "sam", "chat:1")
	if _, err := opened.as(t, admin, "person", "link", "alex", "chat:1"); !errors.Is(err, organisation.ErrIdentityLinked) {
		t.Fatalf("err = %v, want ErrIdentityLinked", err)
	}
	if _, err := opened.as(t, admin, "person", "link", "carol", "chat:2"); !errors.Is(err, organisation.ErrPersonUnknown) {
		t.Fatalf("err = %v, want ErrPersonUnknown", err)
	}
}

func TestAMalformedPersonOrIdentityIsRefused(t *testing.T) {
	cases := []struct {
		argv []string
		want clitext.Key
	}{
		{[]string{"person", "add"}, clitext.HostFaultPersonIDMissing},
		{[]string{"person", "add", "two words"}, clitext.HostFaultPersonIDInvalid},
		{[]string{"person", "link", "local"}, clitext.HostFaultPersonIdentityBad},
		{[]string{"person", "link", "local", "not an identity"}, clitext.HostFaultPersonIdentityBad},
	}
	opened := newDesk(t)
	for _, tc := range cases {
		_, err := opened.as(t, admin, tc.argv...)
		requireKey(t, err, tc.want)
	}
}

func TestAFreshDaemonListsTheLocalPersonAlone(t *testing.T) {
	text := newDesk(t).must(t, admin, "person", "list")
	if lines := strings.Split(text, "\n"); len(lines) != 1 || !strings.HasPrefix(text, admin) {
		t.Fatalf("people = %q, want one local line", text)
	}
}

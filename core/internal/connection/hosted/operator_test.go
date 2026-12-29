package hosted

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestASignInLinkIsPostedInTheWordsOfItsKind(t *testing.T) {
	for _, tc := range []struct {
		code    contracts.Code
		browser bool
	}{{code: contracts.CodeConnectorSignIn}, {code: contracts.CodeConnectorSignInOAuth, browser: true}} {
		family := familyReaching(t, nil)
		link := connectors.SignInLink{Instance: connectors.Instance{Name: "box", Kind: connectorstest.KindLinked}, URL: "https://example.test/sign-in", Browser: tc.browser}
		if _, err := (operator{family: family.Family}).SendLink(t.Context(), "s1", link); err != nil {
			t.Fatal(err)
		}
		posted := family.posts.links
		if len(posted) != 1 || posted[0].session != "s1" || posted[0].notice.Code != tc.code {
			t.Fatalf("links = %+v, want one %v beside s1", posted, tc.code)
		}
		for name, want := range map[string]string{noticeFamily: testFamily, noticeInstance: "box", noticeKind: connectorstest.KindLinked, noticeLink: link.URL} {
			if got := argOf(posted[0].notice, name); got != want {
				t.Errorf("the link gives %v for %s, want %q", got, name, want)
			}
		}
	}
}

func TestARequestToAddFromATerminalNamesItsCommand(t *testing.T) {
	family := familyReaching(t, nil)
	family.voice.unheard = errors.New("nobody reads the session")
	name, err := contracts.ParseConnectorName("box")
	if err != nil {
		t.Fatal(err)
	}
	request := connectors.AddRequest{Name: name, Kind: connector.Kind{Name: connectorstest.KindKeyed}}
	if err := (operator{family: family.Family}).Ask("s1", request); !errors.Is(err, family.voice.unheard) {
		t.Fatalf("Ask = %v, want the reason nobody heard it", err)
	}
	asked := family.voice.asked
	if len(asked) != 1 || asked[0].notice.Code != contracts.CodeConnectorAddRequested || argOf(asked[0].notice, noticeCommand) != testFamily+" add box" {
		t.Fatalf("asked %+v, want the command that adds box", asked)
	}
}

package sessioncmd

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/following"
)

type fakeFollowers struct {
	outcome  following.Outcome
	err      error
	followed []following.Request
	released []string
	adopted  []following.Adoption
}

func (f *fakeFollowers) Follow(_ context.Context, asked following.Request) (following.Outcome, error) {
	f.followed = append(f.followed, asked)
	return f.outcome, f.err
}

func (f *fakeFollowers) Unfollow(_ context.Context, session, gateway string) (following.Outcome, error) {
	f.released = append(f.released, session+"/"+gateway)
	return f.outcome, f.err
}

func (f *fakeFollowers) Adopt(_ context.Context, asked following.Adoption) (following.Outcome, error) {
	f.adopted = append(f.adopted, asked)
	return f.outcome, f.err
}

func (f *fakeFollowers) run(t *testing.T, lang i18n.Language, args ...string) (string, error) {
	t.Helper()
	return dispatch(t.Context(), t, func(messages *clitext.Messages, name naming) []contracts.Command {
		return Follows(name, FollowNeeds{Messages: messages, Language: speaking(lang), Followers: f})
	}, lang, args...)
}

func TestFollowMirrorsAtEveryLevelByDefault(t *testing.T) {
	desk := &fakeFollowers{outcome: following.Outcome{Gateways: []string{"radio"}, Levels: map[string]string{"radio": "all"}, Live: true}}
	got, err := desk.run(t, i18n.English, "follow", "--name", "Alpha", "--gateway", " radio ")
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"session":"alpha","gateway":"radio","mode":"mirror","level":"all","gateways":["radio"],"levels":{"radio":"all"},"appliesAt":"live"}`; got != want {
		t.Errorf("follow answered %s, want %s", got, want)
	}
	want := following.Request{Session: "alpha", Gateway: "radio", Mode: following.Mirror, Level: audience.LevelAll}
	if len(desk.followed) != 1 || desk.followed[0] != want {
		t.Errorf("follow asked for %+v, want %+v", desk.followed, want)
	}
}

func TestFollowRefusesAModeOrALevelNobodyKnows(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want error
	}{
		{[]string{"follow", "--name", "alpha", "--gateway", "radio", "--mode", "sideways"}, following.ErrMode},
		{[]string{"follow", "--name", "alpha", "--gateway", "radio", "--level", "loud"}, following.ErrLevel},
		{[]string{"adopt-salon", "--name", "alpha", "--gateway", "radio", "--salon", "S1", "--level", "loud"}, following.ErrLevel},
	} {
		desk := &fakeFollowers{}
		if _, err := desk.run(t, i18n.English, tc.args...); !errors.Is(err, tc.want) {
			t.Errorf("%v = %v, want %v", tc.args, err, tc.want)
		}
		if len(desk.followed)+len(desk.adopted) != 0 {
			t.Errorf("%v changed the gateways", tc.args)
		}
	}
}

func TestUnfollowSaysWhenTheSalonStaysOpen(t *testing.T) {
	for lang, warning := range map[i18n.Language]string{
		i18n.English: "the gateway's salon could not be archived, it stays open and must be closed by hand",
		i18n.French:  "le salon de la passerelle n'a pas pu être archivé, il reste ouvert et doit être fermé à la main",
	} {
		desk := &fakeFollowers{outcome: following.Outcome{Gateways: []string{}, Levels: make(map[string]string), LeftOpen: true}}
		got, err := desk.run(t, lang, "unfollow", "--name", "alpha", "--gateway", "radio")
		if err != nil {
			t.Fatal(err)
		}
		if want := `{"session":"alpha","gateway":"radio","gateways":[],"levels":{},"appliesAt":"next-start","warning":"` + warning + `"}`; got != want {
			t.Errorf("unfollow answered %s, want %s", got, want)
		}
		if len(desk.released) != 1 || desk.released[0] != "alpha/radio" {
			t.Errorf("unfollow released %v, want alpha/radio", desk.released)
		}
	}
}

func TestAdoptSalonPassesTheSalonAndItsLevel(t *testing.T) {
	desk := &fakeFollowers{outcome: following.Outcome{Gateways: []string{"radio"}, Levels: map[string]string{"radio": "agreements"}}}
	got, err := desk.run(t, i18n.English, "adopt-salon", "--name", "alpha", "--gateway", "radio", "--salon", " S1 ", "--level", "agreements")
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"session":"alpha","gateway":"radio","level":"agreements","gateways":["radio"],"levels":{"radio":"agreements"},"appliesAt":"next-start"}`; got != want {
		t.Errorf("adopt-salon answered %s, want %s", got, want)
	}
	want := following.Adoption{Session: "alpha", Gateway: "radio", Level: audience.LevelAgreements, Salon: "S1"}
	if len(desk.adopted) != 1 || desk.adopted[0] != want {
		t.Errorf("adopt-salon asked for %+v, want %+v", desk.adopted, want)
	}
}

func TestARefusalToFollowIsWordedInTheLanguageOfThePerson(t *testing.T) {
	messages := clitext.NewMessages()
	for refusal, want := range map[error]string{
		following.ErrGateway:      "aucune passerelle de ce type n'est installée",
		following.ErrUnlinked:     "cette session n'est liée à aucune personne, elle ne peut pas être suivie",
		following.ErrUnbound:      "cette passerelle ne suit pas la session",
		following.ErrNoSalon:      "le salon de la passerelle n'a pas pu être ouvert, la session garde ses passerelles",
		following.ErrSalonInUse:   "le salon de la passerelle appartient déjà à une autre session, la session garde ses passerelles",
		following.ErrAdoptNothing: "le salon à adopter est absent ou inconnu de cette passerelle",
		following.ErrAdoptInUse:   "ce salon appartient déjà à une autre session",
		following.ErrAdoptBound:   "cette passerelle suit déjà la session, libérez-la avant d'adopter un salon",
	} {
		_, err := (&fakeFollowers{err: refusal}).run(t, i18n.French, "adopt-salon", "--name", "alpha", "--gateway", "radio", "--salon", "S1")
		if got, translated := messages.ErrorText(i18n.French, err); !translated || got != want {
			t.Errorf("%v is worded %q, %v; want %q", refusal, got, translated, want)
		}
	}
}

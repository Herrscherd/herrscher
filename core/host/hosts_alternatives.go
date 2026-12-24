package host

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const maxHostOffers = 3

// PlacementOffer is a host that could take a refused session now, by this daemon's own count.
type PlacementOffer struct {
	Name      string
	Unlimited bool
	Free      int
}

func (p hostPlacer) ReadyForSession(ctx context.Context, name, session, project string) (*state.HostSlot, error) {
	slot, err := p.Ready(ctx, name)
	if err == nil || ctx.Err() != nil || !refusedForRoom(err) {
		return slot, err
	}
	return nil, &AlternativesError{messages: p.messages, cause: err, session: session, project: project, offers: p.offersFor(name, project)}
}

func refusedForRoom(err error) bool {
	return retryableAdmission(err) || errors.Is(err, errHostWaitLimit)
}

func (p hostPlacer) offersFor(origin, project string) []PlacementOffer {
	if project != "" && !isPlainHostName(project) {
		return nil
	}
	offers := []PlacementOffer{{Name: fleet.Local, Unlimited: true}}
	want := p.wantedVersion()
	hosts := p.st.SnapshotHosts()
	for i := range hosts {
		if offer, ok := p.offerOf(hosts[i], origin, project, want); ok {
			offers = append(offers, offer)
		}
	}
	slices.SortStableFunc(offers, compareOffers)
	return offers[:min(len(offers), maxHostOffers)]
}

func (p hostPlacer) wantedVersion() string {
	if p.sourceVersion == nil {
		return ""
	}
	return p.sourceVersion()
}

func (p hostPlacer) offerOf(host fleet.Host, origin, project, want string) (PlacementOffer, bool) {
	if host.Name == origin || !isPlainHostName(host.Name) || host.Bin == "" || host.SSH == "" || host.KeyChanged != "" {
		return PlacementOffer{}, false
	}
	if checkProject(host, project) != nil {
		return PlacementOffer{}, false
	}
	if want != "" && host.Version != want {
		return PlacementOffer{}, false
	}
	if host.MaxSessions == 0 {
		return PlacementOffer{Name: host.Name, Unlimited: true}, true
	}
	free := host.MaxSessions - p.st.HostTaken(host.Name)
	return PlacementOffer{Name: host.Name, Free: free}, free > 0
}

func compareOffers(first, second PlacementOffer) int {
	if first.Unlimited != second.Unlimited {
		if first.Unlimited {
			return -1
		}
		return 1
	}
	if first.Free != second.Free {
		return second.Free - first.Free
	}
	return strings.Compare(first.Name, second.Name)
}

// AlternativesError is a refusal for a full or unreachable host that carries the other hosts proposed.
type AlternativesError struct {
	messages *clitext.Messages
	cause    error
	session  string
	project  string
	offers   []PlacementOffer
}

func (e *AlternativesError) Error() string {
	return e.Phrase(e.messages, i18n.English)
}

func (e *AlternativesError) Unwrap() error {
	return e.cause
}

// Offers returns the hosts proposed for the refused session, best first.
func (e *AlternativesError) Offers() []PlacementOffer {
	return slices.Clone(e.offers)
}

// Session returns the name of the refused session.
func (e *AlternativesError) Session() string {
	return e.session
}

// Project returns the project of the refused session, empty when it names none.
func (e *AlternativesError) Project() string {
	return e.project
}

// Phrase returns the refusal with the hosts that can take the session, each with the command that starts it there.
func (e *AlternativesError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	if len(e.offers) == 0 {
		return messages.CausedText(lang, e.cause, clitext.HostsAlternativesNone, nil)
	}
	commands := make([]string, 0, len(e.offers))
	for _, offer := range e.offers {
		commands = append(commands, e.offerText(messages, lang, offer))
	}
	return messages.CausedText(lang, e.cause, clitext.HostsAlternatives, map[string]any{clitext.ParamOffers: strings.Join(commands, "; ")})
}

func (e *AlternativesError) offerText(messages *clitext.Messages, lang i18n.Language, offer PlacementOffer) string {
	command := e.offerCommand(messages.For(lang), offer.Name)
	if offer.Unlimited {
		return messages.For(lang).Text(clitext.HostsOfferUnlimited, map[string]any{clitext.ParamCommand: command})
	}
	return messages.For(lang).Text(clitext.HostsOfferFree, map[string]any{clitext.ParamCommand: command, clitext.ParamCount: offer.Free})
}

func (e *AlternativesError) offerCommand(text *clitext.Translator, host string) string {
	if e.project == "" {
		return text.Text(clitext.HostsOfferCommand, clitext.Params{clitext.ParamSession: e.session, clitext.ParamHost: host})
	}
	return text.Text(clitext.HostsOfferCommandProject, clitext.Params{clitext.ParamSession: e.session, clitext.ParamHost: host, clitext.ParamProject: e.project})
}

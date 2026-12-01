package host

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const maxHostOffers = 3

const (
	offerSessionParam = "Session"
	offerHostParam    = "Host"
	offerProjectParam = "Project"
	offerCommandParam = "Command"
	offerOffersParam  = "Offers"
)

type hostOffer struct {
	name      string
	unlimited bool
	free      int
}

func (p hostPlacer) ReadyForSession(ctx context.Context, name, session, project string) (*state.HostSlot, error) {
	slot, err := p.Ready(ctx, name)
	if err == nil || ctx.Err() != nil || !refusedForRoom(err) {
		return slot, err
	}
	return nil, &hostAlternativesError{messages: p.messages, cause: err, session: session, project: project, offers: p.offersFor(name, project)}
}

func refusedForRoom(err error) bool {
	return retryableAdmission(err) || errors.Is(err, errHostWaitLimit)
}

func (p hostPlacer) offersFor(origin, project string) []hostOffer {
	if project != "" && !isPlainHostName(project) {
		return nil
	}
	offers := []hostOffer{{name: state.LocalHost, unlimited: true}}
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

func (p hostPlacer) offerOf(host state.Host, origin, project, want string) (hostOffer, bool) {
	if host.Name == origin || !isPlainHostName(host.Name) || host.Bin == "" || host.SSH == "" || host.KeyChanged != "" {
		return hostOffer{}, false
	}
	if checkProject(host, project) != nil {
		return hostOffer{}, false
	}
	if want != "" && host.Version != want {
		return hostOffer{}, false
	}
	if host.MaxSessions == 0 {
		return hostOffer{name: host.Name, unlimited: true}, true
	}
	free := host.MaxSessions - p.st.HostTaken(host.Name)
	return hostOffer{name: host.Name, free: free}, free > 0
}

func compareOffers(first, second hostOffer) int {
	if first.unlimited != second.unlimited {
		if first.unlimited {
			return -1
		}
		return 1
	}
	if first.free != second.free {
		return second.free - first.free
	}
	return strings.Compare(first.name, second.name)
}

type hostAlternativesError struct {
	messages *hostMessages
	cause    error
	session  string
	project  string
	offers   []hostOffer
}

func (e *hostAlternativesError) Error() string {
	return e.render(e.messages, i18n.English)
}

func (e *hostAlternativesError) Unwrap() error {
	return e.cause
}

func (e *hostAlternativesError) render(messages *hostMessages, lang i18n.Language) string {
	detail := errorTextIn(messages, lang, e.cause)
	if len(e.offers) == 0 {
		return messages.text(lang, "hosts.alternatives_none", map[string]any{detailParam: detail})
	}
	commands := make([]string, 0, len(e.offers))
	for _, offer := range e.offers {
		commands = append(commands, e.offerText(messages, lang, offer))
	}
	return messages.text(lang, "hosts.alternatives", map[string]any{detailParam: detail, offerOffersParam: strings.Join(commands, "; ")})
}

func (e *hostAlternativesError) offerText(messages *hostMessages, lang i18n.Language, offer hostOffer) string {
	commandKey := "hosts.offer_command"
	if e.project != "" {
		commandKey = "hosts.offer_command_project"
	}
	command := messages.text(lang, commandKey, map[string]any{
		offerSessionParam: e.session,
		offerHostParam:    offer.name,
		offerProjectParam: e.project,
	})
	if offer.unlimited {
		return messages.text(lang, "hosts.offer_unlimited", map[string]any{offerCommandParam: command})
	}
	return messages.text(lang, "hosts.offer_free", map[string]any{offerCommandParam: command, countParam: offer.free})
}

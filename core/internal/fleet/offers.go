package fleet

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const maxOffers = 3

// Offer is a host that could take a refused session now, by this daemon's own count.
type Offer struct {
	Name      string
	Unlimited bool
	Free      int
}

// Request is a session that looks for a place. Project is empty when the session names none.
type Request struct {
	Host    string
	Session string
	Project string
}

// AdmitOrOffer takes a place for request, and names the other hosts that could take the session when the one it asks for has no room.
func (p *Placement) AdmitOrOffer(ctx context.Context, request Request, reserve Reserve) error {
	err := p.AdmitOrWait(ctx, request.Host, reserve)
	if err == nil || ctx.Err() != nil || !refusedForRoom(err) {
		return err
	}
	return &AlternativesError{Cause: err, Request: request, Offers: p.offersFor(request)}
}

func refusedForRoom(err error) bool {
	return retryable(err) || errors.Is(err, ErrWaitLimit)
}

func (p *Placement) offersFor(request Request) []Offer {
	if request.Project != "" && !PlainName(request.Project) {
		return nil
	}
	offers := []Offer{{Name: Local, Unlimited: true}}
	want := p.needs.Version()
	hosts := p.needs.Hosts.SnapshotHosts()
	for index := range hosts {
		if offer, ok := p.offerOf(&hosts[index], request, want); ok {
			offers = append(offers, offer)
		}
	}
	slices.SortStableFunc(offers, compareOffers)
	return offers[:min(len(offers), maxOffers)]
}

func (p *Placement) offerOf(host *Host, request Request, want string) (Offer, bool) {
	if host.Name == request.Host || !PlainName(host.Name) || host.Bin == "" || host.SSH == "" || host.KeyChanged != "" {
		return Offer{}, false
	}
	if host.CheckProject(request.Project) != nil {
		return Offer{}, false
	}
	if want != "" && host.Version != want {
		return Offer{}, false
	}
	if host.MaxSessions == 0 {
		return Offer{Name: host.Name, Unlimited: true}, true
	}
	free := host.MaxSessions - p.needs.Hosts.HostTaken(host.Name)
	return Offer{Name: host.Name, Free: free}, free > 0
}

func compareOffers(first, second Offer) int {
	if first.Unlimited != second.Unlimited {
		if first.Unlimited {
			return -1
		}
		return 1
	}
	return cmp.Or(cmp.Compare(second.Free, first.Free), strings.Compare(first.Name, second.Name))
}

// AlternativesError is the refusal of a host without room, or out of reach, with the other hosts proposed, best first.
type AlternativesError struct {
	Cause   error
	Request Request
	Offers  []Offer
}

func (e *AlternativesError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *AlternativesError) Unwrap() error {
	return e.Cause
}

// Phrase returns the refusal in lang with the hosts that can take the session, each with the command that starts it there.
func (e *AlternativesError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	if len(e.Offers) == 0 {
		return messages.CausedText(lang, e.Cause, clitext.HostsAlternativesNone, nil)
	}
	commands := make([]string, 0, len(e.Offers))
	for _, offer := range e.Offers {
		commands = append(commands, e.offerText(messages.For(lang), offer))
	}
	return messages.CausedText(lang, e.Cause, clitext.HostsAlternatives, clitext.Params{clitext.ParamOffers: strings.Join(commands, "; ")})
}

func (e *AlternativesError) offerText(text *clitext.Translator, offer Offer) string {
	command := e.offerCommand(text, offer.Name)
	if offer.Unlimited {
		return text.Text(clitext.HostsOfferUnlimited, clitext.Params{clitext.ParamCommand: command})
	}
	return text.Text(clitext.HostsOfferFree, clitext.Params{clitext.ParamCommand: command, clitext.ParamCount: offer.Free})
}

func (e *AlternativesError) offerCommand(text *clitext.Translator, host string) string {
	if e.Request.Project == "" {
		return text.Text(clitext.HostsOfferCommand, clitext.Params{clitext.ParamSession: e.Request.Session, clitext.ParamHost: host})
	}
	return text.Text(clitext.HostsOfferCommandProject, clitext.Params{clitext.ParamSession: e.Request.Session, clitext.ParamHost: host, clitext.ParamProject: e.Request.Project})
}

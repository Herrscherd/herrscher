package following

import (
	"errors"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrSalonHeld is returned by Records when another session, or another gateway of the session, already talks in a salon.
var ErrSalonHeld = errors.New("the salon already holds a conversation")

var (
	// ErrMode is returned for a mode that is neither Mirror nor Transfer.
	ErrMode = localized.NewSentinel(clitext.HostFaultFollowMode, "the follow mode is mirror or transfer")
	// ErrLevel is returned for a notification level no gateway knows.
	ErrLevel = localized.NewSentinel(clitext.HostFaultFollowLevel, "the notification level is all or agreements")
	// ErrGateway is returned for a gateway kind that is not installed.
	ErrGateway = localized.NewSentinel(clitext.HostFaultFollowGateway, "no gateway of this kind is installed")
	// ErrUnlinked is returned for a session that belongs to no person.
	ErrUnlinked = localized.NewSentinel(clitext.HostFaultFollowUnlinked, "this session is linked to no person, so it cannot be followed")
	// ErrUnbound is returned when the gateway to release does not follow the session.
	ErrUnbound = localized.NewSentinel(clitext.HostFaultFollowUnbound, "this gateway does not follow the session")
	// ErrGatewayCut is returned when the gateway is switched off, so that it cannot follow a session.
	ErrGatewayCut = localized.NewSentinel(clitext.HostFaultFollowGatewayCut, "the gateway is switched off, so it cannot follow the session")
	// ErrNoSalon is returned when the gateway is installed but does not run here, so that nothing can open its salon.
	ErrNoSalon = localized.NewSentinel(clitext.HostFaultFollowSalon, "the gateway's salon could not be opened, the session keeps its gateways")
	// ErrSalonInUse is returned when the salon opened for a session already belongs to another one.
	ErrSalonInUse = localized.NewSentinel(clitext.HostFaultFollowSalonInUse, "the gateway's salon already belongs to another session, the session keeps its gateways")
	// ErrAdoptNothing is returned when no salon to adopt is named.
	ErrAdoptNothing = localized.NewSentinel(clitext.HostFaultAdoptSalon, "the salon to adopt is missing or unknown to this gateway")
	// ErrAdoptInUse is returned when the salon to adopt already belongs to another session.
	ErrAdoptInUse = localized.NewSentinel(clitext.HostFaultAdoptSalonInUse, "this salon already belongs to another session")
	// ErrAdoptBound is returned when the gateway of the salon to adopt already follows the session.
	ErrAdoptBound = localized.NewSentinel(clitext.HostFaultAdoptBound, "this gateway already follows the session, release it before adopting a salon")
)

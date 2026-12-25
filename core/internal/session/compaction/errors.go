package compaction

import (
	"errors"
	"fmt"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgecall"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrUnsupported reports a session whose backend cannot compact.
	ErrUnsupported = localized.NewSentinel(clitext.HostFaultCompactUnsupported, "its backend does not implement Compactor")
	// ErrQueueFull reports a compaction the turn queue had no room for.
	ErrQueueFull = localized.NewSentinel(clitext.HostFaultCompactQueueFull, "the turn queue is full, the compaction was not queued")
	// ErrNoFactory reports a compactor plugin that builds nothing.
	ErrNoFactory = localized.NewSentinel(clitext.HostFaultNoCompactorFactory, "is a compactor plugin but provides no Compactor factory")
	// ErrNilCompactor reports a compactor plugin that built nothing.
	ErrNilCompactor = localized.NewSentinel(clitext.HostFaultNilCompactor, "its Compactor factory returned no stage")
	// ErrNoPlugin reports a stage named in the stack that no plugin provides.
	ErrNoPlugin = localized.NewSentinel(clitext.HostFaultNoCompactorPlugin, "no compactor plugin is registered under this name")
)

type unavailableError struct {
	cause  error
	reason string
}

func (e unavailableError) Error() string {
	return e.reason
}

func (e unavailableError) Unwrap() error {
	return e.cause
}

func (e unavailableError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeCompactUnavailable, Args: []contracts.Arg{contracts.Text("Reason", e.reason)}}
}

func unsupported(session, vendor string) error {
	return unavailableError{
		cause:  ErrUnsupported,
		reason: fmt.Sprintf("session %q runs %q: its backend does not implement Compactor", session, vendor),
	}
}

func queueFull(session string) error {
	return unavailableError{
		cause:  ErrQueueFull,
		reason: fmt.Sprintf("session %q: the turn queue is full, the compaction was not queued", session),
	}
}

// SettingsError reports a stage of the stack whose settings are missing.
type SettingsError struct {
	Stage   string
	Missing *contracts.MissingSettingsError
}

func (e *SettingsError) Error() string {
	return e.Missing.Error()
}

func (e *SettingsError) Unwrap() error {
	return e.Missing
}

// Notice names the settings to fill in.
func (e *SettingsError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSettingMissing, Args: []contracts.Arg{contracts.Text("Settings", strings.Join(e.Missing.Missing, ", "))}}
}

func knownReason(err error) (string, bool) {
	switch {
	case errors.Is(err, bridgelink.ErrGone):
		return eventwire.CompactReasonBridgeGone, true
	case errors.Is(err, ErrNoFactory):
		return eventwire.CompactReasonNoCompactorFactory, true
	case errors.Is(err, ErrNilCompactor):
		return eventwire.CompactReasonNilCompactor, true
	case errors.Is(err, ErrNoPlugin):
		return eventwire.CompactReasonNoCompactorPlugin, true
	case errors.Is(err, historywire.ErrNoHistoryEditor):
		return eventwire.CompactReasonNoHistoryPort, true
	case errors.Is(err, bridgecall.ErrHistoryTimeout):
		return eventwire.CompactReasonHistoryTimeout, true
	case errors.Is(err, bridgecall.ErrCompactionTimeout):
		return eventwire.CompactReasonCompactionTimeout, true
	case errors.Is(err, bridgelink.ErrFull):
		return eventwire.CompactReasonTurnQueueFull, true
	case errors.Is(err, bridgelink.ErrFullAfterSend):
		return eventwire.CompactReasonTurnQueueFullAfterSend, true
	case errors.Is(err, bridgelink.ErrStopped):
		return eventwire.CompactReasonDemuxStopped, true
	case errors.Is(err, historywire.ErrHistoryTooLarge):
		return eventwire.CompactReasonHistoryTooLarge, true
	case errors.Is(err, bridgecall.ErrTooManyEdits):
		return eventwire.CompactReasonTooManyEdits, true
	}
	return "", false
}

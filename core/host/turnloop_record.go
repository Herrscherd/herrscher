package host

import (
	"context"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/bridge"
)

func (d *sessionDriver) resolveAttachments(ctx context.Context, message contracts.Message) []string {
	if len(message.Attachments) == 0 {
		return nil
	}
	return bridge.ResolveAttachments(ctx, Logger(false).With("component", "bridge"), nil, message, d.name, d.audience.AttachmentHosts())
}

func (d *sessionDriver) currentTurnID() string {
	return d.signature.TurnID()
}

func (d *sessionDriver) enforceTokenGuard(ctx context.Context, guard *tokenGuard, e contracts.Event) {
	spent, over := guard.trips(e)
	if !over {
		return
	}
	d.Interrupt()
	d.voice.ShowNotice(ctx, tokenCeilingNotice(spent, guard.headroom))
}

func tokenCeilingNotice(spent, margin uint64) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeTurnTokenCeiling, Args: []contracts.Arg{
		contracts.Text("Spent", strconv.FormatUint(spent, 10)),
		contracts.Text("Margin", strconv.FormatUint(margin, 10)),
	}}
}

func turnTokens(event contracts.Event) uint64 {
	total := 0
	if event.Tokens > 0 {
		total += event.Tokens
	}
	if event.TokensIn > 0 {
		total += event.TokensIn
	}
	return uint64(total)
}

package host

import (
	"bytes"
	"context"
	"log/slog"
	"math"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/timeline"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestTheLedgerWarnsAndSendsTheSpendWhenTheToolOutputsCannotBeEncoded(t *testing.T) {
	var logs bytes.Buffer
	var sent []usage.Record
	spending := sessionSpending{session: "s", keep: func(_ context.Context, records []usage.Record) { sent = append(sent, records...) }, log: slog.New(slog.NewTextHandler(&logs, nil))}
	calls := []timeline.Call{{Tool: "bash", OutputTokens: 3, OutputMeasured: true}}

	spending.turn(t.Context(), record.Spent{Reply: contracts.ReplyEvent{Spend: contracts.Spend{TokensIn: 5, Cost: math.NaN()}}, Calls: calls})

	if count := strings.Count(logs.String(), "usage tool outputs not recorded"); count != 1 {
		t.Fatalf("warnings = %d, want the tool outputs not recorded warning once:\n%s", count, logs.String())
	}
	if len(sent) != 1 || sent[0].In != 5 || sent[0].ToolOutputs != nil {
		t.Fatalf("sent records = %+v, want the spend of the turn sent without tool outputs", sent)
	}
}

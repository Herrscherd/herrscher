package operatorpost_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

var errRefused = errors.New("the platform refused")

type voice struct {
	said []contracts.Code
}

func (v *voice) timesAbandoned() int {
	count := 0
	for _, code := range v.said {
		if code == contracts.CodeTurnInterrupted {
			count++
		}
	}
	return count
}

type desk struct {
	gateway.Gateway
	voice

	withdrawn      []contracts.MessageID
	refusals       int
	refused        contracts.MessageID
	postRefusals   int
	postError      error
	beforeWithdraw func()
}

func (d *desk) Manifest() contracts.Manifest { return contracts.Manifest{Kind: "chat"} }

func (d *desk) PostNoticeForOperator(_ context.Context, _ contracts.Conversation, _ i18n.Language, notice contracts.Notice) (contracts.MessageID, error) {
	if d.postRefusals > 0 {
		d.postRefusals--
		return "", errRefused
	}
	d.said = append(d.said, notice.Code)
	return contracts.MessageID("message-" + strconv.Itoa(len(d.said))), d.postError
}

func (d *desk) WithdrawForOperator(_ context.Context, _ contracts.Conversation, msg contracts.MessageID) error {
	if d.beforeWithdraw != nil {
		d.beforeWithdraw()
	}
	if msg == d.refused {
		return errRefused
	}
	if d.refusals > 0 {
		d.refusals--
		return errRefused
	}
	d.withdrawn = append(d.withdrawn, msg)
	return nil
}

type lobby struct {
	gateway.Gateway
	voice
}

func (l *lobby) Manifest() contracts.Manifest { return contracts.Manifest{Kind: "lobby"} }

func (l *lobby) Notify(_ context.Context, _ contracts.Conversation, _ i18n.Language, notice contracts.Notice) (contracts.MessageID, error) {
	l.said = append(l.said, notice.Code)
	return contracts.MessageID("notice-" + strconv.Itoa(len(l.said))), nil
}

func turnInterrupted(id string) operatorpost.Wait {
	return operatorpost.Wait{ID: id, Lang: i18n.English, Code: contracts.CodeTurnInterrupted}
}

func signInNotice() contracts.Notice { return contracts.Notice{Code: contracts.CodeMCPSignInRequired} }

func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }

type allDay struct{}

func (allDay) Contains(time.Time) bool { return true }

func (allDay) UntilEnd(time.Time) time.Duration { return time.Hour }

func alwaysQuiet() quiet.Gate {
	return quiet.New(quiet.Needs{Hours: func() quiet.Hours { return allDay{} }, Now: time.Now})
}

func audienceOf(gateways ...gateway.Gateway) operatorpost.Audience {
	audience := operatorpost.Audience{Lang: i18n.English, Log: discard()}
	for _, chatGateway := range gateways {
		audience.Rooms = append(audience.Rooms, operatorpost.Room{Gateway: chatGateway, Conversation: contracts.Conversation{Gateway: chatGateway.Manifest().Kind, ID: "room"}})
	}
	return audience
}

func ledgerPath(dir string) string { return filepath.Join(dir, "posts.json") }

func ledgerIn(dir string, log *slog.Logger) *operatorpost.Ledger {
	return operatorpost.NewLedger(operatorpost.Needs{Path: ledgerPath(dir), Aside: ledgerPath(dir) + ".aside", Write: atomicfile.Write, Log: log})
}

func note(t *testing.T, dir string, records ...operatorpost.Record) {
	t.Helper()
	raw, err := json.Marshal(records)
	if err != nil {
		t.Fatalf("encode the ledger: %v", err)
	}
	if err := os.WriteFile(ledgerPath(dir), raw, 0o600); err != nil {
		t.Fatalf("write the ledger: %v", err)
	}
}

func noted(t *testing.T, dir string) []operatorpost.Record {
	t.Helper()
	raw, err := os.ReadFile(ledgerPath(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatalf("read the ledger: %v", err)
	}
	var records []operatorpost.Record
	if err := json.Unmarshal(raw, &records); err != nil {
		t.Fatalf("decode the ledger: %v", err)
	}
	return records
}

func restart(t *testing.T, dir string, gateways ...gateway.Gateway) []operatorpost.Record {
	t.Helper()
	return restartWith(t, ledgerIn(dir, discard()), operatorpost.Restart{Gateways: gateways})
}

func restartWith(t *testing.T, ledger *operatorpost.Ledger, restart operatorpost.Restart) []operatorpost.Record {
	t.Helper()
	kept, err := ledger.WithdrawLeft(t.Context(), restart)
	if err != nil {
		t.Fatalf("WithdrawLeft: %v", err)
	}
	return kept
}

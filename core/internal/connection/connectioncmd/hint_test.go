package connectioncmd

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	hintedKey = "sk-ant-api03-Qw3rTyUiOpAsDfGhJkLzXcVbNm-middle-segment-4f2a"
	wantHint  = `"keyHint":"sk-ant…4f2a"`
)

func hintDesk(t *testing.T, owner, key string) *desk {
	t.Helper()
	d := newDesk(t)
	d.declare(work, owner)
	if err := d.tokens().Store(t.Context(), work, key); err != nil {
		t.Fatal(err)
	}
	return d
}

func (d *desk) listJSON(ctx context.Context) string {
	d.t.Helper()
	input := args()
	input.JSON = true
	text := d.mustRun(ctx, verbList, input)
	if !strings.Contains(text, `"id":"`+work+`"`) {
		d.t.Fatalf("list = %s, want the connection listed", text)
	}
	return text
}

func TestTheKeyHintShowsAtMostThePublicPrefixAndTheLastFourCharacters(t *testing.T) {
	tests := []struct {
		name, key, want string
	}{
		{name: "a known vendor prefix is kept", key: hintedKey, want: wantHint},
		{name: "a project key keeps its public prefix", key: "sk-proj-AbCdEfGhIjKlMnOpQrStUv-4f2a", want: `"keyHint":"sk-proj…4f2a"`},
		{name: "a generic sk key keeps its public prefix", key: "sk-abcdefghijklmnopqrstuvwxyz0123wxyz", want: `"keyHint":"sk…wxyz"`},
		{name: "a short key has no hint", key: "sk-ant-short-4f2a"},
		{name: "a key whose prefix is not a known vendor shows only the tail", key: "ab-cdefg-ijklmnopqrstuvwxyz0123wxyz", want: `"keyHint":"…wxyz"`},
		{name: "a key without a dash shows only the tail", key: "abcdefghijklmnopqrstuvwxyz0123wxyz", want: `"keyHint":"…wxyz"`},
		{name: "a long first segment is not a prefix", key: "abcdefgh-ijklmnop-qrstuvwxyz0123wxyz", want: `"keyHint":"…wxyz"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := hintDesk(t, state.LocalPersonID, tt.key).listJSON(asOperator(t))
			if !strings.Contains(out, tt.want) || tt.want == "" && strings.Contains(out, "keyHint") {
				t.Fatalf("list = %s, want %q", out, tt.want)
			}
			if strings.Contains(out, tt.key) || strings.Contains(out, "middle-segment") {
				t.Fatalf("list leaks the key: %s", out)
			}
		})
	}
}

func TestTheKeyHintIsShownOnlyToTheOwnerOrTheOperator(t *testing.T) {
	tests := []struct {
		name   string
		owner  string
		caller connection.Caller
		want   bool
	}{
		{name: "the operator sees the hint of any owner", owner: ana, caller: connection.Caller{Person: state.LocalPersonID, Operator: true}, want: true},
		{name: "the owner sees the hint of their connection", owner: ana, caller: connection.Caller{Person: ana}, want: true},
		{name: "another person gets no hint", owner: ana, caller: connection.Caller{Person: bob}},
		{name: "a caller nobody knows gets no hint", owner: state.LocalPersonID},
		{name: "a session acting for the owner gets no hint", owner: ana, caller: connection.Caller{Person: ana, Session: "s1"}},
		{name: "a session of the operator gets no hint", owner: state.LocalPersonID, caller: connection.Caller{Person: state.LocalPersonID, Session: "s1", Operator: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := hintDesk(t, tt.owner, hintedKey).listJSON(as(t, tt.caller))
			if got := strings.Contains(out, wantHint); got != tt.want {
				t.Fatalf("hint shown = %t, want %t: %s", got, tt.want, out)
			}
			if strings.Contains(out, hintedKey) {
				t.Fatalf("list leaks the key: %s", out)
			}
		})
	}
}

func TestTheKeyHintOfAnOwnerlessConnectionStaysHiddenFromAnUnknownCaller(t *testing.T) {
	d := hintDesk(t, state.LocalPersonID, hintedKey)
	for idx := range d.store.ConnectionMarks {
		d.store.ConnectionMarks[idx].Owner = ""
	}
	if out := d.listJSON(as(t, connection.Caller{})); strings.Contains(out, "keyHint") {
		t.Fatalf("the hint of an ownerless connection is shown to a caller nobody knows: %s", out)
	}
	if out := d.listJSON(asOperator(t)); !strings.Contains(out, wantHint) {
		t.Fatalf("the operator control does not show the hint, the test proves nothing: %s", out)
	}
}

func TestOnlyTheJSONListOpensTheVaultAndItAnswersWhenTheVaultIsDamaged(t *testing.T) {
	d := hintDesk(t, state.LocalPersonID, hintedKey)
	if err := os.WriteFile(vault.FilePath(d.vaultDir), []byte("not a vault"), 0o600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	d.mustRun(asOperator(t), verbList, args())
	if logs.Len() != 0 {
		t.Fatalf("the list in text read the vault: %s", logs.String())
	}
	if out := d.listJSON(asOperator(t)); strings.Contains(out, "keyHint") {
		t.Fatalf("the list carries a hint after a vault failure: %s", out)
	}
	if !strings.Contains(logs.String(), "vault cannot be read") {
		t.Fatalf("the list in JSON did not read the vault: %q", logs.String())
	}
}

package connectioncmd

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const tokenSentinel = "herrscher-sentinel-testbackend-oauth-7c3d"

func (d *desk) addWithToken(ref, typed string) (string, error) {
	d.t.Helper()
	d.secret = func() (string, error) { return typed, nil }
	return d.run(asOperator(d.t), verbAdd, args(paramRef, ref, paramToken, flagOn))
}

func (d *desk) mustAddWithToken(ref string) string {
	d.t.Helper()
	reply, err := d.addWithToken(ref, tokenSentinel+"\n")
	if err != nil {
		d.t.Fatal(err)
	}
	return reply
}

func (d *desk) keptToken(connID string) string {
	d.t.Helper()
	token, _, err := d.tokens().Load(d.t.Context(), connID)
	if err != nil {
		d.t.Fatal(err)
	}
	return token
}

func TestTheTokenIsKeptInTheVaultAndShownNowhere(t *testing.T) {
	d := newDesk(t)
	reply := d.mustAddWithToken(work)
	if got := d.keptToken(work); got != tokenSentinel {
		t.Fatalf("token = %q, want the one typed", got)
	}
	if _, err := os.Stat(d.accounts.Root); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("accounts dir stat = %v, want no profile written", err)
	}
	asJSON := args()
	asJSON.JSON = true
	for _, output := range []string{reply, d.mustRun(asOperator(t), verbList, args()), d.mustRun(asOperator(t), verbList, asJSON)} {
		if !strings.Contains(output, work) || strings.Contains(output, tokenSentinel) {
			t.Fatalf("output = %q, want the connection without its token", output)
		}
	}
	requireNoPlaintextUnder(t, d.vaultDir)
}

func requireNoPlaintextUnder(t *testing.T, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		body, readErr := os.ReadFile(path)
		if strings.Contains(string(body), tokenSentinel) {
			t.Errorf("%s holds the token in clear", path)
		}
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNoTokenIsAskedWithoutTheOption(t *testing.T) {
	d := newDesk(t)
	d.mustRun(asOperator(t), verbAdd, args(paramRef, work))
	if got := d.keptToken(work); got != "" {
		t.Fatalf("token = %q, want none", got)
	}
}

func TestRemoveForgetsTheTokenWithTheConnection(t *testing.T) {
	d := newDesk(t)
	d.mustAddWithToken(work)
	d.mustRun(asOperator(t), verbRemove, args(paramRef, work))
	if got := d.keptToken(work); got != "" {
		t.Fatalf("token = %q after the remove, want none", got)
	}
}

func TestRemoveRefusedForABoundConnectionKeepsItsToken(t *testing.T) {
	d := newDesk(t)
	d.mustAddWithToken(work)
	d.session("s1", state.LocalPersonID, work)
	_, err := d.run(asOperator(t), verbRemove, args(paramRef, work))
	if _, inUse := errors.AsType[*connection.InUseError](err); !inUse {
		t.Fatalf("err = %v, want the removal refused because a session uses the connection", err)
	}
	if d.keptToken(work) != tokenSentinel || len(d.listed()) != 1 {
		t.Fatal("the refused removal must keep the connection and its token")
	}
}

func TestAnOrphanTokenNamesTheCommandThatRemovesIt(t *testing.T) {
	d := newDesk(t)
	d.mustAddWithToken(work)
	d.breakVault()
	_, err := d.run(asOperator(t), verbRemove, args(paramRef, work))
	warning, ok := errors.AsType[*localized.Error](err)
	if !ok {
		t.Fatalf("err = %v, want the orphan token warning", err)
	}
	const command = "herrscher vault rm " + backendfixture.TokenVaultPrefix + "work"
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		if text, renderErr := warning.Render(lang); renderErr != nil || !strings.Contains(text, command) {
			t.Fatalf("%v warning = %q, %v, want the exact removal command %q", lang, text, renderErr, command)
		}
	}
	if rows := d.listed(); len(rows) != 0 {
		t.Fatalf("rows = %+v, want the connection removed even though its token stays", rows)
	}
}

func TestNothingStaysDeclaredWhenTheTokenIsNotKept(t *testing.T) {
	tests := []struct {
		name  string
		ref   string
		typed string
		setup func(*desk)
		want  error
	}{
		{name: "the vault cannot be written", ref: work, typed: tokenSentinel, setup: (*desk).breakVault},
		{name: "the backend takes no token", ref: plainKind + ":work", typed: tokenSentinel, want: connection.ErrTokenVendor},
		{name: "the token is empty", ref: work, typed: "   \n", want: errTokenEmpty},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newDesk(t)
			if tt.setup != nil {
				tt.setup(d)
			}
			_, err := d.addWithToken(tt.ref, tt.typed)
			if err == nil || tt.want != nil && !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if strings.Contains(err.Error(), tokenSentinel) {
				t.Fatalf("err = %q, must not carry the token", err)
			}
			if rows := d.listed(); len(rows) != 0 {
				t.Fatalf("rows = %+v, want the declared connection rolled back", rows)
			}
		})
	}
}

func TestARemoveDuringTheTokenPromptLeavesNoOrphanToken(t *testing.T) {
	d := newDesk(t)
	d.secret = func() (string, error) {
		d.mustRun(asOperator(t), verbRemove, args(paramRef, work))
		return tokenSentinel, nil
	}
	_, err := d.run(asOperator(t), verbAdd, args(paramRef, work, paramToken, flagOn))
	if !errors.Is(err, connection.ErrUnknown) {
		t.Fatalf("err = %v, want the add refused with ErrUnknown once the connection was removed", err)
	}
	if d.keptToken(work) != "" || len(d.listed()) != 0 {
		t.Fatal("a removed connection must leave no token and no row")
	}
}

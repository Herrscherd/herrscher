package connectioncmd

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
)

func withAccess(input contracts.Input, level string) contracts.Input {
	input.Args = map[string]string{paramAccess: level}
	return input
}

func requireAccessRefused(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
	noticed, ok := errors.AsType[contracts.NoticeError](err)
	if !ok || noticed.Notice().Code != contracts.CodeAccessRefused {
		t.Fatalf("err = %v, want a refusal that carries the access refused notice", err)
	}
}

func TestShareRecordsTheLevelAndWhoGaveIt(t *testing.T) {
	d := newDesk(t, work)
	d.mustRun(asOperator(t), verbShare, withAccess(words(work, ana), contracts.LevelWrite.String()))
	share, found := d.store.ShareOf(work, ana)
	if !found || share.Level != contracts.LevelWrite || share.GrantedBy != authz.LocalPersonID || share.Origin != connection.ShareOriginCommand {
		t.Fatalf("share = %+v, found %v, want a write share given by the local person", share, found)
	}
	if !share.CreatedAt.Equal(noon()) {
		t.Fatalf("share created at %v, want the clock of the sharing", share.CreatedAt)
	}
	d.mustRun(asOperator(t), verbShare, words(work, bob))
	if share, _ = d.store.ShareOf(work, bob); share.Level != contracts.LevelRead {
		t.Fatalf("level without --access = %v, want read", share.Level)
	}
}

func TestShareRefusesWhatItCannotRecord(t *testing.T) {
	tests := []struct {
		name  string
		input contracts.Input
		want  error
	}{
		{name: "no target", input: words(work), want: errShareTarget},
		{name: "a blank target", input: words(work, " "), want: errShareTarget},
		{name: "two targets", input: words(work, ana, bob), want: errShareTarget},
		{name: "an unknown level", input: withAccess(words(work, ana), "lecture"), want: errLevel},
		{name: "an unknown connection", input: words("testbackend:gone", ana), want: connection.ErrUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newDesk(t, work)
			if _, err := d.run(asOperator(t), verbShare, tt.input); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if shares := d.store.SnapshotShares(); len(shares) != 0 {
				t.Fatalf("shares = %+v, want none", shares)
			}
		})
	}
}

func TestShareNeedsTheManageRight(t *testing.T) {
	d := newDesk(t, work)
	d.lendToAna(work, contracts.LevelSend, connection.ShareOriginCommand)
	_, err := d.run(asPerson(t, ana), verbShare, words(work, bob))
	requireAccessRefused(t, err, connection.ErrRight)
	if _, found := d.store.ShareOf(work, bob); found {
		t.Fatal("a share was recorded without the manage right")
	}
	d.lendToAna(work, contracts.LevelAdmin, connection.ShareOriginCommand)
	d.mustRun(asPerson(t, ana), verbShare, words(work, bob))
}

func TestARefusalSpeaksTheLanguageOfTheCaller(t *testing.T) {
	for tag, lang := range map[string]i18n.Language{"fr": i18n.French, "en": i18n.English} {
		ctx := clitext.WithCallerLanguage(asPerson(t, ana), tag)
		_, err := newDesk(t, work).run(ctx, verbShare, words(work, bob))
		want := clitext.NewMessages().For(lang).Text(clitext.HostFaultConnectionRight, nil)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("refusal in %s = %v, want %q", tag, err, want)
		}
	}
}

func TestChangingTheLevelOfAShareEndsTheLeasesItGave(t *testing.T) {
	d := newDesk(t, work)
	d.lendToAna(work, contracts.LevelSend, connection.ShareOriginCommand)
	d.leases.running = []lease{{connection: work, session: "s-ana", person: ana}, {connection: work, session: "s-local", person: authz.LocalPersonID}}
	d.mustRun(asOperator(t), verbShare, withAccess(words(work, ana), contracts.LevelSend.String()))
	if len(d.leases.running) != 2 {
		t.Fatalf("leases = %+v, want both kept when the level stays", d.leases.running)
	}
	d.mustRun(asOperator(t), verbShare, withAccess(words(work, ana), contracts.LevelRead.String()))
	if len(d.leases.running) != 1 || d.leases.running[0].person != authz.LocalPersonID {
		t.Fatalf("leases = %+v, want those of ana ended", d.leases.running)
	}
}

func TestUnshareRemovesTheShareAndEndsItsLeases(t *testing.T) {
	d := newDesk(t, work)
	d.lendToAna(work, contracts.LevelRead, connection.ShareOriginCommand)
	d.leases.running = []lease{{connection: work, session: "s-ana", person: ana}, {connection: work, session: "s-local", person: authz.LocalPersonID}}
	_, err := d.run(asPerson(t, bob), verbUnshare, words(work, ana))
	requireAccessRefused(t, err, connection.ErrRight)
	d.mustRun(asOperator(t), verbUnshare, words(work, ana))
	if _, found := d.store.ShareOf(work, ana); found {
		t.Fatal("share still present after unshare")
	}
	if len(d.leases.running) != 1 || d.leases.running[0].person != authz.LocalPersonID {
		t.Fatalf("leases = %+v, want only those of ana ended", d.leases.running)
	}
}

func TestTheSharedListShowsWhatTheCallerManagesWithItsOrigin(t *testing.T) {
	d := newDesk(t, work, mainConn)
	d.lendToAna(work, contracts.LevelRead, connection.ShareOriginCommand)
	d.lendToAna(mainConn, contracts.LevelRead, connection.ShareOriginAlways)
	if text := d.mustRun(asPerson(t, ana), verbList, args(paramShared, flagOn)); strings.Contains(text, work) {
		t.Fatalf("list = %q, leaks a share the caller does not manage", text)
	}
	text := d.mustRun(asOperator(t), verbList, args(paramShared, flagOn))
	asJSON := args(paramShared, flagOn)
	asJSON.JSON = true
	body := d.mustRun(asOperator(t), verbList, asJSON)
	var shares []connection.Share
	if err := json.Unmarshal([]byte(body), &shares); err != nil || len(shares) != 2 {
		t.Fatalf("json = %s, %v, want both shares", body, err)
	}
	for _, output := range []string{text, body} {
		if !strings.Contains(output, connection.ShareOriginCommand) || !strings.Contains(output, connection.ShareOriginAlways) {
			t.Fatalf("list = %q, want both origins", output)
		}
		if strings.Contains(strings.ToLower(output), "token") || strings.Contains(output, "hsk_") {
			t.Fatalf("list carries a token: %q", output)
		}
	}
	asJSON.Rest = []string{work}
	if one := d.mustRun(asOperator(t), verbList, asJSON); !strings.Contains(one, work) || strings.Contains(one, mainConn) {
		t.Fatalf("list of %s = %q, want its shares alone", work, one)
	}
}

func TestTheSharedListOfNothingIsAnEmptyArray(t *testing.T) {
	input := args(paramShared, flagOn)
	input.JSON = true
	if text := newDesk(t, work).mustRun(asOperator(t), verbList, input); text != "[]" {
		t.Fatalf("json = %q, want []", text)
	}
}

func TestRevokeNeedsTheManageRightOnTheConnection(t *testing.T) {
	tests := []struct {
		name    string
		caller  func(*testing.T) context.Context
		level   contracts.Level
		allowed bool
	}{
		{name: "the owner of the daemon", caller: asOperator, allowed: true},
		{name: "an administrator", caller: func(t *testing.T) context.Context { t.Helper(); return asPerson(t, ana) }, level: contracts.LevelAdmin, allowed: true},
		{name: "a holder below administrator", caller: func(t *testing.T) context.Context { t.Helper(); return asPerson(t, ana) }, level: contracts.LevelWrite},
		{name: "a stranger", caller: func(t *testing.T) context.Context { t.Helper(); return asPerson(t, bob) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newDesk(t, work)
			if tt.level != 0 {
				d.lendToAna(work, tt.level, connection.ShareOriginCommand)
			}
			d.leases.running = []lease{{connection: work, session: "s1"}}
			_, err := d.run(tt.caller(t), verbRevoke, args(paramRef, work))
			if tt.allowed {
				if err != nil || len(d.leases.running) != 0 {
					t.Fatalf("err = %v, leases = %+v, want them ended", err, d.leases.running)
				}
				return
			}
			requireAccessRefused(t, err, connection.ErrRight)
			if len(d.leases.running) != 1 {
				t.Fatal("the refused revoke ended the lease")
			}
		})
	}
}

func TestRevokeOfASessionIsAllowedToItsPerson(t *testing.T) {
	d := newDesk(t, work)
	d.session("s-ana", ana, "")
	d.session("s-local", authz.LocalPersonID, "")
	d.leases.running = []lease{{connection: work, session: "s-ana"}, {connection: work, session: "s-local"}}
	d.mustRun(asPerson(t, ana), verbRevoke, args(paramSession, "s-ana"))
	_, err := d.run(asPerson(t, ana), verbRevoke, args(paramSession, "s-local"))
	requireAccessRefused(t, err, connection.ErrRight)
	_, err = d.run(as(t, connection.Caller{}), verbRevoke, args(paramSession, "nobody"))
	requireAccessRefused(t, err, connection.ErrRight)
	if len(d.leases.running) != 1 || d.leases.running[0].session != "s-local" {
		t.Fatalf("leases = %+v, want only s-local", d.leases.running)
	}
}

func TestMoveHandsItsOperandsOver(t *testing.T) {
	d := newDesk(t, work)
	move := words(work)
	move.Args = map[string]string{paramTo: "org:vsk"}
	if got := d.mustRun(asOperator(t), verbMove, move); got != "move "+work+" org:vsk" {
		t.Fatalf("move = %q", got)
	}
}

func TestRequestAsksForTheGivenLevel(t *testing.T) {
	d := newDesk(t, work)
	asked := clitext.NewMessages().For(i18n.English).Text(clitext.HostConnectionAccessAsked, clitext.Params{clitext.ParamPerson: ana, clitext.ParamConnection: work})
	if got := d.mustRun(asPerson(t, ana), verbRequest, withAccess(words(work), contracts.LevelWrite.String())); got != asked {
		t.Fatalf("request = %q, want %q", got, asked)
	}
	if len(d.asked.levels) != 1 || d.asked.levels[0] != contracts.LevelWrite {
		t.Fatalf("asked levels = %v, want write", d.asked.levels)
	}
}

func TestRequestOnAConnectionAlreadyLentAsksNothing(t *testing.T) {
	d := newDesk(t, work)
	d.lendToAna(work, contracts.LevelRead, connection.ShareOriginCommand)
	held := clitext.NewMessages().For(i18n.English).Text(clitext.HostConnectionAccessHeld, clitext.Params{clitext.ParamPerson: ana, clitext.ParamConnection: work})
	if got := d.mustRun(asPerson(t, ana), verbRequest, words(work)); got != held {
		t.Fatalf("request = %q, want %q", got, held)
	}
	if len(d.asked.levels) != 0 {
		t.Fatalf("asked levels = %v, want no question", d.asked.levels)
	}
}

func TestRequestRefusesAnUnknownLevel(t *testing.T) {
	d := newDesk(t, work)
	if _, err := d.run(asPerson(t, ana), verbRequest, withAccess(words(work), "lecture")); !errors.Is(err, errLevel) {
		t.Fatalf("request err = %v, want errLevel", err)
	}
	if len(d.asked.levels) != 0 {
		t.Fatalf("asked levels = %v, want no question", d.asked.levels)
	}
}

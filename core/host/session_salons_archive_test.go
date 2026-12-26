package host

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const followTargetKind = "followtarget"

func followThenUnfollow(t *testing.T, st *state.State, table *sessionTable) {
	t.Helper()
	if _, err := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := sessionLeafFor("unfollow", sessionUnfollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil)); err != nil {
		t.Fatal(err)
	}
}

func TestUnfollowArchivesTheOpenedSalonOfTheGateway(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	followThenUnfollow(t, st, table)
	salons := salonsOf(t, table)
	if len(salons.discarded) != 1 || salons.discarded[0] != salons.opened[0] {
		t.Fatalf("discarded = %v, want the opened salon %v", salons.discarded, salons.opened)
	}
}

func TestUnfollowKeepsAnAdoptedSalon(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	if _, err := st.AdoptSessionGateway("alpha", followProbeKind, audience.LevelAll, "ADOPTED"); err != nil {
		t.Fatal(err)
	}
	if _, err := sessionLeafFor("unfollow", sessionUnfollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil)); err != nil {
		t.Fatal(err)
	}
	if got := salonsOf(t, table).discarded; len(got) != 0 {
		t.Fatalf("unfollow archived %v, want the adopted salon kept", got)
	}
}

func TestTransferArchivesTheSalonsItDrops(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{Kind: followTargetKind, Category: contracts.CategoryGateway}})
	table.gateways = append(table.gateways, kindedDep(followTargetKind))
	if _, err := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil)); err != nil {
		t.Fatal(err)
	}
	transfer := followArgs(map[string]string{paramGateway: followTargetKind, paramFollowMode: followTransfer})
	if _, err := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), transfer); err != nil {
		t.Fatal(err)
	}
	salons := salonsOf(t, table)
	if len(salons.discarded) != 1 || salons.discarded[0] != salons.opened[0] {
		t.Fatalf("transfer archived %v, want the dropped salon %v", salons.discarded, salons.opened[0])
	}
}

func TestASalonIsArchivedOnceTheSessionNoLongerWritesToIt(t *testing.T) {
	for _, verb := range []string{"unfollow", "transfer"} {
		t.Run(verb, func(t *testing.T) {
			st, table := followVerbFixture(t, true, nil)
			contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{Kind: followTargetKind, Category: contracts.CategoryGateway}})
			table.gateways = append(table.gateways, kindedDep(followTargetKind))
			follow := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage))
			if _, err := follow.Run(context.Background(), followArgs(nil)); err != nil {
				t.Fatal(err)
			}
			driver := table.Lookup("alpha")
			var releasedAtArchive []bool
			salonsOf(t, table).beforeDiscard = func() {
				releasedAtArchive = append(releasedAtArchive, driver.Audience.Released(followProbeKind))
			}
			leaf, input := follow, followArgs(map[string]string{paramGateway: followTargetKind, paramFollowMode: followTransfer})
			if verb == "unfollow" {
				leaf, input = sessionLeafFor("unfollow", sessionUnfollowLeaf(testSessionLeafNames(), st, table, followLanguage)), followArgs(nil)
			}
			if _, err := leaf.Run(context.Background(), input); err != nil {
				t.Fatal(err)
			}
			if len(releasedAtArchive) != 1 || !releasedAtArchive[0] {
				t.Fatalf("gateway released when its salon is archived = %v, want one archive after the release", releasedAtArchive)
			}
		})
	}
}

func TestConcurrentFollowsOpenOneSalon(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	fake := salonsOf(t, table)
	var calls atomic.Int32
	firstOpening := make(chan struct{})
	secondOpening := make(chan struct{}, 1)
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseFirst := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseFirst)
	fake.beforeOpen = func() {
		switch calls.Add(1) {
		case 1:
			close(firstOpening)
			<-release
		case 2:
			secondOpening <- struct{}{}
		}
	}
	cmd := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage))
	var wg sync.WaitGroup
	follow := func() {
		defer wg.Done()
		if _, err := cmd.Run(context.Background(), followArgs(nil)); err != nil {
			t.Error(err)
		}
	}
	wg.Add(1)
	go follow()
	<-firstOpening
	wg.Add(1)
	go follow()
	select {
	case <-secondOpening:
		t.Fatal("the second follow opened a salon while the first was still opening it")
	case <-time.After(time.Second):
	}
	releaseFirst()
	wg.Wait()
	if got := fake.opened; len(got) != 1 {
		t.Fatalf("two simultaneous follows opened %v, want one salon", got)
	}
}

func TestUnfollowThenFollowSendsNothingToTheOldSalon(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	followThenUnfollow(t, st, table)
	if _, err := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil)); err != nil {
		t.Fatal(err)
	}
	salons := salonsOf(t, table)
	if len(salons.opened) != 2 {
		t.Fatalf("opened = %v, want a new salon after the unfollow", salons.opened)
	}
	if got := sessionOf(t, st).Salons[followProbeKind]; got != salons.opened[1] {
		t.Fatalf("the session binds %q, want the new salon %q", got, salons.opened[1])
	}
}

func TestSalonArchiveFailureIsSaidInTheReply(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	table.messages = clitext.NewMessages()
	if _, err := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil)); err != nil {
		t.Fatal(err)
	}
	salonsOf(t, table).discardErr = errors.New("archive refused")
	result, err := sessionLeafFor("unfollow", sessionUnfollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil))
	if err != nil {
		t.Fatal(err)
	}
	if reply := followReplyOf(t, result); reply.Warning == "" {
		t.Fatal("unfollow whose archive failed reply carries no warning")
	}
}

func TestFollowOfAVanishedSessionArchivesItsSalonAndRefuses(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	salons := salonsOf(t, table)
	salons.beforeOpen = func() {
		if _, err := st.RemoveSession("alpha"); err != nil {
			t.Fatal(err)
		}
	}
	_, err := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil))
	var notFound *NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("follow of a vanished session = %v, want a NotFoundError", err)
	}
	if len(salons.discarded) != 1 || salons.discarded[0] != salons.opened[0] {
		t.Fatalf("discarded = %v, want the salon opened for the vanished session %v", salons.discarded, salons.opened)
	}
}

func adoptArgs(salon string) contracts.Input {
	return followArgs(map[string]string{paramSalon: salon})
}

func TestAdoptRefusesAnInvalidSalon(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	salonsOf(t, table).checkErr = errors.New("no such channel")
	if _, err := adoptSalonRun(st, table)(context.Background(), adoptArgs("GHOST")); err == nil {
		t.Fatal("adopt of an invalid salon succeeded")
	}
	if got := sessionOf(t, st).Gateways; len(got) != 0 {
		t.Fatalf("an invalid salon left gateways %v bound", got)
	}
}

func TestAdoptRefusesASalonUsedByAnotherSession(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "beta", Gateways: []string{followProbeKind}, Salons: map[string]string{followProbeKind: "SHARED"}}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := adoptSalonRun(st, table)(context.Background(), adoptArgs("SHARED")); !errors.Is(err, errAdoptSalonInUse) {
		t.Fatalf("adopt of a salon used by another session = %v, want %v", err, errAdoptSalonInUse)
	}
}

func TestAdoptedSalonIsNotArchivedOnUnfollow(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	if _, err := adoptSalonRun(st, table)(context.Background(), adoptArgs("ADOPTED")); err != nil {
		t.Fatal(err)
	}
	if got := sessionOf(t, st).Salons[followProbeKind]; got != "ADOPTED" {
		t.Fatalf("adopt bound salon %q, want ADOPTED", got)
	}
	if _, err := sessionLeafFor("unfollow", sessionUnfollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil)); err != nil {
		t.Fatal(err)
	}
	for _, id := range salonsOf(t, table).discarded {
		if id == "ADOPTED" {
			t.Fatal("unfollow archived the adopted salon, which Herrscher did not open")
		}
	}
}

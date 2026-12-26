package issuetrigger_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errForgeDown = errors.New("forge down")

func epoch() time.Time {
	return time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
}

type fakeForge struct {
	contracts.Forge

	mu          sync.Mutex
	issues      []contracts.Issue
	mentions    map[int]string
	version     int
	conditional bool
	failNext    bool
	notModified int
	listed      chan struct{}
}

func (f *fakeForge) nextListing() <-chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listed = make(chan struct{})
	return f.listed
}

func (f *fakeForge) touch(number int, updated time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.version++
	for idx := range f.issues {
		if f.issues[idx].Ref.Number() == number {
			f.issues[idx].UpdatedAt = epoch().Add(updated)
		}
	}
}

func (f *fakeForge) add(issue contracts.Issue) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.version++
	f.issues = append(f.issues, issue)
}

func (f *fakeForge) selected(query contracts.IssueQuery) []contracts.Issue {
	var out []contracts.Issue
	for index := range f.issues {
		issue := f.issues[index]
		if !matches(issue, query, f.mentions) {
			continue
		}
		out = append(out, issue)
	}
	slices.SortFunc(out, func(a, b contracts.Issue) int { return a.UpdatedAt.Compare(b.UpdatedAt) })
	return out
}

func matches(issue contracts.Issue, query contracts.IssueQuery, mentions map[int]string) bool {
	for _, label := range query.Labels {
		if !slices.Contains(issue.Labels, label) {
			return false
		}
	}
	if !query.Mentioned.IsZero() && mentions[issue.Ref.Number()] != query.Mentioned.String() {
		return false
	}
	return query.UpdatedSince.IsZero() || !issue.UpdatedAt.Before(query.UpdatedSince)
}

func (f *fakeForge) Issues(_ context.Context, _ contracts.ForgeRepoRef, query contracts.IssueQuery, _ contracts.PageRequest) (contracts.Page[contracts.Issue], error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failNext {
		f.failNext = false
		return contracts.Page[contracts.Issue]{}, errForgeDown
	}
	if f.listed != nil {
		close(f.listed)
		f.listed = nil
	}
	return contracts.Page[contracts.Issue]{Items: f.selected(query)}, nil
}

type conditionalForge struct {
	*fakeForge
}

func (f *conditionalForge) IssuesSince(_ context.Context, repo contracts.ForgeRepoRef, query contracts.IssueQuery, page contracts.PageRequest, since contracts.Revision) (contracts.IssueListing, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	etag := strconv.Itoa(f.version)
	if previous, ok := contracts.IssueListingETag(since, repo, query, page); ok && previous == etag {
		f.notModified++
		return contracts.IssueListing{}, contracts.ErrForgeNotModified
	}
	if f.failNext {
		f.failNext = false
		return contracts.IssueListing{}, errForgeDown
	}
	return contracts.IssueListing{
		Page:     contracts.Page[contracts.Issue]{Items: f.selected(query)},
		Revision: contracts.IssueListingRevision(repo, query, page, etag),
	}, nil
}

var errCreate = errors.New("create refused")

type recordingCreator struct {
	mu         sync.Mutex
	sessions   []contracts.CreateSession
	closed     []string
	failNext   bool
	closeFails bool
	store      *state.State
	beforeAdd  func()
	afterAdd   func()
}

var errClose = errors.New("close refused")

func (c *recordingCreator) Close(_ context.Context, name string, _ bool) (contracts.Result, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closeFails {
		return contracts.Result{}, errClose
	}
	c.closed = append(c.closed, name)
	if c.store != nil {
		if _, err := c.store.RemoveSession(name); err != nil {
			return contracts.Result{}, err
		}
	}
	return contracts.Result{}, nil
}

func (c *recordingCreator) Create(ctx context.Context, spec contracts.CreateSession) (contracts.Result, error) {
	if err := ctx.Err(); err != nil {
		return contracts.Result{}, err
	}
	if c.beforeAdd != nil {
		c.beforeAdd()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failNext {
		c.failNext = false
		return contracts.Result{}, errCreate
	}
	c.sessions = append(c.sessions, spec)
	if c.store != nil {
		if err := c.store.AddSessionInSlot(state.Session{Name: spec.Name}, nil); err != nil {
			return contracts.Result{}, err
		}
	}
	if c.afterAdd != nil {
		c.afterAdd()
	}
	return contracts.Result{}, nil
}

func (c *recordingCreator) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.sessions)
}

type harness struct {
	t          *testing.T
	path       string
	forge      *fakeForge
	creator    *recordingCreator
	seeded     []string
	clock      time.Time
	target     issuetrigger.Target
	poller     *issuetrigger.Poller
	store      *state.State
	refuses    int
	delivered  []string
	announced  []contracts.Notice
	logs       bytes.Buffer
	breakSaves bool
	duringSeed func()
	seedMu     sync.Mutex
}

func newHarness(t *testing.T, conditional bool) *harness {
	t.Helper()
	repo, err := contracts.ParseRepoRef("github.com/Herrscherd/herrscher")
	if err != nil {
		t.Fatal(err)
	}
	alice, err := contracts.ParseForgeLogin("alice")
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{
		t:       t,
		path:    filepath.Join(t.TempDir(), "state.json"),
		forge:   &fakeForge{mentions: make(map[int]string), conditional: conditional},
		creator: &recordingCreator{},
		clock:   epoch(),
		target: issuetrigger.Target{
			Repo:    repo,
			Agent:   "builder",
			Period:  time.Minute,
			Filters: []issuetrigger.Filter{issuetrigger.LabelFilter("ready"), issuetrigger.MentionFilter(alice)},
		},
	}
	h.store = state.NewState(h.path)
	h.creator.store = h.store
	h.poller = h.newPoller(h.store)
	return h
}

func (h *harness) newPoller(store *state.State) *issuetrigger.Poller {
	var forgeClient contracts.Forge = h.forge
	if h.forge.conditional {
		forgeClient = &conditionalForge{h.forge}
	}
	open := func(context.Context, issuetrigger.Target) (contracts.Forge, error) { return forgeClient, nil }
	seed := func(session, task string) bool {
		h.seedMu.Lock()
		defer h.seedMu.Unlock()
		h.seeded = append(h.seeded, session+"|"+workIn(task))
		if h.duringSeed != nil {
			h.duringSeed()
		}
		if h.breakSaves {
			if err := os.Remove(h.path); err != nil {
				h.t.Fatalf("remove the state file: %v", err)
			}
			if err := os.Mkdir(h.path, 0o755); err != nil {
				h.t.Fatalf("replace the state file with a directory: %v", err)
			}
		}
		if h.refuses > 0 {
			h.refuses--
			return false
		}
		h.delivered = append(h.delivered, session+"|"+workIn(task))
		return true
	}
	return issuetrigger.NewPoller(issuetrigger.Needs{
		Store:    store,
		Open:     open,
		Sessions: h.creator,
		Seed:     seed,
		Messages: clitext.NewMessages(),
		Language: func() i18n.Language { return i18n.English },
		Now:      func() time.Time { return h.clock },
		Announce: func(notice contracts.Notice) { h.announced = append(h.announced, notice) },
		Log:      slog.New(slog.NewTextHandler(&h.logs, nil)),
		Targets:  []issuetrigger.Target{h.target},
	})
}

var issueNumber = regexp.MustCompile(`issue (#\d+)`)

func workIn(task string) string {
	found := issueNumber.FindStringSubmatch(task)
	if found == nil {
		return task
	}
	return "work on " + found[1]
}

func (h *harness) issue(number int, updated time.Duration, association contracts.AuthorAssociation, labels ...string) contracts.Issue {
	h.t.Helper()
	repo, err := contracts.ParseRepoRef("github.com/Herrscherd/herrscher")
	if err != nil {
		h.t.Fatal(err)
	}
	ref, err := contracts.NewIssueRef(repo, number)
	if err != nil {
		h.t.Fatal(err)
	}
	return contracts.Issue{
		Ref:       ref,
		Title:     "issue",
		Labels:    labels,
		UpdatedAt: epoch().Add(updated),
		Author:    contracts.ForgeActor{Login: "bob", Association: association},
	}
}

func (h *harness) poll(t *testing.T) error {
	t.Helper()
	return h.poller.Read(context.Background(), h.target)
}

func (h *harness) start() {
	h.t.Helper()
	if err := h.poll(h.t); err != nil {
		h.t.Fatalf("initial poll: %v", err)
	}
}

func TestLabelOpensOneSessionPerIssue(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	h.forge.add(h.issue(7, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 1 {
		t.Fatalf("sessions = %d, want 1", h.creator.count())
	}
	spec := h.creator.sessions[0]
	if spec.Name != "issue-Herrscherd-herrscher-7" || spec.Agent != "builder" || spec.Clone != "https://github.com/Herrscherd/herrscher" {
		t.Fatalf("session spec = %+v", spec)
	}
	if len(h.seeded) != 1 || h.seeded[0] != "issue-Herrscherd-herrscher-7|work on #7" {
		t.Fatalf("seeded = %v", h.seeded)
	}
}

func TestMentionOpensASession(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	h.forge.mentions[8] = "alice"
	h.forge.add(h.issue(8, time.Minute, contracts.AssociationCollaborator))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 1 || h.creator.sessions[0].Name != "issue-Herrscherd-herrscher-8" {
		t.Fatalf("sessions = %+v", h.creator.sessions)
	}
}

func TestPullRequestsAreNeverOpened(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	pr := h.issue(9, time.Minute, contracts.AssociationMember, "ready")
	pr.IsPullRequest = true
	h.forge.add(pr)
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 0 {
		t.Fatalf("a pull request opened %d sessions", h.creator.count())
	}
}

func TestUntrustedAuthorsAreNeverOpened(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	h.forge.add(h.issue(10, time.Minute, contracts.AssociationNone, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 0 {
		t.Fatalf("an untrusted author opened %d sessions", h.creator.count())
	}
}

func TestUnchangedListingCostsNothing(t *testing.T) {
	h := newHarness(t, true)
	h.start()
	h.forge.add(h.issue(11, time.Minute, contracts.AssociationOwner, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	for range 2 {
		if err := h.poll(t); err != nil {
			t.Fatal(err)
		}
	}
	before := h.forge.notModified
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if h.forge.notModified != before+len(h.target.Filters) {
		t.Fatalf("unchanged listings were not all answered with a 304: %d -> %d", before, h.forge.notModified)
	}
	if h.creator.count() != 1 {
		t.Fatalf("sessions = %d, want 1", h.creator.count())
	}
}

func TestRestartDoesNotOpenTheSameIssueAgain(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	h.forge.add(h.issue(12, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	restored, err := state.LoadState(h.path)
	if err != nil {
		t.Fatal(err)
	}
	h.poller = h.newPoller(restored)
	h.forge.add(h.issue(13, 3*time.Minute, contracts.AssociationMember))
	h.clock = epoch().Add(4 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 1 {
		t.Fatalf("sessions after restart = %d, want 1", h.creator.count())
	}
}

const listingPatience = 10 * time.Second

func (h *harness) readDuringTheOpening(concurrent *sync.WaitGroup) {
	h.t.Helper()
	listed := h.forge.nextListing()
	concurrent.Go(func() {
		if err := h.poll(h.t); err != nil {
			h.t.Errorf("the read started during the opening: %v", err)
		}
	})
	select {
	case <-listed:
	case <-time.After(listingPatience):
		h.t.Error("the read started during the opening never listed the issues")
		return
	}
	lockFree := !h.poller.Deciding()
	if lockFree {
		concurrent.Wait()
	}
}

func TestConcurrentTicksOpenOneSession(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	h.forge.add(h.issue(14, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	var concurrent sync.WaitGroup
	h.creator.beforeAdd = func() {
		h.creator.beforeAdd = nil
		h.readDuringTheOpening(&concurrent)
	}
	if err := h.poll(t); err != nil {
		t.Errorf("the read that opens the session: %v", err)
	}
	concurrent.Wait()
	if h.creator.count() != 1 || len(h.delivered) != 1 {
		t.Fatalf("concurrent ticks opened %d sessions and delivered %v, want one session and one task", h.creator.count(), h.delivered)
	}
}

func TestForgeErrorKeepsTheWatermark(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	watermark := h.store.IssueTriggerRepo("github.com/Herrscherd/herrscher").Watches["label:ready"].Since
	h.forge.add(h.issue(15, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	h.forge.failNext = true
	if err := h.poll(t); !errors.Is(err, errForgeDown) {
		t.Fatalf("poll error = %v, want the forge error", err)
	}
	after := h.store.IssueTriggerRepo("github.com/Herrscherd/herrscher").Watches["label:ready"].Since
	if !after.Equal(watermark) {
		t.Fatalf("watermark moved on a failed read: %s -> %s", watermark, after)
	}
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 1 {
		t.Fatalf("sessions after retry = %d, want 1", h.creator.count())
	}
}

func TestEveryIssueOpensExactlyOnceAcrossTicks(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	for number := 20; number < 28; number++ {
		h.forge.add(h.issue(number, time.Minute, contracts.AssociationMember, "ready"))
	}
	h.clock = epoch().Add(2 * time.Minute)
	for tick, want := range []int{3, 6, 8} {
		if err := h.poll(t); err != nil {
			t.Fatal(err)
		}
		if h.creator.count() != want {
			t.Fatalf("after tick %d sessions = %d, want %d", tick+1, h.creator.count(), want)
		}
	}
	names := make(map[string]bool)
	for _, spec := range h.creator.sessions {
		if names[spec.Name] {
			t.Fatalf("session %q opened twice", spec.Name)
		}
		names[spec.Name] = true
	}
}

func TestCreateFailureReleasesTheIssueForTheNextRead(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	h.forge.add(h.issue(16, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	h.creator.failNext = true
	if err := h.poll(t); !errors.Is(err, errCreate) {
		t.Fatalf("poll error = %v, want the create error", err)
	}
	if len(h.creator.closed) != 0 {
		t.Fatalf("a session closed after its create was refused: %v", h.creator.closed)
	}
	if h.creator.count() != 0 {
		t.Fatalf("sessions after a refused create = %d, want 0", h.creator.count())
	}
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 1 {
		t.Fatalf("sessions after the retry = %d, want 1", h.creator.count())
	}
}

func TestAFailedIssueIsRetriedWhileALaterOneOpens(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	h.forge.add(h.issue(16, time.Minute, contracts.AssociationMember, "ready"))
	h.forge.add(h.issue(17, 2*time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(3 * time.Minute)
	h.creator.failNext = true
	if err := h.poll(t); !errors.Is(err, errCreate) {
		t.Fatalf("first poll error = %v, want the create error", err)
	}
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 2 {
		t.Fatalf("sessions = %d, want 2: the refused issue must not be lost", h.creator.count())
	}
}

func TestAnEvictedIssueReopensOnlyAfterItsSessionIsRemoved(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	h.forge.add(h.issue(1, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	repo := h.target.Repo.String()
	for number := 100; number < 400; number++ {
		if _, err := h.store.ClaimIssue(repo, number, issuetrigger.SessionName(h.target.Repo, number)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.store.RemoveSession(issuetrigger.SessionName(h.target.Repo, 1)); err != nil {
		t.Fatal(err)
	}
	h.forge.touch(1, 5*time.Minute)
	h.clock = epoch().Add(6 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 2 {
		t.Fatalf("sessions = %d, want 2: an evicted issue reopens once its session is gone", h.creator.count())
	}
}

func TestAnEvictedIssueUpdatedAgainDoesNotReopen(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	h.forge.add(h.issue(1, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	repo := h.target.Repo.String()
	for number := 100; number < 400; number++ {
		if _, err := h.store.ClaimIssue(repo, number, issuetrigger.SessionName(h.target.Repo, number)); err != nil {
			t.Fatal(err)
		}
	}
	h.forge.touch(1, 5*time.Minute)
	h.clock = epoch().Add(6 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 1 {
		t.Fatalf("an evicted issue reopened: sessions = %d, want 1", h.creator.count())
	}
}

func TestSessionNameFitsTheSessionNameRule(t *testing.T) {
	repo, err := contracts.ParseRepoRef("github.com/Herrscherd/a.very.long.repository.name.that.keeps.going.and.going.on.and.on")
	if err != nil {
		t.Fatal(err)
	}
	name := issuetrigger.SessionName(repo, 123456)
	if len(name) > issuetrigger.MaxSessionName {
		t.Fatalf("name %q is %d characters", name, len(name))
	}
	if name[len(name)-7:] != "-123456" {
		t.Fatalf("name %q does not end with the issue number", name)
	}
}

func TestASeedRefusedOnTheFirstTickIsRetriedOnTheNextAndDeliveredOnce(t *testing.T) {
	h := newHarness(t, false)
	h.refuses = 1
	h.start()
	h.forge.add(h.issue(17, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.creator.closed) != 1 || h.creator.count() != 1 {
		t.Fatalf("after the refused first tick: closed %v, sessions opened %d, want the session it opened closed", h.creator.closed, h.creator.count())
	}
	h.clock = epoch().Add(4 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 2 {
		t.Fatalf("sessions opened = %d, want the second tick to open the issue again", h.creator.count())
	}
	if len(h.delivered) != 1 || h.delivered[0] != h.creator.sessions[1].Name+"|work on #17" {
		t.Fatalf("delivered = %v, want the task handed over exactly once, to the second session", h.delivered)
	}
}

func TestAFailedCloseKeepsTheSessionAndTheTaskIsRetriedOnThatSession(t *testing.T) {
	h := newHarness(t, false)
	h.refuses = 1
	h.creator.closeFails = true
	h.start()
	h.forge.add(h.issue(18, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); !errors.Is(err, errClose) {
		t.Fatalf("poll error = %v, want the close error surfaced", err)
	}
	h.creator.closeFails = false
	h.clock = epoch().Add(4 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if h.creator.count() != 1 {
		t.Fatalf("sessions opened = %d, want the task retried on the session that is kept, not a new one", h.creator.count())
	}
	if len(h.delivered) != 1 || h.delivered[0] != h.creator.sessions[0].Name+"|work on #18" {
		t.Fatalf("delivered = %v, want the task handed over once to the kept session", h.delivered)
	}
}

func TestARepeatedlyRefusedTaskStopsOpeningSessionsAndNotifiesOnce(t *testing.T) {
	h := newHarness(t, false)
	h.refuses = 99
	h.start()
	h.forge.add(h.issue(19, time.Minute, contracts.AssociationMember, "ready"))
	for tick := 1; tick <= 5; tick++ {
		h.clock = epoch().Add(time.Duration(2*tick) * time.Minute)
		if err := h.poll(t); err != nil {
			t.Fatal(err)
		}
	}
	if h.creator.count() != issuetrigger.MaxSeedFailures {
		t.Fatalf("sessions opened = %d, want exactly %d: a permanently refused task must not be recreated on every tick", h.creator.count(), issuetrigger.MaxSeedFailures)
	}
	if len(h.creator.closed) != issuetrigger.MaxSeedFailures {
		t.Fatalf("sessions closed = %d, want each refused session closed once", len(h.creator.closed))
	}
	if len(h.announced) != 1 {
		t.Fatalf("operator notified %v, want the issue once after %d refusals", h.announced, issuetrigger.MaxSeedFailures)
	}
	issue, refusals := h.announced[0].Args[0].Value(), h.announced[0].Args[1].Value()
	if issue != "github.com/Herrscherd/herrscher#19" || refusals != issuetrigger.MaxSeedFailures {
		t.Fatalf("operator notified of %v refused %v times, want issue 19 refused %d times", issue, refusals, issuetrigger.MaxSeedFailures)
	}
}

func TestASessionThatAlreadyBearsTheIssueNameIsNeverClosed(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	if err := h.store.AddSessionInSlot(state.Session{Name: issuetrigger.SessionName(h.target.Repo, 20)}, nil); err != nil {
		t.Fatal(err)
	}
	h.forge.add(h.issue(20, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.creator.closed) != 0 {
		t.Fatalf("a session that already bore the issue name was closed: %v", h.creator.closed)
	}
	if h.creator.count() != 0 {
		t.Fatalf("sessions opened = %d, want none: the issue name is taken", h.creator.count())
	}
}

func TestARefusedTaskOnAKeptSessionIsRetriedWithoutClosingIt(t *testing.T) {
	h := newHarness(t, false)
	h.refuses = 1
	h.creator.closeFails = true
	h.start()
	h.forge.add(h.issue(24, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); !errors.Is(err, errClose) {
		t.Fatalf("poll error = %v, want the close error", err)
	}
	h.creator.closeFails = false
	h.refuses = 1
	h.clock = epoch().Add(4 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	h.clock = epoch().Add(6 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.creator.closed) != 0 {
		t.Fatalf("a session that existed was closed after a refusal: %v", h.creator.closed)
	}
	if h.creator.count() != 1 || len(h.delivered) != 1 || h.delivered[0] != h.creator.sessions[0].Name+"|work on #24" {
		t.Fatalf("sessions %d, delivered %v: the kept session must receive the task once, without a new session", h.creator.count(), h.delivered)
	}
}

func TestASessionOfAnotherContextBearingTheIssueNameReceivesNoTask(t *testing.T) {
	h := newHarness(t, false)
	h.refuses = 1
	h.start()
	h.forge.add(h.issue(25, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if err := h.store.AddSessionInSlot(state.Session{Name: issuetrigger.SessionName(h.target.Repo, 25)}, nil); err != nil {
		t.Fatal(err)
	}
	h.clock = epoch().Add(4 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.delivered) != 0 {
		t.Fatalf("delivered = %v: a session of another context must not receive the task", h.delivered)
	}
}

func TestAFailedRecreateKeepsTheRefusalCountAndStopsAtTheBound(t *testing.T) {
	h := newHarness(t, false)
	h.refuses = 99
	h.start()
	h.forge.add(h.issue(26, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	h.creator.failNext = true
	h.clock = epoch().Add(4 * time.Minute)
	if err := h.poll(t); !errors.Is(err, errCreate) {
		t.Fatalf("poll error = %v, want the create error", err)
	}
	for tick := 3; tick <= 6; tick++ {
		h.clock = epoch().Add(time.Duration(2*tick) * time.Minute)
		if err := h.poll(t); err != nil {
			t.Fatal(err)
		}
	}
	if h.creator.count() != issuetrigger.MaxSeedFailures {
		t.Fatalf("sessions opened = %d, want exactly %d: a failed recreate must not reset the refusals", h.creator.count(), issuetrigger.MaxSeedFailures)
	}
}

func TestAMarkedSeedSurvivesAFailedSaveAndIsNotDeliveredAgain(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	h.forge.add(h.issue(27, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	h.breakSaves = true
	if err := h.poll(t); err == nil {
		t.Fatal("a save that fails after the delivery was not reported")
	}
	h.breakSaves = false
	if err := os.Remove(h.path); err != nil {
		t.Fatal(err)
	}
	h.clock = epoch().Add(4 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.delivered) != 1 {
		t.Fatalf("delivered %d times, want the task handed over exactly once", len(h.delivered))
	}
}

func TestSettledIssuesDoNotUseUpTheListingLimit(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	repo := h.target.Repo.String()
	for _, number := range []int{28, 29, 30} {
		if _, err := h.store.ClaimIssue(repo, number, issuetrigger.SessionName(h.target.Repo, number)); err != nil {
			t.Fatal(err)
		}
		for range issuetrigger.MaxSeedFailures {
			if _, err := h.store.FailIssueSeed(repo, number); err != nil {
				t.Fatal(err)
			}
		}
		h.forge.add(h.issue(number, time.Minute, contracts.AssociationMember, "ready"))
	}
	h.forge.add(h.issue(31, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.delivered) != 1 || h.delivered[0] != h.creator.sessions[0].Name+"|work on #31" {
		t.Fatalf("delivered = %v: the exhausted issues took the listing limit, issue 31 was not opened", h.delivered)
	}
}

func TestAnIssueListedTwiceIsDeliveredOnce(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	h.forge.add(h.issue(50, time.Minute, contracts.AssociationMember, "ready"))
	h.forge.add(h.issue(50, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.delivered) != 1 {
		t.Fatalf("delivered %v: an issue listed twice must hand its task over once", h.delivered)
	}
	if h.creator.count() != 1 {
		t.Fatalf("sessions opened = %d, want 1", h.creator.count())
	}
}

func TestARefusedIssueListedTwiceStaysWithinTheBound(t *testing.T) {
	h := newHarness(t, false)
	h.refuses = 99
	h.start()
	h.forge.add(h.issue(52, time.Minute, contracts.AssociationMember, "ready"))
	h.forge.add(h.issue(52, time.Minute, contracts.AssociationMember, "ready"))
	for tick := 1; tick <= 5; tick++ {
		h.clock = epoch().Add(time.Duration(2*tick) * time.Minute)
		if err := h.poll(t); err != nil {
			t.Fatal(err)
		}
	}
	if h.creator.count() != issuetrigger.MaxSeedFailures {
		t.Fatalf("sessions opened = %d, want exactly %d: a duplicate listing must not add refusals", h.creator.count(), issuetrigger.MaxSeedFailures)
	}
}

func keptSessionAfterRefusal(t *testing.T, number int) *harness {
	t.Helper()
	h := newHarness(t, false)
	h.refuses = 1
	h.creator.closeFails = true
	h.start()
	h.forge.add(h.issue(number, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); !errors.Is(err, errClose) {
		t.Fatalf("poll error = %v, want the close error", err)
	}
	return h
}

func (h *harness) restart(t *testing.T) {
	t.Helper()
	restored, err := state.LoadState(h.path)
	if err != nil {
		t.Fatal(err)
	}
	h.store = restored
	h.creator.store = restored
	h.poller = h.newPoller(restored)
}

func TestARestartKeepsTheKeptSessionOfTheIssue(t *testing.T) {
	h := keptSessionAfterRefusal(t, 53)
	name := h.creator.sessions[0].Name
	h.restart(t)
	h.creator.closeFails = false
	h.refuses = 0
	h.clock = epoch().Add(4 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.delivered) != 1 || h.delivered[0] != name+"|work on #53" {
		t.Fatalf("delivered %v: the kept session must receive its task after a restart", h.delivered)
	}
	if h.creator.count() != 1 {
		t.Fatalf("sessions opened = %d, want the kept one only", h.creator.count())
	}
}

func TestARestartDoesNotHandTheTaskToASameNamedSessionOfAnotherContext(t *testing.T) {
	h := keptSessionAfterRefusal(t, 54)
	name := h.creator.sessions[0].Name
	kept := h.store.IssueTriggerRepo(h.target.Repo.String()).Taken[0].Incarnation
	h.restart(t)
	if _, err := h.store.RemoveSession(name); err != nil {
		t.Fatal(err)
	}
	if err := h.store.AddSessionInSlot(state.Session{Name: name}, nil); err != nil {
		t.Fatal(err)
	}
	h.creator.closeFails = false
	h.refuses = 0
	h.clock = epoch().Add(4 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.delivered) != 0 {
		t.Fatalf("delivered %v: a session of another context must not receive the task after a restart", h.delivered)
	}
	restored, err := state.LoadState(h.path)
	if err != nil {
		t.Fatal(err)
	}
	if got := restored.IssueTriggerRepo(h.target.Repo.String()).Taken[0].Incarnation; got != kept {
		t.Fatalf("persisted identity = %q, want the identity of the kept session %q: a mismatch must not rebind the entry", got, kept)
	}
}

func TestAnEntryWithoutIdentityIsNeitherDeliveredNorBoundNorReopened(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	repo := h.target.Repo.String()
	name := issuetrigger.SessionName(h.target.Repo, 55)
	if _, err := h.store.ClaimIssue(repo, 55, name); err != nil {
		t.Fatal(err)
	}
	if err := h.store.AddSessionInSlot(state.Session{Name: name}, nil); err != nil {
		t.Fatal(err)
	}
	h.forge.add(h.issue(55, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.delivered) != 0 {
		t.Fatalf("delivered %v: an entry without identity must not hand its task over", h.delivered)
	}
	if h.creator.count() != 0 || len(h.creator.closed) != 0 {
		t.Fatalf("opened %d, closed %v: an entry without identity must not reopen its issue", h.creator.count(), h.creator.closed)
	}
	restored, err := state.LoadState(h.path)
	if err != nil {
		t.Fatal(err)
	}
	if got := restored.IssueTriggerRepo(repo).Taken[0].Incarnation; got != "" {
		t.Fatalf("persisted identity = %q, want none: the entry must not be bound", got)
	}
	if !strings.Contains(h.logs.String(), "level=WARN") || !strings.Contains(h.logs.String(), "no recorded identity") {
		t.Fatalf("log = %q, want a warning that the entry has no recorded identity", h.logs.String())
	}
}

func TestAnOfferAndAPollOnTheSameIssueDeliverOnce(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	issue := h.issue(56, time.Minute, contracts.AssociationMember, "ready")
	h.forge.add(issue)
	h.clock = epoch().Add(2 * time.Minute)
	open, err := h.poller.Offer(h.target.Repo, issue, nil)
	if err != nil {
		t.Fatal(err)
	}
	var pollErr error
	h.creator.afterAdd = func() { pollErr = h.poll(t) }
	err = open(context.Background())
	h.creator.afterAdd = nil
	if err != nil {
		t.Fatal(err)
	}
	if pollErr != nil {
		t.Fatal(pollErr)
	}
	if len(h.delivered) != 1 {
		t.Fatalf("delivered %d times %v, want the task handed over once while a poll ran during the offer", len(h.delivered), h.delivered)
	}
	if h.creator.count() != 1 {
		t.Fatalf("sessions opened = %d, want 1", h.creator.count())
	}
}

func TestAPollDuringTheDeliveryOfAnOfferDoesNotDeliverAgain(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	issue := h.issue(57, time.Minute, contracts.AssociationMember, "ready")
	h.forge.add(issue)
	h.clock = epoch().Add(2 * time.Minute)
	open, err := h.poller.Offer(h.target.Repo, issue, nil)
	if err != nil {
		t.Fatal(err)
	}
	var pollErr error
	h.duringSeed = func() {
		h.duringSeed = nil
		pollErr = h.poll(t)
	}
	err = open(context.Background())
	h.duringSeed = nil
	if err != nil {
		t.Fatal(err)
	}
	if pollErr != nil {
		t.Fatal(pollErr)
	}
	if len(h.delivered) != 1 {
		t.Fatalf("delivered %d times %v, want the task handed over once while a poll ran during its delivery", len(h.delivered), h.delivered)
	}
}

func TestIdentityLessNamedEntriesDoNotUseUpTheBudget(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	repo := h.target.Repo.String()
	for _, number := range []int{60, 61, 62} {
		name := issuetrigger.SessionName(h.target.Repo, number)
		if _, err := h.store.ClaimIssue(repo, number, name); err != nil {
			t.Fatal(err)
		}
		if err := h.store.AddSessionInSlot(state.Session{Name: name}, nil); err != nil {
			t.Fatal(err)
		}
		h.forge.add(h.issue(number, time.Minute, contracts.AssociationMember, "ready"))
	}
	h.forge.add(h.issue(64, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.delivered) != 1 || h.delivered[0] != issuetrigger.SessionName(h.target.Repo, 64)+"|work on #64" {
		t.Fatalf("delivered %v: the identity-less entries took the budget, issue 64 was not opened", h.delivered)
	}
}

func TestMismatchedIdentitiesDoNotUseUpTheBudget(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	repo := h.target.Repo.String()
	for _, number := range []int{70, 71, 72} {
		name := issuetrigger.SessionName(h.target.Repo, number)
		if _, err := h.store.ClaimIssue(repo, number, name); err != nil {
			t.Fatal(err)
		}
		if err := h.store.AddSessionInSlot(state.Session{Name: name}, nil); err != nil {
			t.Fatal(err)
		}
		if err := h.store.BindIssueSession(repo, number, "stale-incarnation"); err != nil {
			t.Fatal(err)
		}
		h.forge.add(h.issue(number, time.Minute, contracts.AssociationMember, "ready"))
	}
	h.forge.add(h.issue(74, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.delivered) != 1 || h.delivered[0] != issuetrigger.SessionName(h.target.Repo, 74)+"|work on #74" {
		t.Fatalf("delivered %v: the mismatched entries took the budget, issue 74 was not opened once", h.delivered)
	}
}

func TestAFailedOfferReleasesItsMarkAndTheNextPollRetriesIt(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	issue := h.issue(81, time.Minute, contracts.AssociationMember, "ready")
	h.forge.add(issue)
	h.clock = epoch().Add(2 * time.Minute)
	open, err := h.poller.Offer(h.target.Repo, issue, nil)
	if err != nil {
		t.Fatal(err)
	}
	h.creator.failNext = true
	if err := open(context.Background()); !errors.Is(err, errCreate) {
		t.Fatalf("open error = %v, want the create error", err)
	}
	if marks := h.poller.OffersUnderWay(); marks != 0 {
		t.Fatalf("offering marks = %d after a failed open, want none", marks)
	}
	h.clock = epoch().Add(4 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.delivered) != 1 {
		t.Fatalf("delivered %v: the next poll must retry the issue after the failed offer", h.delivered)
	}
}

func TestAPollHoldsTheLockWhileItDecidesAndDelivers(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	h.forge.add(h.issue(82, time.Minute, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	lockFree := false
	h.duringSeed = func() {
		h.duringSeed = nil
		lockFree = !h.poller.Deciding()
	}
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if lockFree {
		t.Fatal("the poller lock was free during the decision and delivery of an issue: two polls could deliver it twice")
	}
	if len(h.delivered) != 1 {
		t.Fatalf("delivered %v, want the issue handed over once", h.delivered)
	}
}

func TestAnOfferInFlightDuringAPollIsRetriedWhenItFails(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	issue := h.issue(91, time.Minute, contracts.AssociationMember, "ready")
	h.forge.add(issue)
	h.forge.add(h.issue(92, 90*time.Second, contracts.AssociationMember, "ready"))
	h.clock = epoch().Add(2 * time.Minute)
	open, err := h.poller.Offer(h.target.Repo, issue, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	h.assertWatchBefore(issue)
	h.creator.failNext = true
	if err := open(context.Background()); err == nil {
		t.Fatal("open should fail")
	}
	h.clock = epoch().Add(4 * time.Minute)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.delivered) != 2 || !strings.Contains(strings.Join(h.delivered, "\n"), "work on #91") {
		t.Fatalf("delivered %v: the issue offered while a poll overlapped the offer was lost", h.delivered)
	}
}

func TestAnOfferStoppedByShutdownReleasesItsMarkAndIsReadAgain(t *testing.T) {
	h := newHarness(t, false)
	h.start()
	issue := h.issue(93, time.Minute, contracts.AssociationMember, "ready")
	h.forge.add(issue)
	h.clock = epoch().Add(2 * time.Minute)
	open, err := h.poller.Offer(h.target.Repo, issue, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	h.assertWatchBefore(issue)
	shutdown, stop := context.WithCancel(context.Background())
	stop()
	if err := open(shutdown); err == nil {
		t.Fatal("open should fail once the shutdown context is cancelled")
	}
	if marks := h.poller.OffersUnderWay(); marks != 0 {
		t.Fatalf("offering marks = %d after the shutdown, want none", marks)
	}
	h.assertWatchBefore(issue)
	if err := h.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(h.delivered) != 1 || !strings.Contains(h.delivered[0], "work on #93") {
		t.Fatalf("delivered %v: the issue whose creation was stopped by the shutdown was not read again", h.delivered)
	}
}

func (h *harness) assertWatchBefore(issue contracts.Issue) {
	h.t.Helper()
	repo := h.target.Repo.String()
	watch := h.store.IssueTriggerRepo(repo).Watches[h.target.Filters[0].Key()]
	if !watch.Since.Before(issue.UpdatedAt) {
		h.t.Fatalf("the watch is at %v, past issue #%d updated at %v: the issue would not be read again", watch.Since, issue.Ref.Number(), issue.UpdatedAt)
	}
}

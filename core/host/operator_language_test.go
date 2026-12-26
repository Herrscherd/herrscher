package host

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/live"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func fixedLanguage(lang i18n.Language) languageSource {
	return func() i18n.Language { return lang }
}

func testLanguage() languageSource {
	return fixedLanguage(i18n.English)
}

func TestWarningFollowsALiveLanguageChange(t *testing.T) {
	operator := newOperatorLanguage(i18n.English)
	params := map[string]any{clitext.ParamName: "digest"}
	var printed bytes.Buffer
	warnLive(clitext.NewMessages(), &printed, operator.Get, clitext.WarnSessionStart, params)
	english := printed.String()
	printed.Reset()
	operator.set(i18n.French)
	warnLive(clitext.NewMessages(), &printed, operator.Get, clitext.WarnSessionStart, params)
	french := printed.String()
	wantFrench := clitext.NewMessages().For(i18n.French).Text(clitext.WarnSessionStart, params)
	if english == french {
		t.Fatalf("the warning did not change after the operator switched to french: %q", french)
	}
	if !strings.Contains(french, wantFrench) {
		t.Fatalf("after set lang fr, the warning printed %q, want the french %q", french, wantFrench)
	}
}

func TestBuilderRepliesFollowTheLiveOperatorLanguage(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	operator := newOperatorLanguage(i18n.English)
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountScheduleFamily(reg, clitext.NewMessages(), operator.Get, st, fakeAgents{known: map[string]bool{"scout": true}}, &schedulerSlot{}); err != nil {
		t.Fatalf("mountScheduleFamily: %v", err)
	}
	if err := st.PutSchedule(schedule.Schedule{
		Name: "digest", Session: "live", Every: "1h", Task: "t",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("PutSchedule: %v", err)
	}
	operator.set(i18n.French)
	out, err := dispatchText(WithLocalOperator(context.Background()), reg, []string{"schedule", "rm", "--name", "digest"})
	if err != nil {
		t.Fatalf("schedule rm: %v", err)
	}
	want, err := clitext.Text(i18n.French, clitext.HostScheduleRemoved, clitext.Params{clitext.ParamName: "digest"})
	if err != nil {
		t.Fatalf("french text: %v", err)
	}
	if out != want {
		t.Fatalf("schedule rm reply = %q, want the french %q", out, want)
	}
}

func TestSetLangChangesBuilderReplies(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	operator := newOperatorLanguage(i18n.English)
	options := Options{DefaultCmd: "banyan", live: operator}
	setLang := mountedSetLeaf(t, "lang", newDaemonChoices(nil, options, st, newPersistWrites()), operator.Get)
	if _, err := setLang.Run(WithLocalOperator(t.Context()), contracts.Input{Args: map[string]string{"lang": "fr"}}); err != nil {
		t.Fatalf("set lang fr: %v", err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountScheduleFamily(reg, clitext.NewMessages(), operator.Get, st, fakeAgents{known: map[string]bool{"scout": true}}, &schedulerSlot{}); err != nil {
		t.Fatalf("mountScheduleFamily: %v", err)
	}
	if err := st.PutSchedule(schedule.Schedule{
		Name: "digest", Session: "live", Every: "1h", Task: "t",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("PutSchedule: %v", err)
	}
	out, err := dispatchText(WithLocalOperator(t.Context()), reg, []string{"schedule", "rm", "--name", "digest"})
	if err != nil {
		t.Fatalf("schedule rm: %v", err)
	}
	want, err := clitext.Text(i18n.French, clitext.HostScheduleRemoved, clitext.Params{clitext.ParamName: "digest"})
	if err != nil {
		t.Fatalf("french text: %v", err)
	}
	if out != want {
		t.Fatalf("after set lang fr, the builder replied %q, want the french %q", out, want)
	}
}

func TestCommandsFollowsTheLiveLanguageAfterSetLang(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	operator := newOperatorLanguage(i18n.English)
	options := Options{DefaultCmd: "banyan", live: operator}
	reg := cli.NewRegistry(clitext.NewMessages())
	mountCommands(t, reg, operator.Get)
	setLang := mountedSetLeaf(t, "lang", newDaemonChoices(nil, options, st, newPersistWrites()), operator.Get)
	if _, err := setLang.Run(WithLocalOperator(t.Context()), contracts.Input{Args: map[string]string{"lang": "fr"}}); err != nil {
		t.Fatalf("set lang fr: %v", err)
	}
	out, err := dispatchText(WithLocalOperator(t.Context()), reg, []string{"commands"})
	if err != nil {
		t.Fatalf("commands: %v", err)
	}
	want, err := clitext.Text(i18n.French, clitext.CommandHelpKey([]string{commandsName}), nil)
	if err != nil {
		t.Fatalf("french text: %v", err)
	}
	english, err := clitext.Text(i18n.English, clitext.CommandHelpKey([]string{commandsName}), nil)
	if err != nil {
		t.Fatalf("english text: %v", err)
	}
	if want == english {
		t.Fatalf("the french and english help of commands are identical, the test proves nothing")
	}
	if !strings.Contains(out, want) {
		t.Fatalf("after set lang fr, commands replied %q, want the french help %q", out, want)
	}
}

func TestTheOperatorLanguageMayChangeWhileACommandReplies(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	options := withOperatorLanguage(Options{})
	setLang := mountedSetLeaf(t, "lang", newDaemonChoices(nil, options, st, newPersistWrites()), options.live.Get)
	setSource := mountedSetLeaf(t, "source", newDaemonChoices(nil, options, st, newPersistWrites()), options.live.Get)
	ctx := WithLocalOperator(t.Context())
	var both sync.WaitGroup
	both.Go(func() {
		for range 50 {
			for _, tag := range []string{"fr", "en"} {
				if _, err := setLang.Run(ctx, contracts.Input{Args: map[string]string{"lang": tag}}); err != nil {
					t.Errorf("set lang %s: %v", tag, err)
				}
			}
		}
	})
	both.Go(func() {
		for range 50 {
			if _, err := setSource.Run(ctx, contracts.Input{Args: map[string]string{"path": "/src/herrscher"}}); err != nil {
				t.Errorf("set source: %v", err)
			}
		}
	})
	both.Wait()
}

func missingScheduleRemoval(t *testing.T, disp daemonsocket.Dispatcher, name string) string {
	t.Helper()
	_, err := disp.Dispatch(WithLocalOperator(t.Context()), []string{"schedule", "rm", "--name", name})
	if err == nil {
		t.Fatalf("schedule rm %s succeeded, want a not-found error", name)
	}
	return err.Error()
}

func notFoundScheduleText(lang i18n.Language, name string) string {
	return cli.Localize(clitext.NewMessages(), &schedule.NotFoundError{Name: name}, lang).Error()
}

func TestOperatorCommandReplyFollowsALiveLanguageChange(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	operator := newOperatorLanguage(i18n.English)
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountScheduleFamily(reg, clitext.NewMessages(), operator.Get, st, fakeAgents{known: map[string]bool{"scout": true}}, &schedulerSlot{}); err != nil {
		t.Fatalf("mountScheduleFamily: %v", err)
	}
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, lang: i18n.English, language: operator.Get, live: make(map[string]liveSession)})
	disp := h.operatorCommands()
	english := missingScheduleRemoval(t, disp, "digest")
	operator.set(i18n.French)
	french := missingScheduleRemoval(t, disp, "weekly")
	wantEnglish := notFoundScheduleText(i18n.English, "digest")
	wantFrench := notFoundScheduleText(i18n.French, "weekly")
	if wantFrench == wantEnglish {
		t.Fatalf("the french and english not-found texts are identical, the test proves nothing")
	}
	if english != wantEnglish {
		t.Fatalf("before set lang fr, the reply was %q, want the english %q", english, wantEnglish)
	}
	if french != wantFrench {
		t.Fatalf("after set lang fr, the command replied %q, want the french %q", french, wantFrench)
	}
}

func TestSessionCommandReplyFollowsTheOperatorUnlessItsLanguageIsRecorded(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, name := range []string{"s1", "s2"} {
		if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name}, nil); err != nil {
			t.Fatalf("AddSession %s: %v", name, err)
		}
	}
	if _, err := st.SetSessionLanguage("s2", "en"); err != nil {
		t.Fatalf("SetSessionLanguage: %v", err)
	}
	operator := newOperatorLanguage(i18n.English)
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountScheduleFamily(reg, clitext.NewMessages(), operator.Get, st, fakeAgents{known: map[string]bool{"scout": true}}, &schedulerSlot{}); err != nil {
		t.Fatalf("mountScheduleFamily: %v", err)
	}
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, st: st, lang: i18n.English, language: operator.Get, live: make(map[string]liveSession)})
	operator.set(i18n.French)
	followed := missingScheduleRemoval(t, asSession{disp: reg, session: "s1", lang: h.sessionLanguageSource("s1"), messages: clitext.NewMessages()}, "weekly")
	kept := missingScheduleRemoval(t, asSession{disp: reg, session: "s2", lang: h.sessionLanguageSource("s2"), messages: clitext.NewMessages()}, "daily")
	wantFrench := notFoundScheduleText(i18n.French, "weekly")
	wantEnglish := notFoundScheduleText(i18n.English, "daily")
	if followed != wantFrench {
		t.Fatalf("session without its own language replied %q after the operator switched, want the french %q", followed, wantFrench)
	}
	if kept != wantEnglish {
		t.Fatalf("session with a recorded english replied %q after the operator switched, want the english %q", kept, wantEnglish)
	}
}

func malformedCompactFrame() contracts.Event {
	return contracts.Event{T: compactwire.EventResult, Text: "compacté", Done: true, Value: "{"}
}

func compactNoticeLine(t *testing.T, lang i18n.Language) string {
	t.Helper()
	_, err := compactwire.DecodeResult(malformedCompactFrame())
	if err == nil {
		t.Fatal("the malformed compaction frame decoded without error")
	}
	return clitext.NewMessages().For(lang).Text(clitext.WarnSessionCompactionNotice, map[string]any{clitext.ParamName: "s1"}) + clitext.NewMessages().CauseDetail(lang, err) + "\n"
}

func compactWithAMalformedNotice(t *testing.T, d *live.Session, toBridge <-chan contracts.Event, fromBridge chan<- contracts.Event) {
	t.Helper()
	go func() {
		fromBridge <- compactwire.Answer(<-toBridge, malformedCompactFrame())
	}()
	d.Compaction.Manual(t.Context())
}

func TestCompactionNoticeFollowsTheLiveSessionLanguage(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	operator := newOperatorLanguage(i18n.English)
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, st: st, lang: i18n.English, language: operator.Get, live: make(map[string]liveSession)})
	var printed bytes.Buffer
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event, 1)
	link := bridgelink.New(toBridge, fromBridge)
	d := testDriver(driverNeeds{
		name:     "s1",
		link:     link,
		warnings: &printed,
		language: liveSessionLanguage(st, "s1"),
		operator: h.textLanguage(),
		terms:    func() modelcatalog.Terms { return modelcatalog.Terms{Vendor: backendfixture.Kind} },
		policy:   compactPolicy(t, 92),
	})
	mustStartLink(t.Context(), t, link)

	compactWithAMalformedNotice(t, d, toBridge, fromBridge)
	if got, want := printed.String(), compactNoticeLine(t, i18n.English); got != want {
		t.Fatalf("before the session switched, the notice printed %q, want %q", got, want)
	}
	printed.Reset()
	if _, err := st.SetSessionLanguage("s1", "fr"); err != nil {
		t.Fatalf("SetSessionLanguage: %v", err)
	}
	compactWithAMalformedNotice(t, d, toBridge, fromBridge)
	if got, want := printed.String(), compactNoticeLine(t, i18n.French); got != want {
		t.Fatalf("after the session switched to french, the notice printed %q, want %q", got, want)
	}
}

func TestCompactionNoticeFollowsTheOperatorWithoutASessionLanguage(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	operator := newOperatorLanguage(i18n.English)
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, st: st, lang: i18n.English, language: operator.Get, live: make(map[string]liveSession)})
	var printed bytes.Buffer
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event, 1)
	link := bridgelink.New(toBridge, fromBridge)
	d := testDriver(driverNeeds{
		name:     "s1",
		link:     link,
		warnings: &printed,
		language: liveSessionLanguage(st, "s1"),
		operator: h.textLanguage(),
		terms:    func() modelcatalog.Terms { return modelcatalog.Terms{Vendor: backendfixture.Kind} },
		policy:   compactPolicy(t, 92),
	})
	mustStartLink(t.Context(), t, link)

	compactWithAMalformedNotice(t, d, toBridge, fromBridge)
	if got, want := printed.String(), compactNoticeLine(t, i18n.English); got != want {
		t.Fatalf("before the operator switched, the notice printed %q, want %q", got, want)
	}
	printed.Reset()
	operator.set(i18n.French)
	compactWithAMalformedNotice(t, d, toBridge, fromBridge)
	if got, want := printed.String(), compactNoticeLine(t, i18n.French); got != want {
		t.Fatalf("after the operator switched to french, the notice printed %q, want %q", got, want)
	}
}

func TestCausedTextRendersItsCauseInTheReaderLanguage(t *testing.T) {
	messages := clitext.NewMessages()
	params := map[string]any{clitext.ParamName: "digest"}
	goLive := messages.CausedFailure(i18n.English, errors.New("disque plein"), clitext.SessionGoLive, params)
	french := messages.CausedText(i18n.French, goLive, clitext.WarnSessionStart, params)
	want := messages.For(i18n.French).Text(clitext.WarnSessionStart, params) + " : " + messages.For(i18n.French).Text(clitext.SessionGoLive, params) + " : disque plein"
	if french != want {
		t.Fatalf("the cause printed %q in french, want %q", french, want)
	}
}

type dereferencingError struct{ text string }

func (e *dereferencingError) Error() string { return e.text }

func TestTypedNilErrorParamRendersAsNil(t *testing.T) {
	var nilErr *dereferencingError
	var nilWrap *localized.Error
	for _, typedNil := range []error{nilErr, nilWrap} {
		params := map[string]any{clitext.ParamName: "digest"}
		for _, lang := range []i18n.Language{i18n.French, i18n.English} {
			got := clitext.NewMessages().CausedText(lang, typedNil, clitext.WarnSessionStart, params)
			want := clitext.NewMessages().CausedText(lang, errors.New("<nil>"), clitext.WarnSessionStart, params)
			if got != want {
				t.Fatalf("a typed nil %T printed %q in %v, want %q", typedNil, got, lang, want)
			}
		}
	}
}

func TestClosedHubReconcileOpensNoSessionQuietly(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, name := range []string{"alpha", "beta"} {
		if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, Incarnation: name}, nil); err != nil {
			t.Fatalf("AddSession: %v", err)
		}
	}
	var printed bytes.Buffer
	h := newHub(st, nil, nil, t.TempDir(), nil, nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow, withWarnings(&printed))
	h.runtime = isolatedRuntimeDir(t)
	h.instanceID = "t18"
	h.stopLive()
	t.Cleanup(h.stopLive)
	h.reconcile(context.Background())
	closeHubSink(t, h)
	if printed.Len() != 0 {
		t.Fatalf("a closed hub printed %q while its sessions were refused, want no warning", printed.String())
	}
	for _, name := range []string{"alpha", "beta"} {
		if h.isLive(name) {
			t.Fatalf("a closed hub brought session %s live", name)
		}
	}
}

func TestSessionStartWarningFollowsTheSessionLanguage(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "revue", Incarnation: "incarnation", Language: "en"}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	operator := newOperatorLanguage(i18n.French)
	var printed bytes.Buffer
	h := newHub(st, nil, nil, t.TempDir(), nil, nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow, withWarnings(&printed))
	h.language = operator.Get
	h.reconcile(context.Background())
	params := map[string]any{clitext.ParamName: "revue"}
	want := clitext.NewMessages().CausedText(i18n.English, errNoRuntimeLayout, clitext.WarnSessionStart, params)
	french := clitext.NewMessages().CausedText(i18n.French, errNoRuntimeLayout, clitext.WarnSessionStart, params)
	if want == french {
		t.Fatal("the french and english session_start warnings are identical, the test proves nothing")
	}
	if got := strings.TrimSpace(printed.String()); got != want {
		t.Fatalf("session_start printed %q, want the recorded session language %q", got, want)
	}
}

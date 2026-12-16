package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/localized"
)

type fakeTurn struct {
	sentAt time.Time
	record turnRecord
}

type fakeCLI struct {
	root         string
	state        string
	turnCost     float64
	billLag      time.Duration
	sends        int
	early        int
	versionErr   error
	histories    map[string][]fakeTurn
	onSend       func(dir, text string) error
	agentBackend string
}

func newFakeCLI() *fakeCLI {
	return &fakeCLI{turnCost: 0.01, histories: make(map[string][]fakeTurn)}
}

func (f *fakeCLI) run(_ context.Context, args ...string) ([]byte, error) {
	switch {
	case hasArgs(args, "agent", "create"):
		f.agentBackend = flagValue(args, "--backend")
		return nil, os.MkdirAll(filepath.Join(f.state, "agents", flagValue(args, "--name")), 0o700)
	case hasArgs(args, "session", "create"):
		f.histories[flagValue(args, "--name")] = nil
		return nil, nil
	case hasArgs(args, "session", "send"):
		return nil, f.send(args)
	case hasArgs(args, "session", "info"):
		var infos []sessionInfo
		for name := range f.histories {
			infos = append(infos, sessionInfo{Name: name, Dir: f.dirOf(name)})
		}
		return json.Marshal(infos)
	case hasArgs(args, "session", "history"):
		return json.Marshal(f.visible(flagValue(args, "--name")))
	case hasArgs(args, "usage"):
		return f.usage()
	case hasArgs(args, "version"):
		if f.versionErr != nil {
			return nil, f.versionErr
		}
		return []byte("herrscher-test\n"), nil
	}
	return nil, errors.New("unexpected call: " + strings.Join(args, " "))
}

func (f *fakeCLI) send(args []string) error {
	name := flagValue(args, "--name")
	f.sends++
	if turns := f.histories[name]; len(turns) > 0 && !f.billed(turns[len(turns)-1]) {
		f.early++
	}
	if f.onSend != nil {
		dir := f.dirOf(name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		if err := f.onSend(dir, flagValue(args, "--text")); err != nil {
			return err
		}
	}
	f.histories[name] = append(f.histories[name], fakeTurn{
		sentAt: time.Now(),
		record: turnRecord{TokensIn: 10, CacheRead: 5, CacheCreate: 1, Cost: f.turnCost},
	})
	return nil
}

func (f *fakeCLI) billed(turn fakeTurn) bool {
	return time.Since(turn.sentAt) >= f.billLag
}

func (f *fakeCLI) visible(name string) []turnRecord {
	turns := make([]turnRecord, 0, len(f.histories[name]))
	for _, turn := range f.histories[name] {
		record := turn.record
		if !f.billed(turn) {
			record.Cost = 0
		}
		turns = append(turns, record)
	}
	return turns
}

func (f *fakeCLI) usage() ([]byte, error) {
	type row struct {
		Session string  `json:"session"`
		Cost    float64 `json:"cost"`
	}
	var rows []row
	for name := range f.histories {
		var cost float64
		for _, turn := range f.visible(name) {
			cost += turn.Cost
		}
		rows = append(rows, row{Session: name, Cost: cost})
	}
	return json.Marshal(map[string]any{"spend": map[string]any{"sessionRows": rows}})
}

func (f *fakeCLI) dirOf(name string) string {
	return filepath.Join(f.root, name, ".herrscher-sessions", "fake", name)
}

func hasArgs(args []string, prefix ...string) bool {
	if len(args) < len(prefix) {
		return false
	}
	for i, p := range prefix {
		if args[i] != p {
			return false
		}
	}
	return true
}

func flagValue(args []string, flag string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	return ""
}

func appendLine(dir, text string) error {
	file, err := os.OpenFile(filepath.Join(dir, "out.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(text + "\n")
	return errors.Join(writeErr, file.Close())
}

func fakeVersion(_ context.Context, name string) (string, error) {
	return name + "-test", nil
}

func testCampaign(t *testing.T, fake *fakeCLI, turnWait time.Duration) campaign {
	t.Helper()
	fake.state = t.TempDir()
	fake.root = t.TempDir()
	return campaign{
		cli:        fake,
		root:       fake.root,
		state:      fake.state,
		backend:    "test-backend",
		backendCLI: "test-backend-cli",
		model:      "test-model",
		maxUSD:     5,
		runID:      "r1",
		turnWait:   turnWait,
		poll:       time.Millisecond,
		version:    fakeVersion,
	}
}

func demoTask() task {
	return task{
		name:  "demo",
		turns: []string{"one", "two"},
		want:  []expectation{{file: "out.txt", content: "one\ntwo\n"}},
	}
}

func TestPrepareAgentCreatesTheAgentOnTheConfiguredBackend(t *testing.T) {
	fake := newFakeCLI()
	c := testCampaign(t, fake, time.Millisecond)
	if err := c.prepareAgent(context.Background(), "agent-x", modes()[0]); err != nil {
		t.Fatal(err)
	}
	if fake.agentBackend != "test-backend" {
		t.Fatalf("agent created on backend %q, want %q", fake.agentBackend, "test-backend")
	}
}

func TestWaitForTurnsReturnsOnceTheTargetIsBilled(t *testing.T) {
	fake := newFakeCLI()
	c := testCampaign(t, fake, time.Second)
	fake.histories["s"] = []fakeTurn{{record: turnRecord{Cost: 1}}, {record: turnRecord{Cost: 1}}}
	if err := c.waitForTurns(context.Background(), "s", 2); err != nil {
		t.Fatalf("waitForTurns = %v, want nil", err)
	}
}

func TestWaitForTurnsGivesUpAfterTheTurnWait(t *testing.T) {
	fake := newFakeCLI()
	c := testCampaign(t, fake, 20*time.Millisecond)
	fake.histories["s"] = []fakeTurn{{record: turnRecord{Cost: 1}}}
	err := c.waitForTurns(context.Background(), "s", 2)
	if !isKey(err, msgErrTurnTimeout) {
		t.Fatalf("waitForTurns = %v, want msgErrTurnTimeout", err)
	}
}

func TestWaitForTurnsWaitsForTheBillOfTheLastTurn(t *testing.T) {
	fake := newFakeCLI()
	c := testCampaign(t, fake, 20*time.Millisecond)
	fake.histories["s"] = []fakeTurn{{record: turnRecord{Cost: 1}}, {}}
	err := c.waitForTurns(context.Background(), "s", 2)
	if !isKey(err, msgErrTurnTimeout) {
		t.Fatalf("waitForTurns = %v, want msgErrTurnTimeout while the last turn is unbilled", err)
	}
}

func TestWaitForTurnsReturnsOnlyOnceTheBillArrives(t *testing.T) {
	fake := newFakeCLI()
	fake.billLag = 30 * time.Millisecond
	c := testCampaign(t, fake, 2*time.Second)
	start := time.Now()
	if _, err := c.cli.run(context.Background(), "session", "send", "--name", "s", "--text", "hi"); err != nil {
		t.Fatal(err)
	}
	if err := c.waitForTurns(context.Background(), "s", 1); err != nil {
		t.Fatalf("waitForTurns = %v, want nil once the bill is out", err)
	}
	if elapsed := time.Since(start); elapsed < fake.billLag {
		t.Fatalf("waitForTurns returned after %v, before the bill at %v", elapsed, fake.billLag)
	}
}

func TestRunTaskSendsEachTurnOnlyAfterThePreviousOneIsBilled(t *testing.T) {
	fake := newFakeCLI()
	fake.billLag = 30 * time.Millisecond
	fake.onSend = appendLine
	c := testCampaign(t, fake, 5*time.Second)
	res, err := c.runTask(context.Background(), mode{name: "off"}, demoTask(), "agent")
	if err != nil {
		t.Fatalf("runTask: %v", err)
	}
	if fake.early != 0 {
		t.Fatalf("%d turns were sent while the previous one was still unbilled", fake.early)
	}
	if len(res.Turns) != 2 || res.Turns[0].Cost == 0 || res.Turns[1].Cost == 0 {
		t.Fatalf("turns = %+v, want two billed turns", res.Turns)
	}
}

func TestRunTaskStopsBeforeTheTurnThatWouldPassTheCeiling(t *testing.T) {
	fake := newFakeCLI()
	fake.turnCost = 6
	c := testCampaign(t, fake, time.Second)
	_, err := c.runTask(context.Background(), mode{name: "off"}, demoTask(), "agent")
	if !isKey(err, msgErrSpendCap) {
		t.Fatalf("runTask = %v, want msgErrSpendCap after the first turn passed the ceiling", err)
	}
	if fake.sends != 1 {
		t.Fatalf("sent %d turns, want 1: the second starts past the ceiling", fake.sends)
	}
}

func TestMeasureStopsAfterTheTaskThatPassesTheCeiling(t *testing.T) {
	fake := newFakeCLI()
	fake.turnCost = 2
	c := testCampaign(t, fake, time.Second)
	_, err := c.measure(context.Background())
	if !isKey(err, msgErrSpendCap) {
		t.Fatalf("measure = %v, want msgErrSpendCap", err)
	}
	if fake.sends != 3 {
		t.Fatalf("sent %d turns, want 3: the first task ends at 6 USD spent, and the check after it stops the run before the second task", fake.sends)
	}
}

func TestMeasureTakesTheCostOfEachTaskFromItsOwnSessions(t *testing.T) {
	fake := newFakeCLI()
	c := testCampaign(t, fake, time.Second)
	rep, err := c.measure(context.Background())
	if err != nil {
		t.Fatalf("measure: %v", err)
	}
	if len(rep.Tasks) != 6 {
		t.Fatalf("measured %d tasks, want 6 (three per mode)", len(rep.Tasks))
	}
	for _, result := range rep.Tasks {
		if math.Abs(result.CostUSD-0.03) > 1e-9 {
			t.Fatalf("%s cost = %v, want 0.03: its three turns at 0.01 each", result.Session, result.CostUSD)
		}
	}
	if math.Abs(rep.SpendUSD-0.18) > 1e-9 {
		t.Fatalf("SpendUSD = %v, want 0.18 over the six tasks", rep.SpendUSD)
	}
}

func TestMeasureRefusesToRunWithoutItsVersions(t *testing.T) {
	cases := []struct {
		name string
		fail func(*fakeCLI, *campaign)
	}{
		{"herrscher", func(f *fakeCLI, _ *campaign) { f.versionErr = errors.New("no herrscher binary") }},
		{"backend CLI", func(_ *fakeCLI, c *campaign) {
			c.version = func(context.Context, string) (string, error) { return "", errors.New("backend CLI not on PATH") }
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := newFakeCLI()
			c := testCampaign(t, fake, time.Second)
			tc.fail(fake, &c)
			if _, err := c.measure(context.Background()); err == nil {
				t.Fatal("measure succeeded without a version")
			}
			if fake.sends != 0 {
				t.Fatalf("sent %d turns before the versions were known", fake.sends)
			}
		})
	}
}

func TestModesSetEachSwitchOfEachArm(t *testing.T) {
	arms := make(map[string]map[string]string)
	for _, variant := range modes() {
		arms[variant.name] = variant.files
	}
	if len(arms) != 2 {
		t.Fatalf("modes = %d, want the off and on arms", len(arms))
	}
	wantOff := map[string]string{"context-delta": "off", "stable-prefix": "off", "rtk": "off"}
	if !maps.Equal(arms["off"], wantOff) {
		t.Fatalf("off arm = %v, want %v", arms["off"], wantOff)
	}
	wantOn := map[string]string{
		"context-delta": "on",
		"stable-prefix": "on",
		"rtk":           "on",
		"skills-budget": "{\"menuTokens\": 600, \"expansionTokens\": 4000}\n",
	}
	if !maps.Equal(arms["on"], wantOn) {
		t.Fatalf("on arm = %v, want %v", arms["on"], wantOn)
	}
}

func TestCheckExpectationsReportsWhatDiffers(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("same.txt", "gamma\n")
	write("no-newline.txt", "gamma")
	write("wrong.txt", "delta\n")
	write("still-here.txt", "still here\n")

	cases := []struct {
		name       string
		want       []expectation
		mismatches int
	}{
		{"matching content", []expectation{{file: "same.txt", content: "gamma\n"}}, 0},
		{"trailing newline is ignored", []expectation{{file: "no-newline.txt", content: "gamma\n"}}, 0},
		{"wrong content", []expectation{{file: "wrong.txt", content: "gamma\n"}}, 1},
		{"missing file", []expectation{{file: "absent-from-disk.txt", content: "x\n"}}, 1},
		{"file that must be gone is still there", []expectation{{file: "still-here.txt", absent: true}}, 1},
		{"file that must be gone is gone", []expectation{{file: "already-deleted.txt", absent: true}}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := checkExpectations(dir, tc.want)
			if err != nil {
				t.Fatalf("checkExpectations: %v", err)
			}
			if len(got) != tc.mismatches {
				t.Fatalf("mismatches = %v, want %d", got, tc.mismatches)
			}
		})
	}
}

func TestSummarizeWeightsCacheReadsAgainstAllInputTokens(t *testing.T) {
	results := []taskResult{
		{
			Mode:    "off",
			Success: true,
			CostUSD: 0.5,
			Turns: []turnRecord{
				{TokensIn: 10, CacheRead: 30, CacheCreate: 0},
				{TokensIn: 20, CacheRead: 0, CacheCreate: 40},
			},
		},
	}
	got := summarize(results)
	if len(got) != 1 {
		t.Fatalf("summarize returned %d modes, want 1", len(got))
	}
	m := got[0]
	if m.Turns != 2 || m.Tasks != 1 || m.Successes != 1 {
		t.Fatalf("counts = turns %d tasks %d successes %d, want 2 1 1", m.Turns, m.Tasks, m.Successes)
	}
	if m.InputPerTurn != 50 {
		t.Fatalf("InputPerTurn = %v, want 50", m.InputPerTurn)
	}
	if m.CacheRate != 0.3 {
		t.Fatalf("CacheRate = %v, want 0.3", m.CacheRate)
	}
	if m.CostPerTask != 0.5 {
		t.Fatalf("CostPerTask = %v, want 0.5", m.CostPerTask)
	}
}

func TestRenderTableListsModesAndTasks(t *testing.T) {
	rep := report{
		Modes: []modeSummary{{Mode: "off", Tasks: 3, Successes: 2, Turns: 9, InputPerTurn: 1234, CacheRate: 0.5}},
		Tasks: []taskResult{{Mode: "off", Task: "notes", Session: "ctxab-r1-off-notes", Success: false, Mismatches: []mismatch{{Kind: kindContent, File: "count.txt", Content: `"4\n"`}}}},
	}
	out, err := renderTable(rep, testTranslator(t, i18n.English))
	if err != nil {
		t.Fatalf("renderTable: %v", err)
	}
	for _, want := range []string{"| off | 2/3 | 9 | 1234 | 50.0% |", "| off | notes | no | ctxab-r1-off-notes |", `count.txt holds "4\n"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("table lacks %q:\n%s", want, out)
		}
	}
}

func TestRenderTableLocalizesItsHeadersAndMismatches(t *testing.T) {
	rep := report{
		Modes: []modeSummary{{Mode: "off", Tasks: 1, Successes: 1, Turns: 3}},
		Tasks: []taskResult{{Mode: "off", Task: "words", Success: true, Session: "s", Mismatches: []mismatch{{Kind: kindMissing, File: "upper.txt"}}}},
	}
	out, err := renderTable(rep, testTranslator(t, i18n.French))
	if err != nil {
		t.Fatalf("renderTable: %v", err)
	}
	for _, want := range []string{"tâches réussies", "| mode | tâche | réussite | session | coût (USD) | écarts |", "| off | words | oui | s | 0.0000 | upper.txt est absent |"} {
		if !strings.Contains(out, want) {
			t.Fatalf("French table lacks %q:\n%s", want, out)
		}
	}
}

func TestFailureTextNamesEachStepInTheLanguageOfTheRun(t *testing.T) {
	cause := errors.New("exit status 1")
	err := messageError{key: msgErrVersion, params: params{paramName: "backend-cli"}, cause: messageError{key: msgErrCommand, params: params{paramCommand: "version"}, cause: cause}}
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{i18n.English, "cannot read the version of backend-cli: herrscher call failed: version: contextab failed: exit status 1"},
		{i18n.French, "impossible de lire la version de backend-cli: échec de l'appel à herrscher : version: contextab a échoué: exit status 1"},
	}
	for _, tc := range cases {
		if got := failureText(loadCatalogue(), tc.lang, err); got != tc.want {
			t.Fatalf("failureText in %v = %q, want %q", tc.lang, got, tc.want)
		}
	}
}

func TestFailureTextRefusesAMissingKey(t *testing.T) {
	got := failureText(loadCatalogue(), i18n.English, messageError{key: "contextab.not.declared"})
	if got != string(msgErrSystem) {
		t.Fatalf("failureText = %q, want the generic failure key %q", got, msgErrSystem)
	}
}

func isKey(err error, key msgKey) bool {
	known, ok := errors.AsType[messageError](err)
	return ok && known.key == key
}

func testTranslator(t *testing.T, lang i18n.Language) *translator {
	t.Helper()
	cat := loadCatalogue()
	if err := cat.Err(); err != nil {
		t.Fatal(err)
	}
	return cat.For(lang)
}

func TestRunTaskRecordsEveryTurnAndChecksTheFiles(t *testing.T) {
	demo := demoTask()
	cases := []struct {
		name    string
		want    []expectation
		success bool
	}{
		{"expected content", demo.want, true},
		{"unexpected content", []expectation{{file: "out.txt", content: "two\none\n"}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkDemoRun(t, demo, tc.want, tc.success)
		})
	}
}

func checkDemoRun(t *testing.T, demo task, want []expectation, success bool) {
	t.Helper()
	fake := newFakeCLI()
	c := testCampaign(t, fake, time.Second)
	fake.onSend = appendLine
	run := demo
	run.want = want
	res, err := c.runTask(context.Background(), mode{name: "off"}, run, "agent")
	if err != nil {
		t.Fatalf("runTask: %v", err)
	}
	if res.Success != success {
		t.Fatalf("Success = %v, want %v (mismatches %v)", res.Success, success, res.Mismatches)
	}
	if len(res.Turns) != 2 {
		t.Fatalf("recorded %d turns, want 2", len(res.Turns))
	}
	if res.Session != sessionName("r1", "off", "demo") {
		t.Fatalf("Session = %q", res.Session)
	}
	if _, err := os.Stat(filepath.Join(c.root, res.Session, ".git")); err != nil {
		t.Fatalf("the task repository was not initialised: %v", err)
	}
}

func TestRenderTableRefusesABrokenCatalogue(t *testing.T) {
	rep := report{Modes: []modeSummary{{Mode: "off", Tasks: 1}}}
	broken := localized.Broken(errors.New("catalogue broken"))
	if _, err := renderTable(rep, broken.For(i18n.English)); err == nil {
		t.Fatal("renderTable succeeded with a broken catalogue")
	}
}

func TestMismatchTextSaysWhatStillExistsInEachLanguage(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{i18n.English, "x still exists"},
		{i18n.French, "x existe encore"},
	}
	for _, tc := range cases {
		got := mismatchText(testTranslator(t, tc.lang), mismatch{Kind: kindStillExists, File: "x"})
		if got != tc.want {
			t.Fatalf("mismatchText in %v = %q, want %q", tc.lang, got, tc.want)
		}
	}
}

func TestWaitForTurnsReportsAnInterruptionNotATimeout(t *testing.T) {
	fake := newFakeCLI()
	c := testCampaign(t, fake, time.Minute)
	fake.histories["s"] = nil
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := c.waitForTurns(ctx, "s", 1)
	if !isKey(err, msgErrInterrupted) {
		t.Fatalf("waitForTurns = %v, want msgErrInterrupted", err)
	}
	if isKey(err, msgErrTurnTimeout) {
		t.Fatalf("waitForTurns = %v, an interruption must not read as a timeout", err)
	}
}

func TestDefaultLanguageFollowsTheEnvironment(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want i18n.Language
	}{
		{"nothing set", nil, i18n.English},
		{"LANG in French", map[string]string{"LANG": "fr_FR.UTF-8"}, i18n.French},
		{"LC_ALL unsupported decides over LANG", map[string]string{"LC_ALL": "C", "LANG": "fr_FR.UTF-8"}, i18n.English},
		{"LC_ALL French decides over LANG", map[string]string{"LC_ALL": "fr_FR.UTF-8", "LANG": "en_US.UTF-8"}, i18n.French},
		{"LC_ALL German gives English", map[string]string{"LC_ALL": "de_DE.UTF-8", "LANG": "fr_FR.UTF-8"}, i18n.English},
		{"LC_ALL empty is unset, LANG French decides", map[string]string{"LC_ALL": "", "LANG": "fr_FR.UTF-8"}, i18n.French},
		{"LC_MESSAGES French decides over LANG", map[string]string{"LC_MESSAGES": "fr_FR.UTF-8", "LANG": "en_US.UTF-8"}, i18n.French},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			getenv := func(key string) string { return tc.env[key] }
			if got := defaultLanguage(getenv); got != tc.want {
				t.Fatalf("defaultLanguage = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRunReportsAMissingFlagInTheEnvironmentLanguage(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"French", map[string]string{"LANG": "fr_FR.UTF-8"}, "-herrscher est obligatoire"},
		{"English", nil, "-herrscher is required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			getenv := func(key string) string { return tc.env[key] }
			code := run(context.Background(), []string{}, &stdout, &stderr, getenv)
			if code != exitUsage {
				t.Fatalf("run = %d, want exitUsage", code)
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("stderr = %q, want it to contain %q", stderr.String(), tc.want)
			}
		})
	}
}

func TestParseOptionsNamesTheMissingRequiredFlag(t *testing.T) {
	required := []string{"herrscher", "state", "root", "instance", "backend", "model"}
	tran := loadCatalogue().For(i18n.English)
	for _, missing := range required {
		t.Run(missing, func(t *testing.T) {
			var args []string
			for _, name := range required {
				if name != missing {
					args = append(args, "-"+name, "value")
				}
			}
			_, err := parseOptions(args, io.Discard, tran)
			known, ok := errors.AsType[messageError](err)
			if !ok || known.key != msgErrRequired {
				t.Fatalf("error %v, want key %s", err, msgErrRequired)
			}
			if got := known.params[paramName]; got != missing {
				t.Errorf("missing name %v, want %q", got, missing)
			}
		})
	}
}

func TestFailureTextPrefixesARawCauseWithTheTranslatedSystemKey(t *testing.T) {
	t.Parallel()
	msgs := loadCatalogue()
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		translator := msgs.For(lang)
		prefix := translator.Text(msgErrSystem, nil)
		if got, want := failureText(msgs, lang, errors.New("disk full")), prefix+": disk full"; got != want {
			t.Fatalf("failureText in %v = %q, want %q", lang, got, want)
		}
		chained := messageError{key: msgErrCommand, params: params{paramCommand: "version"}, cause: errors.New("exit status 1")}
		command := translator.Text(msgErrCommand, params{paramCommand: "version"})
		if got, want := failureText(msgs, lang, chained), command+": "+prefix+": exit status 1"; got != want {
			t.Fatalf("chained failureText in %v = %q, want %q", lang, got, want)
		}
	}
}

func TestFailureTextFallsBackToTheSystemKeyWhenTheCatalogueIsBroken(t *testing.T) {
	t.Parallel()
	broken := localized.Broken(errors.New("locales unreadable"))
	if got := failureText(broken, i18n.French, errors.New("disk full")); got != string(msgErrSystem) {
		t.Fatalf("failureText = %q, want the generic failure key %q", got, msgErrSystem)
	}
}

func TestParamsMismatchKeepsTheKeyAndTheGivenNames(t *testing.T) {
	t.Parallel()
	_, err := loadCatalogue().Text(i18n.English, msgErrRequired, params{"bogus": 1})
	var detail localized.ParamsError
	if !errors.Is(err, localized.ErrParamsMismatch) || !errors.As(err, &detail) {
		t.Fatalf("a parameter mismatch lost its sentinel or its detail: %v", err)
	}
	if detail.Key() != msgErrRequired || len(detail.Given()) != 1 || detail.Given()[0] != "bogus" {
		t.Fatalf("the detail does not name the key and the given params: %+v", detail)
	}
}

func TestFailureTextNamesTheSystemKeyWithoutACause(t *testing.T) {
	t.Parallel()
	msgs := loadCatalogue()
	want := msgs.For(i18n.French).Text(msgErrSystem, nil)
	if got := failureText(msgs, i18n.French, nil); got != want || got == "" {
		t.Fatalf("a failure without a cause printed %q, want the system key %q", got, want)
	}
}

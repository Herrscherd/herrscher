package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeCLI struct {
	root       string
	state      string
	perSession float64
	histories  map[string][]turnRecord
	onSend     func(dir, text string) error
}

func newFakeCLI() *fakeCLI {
	return &fakeCLI{histories: make(map[string][]turnRecord)}
}

func (f *fakeCLI) run(_ context.Context, args ...string) ([]byte, error) {
	switch {
	case hasArgs(args, "agent", "create"):
		return nil, os.MkdirAll(filepath.Join(f.state, "agents", flagValue(args, "--name")), 0o700)
	case hasArgs(args, "session", "create"):
		f.histories[flagValue(args, "--name")] = nil
		return nil, nil
	case hasArgs(args, "session", "send"):
		name := flagValue(args, "--name")
		if f.onSend != nil {
			dir := f.dirOf(name)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return nil, err
			}
			if err := f.onSend(dir, flagValue(args, "--text")); err != nil {
				return nil, err
			}
		}
		f.histories[name] = append(f.histories[name], turnRecord{TokensIn: 10, CacheRead: 5, CacheCreate: 1, Cost: 0.01})
		return nil, nil
	case hasArgs(args, "session", "info"):
		var infos []sessionInfo
		for name := range f.histories {
			infos = append(infos, sessionInfo{Name: name, Dir: f.dirOf(name)})
		}
		return json.Marshal(infos)
	case hasArgs(args, "session", "history"):
		return json.Marshal(f.histories[flagValue(args, "--name")])
	case hasArgs(args, "usage"):
		type row struct {
			Session string  `json:"session"`
			Cost    float64 `json:"cost"`
		}
		var rows []row
		for name := range f.histories {
			rows = append(rows, row{Session: name, Cost: f.perSession})
		}
		return json.Marshal(map[string]any{"spend": map[string]any{"sessionRows": rows}})
	case hasArgs(args, "version"):
		return []byte("herrscher-test\n"), nil
	}
	return nil, errors.New("unexpected call: " + strings.Join(args, " "))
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

func testCampaign(t *testing.T, fake *fakeCLI, turnWait time.Duration) campaign {
	t.Helper()
	fake.state = t.TempDir()
	fake.root = t.TempDir()
	return campaign{
		cli:      fake,
		root:     fake.root,
		state:    fake.state,
		model:    "claude-haiku-5-5",
		maxUSD:   5,
		runID:    "r1",
		turnWait: turnWait,
		poll:     time.Millisecond,
	}
}

func TestWaitForTurnsReturnsOnceTheTargetIsBilled(t *testing.T) {
	fake := newFakeCLI()
	c := testCampaign(t, fake, time.Second)
	fake.histories["s"] = []turnRecord{{Cost: 1}, {Cost: 1}}
	if err := c.waitForTurns(context.Background(), "s", 2); err != nil {
		t.Fatalf("waitForTurns = %v, want nil", err)
	}
}

func TestWaitForTurnsGivesUpAfterTheTurnWait(t *testing.T) {
	fake := newFakeCLI()
	c := testCampaign(t, fake, 20*time.Millisecond)
	fake.histories["s"] = []turnRecord{{Cost: 1}}
	err := c.waitForTurns(context.Background(), "s", 2)
	if !errors.Is(err, ErrTurnTimeout) {
		t.Fatalf("waitForTurns = %v, want ErrTurnTimeout", err)
	}
}

func TestWaitForTurnsWaitsForTheBillOfTheLastTurn(t *testing.T) {
	fake := newFakeCLI()
	c := testCampaign(t, fake, 20*time.Millisecond)
	fake.histories["s"] = []turnRecord{{Cost: 1}, {}}
	err := c.waitForTurns(context.Background(), "s", 2)
	if !errors.Is(err, ErrTurnTimeout) {
		t.Fatalf("waitForTurns = %v, want ErrTurnTimeout while the last turn is unbilled", err)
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
		Tasks: []taskResult{{Mode: "off", Task: "notes", Session: "ctxab-r1-off-notes", Success: false, Mismatches: []string{"count.txt holds \"4\\n\""}}},
	}
	out := renderTable(rep)
	for _, want := range []string{"| off | 2/3 | 9 | 1234 | 50.0% |", "| off | notes | false | ctxab-r1-off-notes |", "count.txt holds"} {
		if !strings.Contains(out, want) {
			t.Fatalf("table lacks %q:\n%s", want, out)
		}
	}
}

func TestRunTaskRecordsEveryTurnAndChecksTheFiles(t *testing.T) {
	demo := task{
		name:  "demo",
		turns: []string{"one", "two"},
		want:  []expectation{{file: "out.txt", content: "one\ntwo\n"}},
	}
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

func TestMeasureStopsWhenSpendPassesTheCeiling(t *testing.T) {
	fake := newFakeCLI()
	fake.perSession = 6
	c := testCampaign(t, fake, time.Second)
	_, err := c.measure(context.Background())
	if !errors.Is(err, ErrSpendCap) {
		t.Fatalf("measure = %v, want ErrSpendCap", err)
	}
}

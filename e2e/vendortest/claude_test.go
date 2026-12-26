package vendortest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type event struct {
	Type      string     `json:"type"`
	Subtype   string     `json:"subtype"`
	SessionID string     `json:"session_id"`
	IsError   bool       `json:"is_error"`
	Result    string     `json:"result"`
	Errors    []string   `json:"errors"`
	Usage     tokenUsage `json:"usage"`
	Message   struct {
		Content []struct {
			Type      string          `json:"type"`
			Text      string          `json:"text"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Input     json.RawMessage `json:"input"`
			ToolUseID string          `json:"tool_use_id"`
			IsError   bool            `json:"is_error"`
			Content   string          `json:"content"`
		} `json:"content"`
		Usage *messageUsage `json:"usage"`
	} `json:"message"`
}

func streamArgs() []string {
	return []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose"}
}

func promptLine(tb testing.TB, text string) string {
	tb.Helper()
	line, err := json.Marshal(map[string]any{"type": "user", "message": map[string]string{"role": "user", "content": text}})
	if err != nil {
		tb.Fatal(err)
	}
	return string(line) + "\n"
}

func scriptFiles(tb testing.TB, script string) Files {
	tb.Helper()
	dir := tb.TempDir()
	files := Files{Script: filepath.Join(dir, "claude.script"), Log: filepath.Join(dir, "claude.log"), Turns: filepath.Join(dir, "claude.turns")}
	if err := os.WriteFile(files.Script, []byte(script), 0o600); err != nil {
		tb.Fatal(err)
	}
	return files
}

func run(tb testing.TB, files Files, input string) (int, []event) {
	tb.Helper()
	code, events, err := replayed(files, input)
	if err != nil {
		tb.Fatal(err)
	}
	return code, events
}

var errNotEvent = errors.New("the fake wrote a line that is not an event")

func replayed(files Files, input string) (int, []event, error) {
	var out, errOut bytes.Buffer
	code := Claude(streamArgs(), Streams{In: strings.NewReader(input), Out: &out, Err: &errOut}, files)
	var events []event
	for line := range strings.Lines(out.String()) {
		var decoded event
		if err := json.Unmarshal([]byte(line), &decoded); err != nil {
			return code, nil, fmt.Errorf("%w: %q", errNotEvent, line)
		}
		events = append(events, decoded)
	}
	return code, events, nil
}

func summary(events []event) []string {
	var got []string
	for index := range events {
		current := &events[index]
		switch current.Type {
		case wordAssistant:
			for blockIndex := range current.Message.Content {
				block := &current.Message.Content[blockIndex]
				got = append(got, block.Type+":"+block.Text+block.Name+block.ID+string(block.Input))
			}
		case "user":
			for blockIndex := range current.Message.Content {
				block := &current.Message.Content[blockIndex]
				got = append(got, fmt.Sprintf("%s:%s:%t:%s", block.Type, block.ToolUseID, block.IsError, block.Content))
			}
		case "result":
			if current.IsError {
				got = append(got, "failed:"+strings.Join(current.Errors, "|"))
			} else {
				got = append(got, "result:"+current.Result)
			}
		}
	}
	return got
}

func TestClaudeReplaysEachStep(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script string
		input  []string
		code   int
		want   []string
	}{
		{"text", "text hi\ntext there", []string{"go"}, 0, []string{"text:hi", "text:there", "result:hi\n\nthere"}},
		{"tool", "tool Bash {\"command\":\"ls\"}\ntext done", []string{"go"}, 0, []string{"tool_use:Bashtoolu_1{\"command\":\"ls\"}", "tool_result:toolu_1:false:done", "text:done", "result:done"}},
		{"error", "error quota exhausted", []string{"go"}, 0, []string{"failed:quota exhausted"}},
		{"error after text", "text partial\nerror boom", []string{"go"}, 0, []string{"text:partial", "failed:boom"}},
		{"echo past the end", "", []string{"first line\nlast line"}, 0, []string{"text:echo: last line", "result:echo: last line"}},
		{"crash", "text partial\ncrash", []string{"go"}, exitFailure, []string{"text:partial"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var input strings.Builder
			for _, text := range tc.input {
				input.WriteString(promptLine(t, text))
			}
			code, events := run(t, scriptFiles(t, tc.script), input.String())
			if got := summary(events); code != tc.code || strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Fatalf("got exit %d %q, want exit %d %q", code, got, tc.code, tc.want)
			}
		})
	}
}

func TestClaudeListsItsModelWithoutConsumingATurn(t *testing.T) {
	files := scriptFiles(t, "text first\n")
	var out, errOut bytes.Buffer
	request := `{"type":"control_request","request_id":"r1","request":{"subtype":"initialize"}}` + "\n"
	code := Claude(streamArgs(), Streams{In: strings.NewReader(request + promptLine(t, "go")), Out: &out, Err: &errOut}, files)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	answer, turn, _ := strings.Cut(out.String(), "\n")
	want := `{"type":"control_response","response":{"subtype":"success","request_id":"r1","response":{"models":[{"value":"` + Model + `","displayName":"` + Model + `"}]}}}`
	if answer != want {
		t.Fatalf("answer = %s, want %s", answer, want)
	}
	if !strings.Contains(turn, `"text":"first"`) {
		t.Fatalf("turn after the listing = %s, want the first scripted one", turn)
	}
}

func TestClaudeAnnouncesTheSessionIDOnInitAndResult(t *testing.T) {
	files := scriptFiles(t, "session tok-1\ntext hi\n")
	_, events := run(t, files, promptLine(t, "go"))
	if len(events) < 2 {
		t.Fatalf("got %d events, want an init and a result", len(events))
	}
	if first := events[0]; first.Type != "system" || first.Subtype != "init" || first.SessionID != "tok-1" {
		t.Errorf("init: got %+v, want system init with session tok-1", first)
	}
	if last := events[len(events)-1]; last.Type != "result" || last.SessionID != "tok-1" {
		t.Errorf("result: got %+v, want a result with session tok-1", last)
	}
	recorded, err := os.ReadFile(files.Log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(recorded), "session tok-1\n") {
		t.Errorf("log: got %q, want the session step recorded", recorded)
	}
}

func TestClaudeCountsTurnsAcrossProcesses(t *testing.T) {
	files := scriptFiles(t, "text one\n---\ntext two\n")
	var got []string
	for range 2 {
		_, events := run(t, files, promptLine(t, "go"))
		got = append(got, summary(events)...)
	}
	if want := "text:one|result:one|text:two|result:two"; strings.Join(got, "|") != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	logged, err := os.ReadFile(files.Log)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(logged), "prompt \"go\"") != 2 {
		t.Fatalf("log: %q", logged)
	}
}

func TestClaudeHangsUntilStdinCloses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		files := scriptFiles(t, "hang")
		stdin, feed := io.Pipe()
		var out bytes.Buffer
		done := make(chan int, 1)
		go func() {
			done <- Claude(streamArgs(), Streams{In: stdin, Out: &out, Err: io.Discard}, files)
		}()
		prompts := promptLine(t, "go") + promptLine(t, "again")
		written := make(chan error, 1)
		go func() {
			_, err := io.WriteString(feed, prompts)
			written <- err
		}()
		synctest.Wait()
		select {
		case code := <-done:
			t.Fatalf("returned %d while stdin was still open", code)
		default:
		}
		if err := <-written; err != nil {
			t.Fatal(err)
		}
		if err := feed.Close(); err != nil {
			t.Fatal(err)
		}
		if code := <-done; code != 0 || out.Len() != 0 {
			t.Fatalf("got exit %d and %q, want a silent exit 0", code, out.String())
		}
	})
}

func TestClaudeGivesConcurrentProcessesDistinctTurns(t *testing.T) {
	const fakes = 8
	var script strings.Builder
	for turn := range fakes {
		fmt.Fprintf(&script, "text t%d\n---\n", turn)
	}
	files := scriptFiles(t, script.String())
	prompt := promptLine(t, "go")
	replies := make(chan string, fakes)
	failures := make(chan error, fakes)
	var group sync.WaitGroup
	for range fakes {
		group.Go(func() {
			_, events, err := replayed(files, prompt)
			failures <- err
			replies <- strings.Join(summary(events), "|")
		})
	}
	group.Wait()
	close(replies)
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	seen := make(map[string]bool, fakes)
	for reply := range replies {
		seen[reply] = true
	}
	if len(seen) != fakes {
		t.Fatalf("got %d distinct turns out of %d: %v", len(seen), fakes, seen)
	}
}

func TestLockTurnsNamesAStaleLock(t *testing.T) {
	turns := filepath.Join(t.TempDir(), "claude.turns")
	if err := os.WriteFile(turns+".lock", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := lockTurnsWithin(turns, 0)
	locked, isLocked := errors.AsType[*turnsLockedError](err)
	if !isLocked || locked.Lock != turns+".lock" {
		t.Fatalf("got %v, want the stale lock named", err)
	}
}

func TestSpawnRefusesToRunWithoutTheLogPath(t *testing.T) {
	err := (&replay{}).spawn("descendant.pid")
	if !errors.Is(err, errNoLog) {
		t.Fatalf("got %v, want %v", err, errNoLog)
	}
}

func TestDescendantSleepArgMatchesItsDuration(t *testing.T) {
	if got := strconv.Itoa(int(DescendantSleep / time.Second)); got != descendantSleepArg {
		t.Fatalf("the sleep argument %q does not match %v (%q)", descendantSleepArg, DescendantSleep, got)
	}
}

func TestOneShotRepliesWithTheTextOfTheTurn(t *testing.T) {
	files := scriptFiles(t, "text Voici\ntext là\n")
	args := []string{"-p", "say ping please"}
	r, err := openReplay(files, args)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if callErr := r.oneShot(strings.NewReader("say ping please"), &out, args); callErr != nil {
		t.Fatal(callErr)
	}
	var reply event
	if decodeErr := json.Unmarshal(out.Bytes(), &reply); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if reply.Result != "Voici\n\nlà" {
		t.Fatalf("got reply %q, want the text steps of the turn", reply.Result)
	}
}

func TestOneShotReadsTheTurnFromStdinOnly(t *testing.T) {
	files := scriptFiles(t, "text Voici\n")
	args := []string{"-p"}
	r, err := openReplay(files, args)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if callErr := r.oneShot(strings.NewReader("say ping please"), &out, args); callErr != nil {
		t.Fatal(callErr)
	}
	if got := recordedPrompt(t, files); got != "say ping please" {
		t.Fatalf("fake read prompt %q from a bare -p, want the turn from stdin", got)
	}
}

func TestOneShotHealthProbeReadsArgvWhenStdinIsEmpty(t *testing.T) {
	files := scriptFiles(t, "text Voici\n")
	args := []string{"--tools", "", "--no-session-persistence", "-p", "say ping please"}
	r, err := openReplay(files, args)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if callErr := r.oneShot(strings.NewReader(""), &out, args); callErr != nil {
		t.Fatal(callErr)
	}
	if got := recordedPrompt(t, files); got != "say ping please" {
		t.Fatalf("fake read prompt %q with empty stdin, want the argv value", got)
	}
}

func TestOneShotTurnIsEmptyWhenStdinIsEmptyOutsideTheProbe(t *testing.T) {
	files := scriptFiles(t, "text Voici\n")
	args := []string{"-p", "say ping please"}
	r, err := openReplay(files, args)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if callErr := r.oneShot(strings.NewReader(""), &out, args); callErr != nil {
		t.Fatal(callErr)
	}
	if got := recordedPrompt(t, files); got != "" {
		t.Fatalf("fake read prompt %q from a bare -p with empty stdin, want the empty stdin as the prompt", got)
	}
	turns, readErr := os.ReadFile(files.Turns)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got := string(turns); got != "1" {
		t.Fatalf("turn count %q after a one-shot call with empty stdin, want 1: only the auth status probe is answered without a turn", got)
	}
}

func TestAuthStatusProbeSaysSignedInWithoutATurn(t *testing.T) {
	probes := map[string][]string{
		"bare":       {"auth", "status"},
		"with flags": {"auth", "status", "--json"},
	}
	for name, probe := range probes {
		t.Run(name, func(t *testing.T) {
			assertSignedInWithoutATurn(t, probe)
		})
	}
}

func assertSignedInWithoutATurn(t *testing.T, probe []string) {
	t.Helper()
	files := scriptFiles(t, "text A\n---\ntext B\n")
	probeReplay, err := openReplay(files, probe)
	if err != nil {
		t.Fatal(err)
	}
	var status bytes.Buffer
	if callErr := probeReplay.oneShot(strings.NewReader(""), &status, probe); callErr != nil {
		t.Fatal(callErr)
	}
	if got := strings.TrimSpace(status.String()); got != `{"loggedIn":true}` {
		t.Fatalf("the probe %q answered %s, want a signed-in status", probe, got)
	}
	turnArgs := []string{"-p"}
	turnReplay, err := openReplay(files, turnArgs)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if callErr := turnReplay.oneShot(strings.NewReader("first"), &out, turnArgs); callErr != nil {
		t.Fatal(callErr)
	}
	var reply event
	if decodeErr := json.Unmarshal(out.Bytes(), &reply); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if reply.Result != "A" {
		t.Fatalf("got reply %q after the probe %q, want the first turn of the script", reply.Result, probe)
	}
}

func recordedPrompt(tb testing.TB, files Files) string {
	tb.Helper()
	log, err := os.ReadFile(files.Log)
	if err != nil {
		tb.Fatal(err)
	}
	for _, line := range strings.Split(string(log), "\n") {
		if quoted, found := strings.CutPrefix(line, "prompt "); found {
			prompt, unquoteErr := strconv.Unquote(quoted)
			if unquoteErr != nil {
				tb.Fatal(unquoteErr)
			}
			return prompt
		}
	}
	tb.Fatalf("no prompt line in the record:\n%s", log)
	return ""
}

func TestClaudeReportsScriptedInputTokens(t *testing.T) {
	files := scriptFiles(t, "usage 950\ntext hi\n")
	_, events := run(t, files, promptLine(t, "go"))
	var reported []int
	var result *event
	for index := range events {
		if events[index].Message.Usage != nil {
			reported = append(reported, events[index].Message.Usage.InputTokens)
		}
		if events[index].Type == "result" {
			result = &events[index]
		}
	}
	if !slices.Equal(reported, []int{950}) {
		t.Errorf("assistant usage: got %v, want [950]", reported)
	}
	if result == nil || result.Usage.InputTokens != 950 {
		t.Errorf("result usage: got %+v, want 950 input tokens", result)
	}
}

func TestClaudeRecordsTheAccountDirOfTheSession(t *testing.T) {
	t.Setenv(envConfigDir, "/accounts/claude/second")
	files := scriptFiles(t, "")
	run(t, files, promptLine(t, "go"))
	log, err := os.ReadFile(files.Log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "\naccount /accounts/claude/second\n") {
		t.Errorf("log %q does not name the account dir", log)
	}
}

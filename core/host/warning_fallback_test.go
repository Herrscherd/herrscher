package host

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/agenttools"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/health"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const nilWarningsChildEnv = "HERRSCHER_NIL_WARNINGS_CHILD"

func TestNilWarningsReachStderrWithoutPanicking(t *testing.T) {
	if os.Getenv(nilWarningsChildEnv) != "" {
		emitNilWarnings()
		return
	}
	printed := runNilWarningsChild(t)
	for _, marker := range []string{"probe-warnto", "probe-warnf", "the approval wait of ", "bad addr", "probe-consolidate"} {
		if !strings.Contains(printed, marker) {
			t.Fatalf("stderr = %q, want it to contain %q", printed, marker)
		}
	}
}

func runNilWarningsChild(t *testing.T) string {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(t.Context(), executable, "-test.run=^TestNilWarningsReachStderrWithoutPanicking$")
	cmd.Env = append(os.Environ(), nilWarningsChildEnv+"=1")
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("nil-writer child failed: %v\n%s", err, stderr.String())
	}
	return stderr.String()
}

func emitNilWarnings() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	consolidated := errors.New("probe-consolidate")
	messages := clitext.NewMessages()

	warnToCaused(messages, nil, i18n.English, errors.New("probe-warnto"), clitext.WarnHealthServer, nil)
	report := approvalTroubleReporter(messages, testLanguage(), nil)
	report(approvaldesk.Trouble{Problem: approvaldesk.RuleNotKept, Err: errors.New("probe-warnf")})
	report(approvaldesk.Trouble{Problem: approvaldesk.WaitShortened, Wait: approval.HookWait, Bound: agenttools.HookAnswerWait()})
	serveHealth(ctx, "bad addr", health.NewHealth(time.Now()), messages, fixedLanguageSource(i18n.English), nil)
	runtime := oneShotSeedRuntime{messages: messages, sessionLanguage: func(string) languageSource { return fixedLanguageSource(i18n.English) }}
	runtime.warn(state.Session{Name: "nil-writer"})(consolidated, clitext.SeedConsolidate, clitext.Params{clitext.ParamName: "nil-writer", clitext.ParamElapsed: "1ms"})
}

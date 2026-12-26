package sessioncmd

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
)

func describeArgs(args []contracts.Arg) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		out = append(out, fmt.Sprintf("%s/%d=%v", a.Name(), a.Kind(), a.Value()))
	}
	return out
}

func TestManagerNoticesCarryTheirCodeArgsAndEnglishText(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		text     string
		wantCode contracts.Code
		wantArgs []string
	}{
		{
			name:     "unknown approval mode",
			err:      &approval.UnknownModeError{Mode: "yolo"},
			text:     `unknown approval mode "yolo": ask, accept-edits, plan, auto, bypass, strict or smart`,
			wantCode: contracts.CodeUnknownApprovalMode,
			wantArgs: []string{"Mode/1=yolo", "Modes/4=[ask accept-edits plan auto bypass strict smart]"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.err.Error(); got != tc.text {
				t.Fatalf("Error() = %q, want %q", got, tc.text)
			}
			notice, ok := errors.AsType[contracts.NoticeError](tc.err)
			if !ok {
				t.Fatalf("%v carries no notice", tc.err)
			}
			got := notice.Notice()
			if got.Code != tc.wantCode {
				t.Fatalf("code = %s, want %s", got.Code.Key(), tc.wantCode.Key())
			}
			if fmt.Sprint(describeArgs(got.Args)) != fmt.Sprint(tc.wantArgs) {
				t.Fatalf("args = %v, want %v", describeArgs(got.Args), tc.wantArgs)
			}
		})
	}
}

func renderNotice(t *testing.T, lang i18n.Language, err error) string {
	t.Helper()
	noticed, ok := errors.AsType[contracts.NoticeError](err)
	if !ok {
		t.Fatalf("%v carries no notice", err)
	}
	text, renderErr := contracts.NewRenderer().Render(lang, noticed.Notice())
	if renderErr != nil {
		t.Fatalf("render %v: %v", err, renderErr)
	}
	return text
}

func TestSessionLimitKeepsItsEnglishTextAndItsSentinel(t *testing.T) {
	err := &lifecycle.LimitError{Max: 3}
	if got, want := err.Error(), "session limit reached (3): close a session before creating another"; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	if !errors.Is(err, lifecycle.ErrSessionLimit) {
		t.Fatal("a limit refusal must still match lifecycle.ErrSessionLimit")
	}
	if got, want := renderNotice(t, i18n.French, err), "limite de sessions atteinte : 3 sessions autorisées ; fermez-en une avant d'en créer une autre"; got != want {
		t.Fatalf("fr = %q, want %q", got, want)
	}
	if got, want := renderNotice(t, i18n.English, err), "session limit reached: 3 sessions allowed; close one before creating another"; got != want {
		t.Fatalf("en = %q, want %q", got, want)
	}
}

func TestInvalidValueWithoutHintUsesTheHintlessCode(t *testing.T) {
	err := &cli.InvalidValueError{Field: "terminal-only", Value: "maybe"}
	if got := err.Notice().Code; got != contracts.CodeInvalidValue {
		t.Fatalf("code = %s, want %s", got.Key(), contracts.CodeInvalidValue.Key())
	}
	if got, want := renderNotice(t, i18n.French, err), "valeur invalide maybe pour terminal-only"; got != want {
		t.Fatalf("fr = %q, want %q", got, want)
	}
}

func TestInvalidValueWithHintKeepsTheHint(t *testing.T) {
	err := &cli.InvalidValueError{Field: "terminal-only", Value: "maybe", Hint: "use true or false"}
	if got := err.Notice().Code; got != contracts.CodeInvalidValueHint {
		t.Fatalf("code = %s, want %s", got.Key(), contracts.CodeInvalidValueHint.Key())
	}
	if got, want := renderNotice(t, i18n.French, err), "valeur invalide maybe pour terminal-only : use true or false"; got != want {
		t.Fatalf("fr = %q, want %q", got, want)
	}
}

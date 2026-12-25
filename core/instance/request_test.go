package instance

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestASourceNamesItselfAndItsZeroValueMeansNoSetting(t *testing.T) {
	for source, want := range map[Source]string{0: "unset", FromFlag: "flag", FromEnv: "env", FromConfig: "config"} {
		if got := source.String(); got != want {
			t.Errorf("Source(%d).String() = %q, want %q", int(source), got, want)
		}
	}
}

func TestTheFirstSettingWithAValueWins(t *testing.T) {
	got := FirstSetting(Setting{From: FromFlag}, Setting{Value: "a", From: FromEnv}, Setting{Value: "b", From: FromConfig})
	if want := (Setting{Value: "a", From: FromEnv}); got != want {
		t.Errorf("FirstSetting = %+v, want %+v", got, want)
	}
	if got := FirstSetting(Setting{From: FromEnv}); got != (Setting{}) {
		t.Errorf("FirstSetting with no value = %+v, want the zero setting", got)
	}
}

func TestARequestResolvesTheInstanceBeforeTheOwner(t *testing.T) {
	for name, tt := range map[string]struct {
		instance, owner, want string
	}{
		"instance wins":     {instance: "alice", owner: "343535234303787009", want: "alice"},
		"long owner":        {owner: "343535234303787009", want: "u03787009"},
		"short owner":       {owner: "12345", want: "u12345"},
		"owner of 8 digits": {owner: "12345678", want: "u12345678"},
		"nothing asked":     {},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Request{Instance: Setting{Value: tt.instance}, Owner: Setting{Value: tt.owner}}.resolve()
			if err != nil || got != tt.want {
				t.Fatalf("resolve = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestAnInvalidRequestNamesTheSettingItCameFrom(t *testing.T) {
	messages := clitext.NewMessages()
	for name, tt := range map[string]struct {
		request Request
		want    InvalidRequestError
	}{
		"flag":            {request: Request{Instance: Setting{Value: "Bad!", From: FromFlag}}, want: InvalidRequestError{Value: "Bad!", source: clitext.ServeIDSourceInstanceFlag}},
		"env":             {request: Request{Instance: Setting{Value: "Bad!", From: FromEnv}}, want: InvalidRequestError{Value: "Bad!", source: clitext.ServeIDSourceInstanceEnv}},
		"config":          {request: Request{Instance: Setting{Value: "Bad!", From: FromConfig}}, want: InvalidRequestError{Value: "Bad!", source: clitext.ServeIDSourceInstanceConfig}},
		"owner in env":    {request: Request{Owner: Setting{Value: "Owner!", From: FromEnv}}, want: InvalidRequestError{Value: "Owner!", Derived: "uOwner!", source: clitext.ServeIDSourceOwnerEnv}},
		"owner in config": {request: Request{Owner: Setting{Value: "Owner!", From: FromConfig}}, want: InvalidRequestError{Value: "Owner!", Derived: "uOwner!", source: clitext.ServeIDSourceOwnerConfig}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := tt.request.resolve()
			invalid, ok := errors.AsType[*InvalidRequestError](err)
			if !ok || *invalid != tt.want {
				t.Fatalf("resolve = %v, want %+v", err, tt.want)
			}
			for _, lang := range []i18n.Language{i18n.English, i18n.French} {
				source := messages.Line(lang, tt.want.source, nil)
				if text, translated := messages.ErrorText(lang, err); !translated || !containsAll(text, tt.want.Value, source) {
					t.Errorf("%s text = %q, want the value and %q", lang, text, source)
				}
			}
		})
	}
}

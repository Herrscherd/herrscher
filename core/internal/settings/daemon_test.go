package settings_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/language"
)

var errDisk = errors.New("disk full")

type gateway struct {
	kind   string
	unseen error
}

func (g gateway) Kind(context.Context, string) (string, error) { return g.kind, g.unseen }

func (gateway) ChannelRef(channel string) string { return "#" + channel }

type ledger struct {
	home, kind, source string
	tags               []string
	failure            error
}

func (l *ledger) HomeKinds() []string { return []string{"category", "forum"} }

func (l *ledger) RecordHome(channel, kind string) error {
	if l.failure == nil {
		l.home, l.kind = channel, kind
	}
	return l.failure
}

func (l *ledger) RecordSource(path string) error {
	if l.failure == nil {
		l.source = path
	}
	return l.failure
}

func (l *ledger) RecordLanguage(tag string) error {
	if l.failure == nil {
		l.tags = append(l.tags, tag)
	}
	return l.failure
}

type operator struct {
	daemon *settings.Daemon
	kept   *ledger
	heard  []i18n.Language
}

func newOperator(channels settings.Channels, byDefault i18n.Language) *operator {
	built := &operator{kept: &ledger{}}
	built.daemon = settings.NewDaemon(settings.DaemonNeeds{
		Channels: channels,
		Ledger:   built.kept,
		Default:  byDefault,
		Speak:    func(lang i18n.Language) { built.heard = append(built.heard, lang) },
	})
	return built
}

func (o *operator) speaks(t *testing.T, locale string) settings.Spoken {
	t.Helper()
	spoken, err := o.daemon.SetLanguage(locale)
	if err != nil {
		t.Fatalf("SetLanguage(%q): %v", locale, err)
	}
	return spoken
}

func TestAChannelThatHoldsConversationsBecomesTheHome(t *testing.T) {
	for _, kind := range []string{"category", "forum"} {
		t.Run(kind, func(t *testing.T) {
			op := newOperator(gateway{kind: kind}, i18n.English)
			home, err := op.daemon.SetHome(t.Context(), "c1")
			if err != nil {
				t.Fatal(err)
			}
			if want := (settings.Home{Channel: "#c1", Kind: kind}); home != want {
				t.Fatalf("home = %+v, want %+v", home, want)
			}
			if op.kept.home != "c1" || op.kept.kind != kind {
				t.Fatalf("recorded %q (%q), want c1 (%q)", op.kept.home, op.kept.kind, kind)
			}
		})
	}
}

func TestAPlainChannelIsRefusedAsHomeAndNotRecorded(t *testing.T) {
	op := newOperator(gateway{kind: "text"}, i18n.English)
	_, err := op.daemon.SetHome(t.Context(), "123")
	refused, ok := errors.AsType[*settings.HomeKindError](err)
	if !ok {
		t.Fatalf("err = %v, want a HomeKindError", err)
	}
	if got, want := refused.Error(), `channel 123 is "text": home must be category or forum`; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	notice := refused.Notice()
	if notice.Code != contracts.CodeChannelKindHome {
		t.Fatalf("code = %s, want %s", notice.Code.Key(), contracts.CodeChannelKindHome.Key())
	}
	english, err := contracts.NewRenderer().Render(i18n.English, notice)
	if err != nil {
		t.Fatal(err)
	}
	for _, named := range []string{"123", "text", "category", "forum"} {
		if !strings.Contains(english, named) {
			t.Fatalf("the notice reads %q, want it to name %s", english, named)
		}
	}
	if op.kept.home != "" {
		t.Fatalf("the refused home was recorded: %q", op.kept.home)
	}
}

func TestAHomeNeedsAChannelAndAGatewayThatManagesThem(t *testing.T) {
	if _, err := newOperator(gateway{kind: "category"}, i18n.English).daemon.SetHome(t.Context(), ""); !errors.Is(err, settings.ErrMissingChannel) {
		t.Fatalf("without a channel: %v, want ErrMissingChannel", err)
	}
	if _, err := newOperator(nil, i18n.English).daemon.SetHome(t.Context(), "c1"); !errors.Is(err, settings.ErrNoChannelAdmin) {
		t.Fatalf("without a gateway: %v, want ErrNoChannelAdmin", err)
	}
}

func TestAChannelTheGatewayCannotReadIsNotAHome(t *testing.T) {
	unseen := errors.New("no such channel")
	op := newOperator(gateway{unseen: unseen}, i18n.English)
	_, err := op.daemon.SetHome(t.Context(), "c1")
	unread, ok := errors.AsType[*settings.InspectError](err)
	if !ok || unread.Channel != "c1" || !errors.Is(err, unseen) {
		t.Fatalf("err = %v, want an InspectError about c1 caused by %v", err, unseen)
	}
}

func TestTheSourceCheckoutIsRecorded(t *testing.T) {
	op := newOperator(nil, i18n.English)
	if err := op.daemon.SetSource("/src/herrscher"); err != nil {
		t.Fatal(err)
	}
	if op.kept.source != "/src/herrscher" {
		t.Fatalf("recorded %q, want /src/herrscher", op.kept.source)
	}
	if err := op.daemon.SetSource(""); !errors.Is(err, settings.ErrMissingPath) {
		t.Fatalf("without a path: %v, want ErrMissingPath", err)
	}
}

func TestALocaleOfASupportedLanguageIsSpokenAndRecorded(t *testing.T) {
	for _, locale := range []string{"fr", "FR", "fr_FR", "fr_FR.UTF-8"} {
		t.Run(locale, func(t *testing.T) {
			op := newOperator(nil, i18n.English)
			if got, want := op.speaks(t, locale), (settings.Spoken{Language: i18n.French, Chosen: true}); got != want {
				t.Fatalf("spoken = %+v, want %+v", got, want)
			}
			if !slices.Equal(op.kept.tags, []string{"fr"}) || !slices.Equal(op.heard, []i18n.Language{i18n.French}) {
				t.Fatalf("recorded %q and spoke %v, want fr", op.kept.tags, op.heard)
			}
		})
	}
}

func TestAutoAndEmptyGoBackToTheDefaultLanguage(t *testing.T) {
	for _, locale := range []string{language.Auto, ""} {
		t.Run("value "+locale, func(t *testing.T) {
			op := newOperator(nil, i18n.Language(0))
			op.speaks(t, "fr")
			if got, want := op.speaks(t, locale), (settings.Spoken{Language: i18n.English}); got != want {
				t.Fatalf("spoken = %+v, want %+v", got, want)
			}
			if !slices.Equal(op.kept.tags, []string{"fr", ""}) || !slices.Equal(op.heard, []i18n.Language{i18n.French, i18n.English}) {
				t.Fatalf("recorded %q and spoke %v, want French then the default", op.kept.tags, op.heard)
			}
		})
	}
}

func TestALanguageOutsideTheClosedSetChangesNothing(t *testing.T) {
	for _, locale := range []string{"klingon", "de_DE"} {
		t.Run(locale, func(t *testing.T) {
			op := newOperator(nil, i18n.English)
			_, err := op.daemon.SetLanguage(locale)
			unsupported, ok := errors.AsType[*settings.UnsupportedLanguageError](err)
			if !ok || unsupported.Asked != locale || !errors.Is(err, language.ErrUnsupportedLang) {
				t.Fatalf("err = %v, want an UnsupportedLanguageError about %s", err, locale)
			}
			if len(op.kept.tags) != 0 || len(op.heard) != 0 {
				t.Fatalf("recorded %q and spoke %v, want nothing", op.kept.tags, op.heard)
			}
		})
	}
}

func TestAChoiceThatIsNotRecordedIsRefusedAndNotSpoken(t *testing.T) {
	op := newOperator(gateway{kind: "category"}, i18n.English)
	op.kept.failure = errDisk
	_, homeErr := op.daemon.SetHome(t.Context(), "c1")
	_, languageErr := op.daemon.SetLanguage("fr")
	for choice, err := range map[string]error{"home": homeErr, "source": op.daemon.SetSource("/src"), "language": languageErr} {
		if _, ok := errors.AsType[*settings.RecordError](err); !ok || !errors.Is(err, errDisk) {
			t.Errorf("%s: err = %v, want a RecordError caused by %v", choice, err, errDisk)
		}
	}
	if len(op.heard) != 0 {
		t.Fatalf("the daemon speaks %v, a language it did not record", op.heard)
	}
}

package outfiles_test

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
)

func inEnglish(key clitext.Key, params clitext.Params) string {
	return clitext.NewMessages().Line(i18n.English, key, params)
}

func naming(names string) clitext.Params {
	return clitext.Params{clitext.ParamNames: names}
}

func TestNoticesNameTheFilesThatStayBehind(t *testing.T) {
	notices := outfiles.Notices{Text: inEnglish}
	files := contracts.TurnFilesEvent{Files: []contracts.OutboundFile{{Name: "a.png"}, {Name: "b.png"}}, Refused: []string{"big.bin"}}
	refused := inEnglish(clitext.OutboundRefused, naming("big.bin"))
	unsent := inEnglish(clitext.OutboundUnsent, naming("a.png, b.png"))
	tests := []struct {
		name string
		got  []string
		want []string
	}{
		{name: "carried files are not missing", got: notices.Missing(files, true), want: []string{refused}},
		{name: "files that nobody carries are missing", got: notices.Missing(files, false), want: []string{refused, unsent}},
		{name: "nothing is missing of an empty turn", got: notices.Missing(contracts.TurnFilesEvent{}, false)},
		{name: "a reply said elsewhere names them all", got: notices.Elsewhere(files), want: []string{inEnglish(clitext.OutboundElsewhere, naming("a.png, b.png, big.bin"))}},
		{name: "a reply said elsewhere without files names none", got: notices.Elsewhere(contracts.TurnFilesEvent{})},
		{name: "files a gateway did not take", got: []string{notices.Failed(files.Files)}, want: []string{inEnglish(clitext.OutboundFailed, naming("a.png, b.png"))}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !slices.Equal(tt.got, tt.want) {
				t.Fatalf("notices = %q, want %q", tt.got, tt.want)
			}
		})
	}
}

func TestAnUnnamedFileIsLabelled(t *testing.T) {
	got := outfiles.Notices{Text: inEnglish}.Failed([]contracts.OutboundFile{{}, {Name: "a.png"}})

	if want := inEnglish(clitext.OutboundFailed, naming(inEnglish(clitext.OutboundUnnamed, nil)+", a.png")); got != want {
		t.Fatalf("notice = %q, want %q", got, want)
	}
}

func TestNoticesGoUnderTheReply(t *testing.T) {
	tests := []struct {
		name    string
		reply   string
		notices []string
		want    string
	}{
		{name: "no notice changes nothing", reply: "hello ", want: "hello "},
		{name: "each notice is a paragraph", reply: "hello", notices: []string{"one", "two"}, want: "hello\n\none\n\ntwo"},
		{name: "a reply without text is only its notices", notices: []string{"one"}, want: "one"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reply := eventview.BodyAs[contracts.ReplyEvent](outfiles.Under(contracts.Event{Body: contracts.ReplyEvent{Text: tt.reply}}, tt.notices).Body)
			if got := reply.Text; got != tt.want {
				t.Fatalf("text = %q, want %q", got, tt.want)
			}
		})
	}
}

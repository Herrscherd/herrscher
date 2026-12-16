package tasklist

import "testing"

func TestCountReadsTheTaskBoxesOfAMarkdownBody(t *testing.T) {
	tests := []struct {
		name string
		body string
		want Tally
	}{
		{name: "empty body", body: "", want: Tally{}},
		{name: "no task list", body: "Fix the crash.\n\n- plain item\n", want: Tally{}},
		{name: "unticked and ticked boxes", body: "- [ ] one\n- [x] two\n- [X] three\n", want: Tally{Checked: 2, Total: 3}},
		{name: "star and plus bullets", body: "* [x] one\n+ [ ] two\n", want: Tally{Checked: 1, Total: 2}},
		{name: "indented nested items", body: "- [x] parent\n  - [ ] child\n\t- [X] tabbed\n", want: Tally{Checked: 2, Total: 3}},
		{name: "box with no text", body: "- [x]\n- [ ]", want: Tally{Checked: 1, Total: 2}},
		{name: "box glued to its text is not a box", body: "- [x]done\n- [ ]\n", want: Tally{Checked: 0, Total: 1}},
		{name: "box outside a list item", body: "[x] loose\nText [x] inline\n", want: Tally{}},
		{name: "unknown box mark", body: "- [y] other\n- [-] dash\n", want: Tally{}},
		{name: "fenced code block is ignored", body: "```\n- [x] example\n```\n- [ ] real\n", want: Tally{Checked: 0, Total: 1}},
		{name: "tilde fence is ignored", body: "~~~md\n- [ ] example\n~~~\n- [x] real\n", want: Tally{Checked: 1, Total: 1}},
		{name: "fence closes only with its own marker", body: "```\n~~~\n- [x] still code\n```\n- [ ] real\n", want: Tally{Checked: 0, Total: 1}},
		{name: "unclosed fence hides the rest", body: "```\n- [x] code\n- [ ] code\n", want: Tally{}},
		{name: "indented fence", body: "- [ ] first\n  ```\n  - [x] code\n  ```\n- [x] last\n", want: Tally{Checked: 1, Total: 2}},
		{name: "CRLF line endings", body: "- [x] one\r\n- [ ] two\r\n", want: Tally{Checked: 1, Total: 2}},
		{name: "CRLF fence closes", body: "```\r\n- [x] code\r\n```\r\n- [ ] real\r\n", want: Tally{Checked: 0, Total: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Count(tt.body); got != tt.want {
				t.Fatalf("Count(%q) = %+v, want %+v", tt.body, got, tt.want)
			}
		})
	}
}

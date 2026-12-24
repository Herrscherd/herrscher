package forge

import "testing"

func TestCountTasksReadsTheTaskBoxesOfAMarkdownBody(t *testing.T) {
	tests := []struct {
		name string
		body string
		want TaskTally
	}{
		{name: "empty body", body: "", want: TaskTally{}},
		{name: "no task list", body: "Fix the crash.\n\n- plain item\n", want: TaskTally{}},
		{name: "unticked and ticked boxes", body: "- [ ] one\n- [x] two\n- [X] three\n", want: TaskTally{Checked: 2, Total: 3}},
		{name: "star and plus bullets", body: "* [x] one\n+ [ ] two\n", want: TaskTally{Checked: 1, Total: 2}},
		{name: "indented nested items", body: "- [x] parent\n  - [ ] child\n\t- [X] tabbed\n", want: TaskTally{Checked: 2, Total: 3}},
		{name: "box with no text", body: "- [x]\n- [ ]", want: TaskTally{Checked: 1, Total: 2}},
		{name: "box glued to its text is not a box", body: "- [x]done\n- [ ]\n", want: TaskTally{Checked: 0, Total: 1}},
		{name: "box outside a list item", body: "[x] loose\nText [x] inline\n", want: TaskTally{}},
		{name: "unknown box mark", body: "- [y] other\n- [-] dash\n", want: TaskTally{}},
		{name: "fenced code block is ignored", body: "```\n- [x] example\n```\n- [ ] real\n", want: TaskTally{Checked: 0, Total: 1}},
		{name: "tilde fence is ignored", body: "~~~md\n- [ ] example\n~~~\n- [x] real\n", want: TaskTally{Checked: 1, Total: 1}},
		{name: "fence closes only with its own marker", body: "```\n~~~\n- [x] still code\n```\n- [ ] real\n", want: TaskTally{Checked: 0, Total: 1}},
		{name: "unclosed fence hides the rest", body: "```\n- [x] code\n- [ ] code\n", want: TaskTally{}},
		{name: "indented fence", body: "- [ ] first\n  ```\n  - [x] code\n  ```\n- [x] last\n", want: TaskTally{Checked: 1, Total: 2}},
		{name: "CRLF line endings", body: "- [x] one\r\n- [ ] two\r\n", want: TaskTally{Checked: 1, Total: 2}},
		{name: "CRLF fence closes", body: "```\r\n- [x] code\r\n```\r\n- [ ] real\r\n", want: TaskTally{Checked: 0, Total: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CountTasks(tt.body); got != tt.want {
				t.Fatalf("CountTasks(%q) = %+v, want %+v", tt.body, got, tt.want)
			}
		})
	}
}

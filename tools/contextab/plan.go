package main

const (
	switchOff      = "off"
	switchOn       = "on"
	skillsBudgetOn = "{\"menuTokens\": 600, \"expansionTokens\": 4000}\n"
)

type mode struct {
	name  string
	files map[string]string
}

func modes() []mode {
	return []mode{
		{
			name: switchOff,
			files: map[string]string{
				"context-delta": switchOff,
				"stable-prefix": switchOff,
				"rtk":           switchOff,
			},
		},
		{
			name: switchOn,
			files: map[string]string{
				"context-delta": switchOn,
				"stable-prefix": switchOn,
				"rtk":           switchOn,
				"skills-budget": skillsBudgetOn,
			},
		},
	}
}

type expectation struct {
	file    string
	content string
	absent  bool
}

type task struct {
	name  string
	turns []string
	want  []expectation
}

func tasks() []task {
	return []task{
		{
			name: "notes",
			turns: []string{
				"Create notes.txt containing exactly three lines, alpha, beta and gamma, one per line.",
				"Reverse the order of the lines in notes.txt, in place.",
				"Create count.txt containing only the number of lines in notes.txt.",
			},
			want: []expectation{
				{file: "notes.txt", content: "gamma\nbeta\nalpha\n"},
				{file: "count.txt", content: "3\n"},
			},
		},
		{
			name: "scores",
			turns: []string{
				"Create scores.csv with the header line name,score and the rows alice,3 and bob,5.",
				"Add the row carol,7 to the end of scores.csv.",
				"Create total.txt containing only the sum of the score column of scores.csv.",
			},
			want: []expectation{
				{file: "scores.csv", content: "name,score\nalice,3\nbob,5\ncarol,7\n"},
				{file: "total.txt", content: "15\n"},
			},
		},
		{
			name: "words",
			turns: []string{
				"Create words.txt with the words red, green and blue, one per line.",
				"Create upper.txt with the same words in uppercase, one per line.",
				"Delete words.txt.",
			},
			want: []expectation{
				{file: "upper.txt", content: "RED\nGREEN\nBLUE\n"},
				{file: "words.txt", absent: true},
			},
		},
	}
}

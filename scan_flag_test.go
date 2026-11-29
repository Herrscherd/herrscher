package main

import (
	"flag"
	"io"
	"testing"
)

func TestScanFlagReadsTheValueTheServeFlagSetKeeps(t *testing.T) {
	cases := map[string][]string{
		"last of two":                  {"-env-file", "a", "-env-file", "b"},
		"last of mixed spelling":       {"--env-file=a", "-cmd", "claude", "-env-file", "b"},
		"stops at the separator":       {"-env-file", "b", "--", "-env-file", "c"},
		"stops at a positional":        {"-env-file", "b", "task", "-env-file", "c"},
		"value that looks like a flag": {"-cmd", "-env-file", "-env-file", "b"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			flags := flag.NewFlagSet("serve", flag.ContinueOnError)
			flags.SetOutput(io.Discard)
			envFile := flags.String("env-file", "", "")
			flags.String("cmd", "", "")
			if err := flags.Parse(args); err != nil {
				t.Fatal(err)
			}
			if got := scanFlag(args, "env-file", ""); got != *envFile {
				t.Fatalf("scanFlag(%q) = %q, flag keeps %q", args, got, *envFile)
			}
		})
	}
}

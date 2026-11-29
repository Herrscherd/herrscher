package main

import (
	"flag"
	"io"
	"testing"

	"github.com/Herrscherd/herrscher/core/config"
)

func parsedServeFlag(t *testing.T, flags *flag.FlagSet, args []string, name string) string {
	t.Helper()
	flags.SetOutput(io.Discard)
	if err := flags.Parse(args); err != nil {
		t.Fatal(err)
	}
	return flags.Lookup(name).Value.String()
}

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
			serve := flag.NewFlagSet("serve", flag.ContinueOnError)
			defineServeFlags(serve, config.Config{}, serveFlagUsage{})
			want := parsedServeFlag(t, serve, args, "env-file")
			if got := scanFlag(args, "env-file", ""); got != want {
				t.Fatalf("scanFlag(%q) = %q, serve keeps %q", args, got, want)
			}
		})
	}
}

func TestScanFlagDoesNotTakeTheNextArgumentAsTheValueOfABooleanFlag(t *testing.T) {
	withBool := func() *flag.FlagSet {
		flags := serveFlagSet()
		flags.Bool("verbose", false, "")
		return flags
	}
	cases := map[string][]string{
		"bare boolean":   {"-verbose", "-env-file", "b"},
		"inline boolean": {"-verbose=false", "-env-file", "b"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			want := parsedServeFlag(t, withBool(), args, "env-file")
			if got := scanFlagIn(withBool(), args, "env-file", ""); got != want {
				t.Fatalf("scanFlagIn(%q) = %q, the flag set keeps %q", args, got, want)
			}
		})
	}
}

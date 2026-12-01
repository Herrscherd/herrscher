package main

import (
	"flag"
	"io"
	"testing"
)

func TestFlagGivenTellsAnExplicitFlagFromItsDefault(t *testing.T) {
	flags := flag.NewFlagSet("service", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.String("env-file", "/default.env", "")
	flags.String("cmd", "", "")
	if err := flags.Parse([]string{"--cmd", "x"}); err != nil {
		t.Fatal(err)
	}
	if flagGiven(flags, "env-file") {
		t.Fatal("env-file left at its default must not count as named")
	}
	if !flagGiven(flags, "cmd") {
		t.Fatal("cmd passed on the command line must count as named")
	}
}

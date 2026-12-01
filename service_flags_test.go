package main

import (
	"errors"
	"flag"
	"io"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/service"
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

func TestInstallServiceRefusesANamedEnvFileThatIsADirectory(t *testing.T) {
	cfg := service.Config{GOOS: "plan9", Home: t.TempDir(), EnvFile: t.TempDir()}
	err := installService(t.Context(), clitext.NewMessages(), cfg, true)
	if !errors.Is(err, service.ErrEnvFileIsDirectory) {
		t.Fatalf("installService with a directory as env file = %v, want ErrEnvFileIsDirectory", err)
	}
}

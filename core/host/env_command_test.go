package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvWrappedCommandName(t *testing.T) {
	tests := []struct {
		name string
		cmd  string
		want string
	}{
		{name: "split string argument", cmd: `env -S "banyan --x"`, want: "banyan"},
		{name: "attached split string", cmd: `env -Sbanyan --x`, want: "banyan"},
		{name: "split string as separate words", cmd: `env -S banyan --x`, want: "banyan"},
		{name: "long split string with equals", cmd: `env --split-string="banyan --x"`, want: "banyan"},
		{name: "split string in a cluster", cmd: `env -iS banyan`, want: "banyan"},
		{name: "split string with a bare assignment", cmd: `env -S "FOO=1 banyan"`, want: "banyan"},
		{name: "assignment after end of options", cmd: `env -- FOO=1 banyan`, want: "banyan"},
		{name: "command right after end of options", cmd: `env -- banyan --x`, want: "banyan"},
		{name: "dash as an alias of -i", cmd: `env - banyan`, want: "banyan"},
		{name: "dash alone names nothing", cmd: `env -`, want: ""},
		{name: "ignore environment with assignment", cmd: `env -i FOO=1 banyan`, want: "banyan"},
		{name: "unset option takes its argument", cmd: `env -u FOO banyan`, want: "banyan"},
		{name: "split string without argument names nothing", cmd: `env -S`, want: ""},
		{name: "end of options without command names nothing", cmd: `env --`, want: ""},
		{name: "nested env inside a split string", cmd: `env -S "env -u X banyan"`, want: "banyan"},
		{name: "nested env after end of options", cmd: `env -- env -u X banyan`, want: "banyan"},
		{name: "env run by env after an option", cmd: `env -i env banyan`, want: "banyan"},
		{name: "doubly nested split string", cmd: `env -S "env -S 'env -u X banyan --x'"`, want: "banyan"},
		{name: "nested env with assignment", cmd: `env -S "env FOO=1 banyan"`, want: "banyan"},
		{name: "nesting within the limit", cmd: strings.Repeat("env ", 5) + "banyan", want: "banyan"},
		{name: "nesting past the limit names nothing", cmd: strings.Repeat("env ", 12) + "banyan", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := commandBinary(commandWords(tt.cmd)); got != tt.want {
				t.Fatalf("commandBinary(%q) = %q, want %q", tt.cmd, got, tt.want)
			}
		})
	}
}

func TestEnvDocumentWritesPrivatelyPastAStrayStagingName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "herrscher.env")
	if err := os.WriteFile(path, []byte("A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := readEnvDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = doc.set("B", "2"); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(path+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	if err = doc.write(path); err != nil {
		t.Fatalf("write blocked by a stray staging name: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat env file: %v", err)
	}
	if info.Mode().Perm() != envFileMode {
		t.Fatalf("env file mode = %v; want %v", info.Mode().Perm(), envFileMode)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "A=1\nB=2\n" {
		t.Fatalf("file = %q, %v; want A=1 and B=2", raw, err)
	}
}

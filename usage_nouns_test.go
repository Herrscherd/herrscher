package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestTopLevelHelpNamesEveryRegisteredNoun(t *testing.T) {
	var out bytes.Buffer
	if err := writeTopUsage(&out, clitext.NewMessages(), i18n.English); err != nil {
		t.Fatal(err)
	}
	named := helpRowNouns(out.String())
	for _, verb := range mkReg(t).Index().Verbs() {
		if !named[verb.Path[0]] {
			t.Errorf("the top-level help does not name the noun of %v", verb.Path)
		}
	}
}

func helpRowNouns(help string) map[string]bool {
	nouns := make(map[string]bool)
	for _, line := range strings.Split(help, "\n") {
		if !strings.HasPrefix(line, "    ") {
			continue
		}
		if fields := strings.Fields(line); len(fields) > 0 {
			nouns[fields[0]] = true
		}
	}
	return nouns
}

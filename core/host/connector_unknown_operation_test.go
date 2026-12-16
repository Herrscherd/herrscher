package host

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestAnUndeclaredOperationLogsOneLineWithoutItsName(t *testing.T) {
	fake := connectorstest.New(t, "alpha")
	service := connectorService(t.TempDir(), nil, fake.Connector())
	if err := service.Catalog().Add(t.Context(), connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked}, nil, ""); err != nil {
		t.Fatal(err)
	}
	const forged = "ls\nforged line"
	if _, err := service.Run(t.Context(), connectors.Operator(), connectors.Request{Operation: forged, Target: "bravo"}); err == nil {
		t.Fatal("the undeclared operation ran")
	}
	log, err := service.Log(connectors.Filter{}, 0)
	if err != nil || len(log.Entries) != 1 {
		t.Fatalf("journal = %+v, %v, want one entry", log.Entries, err)
	}
	translator := replyText(clitext.NewMessages(), i18n.English)
	line := journalLine(&log.Entries[0], translator)
	if strings.Contains(line, "\n") || strings.Contains(line, "forged") {
		t.Fatalf("line = %q, want one line without the undeclared name", line)
	}
	if !strings.Contains(line, translator.Text(clitext.HostConnectorReasonUnknownOperation, nil)) {
		t.Fatalf("line = %q, want the unknown operation reason", line)
	}
}

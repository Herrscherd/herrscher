package connectorcmd

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestTheLogRefusesALimitThatIsNotAPositiveWholeNumber(t *testing.T) {
	commands := commandsOf(t, i18n.English, connectorstest.New(t, "alpha").Connector())
	for _, limit := range []string{"0", "-3", "many"} {
		if _, err := commands.log(t.Context(), contracts.Input{Args: map[string]string{paramLimit: limit}}); !errors.Is(err, errLogLimit) {
			t.Errorf("log --limit %s = %v, want errLogLimit", limit, err)
		}
	}
}

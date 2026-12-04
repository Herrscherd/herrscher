package usage

import (
	"context"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/tlspolicy/tlspolicytest"
)

func TestThePriceDownloadRefusesAServerThatSpeaksTLS12Only(t *testing.T) {
	source := &PriceSource{URL: tlspolicytest.LegacyServer(t).URL, Now: time.Now}
	_, err := source.download(context.Background())
	tlspolicytest.RequireProtocolRefusal(t, err)
}

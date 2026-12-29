//go:build !windows

package host

import (
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func eventText(event contracts.Event) string {
	if eventview.Of(event).Notice == nil {
		return eventview.Of(event).Text
	}
	text, err := contracts.NewRenderer().Render(i18n.English, *eventview.Of(event).Notice)
	if err != nil {
		return err.Error()
	}
	return text
}

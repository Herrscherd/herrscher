//go:build !windows

package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func eventText(event contracts.Event) string {
	if event.Notice == nil {
		return event.Text
	}
	text, err := contracts.NewRenderer().Render(i18n.English, *event.Notice)
	if err != nil {
		return err.Error()
	}
	return text
}

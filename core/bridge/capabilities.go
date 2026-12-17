package bridge

import (
	"log/slog"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const capabilitiesIntroKey = "capabilities.intro"

func capabilitiesBlock(log *slog.Logger, lang i18n.Language, summary string) string {
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return ""
	}
	var out strings.Builder
	out.WriteString("<capabilities>\n")
	out.WriteString(newBridgeMessages(log).render(lang, capabilitiesIntroKey, nil))
	out.WriteString("\nVerbs you may run:\n")
	out.WriteString(summary)
	out.WriteString("\n</capabilities>")
	return out.String()
}

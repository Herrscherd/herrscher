package bridge

import (
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const (
	capabilitiesIntroKey = "capabilities.intro"
	capabilitiesVerbsKey = "capabilities.verbs"
)

func capabilitiesBlock(messages *bridgeMessages, lang i18n.Language, summary string) string {
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return ""
	}
	var out strings.Builder
	out.WriteString("<capabilities>\n")
	out.WriteString(messages.render(lang, capabilitiesIntroKey, nil))
	out.WriteString("\n")
	out.WriteString(messages.render(lang, capabilitiesVerbsKey, nil))
	out.WriteString("\n")
	out.WriteString(summary)
	out.WriteString("\n</capabilities>")
	return out.String()
}

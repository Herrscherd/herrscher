package handover

import "github.com/Herrscherd/herrscher-contracts/i18n"

const briefOrder = "Write the handover brief of this conversation, for a session that does not have your history: " +
	"what is built, what is decided, what stays open (the questions the operator has not settled), " +
	"the files, branches and PRs in play, and the immediate next step. " +
	"Reply only with the brief, without preamble, and change nothing in the repository."

func briefTask(lang i18n.Language) string {
	switch lang {
	case i18n.French:
		return briefOrder + " Write the brief in French."
	case i18n.English:
		return briefOrder + " Write the brief in English."
	}
	return briefOrder
}

func firstMessage(source, brief string) string {
	return "[Handover from session " + source + "]\n\n" + brief
}

// Package errortext gives an error the words of the person who reads it.
package errortext

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// Localize returns err written in lang, from the texts its own package carries and from the faults of the packages that sit below the catalog.
func Localize(messages *clitext.Messages, lang i18n.Language, err error) error {
	if err == nil {
		return nil
	}
	resolved := i18n.Resolve(lang)
	text, translated := messages.ErrorText(resolved, err)
	text, foreign := translateForeignFaults(messages, resolved, text, err)
	if !translated && !foreign {
		return err
	}
	return cli.Phrase(text, err)
}

// Of returns the text of err in lang, empty when nothing in it has one.
func Of(messages *clitext.Messages, lang i18n.Language, err error) string {
	text, _ := messages.ErrorText(i18n.Resolve(lang), err)
	return text
}

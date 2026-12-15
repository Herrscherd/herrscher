package clitext

import "github.com/Herrscherd/herrscher-contracts/i18n"

// GitRefusalFailure returns err read as the text of its typed gitenv refusal in lang, and nil when err carries none.
func (m *Messages) GitRefusalFailure(lang i18n.Language, err error) error {
	found, ok := findGitRefusal(err)
	if !ok {
		return nil
	}
	return m.Failure(lang, err, found.key, found.params)
}

package cli

type phrase struct {
	text  string
	cause error
}

// Phrase returns cause as text says it to the caller. A nil cause says that the text is all there is.
func Phrase(text string, cause error) error {
	return &phrase{text: text, cause: cause}
}

func (e *phrase) Error() string { return e.text }

func (e *phrase) Unwrap() error { return e.cause }

func (*phrase) Phrased() {}

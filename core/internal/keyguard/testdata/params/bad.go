package params

type badError struct{}

func (badError) MessageKey() messageKey { return msgNamed }

func (badError) MessageParams() map[string]any { return nil }

func badCalls(name string) []string {
	return []string{
		text(msgNamed, nil),
		text(msgPlain, map[string]any{paramName: name}),
	}
}

func badPhrase() phrase { return phrase{key: msgNamed, params: map[string]any{"Other": 1}} }

func badReturn() (messageKey, map[string]any) { return msgNamed, map[string]any{} }

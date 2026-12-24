package params

type phrase struct {
	key    messageKey
	params map[string]any
}

type denial struct {
	key    messageKey
	params map[string]any
}

type goodError struct{ name string }

func (goodError) MessageKey() messageKey { return msgNamed }

func (e goodError) MessageParams() map[string]any { return map[string]any{paramName: e.name} }

func text(key messageKey, params map[string]any) string { return string(key) }

func good(name string, params map[string]any) []string {
	return []string{
		text(msgPlain, nil),
		text(msgNamed, map[string]any{paramName: name}),
		text(msgNamed, params),
		string(phrase{key: msgPlain}.key),
	}
}

func partial() denial { return denial{key: msgNamed, params: map[string]any{"Wait": 1}} }

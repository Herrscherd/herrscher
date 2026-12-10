package clitext

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestEveryCountedKeyRendersAtZeroOneAndTwo(t *testing.T) {
	messages := NewMessages()
	counted := 0
	for key, fields := range declaredKeys() {
		if !slices.Contains(fields, ParamCount) {
			continue
		}
		counted++
		params := Params{}
		for _, field := range fields {
			params[field] = "x"
		}
		for _, lang := range []i18n.Language{i18n.French, i18n.English} {
			for _, count := range []int{0, 1, 2} {
				countedText(t, messages, lang, key, params, count)
			}
		}
	}
	if counted == 0 {
		t.Fatal("no counted key declared")
	}
}

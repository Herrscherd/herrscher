package clitext

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestParamKeysRenderTheirParamsInBothLanguages(t *testing.T) {
	messages := NewMessages()
	for key, fields := range declaredKeys() {
		if len(fields) == 0 {
			continue
		}
		params := sampleParams(fields)
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			checkRendering(t, messages, lang, key, params)
		}
	}
}

func checkRendering(t *testing.T, messages *Messages, lang i18n.Language, key Key, params Params) {
	t.Helper()
	text, err := messages.Text(lang, key, params)
	if err != nil {
		t.Errorf("key %s in %s: %v", key, lang, err)
		return
	}
	if text == string(key) {
		t.Errorf("key %s renders its raw key in %s", key, lang)
	}
	for name, value := range params {
		if !strings.Contains(text, fmt.Sprint(value)) {
			t.Errorf("key %s in %s does not render param %s (%v): %q", key, lang, name, value, text)
		}
	}
}

func sampleParams(fields []string) Params {
	params := make(Params)
	for _, field := range fields {
		switch field {
		case ParamChoices:
		case ParamCount:
			params[field] = 2
		default:
			params[field] = "sample" + field
		}
	}
	return params
}

func TestKeyErrorFindsEveryFailureOfItsKey(t *testing.T) {
	failure := AccountHostFailure("perso", "alpha")
	if !errors.Is(failure, MatchKey(HostErrAccountHost)) {
		t.Fatal("a failure must match the KeyError of its key")
	}
	if errors.Is(failure, MatchKey(HostErrAccountRemote)) {
		t.Fatal("a failure must not match the KeyError of another key")
	}
}

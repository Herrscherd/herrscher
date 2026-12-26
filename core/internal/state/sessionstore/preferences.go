package sessionstore

import "github.com/Herrscherd/herrscher/core/internal/state"

// Preferences keeps the choices that a person makes for one session.
type Preferences struct {
	Store *state.State
}

// Speak keeps the language that the session speaks, or forgets it when lang is empty.
func (p Preferences) Speak(name, lang string) error {
	found, err := p.Store.SetSessionLanguage(name, lang)
	return foundOr(name, found, err)
}

// Title keeps the title that raw writes and returns it as it is kept.
func (p Preferences) Title(name, raw string) (string, error) {
	title, err := state.ParseSessionTitle(raw)
	if err != nil {
		return "", err
	}
	found, err := p.Store.SetSessionTitle(name, title)
	if err := foundOr(name, found, err); err != nil {
		return "", err
	}
	return title.String(), nil
}

// CompactAt keeps how full its context is when the session summarises its conversation, or forgets it when percent is nil.
func (p Preferences) CompactAt(name string, percent *int) error {
	found, err := p.Store.SetCompactPercent(name, percent)
	return foundOr(name, found, err)
}

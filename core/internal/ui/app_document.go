package ui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher-contracts/ui"
)

const appIDMaxLength = 48

type appDocument struct {
	Declaration json.RawMessage            `json:"declaration"`
	Catalog     map[string]json.RawMessage `json:"catalog"`
}

func checkApp(appID string, raw []byte, plugins []plugin.Plugin, verbs []contracts.UIVerb) (drawn, error) {
	if collides(appID, plugins) {
		return drawn{}, ErrAppCollides
	}
	doc, err := parseAppDocument(raw)
	if err != nil {
		return drawn{}, err
	}
	catalog, err := doc.catalog()
	if err != nil {
		return drawn{}, err
	}
	app := plugin.Plugin{
		Manifest: contracts.Manifest{Kind: appID},
		UI:       appFiles{ui.DeclarationFile: doc.Declaration},
		Catalog:  catalog,
	}
	bundle, err := plugin.LoadUI(&app)
	if err != nil {
		return drawn{}, fmt.Errorf("%w: %w", ErrAppInvalid, err)
	}
	if err := bundle.CheckVerbs(verbsOpenToApps(verbs)); err != nil {
		return drawn{}, fmt.Errorf("%w: %w", ErrAppInvalid, err)
	}
	return drawn{plugin: &app, bundle: bundle}, nil
}

func verbsOpenToApps(verbs []contracts.UIVerb) []contracts.UIVerb {
	return slices.DeleteFunc(slices.Clone(verbs), func(verb contracts.UIVerb) bool { return !verb.Reach.All() })
}

func collides(appID string, plugins []plugin.Plugin) bool {
	for index := range plugins {
		kind := plugins[index].Manifest.Kind
		if kind == appID || strings.HasPrefix(kind, appID+".") {
			return true
		}
	}
	return false
}

func checkAppID(appID string) error {
	if appID == "" || len(appID) > appIDMaxLength || appID[0] == '-' || appID[len(appID)-1] == '-' {
		return ErrAppID
	}
	for _, char := range appID {
		if !isAppIDRune(char) {
			return ErrAppID
		}
	}
	return nil
}

func isAppIDRune(char rune) bool {
	return (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '-'
}

func parseAppDocument(raw []byte) (appDocument, error) {
	var doc appDocument
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&doc); err != nil {
		return appDocument{}, fmt.Errorf("%w: %w", ErrAppNotJSON, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return appDocument{}, ErrAppNotJSON
	}
	if len(doc.Declaration) == 0 {
		return appDocument{}, ErrAppInvalid
	}
	return doc, nil
}

func (d appDocument) catalog() (appFiles, error) {
	files := make(appFiles, len(d.Catalog))
	for name, messages := range d.Catalog {
		lang, err := i18n.ParseLanguage(name)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrAppInvalid, err)
		}
		files[lang.String()+fileSuffix] = messages
	}
	if _, found := files[i18n.English.String()+fileSuffix]; !found {
		return nil, ErrAppInvalid
	}
	return files, nil
}

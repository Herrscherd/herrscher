package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sync"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const catalogMaxBytes = 256 << 10

// ErrCatalog refuses the texts of a plugin that cannot be read or are too large.
var ErrCatalog = localized.NewSentinel(clitext.HostFaultUICatalog, "the plugin catalog is unreadable or larger than 256 KiB")

func checkCatalog(source fs.FS) error {
	size, err := catalogSize(source)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrCatalog, err)
	}
	if size > catalogMaxBytes {
		return fmt.Errorf("%w: %d", ErrCatalog, size)
	}
	if _, err := i18n.Messages(i18n.English, source); err != nil {
		return fmt.Errorf("%w: %w", ErrCatalog, err)
	}
	return nil
}

func catalogOf(served []drawn, lang i18n.Language, log *slog.Logger) protocol.UICatalog {
	catalog := protocol.UICatalog{}
	for index := range served {
		entry := served[index]
		bundle, err := catalogIn(entry.bundle.Kind, entry.plugin.Catalog, lang)
		if errors.Is(err, i18n.ErrMessageWithoutOther) && lang != i18n.English {
			log.Warn("plugin catalog answered in English", "plugin", entry.bundle.Kind, "language", lang.String(), "err", err)
			bundle, err = catalogIn(entry.bundle.Kind, entry.plugin.Catalog, i18n.English)
		}
		if err != nil {
			log.Warn("plugin catalog left out", "plugin", entry.bundle.Kind, "err", err)
			continue
		}
		catalog = append(catalog, bundle)
	}
	return catalog
}

func catalogIn(kind string, source fs.FS, lang i18n.Language) (protocol.UICatalogBundle, error) {
	english, err := i18n.Messages(i18n.English, source)
	if err != nil {
		return protocol.UICatalogBundle{}, err
	}
	requested, err := i18n.Messages(lang, source)
	if err != nil {
		return protocol.UICatalogBundle{}, err
	}
	served := lang
	if len(requested) == 0 {
		served = i18n.English
	}
	messages := make(map[string]protocol.UIMessage, len(english))
	for messageID, fallback := range english {
		text := fallback
		if translated, found := requested[messageID]; found {
			text = translated
		}
		messages[messageID] = messageOf(text)
	}
	return protocol.UICatalogBundle{Kind: kind, Language: served.String(), Messages: messages}, nil
}

func messageOf(plurals i18n.Plurals) protocol.UIMessage {
	return protocol.UIMessage{Zero: plurals.Zero, One: plurals.One, Two: plurals.Two, Few: plurals.Few, Many: plurals.Many, Other: plurals.Other}
}

func catalogSize(source fs.FS) (int64, error) {
	if source == nil {
		return 0, nil
	}
	var size int64
	err := fs.WalkDir(source, ".", func(_ string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		size += info.Size()
		return nil
	})
	return size, err
}

type catalogs struct {
	build func(i18n.Language) protocol.UICatalog
	mu    sync.Mutex
	done  map[i18n.Language]func() protocol.UICatalog
}

func newCatalogs(build func(i18n.Language) protocol.UICatalog) *catalogs {
	return &catalogs{build: build, done: make(map[i18n.Language]func() protocol.UICatalog)}
}

func (c *catalogs) of(lang i18n.Language) protocol.UICatalog {
	c.mu.Lock()
	once, found := c.done[lang]
	if !found {
		once = sync.OnceValue(func() protocol.UICatalog { return c.build(lang) })
		c.done[lang] = once
	}
	c.mu.Unlock()
	return once()
}

package settings

import (
	"strings"
	"sync"

	"github.com/Herrscherd/herrscher/core/config"
)

// Config is the configuration file of the daemon, edited one key at a time.
type Config struct {
	path    func() string
	editing sync.Mutex
}

// Edited says which key changed in which file. Backup is where the file the daemon could not read was set aside, empty when there was none.
type Edited struct {
	Key    string
	Path   string
	Backup string
}

// NewConfig returns the configuration file at path.
func NewConfig(path func() string) *Config {
	return &Config{path: path}
}

// Get returns the value of key, or the whole file when key is empty.
func (c *Config) Get(key string) (string, error) {
	doc, err := config.ReadDocument(c.path())
	if err != nil {
		return "", err
	}
	return doc.Get(key)
}

// Set gives key the value value.
func (c *Config) Set(key, value string) (Edited, error) {
	return c.edit(key, func(doc *config.Document, trimmed string) error { return doc.Set(trimmed, value) })
}

// Unset removes key.
func (c *Config) Unset(key string) (Edited, error) {
	return c.edit(key, (*config.Document).Unset)
}

func (c *Config) edit(key string, change func(*config.Document, string) error) (Edited, error) {
	key = strings.TrimSpace(key)
	path := c.path()
	c.editing.Lock()
	defer c.editing.Unlock()
	doc, err := config.ReadDocument(path)
	if err != nil {
		return Edited{}, err
	}
	if err := change(&doc, key); err != nil {
		return Edited{}, err
	}
	backup, err := doc.Write(path)
	if err != nil {
		return Edited{}, err
	}
	return Edited{Key: key, Path: path, Backup: backup}, nil
}

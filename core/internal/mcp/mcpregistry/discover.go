package mcpregistry

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/Herrscherd/herrscher/core/declaration"
)

// Found is a file of a provider that declares servers the import would register: Servers are their names, sorted.
type Found struct {
	File    string
	Servers []string
}

// Unread is a file of a provider the import cannot read, and the [RefusedError] that says why.
type Unread struct {
	File  string
	Cause error
}

// Discovery is what the files the providers keep in the home directory declare, sorted by file.
type Discovery struct {
	Found  []Found
	Unread []Unread
}

// Discover reads the user file of each engine under home and reports the servers it declares. It reads only: nothing is registered or written.
func Discover(home string, engines []declaration.MCPEngine) Discovery {
	var discovery Discovery
	for _, file := range userFiles(home, engines) {
		names, err := readServers(file)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			discovery.Unread = append(discovery.Unread, Unread{File: file, Cause: err})
		case len(names) > 0:
			discovery.Found = append(discovery.Found, Found{File: file, Servers: names})
		}
	}
	return discovery
}

func userFiles(home string, engines []declaration.MCPEngine) []string {
	var files []string
	for _, engine := range engines {
		if engine.Files.User == "" {
			continue
		}
		file := filepath.Join(home, engine.Files.User)
		if !slices.Contains(files, file) {
			files = append(files, file)
		}
	}
	slices.Sort(files)
	return files
}

func readServers(file string) ([]string, error) {
	raw, err := readImport(file)
	if err != nil {
		return nil, err
	}
	servers, err := parseImport(file, raw)
	if err != nil {
		return nil, refuseFor(err, RefusedImportParse, file)
	}
	added, err := registrationsOf(servers, file)
	if err != nil {
		return nil, err
	}
	return namesOf(added), nil
}

func namesOf(added []registration) []string {
	names := make([]string, 0, len(added))
	for idx := range added {
		names = append(names, added[idx].record.Name)
	}
	return names
}

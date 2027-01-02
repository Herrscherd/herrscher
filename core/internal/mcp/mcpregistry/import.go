package mcpregistry

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const importLimit = 1 << 20

// Import registers every server the file declares and returns how many it registered. A file git tracks needs trusted.
func (r *Registry) Import(ctx context.Context, from string, trusted bool) (int, error) {
	raw, err := readImport(from)
	if err != nil {
		return 0, err
	}
	tracked, err := r.needs.Tracked(ctx, from)
	if err != nil {
		return 0, refuseFor(err, RefusedImportRead, from)
	}
	if tracked && !trusted {
		return 0, refuse(RefusedImportTracked, from)
	}
	servers, err := parseImport(from, raw)
	if err != nil {
		return 0, refuseFor(err, RefusedImportParse, from)
	}
	added, err := registrationsOf(servers, from)
	if err != nil {
		return 0, err
	}
	return len(added), r.persist(ctx, added)
}

func registrationsOf(servers []mcp.Server, from string) ([]registration, error) {
	added := make([]registration, 0, len(servers))
	for idx := range servers {
		imported, err := register(declarationOf(servers[idx]), from)
		if err != nil {
			return nil, err
		}
		added = append(added, imported)
	}
	return added, nil
}

func declarationOf(server mcp.Server) Declaration {
	return Declaration{Name: server.Name, Transport: server.Transport(), Command: server.Command, URL: server.URL, Args: server.Args, Env: server.Env}
}

func readImport(from string) ([]byte, error) {
	path := filepath.Clean(from)
	linked, err := os.Lstat(path)
	if err != nil {
		return nil, refuseFor(err, RefusedImportRead, from)
	}
	if linked.Mode()&fs.ModeSymlink != 0 {
		return nil, refuse(RefusedImportLink, from)
	}
	if !linked.Mode().IsRegular() {
		return nil, refuse(RefusedImportNotFile, from)
	}
	file, err := openImportFile(path)
	if err != nil {
		return nil, refuseFor(err, RefusedImportRead, from)
	}
	defer obs.CloseRead(file)
	return readOpenedImport(file, linked, from)
}

func readOpenedImport(file *os.File, linked fs.FileInfo, from string) ([]byte, error) {
	opened, err := file.Stat()
	if err != nil {
		return nil, refuseFor(err, RefusedImportRead, from)
	}
	if !opened.Mode().IsRegular() || !os.SameFile(linked, opened) {
		return nil, refuse(RefusedImportNotFile, from)
	}
	raw, err := io.ReadAll(io.LimitReader(file, importLimit+1))
	if err != nil {
		return nil, refuseFor(err, RefusedImportRead, from)
	}
	if len(raw) > importLimit {
		return nil, refuse(RefusedImportTooLarge, from)
	}
	return raw, nil
}

func parseImport(from string, raw []byte) ([]mcp.Server, error) {
	format, ok := declaration.MCPConfig(filepath.Ext(from))
	if !ok {
		return mcp.ParseServers(raw)
	}
	document, err := format.Decode(raw)
	if err != nil {
		return nil, err
	}
	return mcp.ParseServers(document)
}

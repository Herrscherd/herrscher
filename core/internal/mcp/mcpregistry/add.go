package mcpregistry

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/selftools"
)

const shortestMaskedValue = 4

// Declaration is a server to register, as its operator writes it. An empty Transport is deduced from Command and URL.
type Declaration struct {
	Name      string
	Transport string
	Command   string
	URL       string
	Args      []string
	Env       map[string]string
}

type registration struct {
	record mcp.Record
	env    map[string]string
}

// Add registers the declared server and keeps the values of its environment in the vault.
func (r *Registry) Add(ctx context.Context, declared Declaration) error {
	if err := checkName(declared.Name); err != nil {
		return err
	}
	added, err := register(declared, "")
	if err != nil {
		return err
	}
	return r.persist(ctx, []registration{added})
}

func register(declared Declaration, origin string) (registration, error) {
	if declared.Name == selftools.ServerName {
		return registration{}, refuse(RefusedReserved, declared.Name)
	}
	transport, ok := transportOf(declared)
	if !ok {
		return registration{}, refuse(RefusedTransport, transport)
	}
	if !targetMatches(transport, declared.Command, declared.URL) {
		return registration{}, refuse(RefusedTarget, declared.Name)
	}
	if err := checkEnvironment(declared.Name, declared.Env); err != nil {
		return registration{}, err
	}
	return registration{env: declared.Env, record: mcp.Record{
		Name:      declared.Name,
		Transport: transport,
		Command:   declared.Command,
		Args:      declared.Args,
		URL:       declared.URL,
		EnvKeys:   slices.Sorted(maps.Keys(declared.Env)),
		Origin:    origin,
		Status:    mcp.StatusPending,
	}}, nil
}

func transportOf(declared Declaration) (string, bool) {
	switch {
	case declared.Transport != "":
		return mcp.ParseTransport(declared.Transport)
	case declared.Command == "" && declared.URL != "":
		return mcp.TransportHTTP, true
	}
	return mcp.TransportStdio, true
}

func targetMatches(transport, command, url string) bool {
	if transport == mcp.TransportStdio {
		return command != "" && url == ""
	}
	return url != "" && command == ""
}

func checkEnvironment(server string, env map[string]string) error {
	keys := slices.Sorted(maps.Keys(env))
	for _, key := range keys {
		if err := mcp.CheckEnvKey(server, key); err != nil {
			return refuseFor(err, RefusedEnvKey, key)
		}
	}
	for _, key := range keys {
		switch value := env[key]; {
		case strings.ContainsAny(value, "\r\n"):
			return refuseVariable(RefusedEnvNewline, server, key)
		case strings.ContainsRune(value, 0):
			return refuseVariable(RefusedEnvNUL, server, key)
		case len(value) < shortestMaskedValue:
			return refuseVariable(RefusedEnvShort, server, key)
		}
	}
	return nil
}

func (r *Registry) persist(ctx context.Context, added []registration) error {
	records := make([]mcp.Record, 0, len(added))
	for idx := range added {
		records = append(records, added[idx].record)
	}
	if name := r.firstDuplicate(records); name != "" {
		return refuseFor(mcp.ErrServerExists, RefusedExists, name)
	}
	for idx := range added {
		name := added[idx].record.Name
		if err := storeEnvironment(ctx, r.needs.Keeper.Dir, name, added[idx].env); err != nil {
			return errors.Join(refuseFor(err, RefusedVault, name), r.forgetAdded(ctx, records))
		}
	}
	err := r.needs.Store.AddMCPServers(records)
	if err == nil {
		return nil
	}
	if errors.Is(err, mcp.ErrServerExists) {
		err = refuseFor(err, RefusedExists, r.firstDuplicate(records))
	}
	return errors.Join(err, r.forgetAdded(ctx, records))
}

func (r *Registry) firstDuplicate(records []mcp.Record) string {
	for idx := range records {
		if _, found := r.needs.Store.FindMCPServer(records[idx].Name); found {
			return records[idx].Name
		}
	}
	return ""
}

func (r *Registry) forgetAdded(ctx context.Context, records []mcp.Record) error {
	var errs []error
	for idx := range records {
		errs = append(errs, forgetEnvironment(ctx, r.needs.Keeper.Dir, records[idx].Name, records[idx].EnvKeys))
	}
	return errors.Join(errs...)
}

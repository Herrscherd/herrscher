package host

import (
	"context"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory/memorycmd"
	"github.com/Herrscherd/herrscher/core/internal/memory/recallfile"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/memorylink"
)

func mountMemoryFamily(reg *cli.Registry, messages *clitext.Messages, lang languageSource, store *state.State, source memorylink.Source) error {
	ledger := recallfile.Beside(store.Path())
	return memorycmd.Mount(reg, memorycmd.Needs{
		Messages:    messages,
		Language:    lang,
		Lend:        memorylink.Lend(source),
		MayRead:     sessionMemoryGate(store, projects.RoleRead),
		MayWrite:    sessionMemoryGate(store, projects.RoleWrite),
		Shelf:       memory.NewShelf(recallNeeds(ledger, slog.Default())),
		LedgerPath:  ledger.Path(),
		Settings:    recallfile.SettingsBeside(store.Path()),
		Ledger:      ledger.Read,
		RecallFloor: bridge.RecallFloor(),
	})
}

func sessionMemoryGate(store *state.State, required projects.Role) func(context.Context) error {
	return func(ctx context.Context) error {
		return requireSessionMemoryRole(store, authz.PrincipalFrom(ctx), required)
	}
}

func requireSessionMemoryRole(store *state.State, principal authz.Principal, required projects.Role) error {
	if store == nil {
		return nil
	}
	actor, err := accessview.Of(store).Actor(principal)
	if err != nil {
		return err
	}
	if principal.Session == "" {
		return actor.RequireLinked()
	}
	return projects.RoleFault(store.RequireSessionMemoryRole(principal.Session, actor, required))
}

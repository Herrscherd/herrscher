package bridge

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type scopePin struct {
	resolve  ScopeResolver
	current  string
	agent    string
	orch     contracts.Orchestrator
	allowed  func(project string) bool
	governed func(project string) bool
	settled  bool
}

func (p *scopePin) settle(ctx context.Context, prompt string) string {
	if p == nil || p.settled {
		return ""
	}
	p.settled = true
	chosen := p.resolve.Resolve(ctx, prompt)
	if chosen == "" || chosen == p.current {
		return p.current
	}
	if p.allowed != nil && !p.allowed(chosen) {
		return p.current
	}
	if scoper, ok := p.orch.(interface{ SetScope(contracts.MemoryScope) }); ok {
		scope := contracts.MemoryScope{Project: contracts.ProjectKey(chosen)}
		if p.agent != "" {
			scope.Agent = contracts.AgentKey(p.agent)
		}
		scoper.SetScope(scope)
	}
	if explicit, ok := p.orch.(interface{ SetExplicitProject(bool) }); ok && p.governed != nil {
		explicit.SetExplicitProject(p.governed(chosen))
	}
	return chosen
}

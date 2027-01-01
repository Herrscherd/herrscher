package coordination

import (
	"context"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// Handoff opens a session of another agent on the work of one, and gives it the task. The new session has no lead.
func (c *Coordinator) Handoff(ctx context.Context, req gateway.HandoffRequest) (string, error) {
	target, known := c.Agents.Get(req.ToAgent)
	if !known {
		return "", c.failure(&UnknownAgentError{Name: req.ToAgent}, clitext.HandoffWrap)
	}
	from, found := c.find(req.FromSession)
	if !found {
		return "", c.failure(&missingSessionError{Role: roleSession, Name: req.FromSession}, clitext.HandoffWrap)
	}
	if err := c.requireVisible(from, req.ToAgent, clitext.HandoffWrap); err != nil {
		return "", err
	}
	return c.spawn(ctx, assignment{from: from, agent: req.ToAgent, task: req.Task, runtime: inheritedRuntime(from, target)})
}

// Delegate spawns a worker of a lead and gives it the task.
func (c *Coordinator) Delegate(ctx context.Context, req gateway.DelegateRequest) (string, error) {
	return c.delegate(ctx, req, assignment{})
}

// DelegateWithPosture delegates under the approval mode given, or refuses it when the lead does not hold as much itself.
func (c *Coordinator) DelegateWithPosture(ctx context.Context, req gateway.DelegateRequest, approvals string) (string, error) {
	return c.delegate(ctx, req, assignment{approvals: approvals})
}

// DelegateRecording delegates and calls beforeSeed with the name of the worker before it receives its task. The worker is
// dropped when beforeSeed fails.
func (c *Coordinator) DelegateRecording(ctx context.Context, req gateway.DelegateRequest, beforeSeed func(worker string) error) (string, error) {
	return c.delegate(ctx, req, assignment{beforeSeed: beforeSeed})
}

func (c *Coordinator) delegate(ctx context.Context, req gateway.DelegateRequest, work assignment) (string, error) {
	agent, role, err := splitAgentRole(req.ToAgent, req.Role)
	if err != nil {
		return "", c.failure(err, clitext.DelegateWrap)
	}
	if role == "" && req.Model != "" {
		return "", c.failure(&modelWithoutRoleError{Agent: agent, Model: req.Model}, clitext.DelegateWrap)
	}
	target, known := c.Agents.Get(agent)
	if !known {
		return "", c.failure(&UnknownAgentError{Name: agent}, clitext.DelegateWrap)
	}
	lead, found := c.find(req.FromSession)
	if !found {
		return "", c.failure(&missingSessionError{Role: roleLead, Name: req.FromSession}, clitext.DelegateWrap)
	}
	if err := c.requireVisible(lead, agent, clitext.DelegateWrap); err != nil {
		return "", err
	}
	work.from, work.parent, work.agent, work.task = lead, lead.Name, agent, req.Task
	if role == "" {
		work.runtime = inheritedRuntime(lead, target)
		return c.spawn(ctx, work)
	}
	work.runtime, err = roleRuntime(lead, target, roleRequest{agent: agent, role: role, model: req.Model})
	if err != nil {
		return "", c.failure(err, clitext.DelegateWrap)
	}
	worker, err := c.spawn(ctx, work)
	if err != nil {
		return "", c.Messages.CausedFailure(i18n.English, err, clitext.DelegateRole, clitext.Params{
			clitext.ParamName: agent, clitext.ParamRole: role, clitext.ParamModel: work.runtime.model,
		})
	}
	return worker, nil
}

// FanOut spawns one worker for each task and seals the cohort on the ones that started. It stops at the first that fails, and
// returns the names of the ones before it.
func (c *Coordinator) FanOut(ctx context.Context, req gateway.FanOutRequest) ([]string, error) {
	agent, role, err := splitAgentRole(req.ToAgent, req.Role)
	if err != nil {
		return nil, c.failure(err, clitext.FanoutWrap)
	}
	target, known := c.Agents.Get(agent)
	if !known {
		return nil, c.failure(&UnknownAgentError{Name: agent}, clitext.FanoutWrap)
	}
	sessions := c.Sessions.All()
	lead, found := named(sessions, req.FromSession)
	if !found {
		return nil, c.failure(&missingSessionError{Role: roleLead, Name: req.FromSession}, clitext.FanoutWrap)
	}
	if err := c.requireVisible(lead, agent, clitext.FanoutWrap); err != nil {
		return nil, err
	}
	if len(req.Tasks) == 0 {
		return nil, errFanoutNoTasks
	}
	work := assignment{from: lead, parent: lead.Name, agent: agent, runtime: inheritedRuntime(lead, target)}
	if role != "" {
		work.runtime, err = roleRuntime(lead, target, roleRequest{agent: agent, role: role})
		if err != nil {
			return nil, c.failure(err, clitext.FanoutWrap)
		}
	}
	already := c.Cohorts.size(sessions, lead.Name)
	spawned, err := c.spawnEach(ctx, work, req.Tasks)
	if len(spawned) > 0 {
		c.Cohorts.seal(lead.Name, already+len(spawned))
	}
	return spawned, err
}

func (c *Coordinator) spawnEach(ctx context.Context, work assignment, tasks []string) ([]string, error) {
	var spawned []string
	for _, task := range tasks {
		work.task = task
		worker, err := c.spawn(ctx, work)
		if err != nil {
			return spawned, err
		}
		spawned = append(spawned, worker)
	}
	return spawned, nil
}

// Route picks the agent whose tags match the task best and delegates to it. It returns the agent and the worker.
func (c *Coordinator) Route(ctx context.Context, req gateway.RouteRequest) (string, string, error) {
	if strings.TrimSpace(req.Task) == "" {
		return "", "", errRouteEmptyTask
	}
	lead, found := c.find(req.FromSession)
	if !found {
		return "", "", c.failure(&missingSessionError{Role: roleLead, Name: req.FromSession}, clitext.RouteWrap)
	}
	roster, err := c.Agents.List()
	if err != nil {
		return "", "", c.failure(err, clitext.RouteWrap)
	}
	if req.Role != "" {
		return c.routeAsRole(ctx, lead, roster, req)
	}
	chosen, matched := pickAgent(roster, req.Task)
	if !matched {
		return "", "", errRouteNoAgent
	}
	if err := c.requireVisible(lead, chosen.Name, clitext.RouteWrap); err != nil {
		return "", "", err
	}
	worker, err := c.spawn(ctx, assignment{
		from: lead, parent: lead.Name, agent: chosen.Name, task: req.Task, runtime: inheritedRuntime(lead, chosen),
	})
	if err != nil {
		return "", "", err
	}
	return chosen.Name, worker, nil
}

func (c *Coordinator) routeAsRole(ctx context.Context, lead Session, roster []Agent, req gateway.RouteRequest) (string, string, error) {
	chosen, matched := pickForRole(roster, req.Role, req.Task)
	if !matched {
		return "", "", c.failure(&noRoleAgentError{Role: req.Role}, clitext.RouteWrap)
	}
	if err := c.requireVisible(lead, chosen.Name, clitext.RouteWrap); err != nil {
		return "", "", err
	}
	runtime, err := roleRuntime(lead, chosen, roleRequest{agent: chosen.Name, role: req.Role})
	if err != nil {
		return "", "", c.failure(err, clitext.RouteWrap)
	}
	worker, err := c.spawn(ctx, assignment{from: lead, parent: lead.Name, agent: chosen.Name, task: req.Task, runtime: runtime})
	if err != nil {
		return "", "", c.failure(err, clitext.RouteWrap)
	}
	return chosen.Name, worker, nil
}

func (c *Coordinator) requireVisible(lead Session, agent string, key clitext.Key) error {
	if err := c.Agents.Require(lead.Person, agent); err != nil {
		return c.failure(err, key)
	}
	return nil
}

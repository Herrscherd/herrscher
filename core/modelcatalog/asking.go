package modelcatalog

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/localized"
)

const discoveryGrace = 2 * time.Second

var errDiscoveryNoAnswer = localized.NewSentinel(clitext.HostFaultDiscoveryNoAnswer, "no answer before the discovery deadline")

type discoveryJob struct {
	kind   string
	plugin *plugin.Plugin
}

type discoveryAnswer struct {
	models []contracts.ModelSpec
	err    error
}

func (a discoveryAnswer) under(policy contracts.RoutePolicy) discoveryAnswer {
	a.models = contracts.FilterModels(a.models, policy)
	return a
}

func (d *Discovery) askStale(ctx context.Context, plugins []plugin.Plugin, cache snapshot, settings discoverySettings, now time.Time, force bool) (snapshot, []Outcome) {
	creds, credsErr := d.gateway()
	if credsErr != nil && !errors.Is(credsErr, contracts.ErrCredsMissing) {
		slog.Warn("gateway credentials unusable for model discovery, listing without them", "err", credsErr)
	}
	jobs := discoveryJobs(plugins, cache, settings, now, force, credsErr == nil)
	access := plugin.DiscoveryAccess{Gateway: creds, Policy: settings.policy, Getenv: envx.Getenv}
	answers := askVendors(ctx, jobs, settings, access)
	next := cloneCache(cache)
	outcomes := make([]Outcome, 0, len(jobs))
	for _, job := range jobs {
		answer, answered := answers[job.kind]
		if !answered {
			answer = discoveryAnswer{err: errDiscoveryNoAnswer}
		}
		outcomes = append(outcomes, applyAnswer(&next, job, answer.under(settings.policy), now))
	}
	sort.Slice(outcomes, func(left, right int) bool { return outcomes[left].Vendor < outcomes[right].Vendor })
	return next, outcomes
}

func discoveryJobs(plugins []plugin.Plugin, cache snapshot, settings discoverySettings, now time.Time, force, gatewayReady bool) []discoveryJob {
	if settings.policy == contracts.PolicyGatewayOnly && !gatewayReady {
		return nil
	}
	var jobs []discoveryJob
	for idx := range plugins {
		declared := &plugins[idx]
		kind := declared.Manifest.Kind
		if declared.Discover == nil || !settings.enabled(kind) {
			continue
		}
		if !force && !cache.stale(kind, now, settings.ttl) {
			continue
		}
		jobs = append(jobs, discoveryJob{kind: kind, plugin: declared})
	}
	return jobs
}

func askVendors(ctx context.Context, jobs []discoveryJob, settings discoverySettings, access plugin.DiscoveryAccess) map[string]discoveryAnswer {
	type reply struct {
		kind   string
		answer discoveryAnswer
	}
	replies := make(chan reply, len(jobs))
	for _, job := range jobs {
		go func(job discoveryJob) {
			vendorCtx, cancel := context.WithTimeout(ctx, settings.timeout)
			defer cancel()
			answer := discoverSignedIn(vendorCtx, job.plugin.Discover, access, settings.logins.of(job.kind))
			replies <- reply{kind: job.kind, answer: answer}
		}(job)
	}
	answers := make(map[string]discoveryAnswer, len(jobs))
	deadline := time.NewTimer(settings.timeout + discoveryGrace)
	defer deadline.Stop()
	for range jobs {
		select {
		case received := <-replies:
			answers[received.kind] = received.answer
		case <-deadline.C:
			return answers
		}
	}
	return answers
}

func discoverSignedIn(ctx context.Context, discover plugin.ModelDiscoverer, access plugin.DiscoveryAccess, logins []map[string]string) discoveryAnswer {
	answer := discoveryAnswer{err: plugin.ErrSignedOut}
	for _, env := range logins {
		accountAccess := access
		accountAccess.Getenv = envx.Over(env, access.Getenv)
		answer.models, answer.err = discover(ctx, accountAccess)
		if !errors.Is(answer.err, plugin.ErrSignedOut) {
			break
		}
	}
	return answer
}

func applyAnswer(next *snapshot, job discoveryJob, answer discoveryAnswer, now time.Time) Outcome {
	outcome := Outcome{Vendor: job.kind, Login: loginLine(job.plugin)}
	previous := next.modelsOf(job.kind)
	models, err := answer.models, answer.err
	if err == nil {
		models, err = plugin.PrepareDiscovered(job.kind, models)
	}
	if err != nil {
		outcome.Err, outcome.Kept = err, len(previous) > 0
		outcome.Count = visibleCount(previous)
		entry := next.Vendors[job.kind]
		signedOut := entry.signedOutAfter(err)
		outcome.SignedOut, outcome.remarked = errors.Is(err, plugin.ErrSignedOut), signedOut != entry.SignedOut
		if outcome.remarked {
			entry.SignedOut = signedOut
			next.Vendors[job.kind] = entry
		}
		return outcome
	}
	if len(models) == 0 {
		models = previous
	} else {
		models = append(models, withdrawnModels(previous, models)...)
	}
	next.Vendors[job.kind] = vendorDiscovery{FetchedAt: now, Models: toCached(models)}
	outcome.Count, outcome.Refreshed = visibleCount(models), true
	return outcome
}

func withdrawnModels(previous, served []contracts.ModelSpec) []contracts.ModelSpec {
	listed := make(map[string]bool, len(served))
	for idx := range served {
		listed[served[idx].ID] = true
	}
	var withdrawn []contracts.ModelSpec
	for idx := range previous {
		model := previous[idx]
		if listed[model.ID] {
			continue
		}
		model.Hidden, model.Default = true, false
		withdrawn = append(withdrawn, model)
	}
	return withdrawn
}

func visibleCount(models []contracts.ModelSpec) int {
	count := 0
	for idx := range models {
		if !models[idx].Hidden {
			count++
		}
	}
	return count
}

func anyToSave(outcomes []Outcome) bool {
	for _, outcome := range outcomes {
		if outcome.Refreshed || outcome.remarked {
			return true
		}
	}
	return false
}

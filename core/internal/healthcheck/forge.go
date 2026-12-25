package healthcheck

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/health"
)

type watchedForge struct {
	Forge

	watch *forgeWatch
}

type forgeOpener func(ctx context.Context, host contracts.ForgeHost) (contracts.Forge, error)

type repoProbe func(ctx context.Context, forge contracts.Forge, host contracts.ForgeHost, origin string) (string, *contracts.RepoPermission, error)

func watchedForges(forges []Forge, now func() time.Time) []watchedForge {
	watched := make([]watchedForge, 0, len(forges))
	for _, forge := range forges {
		watched = append(watched, watchedForge{Forge: forge, watch: newForgeWatch(now)})
	}
	return watched
}

func forgeProbes(forges []watchedForge, request Request) []health.Probe {
	if !forgeBuilt(forgeport.Family()) {
		return nil
	}
	probes := make([]health.Probe, 0, len(forges))
	for _, forge := range forges {
		probes = append(probes, health.Probe{
			Check: health.Check{Group: health.GroupForge, Name: forge.Name},
			Run:   forge.run(request),
		})
	}
	return probes
}

func (f watchedForge) run(request Request) probeRun {
	open := func(ctx context.Context, host contracts.ForgeHost) (contracts.Forge, error) {
		return forgeport.Open(ctx, forgeport.Family(), host, f.Credentials)
	}
	if !request.Watching {
		return forgeRun(open, f.Host, request.Origin, checkoutAccess)
	}
	return f.watch.memo(forgeRun(open, f.Host, request.Origin, f.watch.repoAccess(checkoutAccess)), request.Origin)
}

func forgeBuilt(kind string) bool {
	forges := contracts.Default.Forges()
	for index := range forges {
		if forges[index].Manifest.Kind == kind && forges[index].Forge != nil {
			return true
		}
	}
	return false
}

func forgeRun(open forgeOpener, host contracts.ForgeHost, origin string, probeRepo repoProbe) probeRun {
	return func(ctx context.Context, _ bool) (contracts.ProbeReport, health.Measured) {
		forge, err := open(ctx, host)
		if err != nil {
			return health.Unreachable(err), health.Measured{}
		}
		connection, err := forge.Connection(ctx)
		if err != nil {
			return health.ForgeFailure(err)
		}
		facts := &health.Forge{Source: connection.Source, Login: connection.Login, Quota: health.QuotaOf(connection.RateLimit)}
		repo, permission, repoErr := probeRepo(ctx, forge, host, origin)
		facts.Repo, facts.Permission = repo, permission
		report := health.ForgeReport(connection)
		if repoErr != nil {
			facts.RepoErr = repoErr.Error()
			report = health.WithRepoAccess(report, repo, repoErr)
		}
		return report, health.Measured{Forge: facts}
	}
}

func checkoutAccess(ctx context.Context, forge contracts.Forge, host contracts.ForgeHost, origin string) (string, *contracts.RepoPermission, error) {
	ref, hosted := repoHostedBy(host, origin)
	if !hosted {
		return "", nil, nil
	}
	name := ref.Namespace() + "/" + ref.Name()
	permission, err := forge.RepoAccess(ctx, ref)
	if err != nil {
		return name, nil, err
	}
	return name, &permission, nil
}

func repoHostedBy(host contracts.ForgeHost, origin string) (contracts.ForgeRepoRef, bool) {
	ref, err := contracts.ParseRepoRef(origin)
	return ref, err == nil && ref.Host() == host
}

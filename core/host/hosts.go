package host

import (
	"context"
	"fmt"
	"io"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/fleet/fleetcmd"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
	"github.com/Herrscherd/herrscher/core/service"
)

const (
	hostTransferLimit  = 5 * time.Minute
	hostProvisionLimit = service.BuildTimeout + hostTransferLimit
)

func hostDialer(messages *clitext.Messages, lang languageSource, warn io.Writer, layout RuntimeLayout, sshVersion *runner.SSHVersion) fleet.Dialer {
	return fleet.Dialer{Layout: layout, SSHVersion: sshVersion, Unshared: func(target string, cause error) {
		warnLiveCaused(messages, warn, lang, cause, clitext.WarnSSHMultiplexingDisabled, clitext.Params{clitext.ParamName: target})
	}}
}

type sourceCheckout struct {
	messages *clitext.Messages
	lang     languageSource
	dir      string
}

func (s sourceCheckout) Build(ctx context.Context, path, goos, goarch string) error {
	return service.BuildFor(ctx, s.messages, clitext.CallerLanguage(ctx, s.lang), s.dir, path, goos, goarch)
}

func (s sourceCheckout) Version(ctx context.Context) string {
	return service.SourceVersion(ctx, s.dir)
}

func sourceVersionOf(ctx context.Context, store *state.State) string {
	dir := store.SourceDir()
	if dir == "" {
		return ""
	}
	return service.SourceVersion(ctx, dir)
}

func newHostDesk(messages *clitext.Messages, options Options, store *state.State) *fleet.Desk {
	lang := options.live.Get
	return fleet.NewDesk(fleet.Needs{
		Hosts:   store,
		Connect: hostDialer(messages, lang, options.Warnings, options.Runtime, options.sshVersion),
		Source: func() (fleet.Source, bool) {
			dir := store.SourceDir()
			return sourceCheckout{messages: messages, lang: lang, dir: dir}, dir != ""
		},
		Now:    time.Now,
		Rounds: fleet.DefaultRounds(),
	})
}

func mountHosts(reg *cli.Registry, messages *clitext.Messages, options Options, desk *fleet.Desk) error {
	family, err := fleetcmd.Family(fleetcmd.Needs{
		Messages:       messages,
		Lang:           options.live.Get,
		Desk:           desk,
		ProvisionLimit: hostProvisionLimit,
		TailnetPort:    func() (int, error) { return configuredTailnetPort(messages) },
		NearImages:     func() bool { return familyMounted(reg, imagesFamily) },
	})
	if err != nil {
		return err
	}
	return reg.MountNative(family)
}

const imagesFamily = "images"

func familyMounted(reg *cli.Registry, family string) bool {
	leaves := reg.Index().Leaves()
	for index := range leaves {
		if path := leaves[index].Path; len(path) > 1 && path[0] == family {
			return true
		}
	}
	return false
}

func configuredTailnetPort(messages *clitext.Messages) (int, error) {
	cfg, err := loadHubConfig(messages, "")
	if err != nil {
		return 0, err
	}
	return cfg.DeviceTailscale.Port, nil
}

type hostWatch struct {
	hosts *fleet.Watch
}

func newHostWatch(store *state.State, dialer fleet.Dialer, notices *sessionNotices) hostWatch {
	answers := func(ctx context.Context, host fleet.Host) bool { return fleet.Answers(ctx, dialer, host) }
	return hostWatch{hosts: fleet.NewWatch(store, answers, func(name string) {
		notices.fleet(contracts.Notice{Code: contracts.CodeHostOffline, Args: []contracts.Arg{contracts.Text("Host", name)}})
	})}
}

func (w hostWatch) run(ctx context.Context) { w.hosts.Run(ctx) }

func warnCatalog(out io.Writer, messages *clitext.Messages, lang languageSource, key clitext.Key, params clitext.Params) {
	obs.LogWriteFailure(fmt.Fprintln(warnsink.Writer(out), messages.For(lang()).Text(key, params)))
}

func warnHostError(out io.Writer, messages *clitext.Messages, lang languageSource, err error) {
	obs.LogWriteFailure(fmt.Fprintln(warnsink.Writer(out), LocalizeError(messages, lang(), err).Error()))
}

package fleet

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
)

const (
	incomingPrefix         = "herrscher.incoming"
	incomingStaleMinutes   = 60
	incomingCleanupTimeout = 30 * time.Second
)

type noSourceError struct {
	host string
}

func (e *noSourceError) Error() string {
	return fmt.Sprintf("no source checkout configured, so there is no binary to build for %s: run `set source <path>` first", e.host)
}

type homeUnresolvedError struct {
	host string
}

func (e *homeUnresolvedError) Error() string {
	return e.host + ": cannot resolve the remote home directory"
}

// SmokeError reports a binary that was installed on Host and does not run there.
type SmokeError struct {
	Host  string
	Cause error
}

func (e *SmokeError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *SmokeError) Unwrap() error { return e.Cause }

// Phrase returns the sentence of the failure in lang.
func (e *SmokeError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.ProvisionSmoke, clitext.Params{clitext.ParamHost: e.Host}) + messages.CauseDetail(lang, e.Cause)
}

// Provision builds the binary for the host called name, installs it there and records it.
func (d *Desk) Provision(ctx context.Context, name string) (Host, error) {
	host, err := d.find(name)
	if err != nil {
		return Host{}, err
	}
	provisioned, err := d.provision(ctx, host)
	if err != nil {
		return Host{}, err
	}
	_, err = d.hosts.UpdateHost(name, func(host *Host) error {
		host.Bin, host.Version = provisioned.Bin, provisioned.Version
		host.GOOS, host.GOARCH, host.BinSHA256 = provisioned.GOOS, provisioned.GOARCH, provisioned.BinSHA256
		return nil
	})
	if err != nil {
		return Host{}, d.orNotFound(name, err)
	}
	return provisioned, nil
}

func (d *Desk) provision(ctx context.Context, host Host) (Host, error) {
	run, err := d.connect.Open(host)
	if err != nil {
		return Host{}, err
	}
	source, ok := d.source()
	if !ok {
		return Host{}, &noSourceError{host: host.Name}
	}
	install := installation{run: run, host: host.Name}
	target, err := install.prepare(ctx)
	if err != nil {
		return Host{}, err
	}
	digest, err := install.fromSource(ctx, source, target)
	if err != nil {
		return Host{}, err
	}
	bin := install.bin()
	if _, err := capture(ctx, run, bin, "--help"); err != nil {
		return Host{}, &SmokeError{Host: host.Name, Cause: err}
	}
	host.Bin, host.BinSHA256 = bin, digest
	host.GOOS, host.GOARCH = target.goos, target.goarch
	host.Version = source.Version(ctx)
	return host, nil
}

type installation struct {
	run  Runner
	host string
	dir  string
}

func (i *installation) bin() string {
	return i.dir + "/herrscher"
}

func (i *installation) prepare(ctx context.Context) (platform, error) {
	uname, err := capture(ctx, i.run, "uname", "-sm")
	if err != nil {
		return platform{}, err
	}
	target, err := parsePlatform(uname)
	if err != nil {
		return platform{}, fmt.Errorf("%s: %w", i.host, err)
	}
	printed, err := capture(ctx, i.run, "pwd")
	if err != nil {
		return platform{}, err
	}
	home := strings.TrimSpace(printed)
	if home == "" {
		return platform{}, &homeUnresolvedError{host: i.host}
	}
	i.dir = home + "/.herrscher/bin"
	if _, err := capture(ctx, i.run, "mkdir", "-p", i.dir); err != nil {
		return platform{}, err
	}
	return target, nil
}

func (i *installation) fromSource(ctx context.Context, source Source, target platform) (string, error) {
	stage, err := os.MkdirTemp("", "herrscher-provision-")
	if err != nil {
		return "", err
	}
	defer func() { obs.LogCleanup(os.RemoveAll(stage)) }()
	staged := filepath.Join(stage, "herrscher")
	if buildErr := source.Build(ctx, staged, target.goos, target.goarch); buildErr != nil {
		return "", buildErr
	}
	digest, err := runner.FileSHA256(staged)
	if err != nil {
		return "", err
	}
	return digest, i.install(ctx, staged, digest)
}

func (i *installation) install(ctx context.Context, staged, digest string) error {
	i.sweepStale(ctx)
	incoming := i.dir + "/" + incomingPrefix + "-" + rand.Text()
	if err := i.moveIn(ctx, staged, digest, incoming); err != nil {
		return i.discard(ctx, incoming, err)
	}
	return nil
}

func (i *installation) moveIn(ctx context.Context, staged, digest, incoming string) error {
	if err := copyTo(ctx, i.run, staged, incoming); err != nil {
		return err
	}
	if err := i.verify(ctx, incoming, digest); err != nil {
		return err
	}
	if _, err := capture(ctx, i.run, "chmod", "+x", incoming); err != nil {
		return err
	}
	_, err := capture(ctx, i.run, "mv", "-f", incoming, i.bin())
	return err
}

func (i *installation) verify(ctx context.Context, path, want string) error {
	printed, err := capture(ctx, i.run, runner.BinaryDigestArgv(path)...)
	if err != nil {
		return err
	}
	got, err := runner.ParseDigest(printed)
	if err != nil {
		return fmt.Errorf("%s: %w", i.host, err)
	}
	if got != want {
		return fmt.Errorf("%w: %s on %s is %s, staged %s", runner.ErrBinaryChanged, path, i.host, got, want)
	}
	return nil
}

func (i *installation) discard(ctx context.Context, incoming string, cause error) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), incomingCleanupTimeout)
	defer cancel()
	if _, err := capture(cleanupCtx, i.run, "rm", "-f", incoming); err != nil {
		return errors.Join(cause, err)
	}
	return cause
}

func (i *installation) sweepStale(ctx context.Context) {
	_, err := capture(ctx, i.run, "find", i.dir, "-maxdepth", "1", "-name", incomingPrefix+"*", "-mmin", "+"+strconv.Itoa(incomingStaleMinutes), "-delete")
	obs.LogCleanup(err)
}

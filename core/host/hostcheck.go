package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func warnCatalog(out io.Writer, cliMessages *clitext.Messages, lang languageSource, key clitext.Key, params clitext.Params) {
	text, err := cliMessages.Text(lang(), key, params)
	if err != nil {
		text = err.Error()
	}
	obs.LogWriteFailure(fmt.Fprintln(warningWriter(out), text))
}

func warnHostError(out io.Writer, messages *clitext.Messages, cliMessages *clitext.Messages, lang languageSource, err error) {
	obs.LogWriteFailure(fmt.Fprintln(warningWriter(out), localizeHostError(messages, cliMessages, lang(), err).Error()))
}

type hostProbe struct {
	pinned     string
	scanned    string
	reachable  bool
	load       *float64
	resources  *runner.Resources
	measuredAt time.Time
	notes      []string
}

type hostReadings struct {
	key          runner.HostKey
	keyErr       error
	digestOut    string
	digestErr    error
	load         float64
	loadErr      error
	resources    runner.Resources
	resourcesErr error
}

func probeHost(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, sshVersion *runner.SSHVersion, host state.Host, run hostRunner, reachable bool, running int) hostProbe {
	probe := hostProbe{pinned: host.HostKey, reachable: reachable}
	readings := readHost(ctx, sshVersion, host, run)
	probe.checkHostKey(messages, cliMessages, lang, host, readings)
	if run != nil {
		probe.record(cliMessages, lang, host, readings)
	}
	probe.addSessionNotes(cliMessages, lang, host, running)
	return probe
}

func readHost(ctx context.Context, sshVersion *runner.SSHVersion, host state.Host, run hostRunner) hostReadings {
	var readings hostReadings
	together(
		func() {
			if host.SSH != "" {
				readings.key, readings.keyErr = runner.ScanHostKey(ctx, host.SSH, sshVersion)
			}
		},
		func() {
			if run != nil && host.Bin != "" {
				readings.digestOut, readings.digestErr = capture(ctx, run, runner.BinaryDigestArgv(host.Bin)...)
			}
		},
		func() {
			if run != nil {
				readings.load, readings.loadErr = measureLoad(ctx, run)
			}
		},
		func() {
			if run != nil {
				readings.resources, readings.resourcesErr = measureResources(ctx, run)
			}
		},
	)
	return readings
}

func (probe *hostProbe) checkHostKey(messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, host state.Host, readings hostReadings) {
	if host.SSH == "" {
		return
	}
	switch {
	case errors.Is(readings.keyErr, context.DeadlineExceeded):
		probe.notes = append(probe.notes, checkNotes{messages: cliMessages, lang: lang}.caused(clitext.HostFaultKeyUnreadable, errStepTimedOut))
	case readings.keyErr != nil:
		probe.notes = append(probe.notes, localizeHostError(messages, cliMessages, lang, readings.keyErr).Error())
	case readings.key.Fingerprint != host.HostKey:
		probe.scanned = readings.key.Fingerprint
		probe.notes = append(probe.notes, textOrError(cliMessages.Text(lang, clitext.HostKeyChangedNotice, clitext.Params{clitext.ParamHost: host.Name, clitext.ParamPinned: host.HostKey, clitext.ParamFingerprint: readings.key.Fingerprint})))
	}
}

func (probe *hostProbe) record(cliMessages *clitext.Messages, lang i18n.Language, host state.Host, readings hostReadings) {
	if host.Bin != "" {
		probe.notes = append(probe.notes, binaryNotes(cliMessages, lang, host, readings.digestOut, readings.digestErr)...)
	}
	if readings.loadErr == nil {
		load := readings.load
		probe.load = &load
	}
	if readings.resourcesErr == nil {
		resources := readings.resources
		probe.resources = &resources
	} else {
		probe.notes = append(probe.notes, textOrError(cliMessages.Text(lang, clitext.HostResourcesUnreadable, clitext.Params{clitext.ParamHost: host.Name})))
	}
}

func (probe *hostProbe) addSessionNotes(cliMessages *clitext.Messages, lang i18n.Language, host state.Host, running int) {
	view := host
	view.Load = probe.load
	if sessions, err := sessionsText(cliMessages, lang, view, running); err == nil {
		probe.notes = append(probe.notes, sessions)
	}
	if loadLine, err := loadText(cliMessages, lang, view); err == nil {
		probe.notes = append(probe.notes, loadLine)
	}
}

func (probe *hostProbe) apply(host *state.Host) error {
	if probe.scanned != "" && host.HostKey == probe.pinned && probe.scanned != host.HostKey {
		host.KeyChanged = probe.scanned
	}
	if probe.load != nil {
		host.Load, host.LoadAt = probe.load, &probe.measuredAt
	}
	reachable := probe.reachable
	host.Reachable, host.ReachableAt = &reachable, &probe.measuredAt
	if probe.resources != nil {
		host.Cores, host.MemoryBytes, host.ResourcesAt = probe.resources.CPUs, probe.resources.MemoryBytes, &probe.measuredAt
		host.MemoryUsedBytes = memoryUsedOf(*probe.resources)
	}
	return nil
}

func memoryUsedOf(res runner.Resources) *uint64 {
	if res.AvailableBytes == nil || *res.AvailableBytes > res.MemoryBytes {
		return nil
	}
	used := res.MemoryBytes - *res.AvailableBytes
	return &used
}

func binaryNotes(cliMessages *clitext.Messages, lang i18n.Language, host state.Host, digestOut string, digestErr error) []string {
	if digestErr != nil {
		return nil
	}
	got, err := runner.ParseDigest(digestOut)
	if err != nil || got == host.BinSHA256 {
		return nil
	}
	text, textErr := cliMessages.Text(lang, clitext.HostFaultBinaryChanged, nil)
	return []string{textOrError(text, textErr)}
}

func measureLoad(ctx context.Context, run hostRunner) (float64, error) {
	out, err := capture(ctx, run, runner.LoadArgv()...)
	if err != nil {
		return 0, err
	}
	return runner.ParseLoad(out)
}

func measureResources(ctx context.Context, run hostRunner) (runner.Resources, error) {
	out, err := capture(ctx, run, runner.ResourcesArgv()...)
	if err != nil {
		return runner.Resources{}, err
	}
	return runner.ParseResources(out)
}

func textOrError(text string, err error) string {
	if err != nil {
		return err.Error()
	}
	return text
}

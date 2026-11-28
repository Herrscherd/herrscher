package host

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func warnCatalog(out io.Writer, cliMessages *clitext.Messages, lang languageSource, key clitext.Key, params clitext.Params) {
	text, err := cliMessages.Text(lang(), key, params)
	if err != nil {
		text = err.Error()
	}
	logWriteFailure(fmt.Fprintln(warningWriter(out), text))
}

type hostProbe struct {
	pinned  string
	scanned string
	load    *float64
	loadAt  time.Time
	notes   []string
}

// probeHost reads what a check learns about a host. The key scan does not need the host to answer over ssh, so it
// always runs: a changed key is what stops the connection in the first place. Binary and load need run, which is nil
// when the host did not answer.
func probeHost(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, host state.Host, run hostRunner, running int) hostProbe {
	probe := hostProbe{pinned: host.HostKey}
	note := func(key clitext.Key, params clitext.Params) {
		probe.notes = append(probe.notes, textOrError(cliMessages.Text(lang, key, params)))
	}
	if host.SSH != "" {
		key, err := runner.ScanHostKey(ctx, host.SSH, messages.sshVersion)
		switch {
		case err != nil:
			probe.notes = append(probe.notes, localizeHostError(messages, cliMessages, lang, err).Error())
		case host.HostKey == "":
			note(clitext.HostKeyUnpinned, clitext.Params{clitext.ParamHost: host.Name, clitext.ParamFingerprint: key.Fingerprint})
		case key.Fingerprint != host.HostKey:
			probe.scanned = key.Fingerprint
			note(clitext.HostKeyChangedNotice, clitext.Params{clitext.ParamHost: host.Name, clitext.ParamPinned: host.HostKey, clitext.ParamFingerprint: key.Fingerprint})
		}
	}
	if run != nil {
		if host.Bin != "" {
			probe.notes = append(probe.notes, binaryNotes(ctx, cliMessages, lang, host, run)...)
		}
		if load, err := measureLoad(ctx, run); err == nil {
			probe.load, probe.loadAt = &load, time.Now()
		}
	}
	return probe.withSessionNotes(cliMessages, lang, host, running)
}

func (probe hostProbe) withSessionNotes(cliMessages *clitext.Messages, lang i18n.Language, host state.Host, running int) hostProbe {
	view := host
	view.Load = probe.load
	if sessions, err := sessionsText(cliMessages, lang, view, running); err == nil {
		probe.notes = append(probe.notes, sessions)
	}
	if loadLine, err := loadText(cliMessages, lang, view); err == nil {
		probe.notes = append(probe.notes, loadLine)
	}
	return probe
}

func (p hostProbe) apply(host *state.Host) error {
	if p.scanned != "" && host.HostKey == p.pinned && p.scanned != host.HostKey {
		host.KeyChanged = p.scanned
	}
	if p.load != nil {
		host.Load, host.LoadAt = p.load, &p.loadAt
	}
	return nil
}

func binaryNotes(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, host state.Host, run hostRunner) []string {
	if host.BinSHA256 == "" {
		text, err := cliMessages.Text(lang, clitext.HostBinaryUnrecorded, clitext.Params{clitext.ParamHost: host.Name})
		return []string{textOrError(text, err)}
	}
	out, err := capture(ctx, run, runner.BinaryDigestArgv(host.Bin)...)
	if err != nil {
		return nil
	}
	got, err := runner.ParseDigest(out)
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

func textOrError(text string, err error) string {
	if err != nil {
		return err.Error()
	}
	return text
}

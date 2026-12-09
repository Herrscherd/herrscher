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

func warnHostError(out io.Writer, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, err error) {
	logWriteFailure(fmt.Fprintln(warningWriter(out), localizeHostError(messages, cliMessages, lang(), err).Error()))
}

type hostProbe struct {
	pinned  string
	scanned string
	load    *float64
	loadAt  time.Time
	notes   []string
}

func probeHost(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, host state.Host, run hostRunner, running int) hostProbe {
	probe := hostProbe{pinned: host.HostKey}
	note := func(key clitext.Key, params clitext.Params) {
		probe.notes = append(probe.notes, textOrError(cliMessages.Text(lang, key, params)))
	}
	var (
		key       runner.HostKey
		keyErr    error
		digestOut string
		digestErr error
		load      float64
		loadErr   error
	)
	together(
		func() {
			if host.SSH != "" {
				key, keyErr = runner.ScanHostKey(ctx, host.SSH, messages.sshVersion)
			}
		},
		func() {
			if run != nil && host.Bin != "" && host.BinSHA256 != "" {
				digestOut, digestErr = capture(ctx, run, runner.BinaryDigestArgv(host.Bin)...)
			}
		},
		func() {
			if run != nil {
				load, loadErr = measureLoad(ctx, run)
			}
		},
	)
	if host.SSH != "" {
		switch {
		case keyErr != nil:
			probe.notes = append(probe.notes, localizeHostError(messages, cliMessages, lang, keyErr).Error())
		case host.HostKey == "":
			note(clitext.HostKeyUnpinned, clitext.Params{clitext.ParamHost: host.Name, clitext.ParamFingerprint: key.Fingerprint})
		case key.Fingerprint != host.HostKey:
			probe.scanned = key.Fingerprint
			note(clitext.HostKeyChangedNotice, clitext.Params{clitext.ParamHost: host.Name, clitext.ParamPinned: host.HostKey, clitext.ParamFingerprint: key.Fingerprint})
		}
	}
	if run != nil {
		if host.Bin != "" {
			probe.notes = append(probe.notes, binaryNotes(cliMessages, lang, host, digestOut, digestErr)...)
		}
		if loadErr == nil {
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

func (probe hostProbe) apply(host *state.Host) error {
	if probe.scanned != "" && host.HostKey == probe.pinned && probe.scanned != host.HostKey {
		host.KeyChanged = probe.scanned
	}
	if probe.load != nil {
		host.Load, host.LoadAt = probe.load, &probe.loadAt
	}
	return nil
}

func binaryNotes(cliMessages *clitext.Messages, lang i18n.Language, host state.Host, digestOut string, digestErr error) []string {
	if host.BinSHA256 == "" {
		text, err := cliMessages.Text(lang, clitext.HostBinaryUnrecorded, clitext.Params{clitext.ParamHost: host.Name})
		return []string{textOrError(text, err)}
	}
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

func textOrError(text string, err error) string {
	if err != nil {
		return err.Error()
	}
	return text
}

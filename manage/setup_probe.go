package manage

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	probeTimeout    = 20 * time.Second
	probeBodyLimit  = 1 << 16
	redactedSecret  = "[hidden]"
	redactionLength = 6
)

var (
	errNoProbeCommand = localized.CauseError("the check runs no command")
	errNoProbeMessage = localized.CauseError("the check says nothing")
)

type probeState int

const (
	probeIdle probeState = iota
	probeRunning
	probePassed
	probeFailed
)

type probeResult struct {
	params clitext.Params
	key    clitext.Key
	state  probeState
	cause  error
}

func passed(key clitext.Key, params clitext.Params) probeResult {
	return probeResult{state: probePassed, key: key, params: params}
}

func failed(key clitext.Key, params clitext.Params) probeResult {
	return probeResult{state: probeFailed, key: key, params: params}
}

func probeError(err error) probeResult {
	return probeResult{state: probeFailed, key: clitext.SetupProbeFailed, cause: err}
}

type setupCommand struct {
	dir   string
	stdin string
	name  string
	args  []string
	env   []string
	unset []string
}

const processWaitDelay = 5 * time.Second

type commandRunner func(ctx context.Context, cmd setupCommand) ([]byte, error)

func withoutVariables(environ, names []string) []string {
	return slices.DeleteFunc(slices.Clone(environ), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(names, name)
	})
}

func (cmd setupCommand) process(ctx context.Context) *exec.Cmd {
	return exec.CommandContext(ctx, cmd.name, cmd.args...)
}

func execRunner(ctx context.Context, cmd setupCommand) ([]byte, error) {
	proc := cmd.process(ctx)
	proc.Dir = cmd.dir
	proc.WaitDelay = processWaitDelay
	if len(cmd.env) > 0 || len(cmd.unset) > 0 {
		proc.Env = append(withoutVariables(os.Environ(), cmd.unset), cmd.env...)
	}
	if cmd.stdin != "" {
		proc.Stdin = strings.NewReader(cmd.stdin)
	}
	out, err := proc.CombinedOutput()
	if errors.Is(err, exec.ErrWaitDelay) && proc.ProcessState != nil && proc.ProcessState.Success() {
		return out, nil
	}
	return out, err
}

type setupProber struct {
	run    commandRunner
	client *http.Client
}

func liveProber() setupProber {
	return setupProber{run: execRunner, client: host.ThirdPartyHTTPClient(probeTimeout)}
}

type probeRequest struct {
	check         func(context.Context, contracts.SetupProbe) contracts.SetupResult
	values        map[string]string
	secrets       []string
	unset         []string
	loginExpected bool
}

func (prober setupProber) ask(parent context.Context, request probeRequest) probeResult {
	ctx, cancel := context.WithTimeout(parent, probeTimeout)
	defer cancel()
	lent := contracts.SetupProbe{
		Values:  request.values,
		GetJSON: prober.getJSON,
		Command: func(ctx context.Context, stdin string, argv ...string) ([]byte, error) {
			return prober.command(ctx, request.unset, stdin, argv)
		},
	}
	answer := make(chan contracts.SetupResult, 1)
	go func() { answer <- request.check(ctx, lent) }()
	select {
	case result := <-answer:
		return request.result(result)
	case <-ctx.Done():
		return probeError(ctx.Err())
	}
}

func (prober setupProber) command(ctx context.Context, unset []string, stdin string, argv []string) ([]byte, error) {
	if len(argv) == 0 {
		return nil, errNoProbeCommand
	}
	return prober.run(ctx, setupCommand{name: argv[0], args: argv[1:], stdin: stdin, unset: unset})
}

func (request probeRequest) result(result contracts.SetupResult) probeResult {
	if result.Err != nil {
		return probeResult{state: probeFailed, key: clitext.SetupProbeFailed, cause: localized.CauseError(request.redacted(result.Err.Error()))}
	}
	name := clitext.Params{clitext.ParamName: request.redacted(result.Name)}
	switch result.State {
	case contracts.SetupSignedIn:
		return passed(clitext.SetupLoggedIn, name)
	case contracts.SetupSignedOut:
		if request.loginExpected {
			return failed(clitext.SetupLoginUnfinished, nil)
		}
		return failed(clitext.SetupLoggedOut, nil)
	case contracts.SetupKeyEmpty:
		return failed(clitext.SetupKeyEmpty, nil)
	case contracts.SetupKeyAccepted:
		return passed(clitext.SetupKeyAccepted, nil)
	case contracts.SetupKeyRefused:
		return failed(clitext.SetupKeyRefused, nil)
	case contracts.SetupCommandMissing:
		return failed(clitext.SetupCLIMissing, name)
	case contracts.SetupPassed:
		return passed(clitext.ExternalKey(result.Message.Key), request.redactedParams(result.Message.Params))
	case contracts.SetupFailed:
	}
	if result.Message.Key == "" {
		return probeError(errNoProbeMessage)
	}
	return failed(clitext.ExternalKey(result.Message.Key), request.redactedParams(result.Message.Params))
}

func (request probeRequest) redactedParams(params map[string]any) clitext.Params {
	shown := make(clitext.Params, len(params))
	for name, value := range params {
		if text, isText := value.(string); isText {
			value = request.redacted(text)
		}
		shown[name] = value
	}
	return shown
}

func (request probeRequest) redacted(text string) string {
	for _, secret := range request.secrets {
		for _, form := range []string{secret, strings.TrimSpace(secret)} {
			if len(form) < redactionLength {
				continue
			}
			text = strings.ReplaceAll(text, form, redactedSecret)
			text = strings.ReplaceAll(text, url.PathEscape(form), redactedSecret)
			text = strings.ReplaceAll(text, url.QueryEscape(form), redactedSecret)
		}
	}
	return text
}

func (prober setupProber) getJSON(ctx context.Context, endpoint string, header http.Header, into any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return 0, err
	}
	req.Header = header
	resp, err := prober.client.Do(req)
	if err != nil {
		return 0, err
	}
	var decodeErr error
	if resp.StatusCode == http.StatusOK && into != nil {
		decodeErr = json.NewDecoder(io.LimitReader(resp.Body, probeBodyLimit)).Decode(into)
	}
	if err := errors.Join(decodeErr, resp.Body.Close()); err != nil {
		return 0, err
	}
	return resp.StatusCode, nil
}

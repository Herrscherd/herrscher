package drives

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
)

const (
	signInLinkMarker      = "go to the following link: "
	protonPasswordKey     = "PASSWORD"
	protonCodeKey         = "2FA"
	signInLineBytes       = 4 << 10
	operationConfigNew    = "config create"
	operationConfigUpdate = "config update"
	operationAuthorize    = "authorize"
	authorizeConfigSuffix = ".authorize"
	authorizeOutputBytes  = 1 << 20
	pasteStart            = "--->"
	pasteEnd              = "<---End paste"
	configNotLocal        = "config_is_local=false"
	nonInteractive        = "--non-interactive"
	configTokenOption     = "config_token"
	configLocalOption     = "config_is_local"
	configResultVariable  = "RCLONE_RESULT"
	maxConfigSteps        = 32
)

var (
	// ErrNothingObscured reports an rclone obscure that printed nothing.
	ErrNothingObscured = errors.New("rclone obscure printed nothing")
	// ErrNoToken reports an rclone authorize that ended without printing a token.
	ErrNoToken = errors.New("rclone authorize printed no token")
	// ErrConfigRefused reports an rclone configuration step that answered with an error.
	ErrConfigRefused = errors.New("rclone refused the configuration")
	// ErrConfigEndless reports an rclone configuration that kept asking questions past the steps herrscher answers.
	ErrConfigEndless = errors.New("rclone kept asking configuration questions")
)

// ProtonLogin is what a Proton Drive sign in needs: the username, the
// password and, for an account with two factor authentication, the current
// code.
type ProtonLogin struct {
	Username string
	Password string
	Code     string
}

// Claim refuses a name that is already taken. It runs under the exclusive
// lock, right before a remote is created, so a run never writes over, nor
// removes, a remote it did not create.
type Claim func() error

// SignIn connects the remote name of an OAuth kind with no terminal attached,
// in two steps. First rclone authorize runs with no lock held: rclone serves
// the browser callback on 127.0.0.1:53682 itself, each link it asks the
// operator to open is handed to onLink, and the token it prints stays in
// memory. A sign in that fails, reaches the deadline of ctx or is cancelled
// kills rclone and has written nothing. Then, under a short exclusive lock,
// claim is checked and rclone config create writes the remote, the token
// reaching it as RCLONE_RESULT in the environment of one run, never in the
// arguments of a process. A failure there removes the remote this run created.
func (r Rclone) SignIn(ctx context.Context, name string, kind Kind, claim Claim, onLink func(string)) error {
	token, err := r.authorize(ctx, kind, onLink)
	if err != nil {
		return err
	}
	release, err := r.exclusive(ctx)
	if err != nil {
		return err
	}
	defer release()
	if err := claim(); err != nil {
		return err
	}
	if err := r.lockHeld().createAuthorized(ctx, name, kind, token); err != nil {
		return errors.Join(err, r.deleteHeld(context.WithoutCancel(ctx), name))
	}
	return nil
}

func (r Rclone) authorize(ctx context.Context, kind Kind, onLink func(string)) (string, error) {
	scratch := r
	scratch.config = r.config + authorizeConfigSuffix
	cmd := scratch.prepare(ctx, []string{"authorize", kind.RcloneType(), "--auth-no-open-browser"})
	watcher := &linkWatcher{onLink: onLink}
	out := &tailBuffer{limit: authorizeOutputBytes}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(nil), out, watcher
	if runErr := cmd.Run(); runErr != nil {
		return "", rcloneFailure(operationAuthorize, runErr, watcher.lastQuietLine())
	}
	return pastedToken(out.String())
}

func pastedToken(output string) (string, error) {
	_, after, found := strings.Cut(output, pasteStart)
	if !found {
		return "", ErrNoToken
	}
	token, _, found := strings.Cut(after, pasteEnd)
	token = strings.TrimSpace(token)
	if !found || token == "" {
		return "", ErrNoToken
	}
	return token, nil
}

type configStep struct {
	State  string       `json:"State"`
	Option *configAsked `json:"Option"`
	Error  string       `json:"Error"`
}

type configAsked struct {
	Name    string `json:"Name"`
	Default any    `json:"Default"`
}

func (r Rclone) createAuthorized(ctx context.Context, name string, kind Kind, token string) error {
	args := append(append([]string{askPasswordOff, rcloneConfigCmd, rcloneCreateCmd, name, kind.RcloneType()}, OAuthParams(kind)...), configNotLocal, nonInteractive)
	step, err := r.configStep(ctx, operationConfigNew, args, "")
	for range maxConfigSteps {
		if err != nil {
			return err
		}
		if step.State == "" {
			return stepFailure(step)
		}
		if step.Option == nil {
			if failure := stepFailure(step); failure != nil {
				return failure
			}
		}
		step, err = r.configStep(ctx, operationConfigUpdate, []string{askPasswordOff, rcloneConfigCmd, "update", name, "--continue", "--state", step.State}, configAnswer(step, token))
	}
	return ErrConfigEndless
}

func stepFailure(step configStep) error {
	if step.Error == "" {
		return nil
	}
	return &RcloneError{Op: operationConfigUpdate, Detail: lastLine(step.Error), Cause: ErrConfigRefused}
}

func configAnswer(step configStep, token string) string {
	if step.Option == nil {
		return ""
	}
	switch step.Option.Name {
	case configTokenOption:
		return token
	case configLocalOption:
		return "false"
	}
	if step.Option.Default == nil {
		return ""
	}
	return fmt.Sprint(step.Option.Default)
}

func (r Rclone) configStep(ctx context.Context, operation string, args []string, answer string) (configStep, error) {
	runner := r
	if answer != "" {
		runner = r.With([]string{configResultVariable + "=" + answer})
	}
	cmd := runner.prepare(ctx, args)
	out := &tailBuffer{limit: authorizeOutputBytes}
	errOut := &tailBuffer{limit: stderrBytes}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(nil), out, errOut
	if runErr := cmd.Run(); runErr != nil {
		return configStep{}, rcloneFailure(operation, runErr, errOut.String())
	}
	var step configStep
	if err := json.Unmarshal(out.Bytes(), &step); err != nil {
		return configStep{}, &RcloneError{Op: operation, Cause: err}
	}
	return step, nil
}

// CreateProtonRemote creates a Proton Drive remote and signs in once, under
// the exclusive lock, after claim. rclone config create records the username,
// then one stat of the root signs in with the password, obscured by rclone
// obscure, and the code, both in the environment of that run alone, and
// rclone keeps the session it gets in the configuration. Neither the password
// nor the code is ever in the arguments of a process, and herrscher writes
// neither. A sign in that fails removes the remote this run created.
func (r Rclone) CreateProtonRemote(ctx context.Context, name string, login ProtonLogin, claim Claim) error {
	if !safeSettingValue(login.Username) {
		return &BadSettingError{Setting: "username"}
	}
	obscured, err := r.obscure(ctx, login.Password)
	if err != nil {
		return err
	}
	release, err := r.exclusive(ctx)
	if err != nil {
		return err
	}
	defer release()
	if err := claim(); err != nil {
		return err
	}
	held := r.lockHeld()
	createErr := held.runQuiet(ctx, operationConfigNew, []string{askPasswordOff, rcloneConfigCmd, rcloneCreateCmd, name, protonRcloneType, "username=" + login.Username})
	if createErr == nil {
		_, createErr = held.With(protonEnvironment(name, obscured, login.Code)).Stat(ctx, name+":")
	}
	if createErr != nil {
		return errors.Join(createErr, r.deleteHeld(context.WithoutCancel(ctx), name))
	}
	return nil
}

func protonEnvironment(name, obscuredPassword, code string) []string {
	prefix := remoteEnvPrefix + strings.ToUpper(name) + "_"
	env := []string{prefix + protonPasswordKey + "=" + obscuredPassword}
	if code != "" {
		env = append(env, prefix+protonCodeKey+"="+code)
	}
	return env
}

func (r Rclone) obscure(ctx context.Context, secret string) (string, error) {
	cmd := r.prepare(ctx, []string{"obscure", "-"})
	out := &tailBuffer{limit: versionOutputBytes}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(secret), out, io.Discard
	if err := cmd.Run(); err != nil {
		return "", rcloneFailure("obscure", err, "")
	}
	obscured := strings.TrimSpace(out.String())
	if obscured == "" {
		return "", ErrNothingObscured
	}
	return obscured, nil
}

type linkWatcher struct {
	mu      sync.Mutex
	onLink  func(string)
	partial []byte
	quiet   string
}

func (w *linkWatcher) Write(chunk []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.partial = append(w.partial, chunk...)
	for {
		end := bytes.IndexByte(w.partial, '\n')
		if end < 0 {
			break
		}
		w.see(string(w.partial[:end]))
		w.partial = w.partial[end+1:]
	}
	if len(w.partial) > signInLineBytes {
		w.partial = w.partial[:0]
	}
	return len(chunk), nil
}

func (w *linkWatcher) see(line string) {
	if _, link, found := strings.Cut(line, signInLinkMarker); found {
		if link = strings.TrimSpace(link); link != "" && w.onLink != nil {
			w.onLink(link)
		}
		return
	}
	if strings.TrimSpace(line) != "" && !strings.Contains(line, "://") {
		w.quiet = line
	}
}

func (w *linkWatcher) lastQuietLine() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.quiet
}

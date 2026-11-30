package drives

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
)

const (
	signInLinkMarker   = "go to the following link: "
	authNoBrowser      = "config_auth_no_browser=true"
	protonPasswordKey  = "PASSWORD"
	protonCodeKey      = "2FA"
	signInLineBytes    = 4 << 10
	operationConfigNew = "config create"
)

// ErrNothingObscured reports an rclone obscure that printed nothing.
var ErrNothingObscured = errors.New("rclone obscure printed nothing")

// ProtonLogin is what a Proton Drive sign in needs: the username, the
// password and, for an account with two factor authentication, the current
// code.
type ProtonLogin struct {
	Username string
	Password string
	Code     string
}

// SignIn creates the remote name of an OAuth kind with no terminal attached:
// rclone serves the browser callback on 127.0.0.1:53682 itself and writes the
// token into the configuration, so the token never passes through herrscher.
// Each link rclone asks the operator to open is handed to onLink. A sign in
// that fails, reaches the deadline of ctx or is cancelled kills rclone and
// removes what rclone wrote of the remote, all under the exclusive lock.
func (r Rclone) SignIn(ctx context.Context, name string, kind Kind, onLink func(string)) error {
	release, err := r.exclusive(ctx)
	if err != nil {
		return err
	}
	defer release()
	args := append(append([]string{rcloneConfigCmd, rcloneCreateCmd, name, kind.RcloneType()}, OAuthParams(kind)...), authNoBrowser)
	cmd := r.prepare(ctx, args)
	watcher := &linkWatcher{onLink: onLink}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(nil), io.Discard, watcher
	if runErr := cmd.Run(); runErr != nil {
		failure := rcloneFailure(operationConfigNew, runErr, watcher.lastQuietLine())
		return errors.Join(failure, r.deleteHeld(context.WithoutCancel(ctx), name))
	}
	return nil
}

// CreateProtonRemote creates a Proton Drive remote and signs in once, under
// the exclusive lock. rclone config create records the username, then one
// stat of the root signs in with the password, obscured by rclone obscure, and
// the code, both in the environment of that run alone, and rclone keeps the
// session it gets in the configuration. Neither the password nor the code is
// ever in the arguments of a process, and herrscher writes neither. A sign in
// that fails removes the remote.
func (r Rclone) CreateProtonRemote(ctx context.Context, name string, login ProtonLogin) error {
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
	createErr := r.runQuiet(ctx, operationConfigNew, []string{askPasswordOff, rcloneConfigCmd, rcloneCreateCmd, name, protonRcloneType, "username=" + login.Username})
	if createErr == nil {
		_, createErr = r.WithoutConfig().With(protonEnvironment(name, obscured, login.Code)).Stat(ctx, name+":")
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

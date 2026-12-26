package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	paramProfile    = "profile"
	paramFresh      = "fresh"
	freshMarker     = "fresh"
	nativeChoice    = contracts.NativeProfile
	noProfileChoice = ""
)

var (
	errConversationAccount = localized.NewSentinel(clitext.HostFaultConversationAccount, "the session has a conversation under another account: rerun with fresh to start a new conversation, or cancel")
	errBackendCLIMissing   = localized.NewSentinel(clitext.HostFaultBackendCLIMissing, "the backend command of the session is not installed on this machine: install it, then retry")
	errRemoteProfileAbsent = localized.NewSentinel(clitext.HostFaultRemoteProfileAbsent, "the account is not set up on the other machine: create it there and sign in, then retry")
	errAccountDisconnected = localized.NewSentinel(clitext.HostFaultAccountDisconnected, "the vendor CLI of this machine says the account is not connected")
	errRemoteAccount       = localized.NewSentinel(clitext.HostFaultRemoteAccount, "the other machine did not complete the account change, so the session is unchanged: check that the host is reachable and that its herrscher is installed, then retry")
	errAccountSavedRestart = localized.NewSentinel(clitext.HostFaultAccountSavedRestart, "the account is already recorded, but the bridge did not restart: rerun the same command to retry the restart")
	errAccountBadValue     = localized.NewSentinel(clitext.HostFaultAccountBadValue, "the account name is not a plain name: choose another account")
)

const (
	accountCarryTimeout   = 2 * time.Minute
	accountUncarryTimeout = 30 * time.Second
)

type accountBounds struct {
	check   time.Duration
	carry   time.Duration
	uncarry time.Duration
}

func defaultAccountBounds() accountBounds {
	return accountBounds{check: launch.AccountCheckTimeout, carry: accountCarryTimeout, uncarry: accountUncarryTimeout}
}

type turnClaim func(name string) (release func(), ok bool)

type accountEnd interface {
	check(ctx context.Context, profile string) error
	carry(ctx context.Context, from, target, token, copyToken string) (string, error)
	uncarry(ctx context.Context, profile, token string) error
}

type accountEndOf func(sess state.Session) (accountEnd, error)

type localAccounts struct {
	messages *clitext.Messages
	vendor   string
	dir      string
}

func (l localAccounts) check(_ context.Context, profile string) error {
	return validateProfileChoice(l.messages, l.vendor, profile)
}

func (l localAccounts) carry(_ context.Context, from, destination, token, copyToken string) (string, error) {
	source, err := conversationStoreOf(l.messages, l.vendor, from)
	if err != nil {
		return "", err
	}
	target, err := conversationStoreOf(l.messages, l.vendor, destination)
	if err != nil {
		return "", err
	}
	carried, err := conversation.CarryCurrent(source, target, l.dir, token, copyToken)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errConversationAccount, err)
	}
	return carried, nil
}

func (l localAccounts) uncarry(_ context.Context, profile, token string) error {
	target, err := conversationStoreOf(l.messages, l.vendor, profile)
	if err != nil {
		return err
	}
	return target.Discard(l.dir, token)
}

type remoteAccounts struct {
	host   string
	remote sessionmove.RemoteWorktree
	bounds accountBounds
}

func newRemoteAccounts(host string, remote sessionmove.RemoteWorktree) remoteAccounts {
	return remoteAccounts{host: host, remote: remote, bounds: defaultAccountBounds()}
}

func (r remoteAccounts) check(ctx context.Context, profile string) error {
	if _, err := contracts.ParseProfileName(profile); err != nil {
		return errAccountBadValue
	}
	ctx, cancel := context.WithTimeout(ctx, r.bounds.check)
	defer cancel()
	err := r.remote.CheckProfile(ctx, profile)
	if errors.Is(err, sessionmove.ErrProfileUnavailable) {
		return &hostAccountError{Vendor: r.remote.Backend, Name: profile, Host: r.host}
	}
	return remoteAccountFault(err)
}

func (r remoteAccounts) carry(ctx context.Context, from, target, token, copyToken string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.bounds.carry)
	defer cancel()
	carried, err := r.remote.CarryProfile(ctx, from, target, token, copyToken)
	return carried, remoteAccountFault(err)
}

func (r remoteAccounts) uncarry(ctx context.Context, profile, token string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), r.bounds.uncarry)
	defer cancel()
	return remoteAccountFault(r.remote.UncarryProfile(ctx, profile, token))
}

func remoteAccountFault(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, sessionmove.ErrProfileUnavailable):
		return errRemoteProfileAbsent
	case errors.Is(err, sessionmove.ErrBadValue):
		return errAccountBadValue
	case errors.Is(err, conversation.ErrUnsupported):
		return fmt.Errorf("%w: %w", errConversationAccount, err)
	}
	return fmt.Errorf("%w: %w", errRemoteAccount, err)
}

func sessionSetAccountLeaf(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State, sessions *sessionTable, ends accountEndOf) contracts.LeafNode {
	return contracts.Leaf(name("set-account"), contracts.EffectAdmin, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(setSessionAccount(ctx, messages, lang(), store, sessions.ClaimTurnSlot, ends, input.Get(paramName), input.Get(paramProfile), input.Get(paramFresh) == freshMarker))
	}).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramProfile, clitext.CmdParamSessionSetAccountProfile, false).
		Param(paramFresh, clitext.CmdParamSessionSetAccountFresh, false)
}

func findSession(store *state.State, name string) (state.Session, bool) {
	sessions := store.SnapshotSessions()
	for index := range sessions {
		if sessions[index].Name == name {
			return sessions[index], true
		}
	}
	return state.Session{}, false
}

func listSessionAccounts(messages *clitext.Messages, lang i18n.Language, store *state.State, name string) (string, error) {
	sess, ok := findSession(store, name)
	if !ok {
		return "", &NotFoundError{Kind: kindSession, Name: name}
	}
	text := messages.For(lang)
	if !usesLocalAccounts(&sess) {
		return text.Text(clitext.SessionAccountsOfHost, clitext.Params{clitext.ParamHost: sess.Host, clitext.ParamAccount: accountlist.Label(text, sess.Account)}), nil
	}
	root, err := accountRoot(messages, BackendRequest{})
	if err != nil {
		return "", err
	}
	profiles, err := accounts.Store{Root: root}.List()
	if err != nil {
		return "", err
	}
	lines := []string{sess.Vendor + ": " + text.Text(clitext.AccountNativeLabel, nil)}
	for _, profile := range profiles {
		if profile.Vendor != sess.Vendor {
			continue
		}
		lines = append(lines, profileLine(text, profile, sess.Account))
	}
	return strings.Join(lines, "\n"), nil
}

func profileLine(text *clitext.Translator, profile accounts.Profile, chosen string) string {
	line := profile.Name
	if profile.Default {
		line += " " + text.Text(clitext.DefaultMarker, nil)
	}
	if chosen == profile.Name {
		line += " " + text.Text(clitext.SessionAccountThis, nil)
	}
	return line
}

func requireBackendCLI(sess state.Session) error {
	if sess.Host != "" {
		return nil
	}
	binary := commandBinary(commandWords(sess.Cmd))
	if binary == "" {
		return nil
	}
	if _, err := exec.LookPath(backendPath(seedBackendDir(sess), binary)); err != nil {
		return errBackendCLIMissing
	}
	return nil
}

func backendPath(dir, binary string) string {
	if dir == "" || filepath.IsAbs(binary) || !strings.ContainsRune(binary, filepath.Separator) {
		return binary
	}
	return filepath.Join(dir, binary)
}

func setSessionAccount(ctx context.Context, messages *clitext.Messages, lang i18n.Language, store *state.State, claim turnClaim, ends accountEndOf, name, profile string, fresh bool) (string, error) {
	release, ok := claim(name)
	if !ok {
		return "", fmt.Errorf("%s: %w", name, lifecycle.ErrInTurn)
	}
	defer release()
	sess, ok := findSession(store, name)
	if !ok {
		return "", &NotFoundError{Kind: kindSession, Name: name}
	}
	stored := strings.TrimSpace(profile)
	end, err := ends(sess)
	if err != nil {
		return "", err
	}
	if err := checkAccountChoice(ctx, end, stored); err != nil {
		return "", err
	}
	if err := requireBackendCLI(sess); err != nil {
		return "", err
	}
	if err := changeAccount(ctx, store, end, sess, stored, fresh); err != nil {
		return "", err
	}
	return accountChangeNotice(messages, lang, name, stored, fresh), nil
}

func checkAccountChoice(ctx context.Context, end accountEnd, profile string) error {
	if profile == noProfileChoice || profile == nativeChoice {
		return nil
	}
	return end.check(ctx, profile)
}

func changeAccount(ctx context.Context, store *state.State, end accountEnd, sess state.Session, stored string, fresh bool) error {
	if accountChangeCarries(sess, stored, fresh) {
		if err := carryAccount(ctx, store, end, sess, stored); err != nil {
			return err
		}
	} else if err := recordAccount(store, sess, stored, fresh); err != nil {
		return err
	}
	return restartAccountBridge(ctx, sess.Name)
}

func recordAccount(store *state.State, sess state.Session, stored string, fresh bool) error {
	found, err := store.SetAccount(sess.Name, state.AccountRecordOf(sess), stored, fresh)
	if err != nil {
		return err
	}
	if !found {
		return &NotFoundError{Kind: kindSession, Name: sess.Name}
	}
	return nil
}

func restartAccountBridge(ctx context.Context, name string) error {
	restarter, ok := restarterFrom(ctx)
	if !ok {
		return nil
	}
	if err := restarter.RestartBridge(name); err != nil {
		return fmt.Errorf("%s: %w: %w", name, errAccountSavedRestart, err)
	}
	return nil
}

func accountChangeNotice(messages *clitext.Messages, lang i18n.Language, name, profile string, fresh bool) string {
	text := messages.For(lang)
	var key clitext.Key = clitext.SessionAccountNotice
	if fresh {
		key = clitext.SessionAccountNoticeFresh
	}
	return text.Text(key, clitext.Params{clitext.ParamName: name, clitext.ParamAccount: accountlist.Label(text, profile)})
}

func accountChangeCarries(sess state.Session, profile string, fresh bool) bool {
	return !fresh && sess.ResumeToken != "" && sess.Account != profile
}

func carryAccount(ctx context.Context, store *state.State, end accountEnd, sess state.Session, profile string) error {
	copyToken, err := conversation.NewToken()
	if err != nil {
		return err
	}
	carried, err := end.carry(ctx, sess.Account, profile, sess.ResumeToken, copyToken)
	if errors.Is(err, conversation.ErrTokenTaken) {
		return fmt.Errorf("%s: %w", sess.Name, err)
	}
	if err != nil {
		return errors.Join(fmt.Errorf("%s: %w", sess.Name, err), end.uncarry(ctx, profile, copyToken))
	}
	found, err := store.SetAccountCarried(sess.Name, state.AccountRecordOf(sess), profile, carried)
	if err == nil && !found {
		err = &NotFoundError{Kind: kindSession, Name: sess.Name}
	}
	if err != nil {
		return errors.Join(err, end.uncarry(ctx, profile, copyToken))
	}
	return nil
}

func conversationStoreOf(messages *clitext.Messages, vendor, account string) (conversation.Store, error) {
	accountsStore, err := accountStore(messages, BackendRequest{})
	if err != nil {
		return conversation.Store{}, err
	}
	_, profileDir, err := accountsStore.Resolve(account, vendor)
	if err != nil {
		return conversation.Store{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return conversation.Store{}, messages.CausedFailure(i18n.English, err, clitext.AccountHome, nil)
	}
	return conversation.Store{Backend: vendor, Home: home, Profile: profileDir}, nil
}

func validateProfileChoice(messages *clitext.Messages, vendor, profile string) error {
	root, err := accountRoot(messages, BackendRequest{})
	if err != nil {
		return err
	}
	_, _, resolveErr := accounts.Store{Root: root}.Resolve(profile, vendor)
	return resolveErr
}

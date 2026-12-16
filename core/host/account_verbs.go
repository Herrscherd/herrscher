package host

import (
	"context"
	"fmt"
	"strings"

	"github.com/Herrscherd/herrscher/core/cli"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declare"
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

var errConversationAccount = localized.NewSentinel(clitext.HostFaultConversationAccount, "the session has a conversation under another account: rerun with fresh to start a new conversation, or cancel")

func sessionAccountsVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return declare.Cmd(contracts.New(nsSession, "accounts").Reads().
		Help(clitext.CmdHelpSessionAccounts).
		Param(paramName, clitext.CmdParamSessionName, true).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(listSessionAccounts(messages, cliMessages, lang(), store, input.Get(paramName)))
		}))
}

func sessionSetAccountVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return declare.Cmd(contracts.New(nsSession, "set-account").
		Access(nsSession, contracts.LevelAdmin).
		Help(clitext.CmdHelpSessionSetAccount).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramProfile, clitext.CmdParamSessionSetAccountProfile, false).
		Param(paramFresh, clitext.CmdParamSessionSetAccountFresh, false).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(setSessionAccount(messages, cliMessages, lang(), store, input.Get(paramName), input.Get(paramProfile), input.Get(paramFresh) == freshMarker))
		}))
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

func listSessionAccounts(messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, name string) (string, error) {
	sess, ok := findSession(store, name)
	if !ok {
		return "", &NotFoundError{Kind: kindSession, Name: name}
	}
	root, err := accountRoot(messages, BackendRequest{})
	if err != nil {
		return "", err
	}
	profiles, err := accounts.Store{Root: root}.List()
	if err != nil {
		return "", err
	}
	text := replyText(cliMessages, lang)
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

func setSessionAccount(messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, name, profile string, fresh bool) (string, error) {
	sess, ok := findSession(store, name)
	if !ok {
		return "", &NotFoundError{Kind: kindSession, Name: name}
	}
	stored := strings.TrimSpace(profile)
	if err := validateProfileChoice(messages, sess.Vendor, stored); err != nil {
		return "", err
	}
	if accountChangeBlocked(sess, stored, fresh) {
		return "", fmt.Errorf("%s: %w", name, errConversationAccount)
	}
	found, err := store.SetAccount(name, stored, fresh)
	if err != nil {
		return "", err
	}
	if !found {
		return "", &NotFoundError{Kind: kindSession, Name: name}
	}
	return accountChangeNotice(cliMessages, lang, name, stored, fresh), nil
}

func accountChangeNotice(cliMessages *clitext.Messages, lang i18n.Language, name, profile string, fresh bool) string {
	text := replyText(cliMessages, lang)
	var key clitext.Key = clitext.SessionAccountNotice
	if fresh {
		key = clitext.SessionAccountNoticeFresh
	}
	return text.Text(key, clitext.Params{clitext.ParamName: name, clitext.ParamAccount: accountLabel(text, profile)})
}

func accountLabel(text *clitext.Translator, profile string) string {
	switch profile {
	case noProfileChoice:
		return text.Text(clitext.SessionAccountVendorDefault, nil)
	case nativeChoice:
		return text.Text(clitext.SessionAccountNative, nil)
	}
	return profile
}

func accountChangeBlocked(sess state.Session, profile string, fresh bool) bool {
	return !fresh && sess.ResumeToken != "" && sess.Account != profile
}

func validateProfileChoice(messages *hostMessages, vendor, profile string) error {
	if profile == noProfileChoice || profile == nativeChoice {
		return nil
	}
	root, err := accountRoot(messages, BackendRequest{})
	if err != nil {
		return err
	}
	_, _, resolveErr := accounts.Store{Root: root}.Resolve(profile, vendor)
	return resolveErr
}

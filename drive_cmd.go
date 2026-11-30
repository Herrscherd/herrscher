package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/drives"
	"github.com/Herrscherd/herrscher/core/host"
)

const (
	driveVerb       = "drive"
	driveSubAdd     = "add"
	driveFlagTo     = "--to"
	driveFlagFrom   = "--from"
	driveKeyEnvFlag = "--secret-env"
	driveConfigMode = 0o600
)

var (
	errDriveUsage         = errors.New("drive usage")
	errDriveSecretMissing = errors.New("no secret access key")
	errDriveAccount       = errors.New("an r2 drive needs --account")
	errDriveAccessKey     = errors.New("a key drive needs --access-key")
	errDriveUsername      = errors.New("a proton drive needs --username")
)

type driveAddRequest struct {
	name      drives.Name
	kind      drives.Kind
	folders   []string
	access    drives.Access
	accessKey string
	secretEnv string
	region    string
	endpoint  string
	provider  string
	account   string
	username  string
	codeEnv   string
}

func runDrive(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	inSession := os.Getenv(host.SessionCommandSocketVar) != ""
	if len(args) > 0 && args[0] == driveSubAdd && !inSession {
		return runDriveAdd(ctx, messages, args[1:])
	}
	if !inSession {
		args = absoluteLocalPaths(args)
	}
	return runForwarded(ctx, layout, messages, hostMessages, driveVerb, args)
}

func absoluteLocalPaths(args []string) []string {
	out := make([]string, 0, len(args))
	for index := 0; index < len(args); index++ {
		token := args[index]
		name, value, inline := strings.Cut(token, "=")
		if name != driveFlagTo && name != driveFlagFrom {
			out = append(out, token)
			continue
		}
		if !inline {
			if index+1 >= len(args) {
				out = append(out, token)
				continue
			}
			index++
			value = args[index]
		}
		out = append(out, name+"="+absoluteOf(value))
	}
	return out
}

func absoluteOf(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

func driveUsage(messages *clitext.Messages, lang i18n.Language) error {
	return renderError(messages, lang, errDriveUsage, clitext.DriveUsage, clitext.Params{clitext.ParamKind: strings.Join(drives.KindNames(), "|")})
}

func parseDriveAdd(messages *clitext.Messages, lang i18n.Language, args []string) (driveAddRequest, error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return driveAddRequest{}, driveUsage(messages, lang)
	}
	flags := flag.NewFlagSet(driveVerb+" "+driveSubAdd, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	kind := flags.String("kind", "", "")
	folders := flags.String("folders", "", "")
	agents := flags.String("agents", "none", "")
	request := driveAddRequest{}
	flags.StringVar(&request.accessKey, "access-key", "", "")
	flags.StringVar(&request.secretEnv, "secret-env", "", "")
	flags.StringVar(&request.region, "region", "", "")
	flags.StringVar(&request.endpoint, "endpoint", "", "")
	flags.StringVar(&request.provider, "provider", "", "")
	flags.StringVar(&request.account, "account", "", "")
	flags.StringVar(&request.username, "username", "", "")
	flags.StringVar(&request.codeEnv, "code-env", "", "")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() > 0 {
		return driveAddRequest{}, driveUsage(messages, lang)
	}
	var err error
	if request.name, err = drives.ParseName(args[0]); err != nil {
		return driveAddRequest{}, err
	}
	if request.kind, err = drives.ParseKind(*kind); err != nil {
		return driveAddRequest{}, err
	}
	if request.access, err = drives.ParseAccess(*agents); err != nil {
		return driveAddRequest{}, err
	}
	if request.folders, err = drives.ParseFolders(*folders); err != nil {
		return driveAddRequest{}, err
	}
	return request, nil
}

func runDriveAdd(ctx context.Context, messages *clitext.Messages, args []string) error {
	lang := clitext.ClientLanguage()
	request, err := parseDriveAdd(messages, lang, args)
	if err != nil {
		return err
	}
	catalog := drives.Open(host.DrivesDir(host.DefaultStatePath()))
	if err := catalog.Free(request.name); err != nil {
		return err
	}
	drive := drives.Drive{Name: request.name.String(), Kind: request.kind, Folders: request.folders, Default: request.access}
	if err := connectDrive(ctx, messages, lang, catalog, request, drive); err != nil {
		return err
	}
	return writeText(os.Stdout, messages.For(lang), clitext.DriveAdded, clitext.Params{clitext.ParamDrive: drive.Name, clitext.ParamKind: drive.Kind.String(), clitext.ParamAccess: drive.Default.String()})
}

func connectDrive(ctx context.Context, messages *clitext.Messages, lang i18n.Language, catalog drives.Catalog, request driveAddRequest, drive drives.Drive) error {
	switch {
	case request.kind.SignsInWithOAuth():
		if err := writeText(os.Stdout, messages.For(lang), clitext.DriveSignInStarting, clitext.Params{clitext.ParamKind: request.kind.String()}); err != nil {
			return err
		}
		terminal := drives.Terminal{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}
		return recordSignedIn(ctx, catalog, drive, func(rclone drives.Rclone) error {
			return rclone.CreateRemote(ctx, drive.Name, request.kind.RcloneType(), drives.OAuthParams(request.kind), terminal, func() error { return catalog.Free(request.name) })
		})
	case request.kind == drives.KindProton:
		login, err := protonLogin(messages, lang, request)
		if err != nil {
			return err
		}
		return recordSignedIn(ctx, catalog, drive, func(rclone drives.Rclone) error {
			return rclone.CreateProtonRemote(ctx, drive.Name, login, func() error { return catalog.Free(request.name) })
		})
	}
	remote, err := keyRemote(messages, lang, request)
	if err != nil {
		return err
	}
	return catalog.AddKeyDrive(ctx, drive, remote)
}

func recordSignedIn(ctx context.Context, catalog drives.Catalog, drive drives.Drive, signIn func(drives.Rclone) error) error {
	rclone := host.DriveRclone(catalog)
	if err := signIn(rclone); err != nil {
		return err
	}
	if err := os.Chmod(catalog.RcloneConfig(), driveConfigMode); err != nil {
		return err
	}
	if err := catalog.Add(ctx, drive); err != nil {
		return errors.Join(err, rclone.DeleteRemote(context.WithoutCancel(ctx), drive.Name))
	}
	return nil
}

func protonLogin(messages *clitext.Messages, lang i18n.Language, request driveAddRequest) (drives.ProtonLogin, error) {
	if request.username == "" {
		return drives.ProtonLogin{}, renderError(messages, lang, errDriveUsername, clitext.DriveUsernameMissing, nil)
	}
	password, err := driveSecret(messages, lang, request.secretEnv, clitext.DriveProtonPrompt)
	if err != nil {
		return drives.ProtonLogin{}, err
	}
	code, err := driveCode(messages, lang, request.codeEnv)
	if err != nil {
		return drives.ProtonLogin{}, err
	}
	return drives.ProtonLogin{Username: request.username, Password: password, Code: code}, nil
}

func keyRemote(messages *clitext.Messages, lang i18n.Language, request driveAddRequest) (drives.KeyRemote, error) {
	if request.accessKey == "" {
		return drives.KeyRemote{}, renderError(messages, lang, errDriveAccessKey, clitext.DriveAccessKeyMissing, nil)
	}
	remote := drives.KeyRemote{Kind: request.kind, Provider: request.provider, AccessKeyID: request.accessKey, Region: request.region, Endpoint: request.endpoint}
	if request.kind == drives.KindR2 {
		if request.account == "" {
			return drives.KeyRemote{}, renderError(messages, lang, errDriveAccount, clitext.DriveAccountRequired, nil)
		}
		remote.Endpoint = drives.R2Endpoint(request.account)
	}
	secret, err := driveSecret(messages, lang, request.secretEnv, clitext.DriveSecretPrompt)
	if err != nil {
		return drives.KeyRemote{}, err
	}
	remote.Secret = secret
	return remote, nil
}

func driveSecret(messages *clitext.Messages, lang i18n.Language, secretEnv string, prompt clitext.Key) (string, error) {
	if secretEnv != "" {
		if value := strings.TrimSpace(os.Getenv(secretEnv)); value != "" {
			return value, nil
		}
		return "", renderError(messages, lang, errDriveSecretMissing, clitext.DriveSecretMissing, clitext.Params{clitext.ParamName: secretEnv})
	}
	secret, typed, err := typedWithoutEcho(messages, lang, prompt)
	if err != nil {
		return "", err
	}
	if !typed || secret == "" {
		return "", renderError(messages, lang, errDriveSecretMissing, clitext.DriveSecretMissing, clitext.Params{clitext.ParamName: driveKeyEnvFlag})
	}
	return secret, nil
}

func driveCode(messages *clitext.Messages, lang i18n.Language, codeEnv string) (string, error) {
	if codeEnv != "" {
		if value := strings.TrimSpace(os.Getenv(codeEnv)); value != "" {
			return value, nil
		}
		return "", renderError(messages, lang, errDriveSecretMissing, clitext.DriveSecretMissing, clitext.Params{clitext.ParamName: codeEnv})
	}
	code, _, err := typedWithoutEcho(messages, lang, clitext.DriveCodePrompt)
	return code, err
}

func typedWithoutEcho(messages *clitext.Messages, lang i18n.Language, prompt clitext.Key) (string, bool, error) {
	stdin := int(os.Stdin.Fd())
	if !term.IsTerminal(stdin) {
		return "", false, nil
	}
	if err := emitf(os.Stderr, "%s", messages.For(lang).Text(prompt, nil)); err != nil {
		return "", false, err
	}
	typed, readErr := term.ReadPassword(stdin)
	if err := errors.Join(readErr, emitf(os.Stderr, "\n")); err != nil {
		return "", false, err
	}
	return strings.TrimSpace(string(typed)), true, nil
}

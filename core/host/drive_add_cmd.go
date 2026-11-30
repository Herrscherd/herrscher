package host

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/drives"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const (
	verbDriveAdd             = "drive add"
	paramDriveKind           = "kind"
	paramDriveFolders        = "folders"
	paramDriveAgents         = "agents"
	paramDriveAccessKey      = "access-key"
	paramDriveRegion         = "region"
	paramDriveEndpoint       = "endpoint"
	paramDriveProvider       = "provider"
	paramDriveAccount        = "account"
	paramDriveUsername       = "username"
	paramGlobalJSON          = "json"
	driveSignInWait          = 10 * time.Minute
	operatorWithdrawWait     = 30 * time.Second
	plainDriveAddPunctuation = "._/:@+=-"
	driveConfigFileMode      = 0o600
	noticeDriveSignIn        = "selftools.drive_sign_in"
	noticeDriveAddRequest    = "selftools.drive_add_requested"
	noticeDriveLinkStays     = "selftools.drive_sign_in_link_stays"
	noticeParamDrive         = "Drive"
	noticeParamKind          = "Kind"
	noticeParamLink          = "Link"
	noticeParamCommand       = "Command"
)

var (
	errDriveAddOutside    = errors.New("drive add from the daemon is how a session asks the operator for a drive; from a terminal, run `herrscher drive add`")
	errDriveAddParameter  = errors.New("drive add takes a name, --kind, --folders, --agents and, for s3 or r2, --access-key, --region, --endpoint, --provider and --account, or --username for proton; never a secret, which the operator types in a terminal")
	errDriveAddKind       = errors.New("drive add needs --kind")
	errDriveAddValue      = errors.New("a drive add setting holds a character other than ASCII letters, digits and . _ / : @ + = -")
	errDriveAddFolder     = errors.New("a drive add folder holds a backquote")
	errDriveSignInBusy    = errors.New("another drive sign in is waiting for the operator: try again once it ends")
	errDriveSignInLate    = errors.New("the operator did not sign in before the deadline, so nothing was connected")
	errDriveSignInNowhere = errors.New("none of the session's gateways can post a message that no session reads, so the sign in link has nowhere safe to go: connect the drive from a terminal with `herrscher drive add`")
)

type driveAddRequest struct {
	name     drives.Name
	kind     drives.Kind
	folders  []string
	access   drives.Access
	settings []driveAddSetting
}

type driveAddSetting struct {
	flag  string
	value string
}

func driveAddSettingFlags() []string {
	return []string{paramDriveAccessKey, paramDriveRegion, paramDriveEndpoint, paramDriveProvider, paramDriveAccount, paramDriveUsername}
}

func driveAddDeclared() []string {
	return append([]string{paramName, paramDriveKind, paramDriveFolders, paramDriveAgents, paramGlobalJSON}, driveAddSettingFlags()...)
}

func (d driveVerbs) addCommand() contracts.Cmd {
	builder := contracts.New(nsDrive, "add").Help(clitext.CmdHelpDriveAdd).
		ValueParam(paramName, clitext.CmdParamDriveNew, false).
		ValueParam(paramDriveKind, clitext.CmdParamDriveKind, false).
		ValueParam(paramDriveFolders, clitext.CmdParamDriveFolders, false).
		ValueParam(paramDriveAgents, clitext.CmdParamDriveAgents, false)
	for _, flag := range driveAddSettingFlags() {
		builder = builder.ValueParam(flag, clitext.CmdParamDriveSetting, false)
	}
	return builder.Do(d.add)
}

func refuseUndeclaredDriveAddFlags(args []string) error {
	declared := driveAddDeclared()
	for _, token := range args {
		if !strings.HasPrefix(token, "-") {
			continue
		}
		flag, _, _ := strings.Cut(strings.TrimLeft(token, "-"), "=")
		if !slices.Contains(declared, flag) {
			return errDriveAddParameter
		}
	}
	return nil
}

func driveAddName(input contracts.Input) (drives.Name, error) {
	rawName := strings.TrimSpace(input.Get(paramName))
	rest := input.Rest
	if rawName == "" && len(rest) > 0 {
		rawName, rest = strings.TrimSpace(rest[0]), rest[1:]
	}
	if len(rest) > 0 {
		return drives.Name{}, errDriveAddParameter
	}
	if rawName == "" {
		return drives.Name{}, errDriveNameMissing
	}
	return drives.ParseName(rawName)
}

func parseDriveAddInput(input contracts.Input) (driveAddRequest, error) {
	var request driveAddRequest
	var err error
	if request.name, err = driveAddName(input); err != nil {
		return driveAddRequest{}, err
	}
	rawKind := strings.TrimSpace(input.Get(paramDriveKind))
	if rawKind == "" {
		return driveAddRequest{}, errDriveAddKind
	}
	if request.kind, err = drives.ParseKind(rawKind); err != nil {
		return driveAddRequest{}, err
	}
	request.access = drives.AccessNone
	if agents := strings.TrimSpace(input.Get(paramDriveAgents)); agents != "" {
		if request.access, err = drives.ParseAccess(agents); err != nil {
			return driveAddRequest{}, err
		}
	}
	rawFolders := input.Get(paramDriveFolders)
	if strings.ContainsRune(rawFolders, '`') {
		return driveAddRequest{}, errDriveAddFolder
	}
	if request.folders, err = drives.ParseFolders(rawFolders); err != nil {
		return driveAddRequest{}, err
	}
	if request.settings, err = driveAddSettings(input); err != nil {
		return driveAddRequest{}, err
	}
	return request, nil
}

func driveAddSettings(input contracts.Input) ([]driveAddSetting, error) {
	var settings []driveAddSetting
	for _, flag := range driveAddSettingFlags() {
		value := strings.TrimSpace(input.Get(flag))
		if value == "" {
			continue
		}
		if !plainDriveAddValue(value) {
			return nil, errDriveAddValue
		}
		settings = append(settings, driveAddSetting{flag: flag, value: value})
	}
	return settings, nil
}

func plainDriveAddValue(value string) bool {
	return !strings.ContainsFunc(value, func(char rune) bool {
		plain := (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || strings.ContainsRune(plainDriveAddPunctuation, char)
		return !plain
	})
}

func (r driveAddRequest) drive() drives.Drive {
	return drives.Drive{Name: r.name.String(), Kind: r.kind, Folders: r.folders, Default: r.access}
}

func (r driveAddRequest) operatorCommand() string {
	words := []string{"herrscher", "drive", "add", r.name.String(), "--kind", r.kind.String()}
	if len(r.folders) > 0 {
		words = append(words, "--folders", shellQuote(strings.Join(r.folders, ",")))
	}
	if r.access != drives.AccessNone {
		words = append(words, "--agents", r.access.String())
	}
	for _, setting := range r.settings {
		words = append(words, "--"+setting.flag, shellQuote(setting.value))
	}
	return strings.Join(words, " ")
}

func (h *hub) guardDriveAdd(session string, input contracts.Input, args []string) error {
	if err := refuseUndeclaredDriveAddFlags(args); err != nil {
		return err
	}
	request, err := parseDriveAddInput(input)
	if err != nil {
		return err
	}
	if caller := driveCallerOf(h.st, authz.SessionPrincipal(session)); caller.Incarnation == "" {
		return drives.ErrNoIncarnation
	}
	if request.kind.SignsInWithOAuth() && (h.sessions == nil || !h.sessions.reachesOperator(session)) {
		return errDriveSignInNowhere
	}
	return driveService(h.partDir, h.st).Catalog().Free(request.name)
}

func (d driveVerbs) add(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	caller := d.caller(ctx)
	if caller.Session == "" {
		return contracts.Result{}, errDriveAddOutside
	}
	if caller.Incarnation == "" {
		return contracts.Result{}, drives.ErrNoIncarnation
	}
	request, err := parseDriveAddInput(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := d.service.Catalog().Free(request.name); err != nil {
		return contracts.Result{}, err
	}
	if !request.kind.SignsInWithOAuth() {
		return d.askOperatorToAdd(ctx, caller, request)
	}
	return d.signIn(ctx, caller, request)
}

func (d driveVerbs) askOperatorToAdd(ctx context.Context, caller drives.Caller, request driveAddRequest) (contracts.Result, error) {
	params := map[string]any{noticeParamDrive: request.name.String(), noticeParamKind: request.kind.String(), noticeParamCommand: request.operatorCommand()}
	if !d.notices.send(caller.Session, noticeDriveAddRequest, params) {
		return contracts.Result{}, errEnvRequestUnheard
	}
	if err := d.service.RecordAdd(ctx, caller, request.name.String(), drives.OutcomeRequested, nil); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(d.text(clitext.HostDriveAddRequested, clitext.Params{clitext.ParamDrive: request.name.String(), clitext.ParamKind: request.kind.String()})), nil
}

func (d driveVerbs) signIn(ctx context.Context, caller drives.Caller, request driveAddRequest) (contracts.Result, error) {
	if !d.signIns.TryLock() {
		return contracts.Result{}, errDriveSignInBusy
	}
	defer d.signIns.Unlock()
	if !d.notices.reachesOperator(caller.Session) {
		return contracts.Result{}, errDriveSignInNowhere
	}
	drive := request.drive()
	err := d.runSignIn(ctx, caller.Session, request.name, drive)
	if err == nil {
		err = d.recordSignedIn(ctx, drive)
	}
	if journalErr := d.service.RecordAdd(ctx, caller, drive.Name, drives.OutcomeDone, err); journalErr != nil {
		return contracts.Result{}, journalErr
	}
	return contracts.DataResult(d.text(clitext.HostDriveSignedIn, clitext.Params{clitext.ParamDrive: drive.Name, clitext.ParamKind: drive.Kind.String(), clitext.ParamAccess: drive.Default.String()})), nil
}

func (d driveVerbs) runSignIn(ctx context.Context, session string, name drives.Name, drive drives.Drive) error {
	timed, cancel := context.WithTimeoutCause(ctx, driveSignInWait, errDriveSignInLate)
	defer cancel()
	signInCtx, abort := context.WithCancelCause(timed)
	defer abort(nil)
	links := &operatorLinks{}
	defer func() {
		if !links.withdraw(ctx) {
			d.notices.tellOperator(context.WithoutCancel(ctx), session, noticeDriveLinkStays, map[string]any{noticeParamDrive: drive.Name})
		}
	}()
	onLink := func(link string) {
		withdraw, posted := d.notices.postToOperator(signInCtx, session, noticeDriveSignIn, map[string]any{noticeParamDrive: drive.Name, noticeParamKind: drive.Kind.String(), noticeParamLink: link})
		links.keep(withdraw)
		if !posted {
			abort(errDriveSignInNowhere)
		}
	}
	claim := func() error { return d.service.Catalog().Free(name) }
	err := d.service.Rclone().SignIn(signInCtx, drive.Name, drive.Kind, claim, onLink)
	if cause := context.Cause(signInCtx); err != nil && cause != nil {
		err = errors.Join(cause, err)
	}
	return err
}

type operatorLinks struct {
	mu        sync.Mutex
	withdraws []func(context.Context) bool
}

func (l *operatorLinks) keep(withdraw func(context.Context) bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.withdraws = append(l.withdraws, withdraw)
}

func (l *operatorLinks) withdraw(ctx context.Context) bool {
	l.mu.Lock()
	withdraws := l.withdraws
	l.withdraws = nil
	l.mu.Unlock()
	withdrawCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), operatorWithdrawWait)
	defer cancel()
	withdrawn := true
	for _, withdraw := range withdraws {
		withdrawn = withdraw(withdrawCtx) && withdrawn
	}
	return withdrawn
}

func (d driveVerbs) recordSignedIn(ctx context.Context, drive drives.Drive) error {
	catalog := d.service.Catalog()
	if err := os.Chmod(catalog.RcloneConfig(), driveConfigFileMode); err != nil {
		return errors.Join(err, d.service.Rclone().DeleteRemote(context.WithoutCancel(ctx), drive.Name))
	}
	if err := catalog.Add(ctx, drive); err != nil {
		return errors.Join(err, d.service.Rclone().DeleteRemote(context.WithoutCancel(ctx), drive.Name))
	}
	return nil
}

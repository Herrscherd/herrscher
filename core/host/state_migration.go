package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/instanceid"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/shellquote"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

var plainShellWord = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

type instanceOrigin int

const (
	instanceStored instanceOrigin = iota
	instanceConfigured
	instanceGenerated
)

func chooseInstanceID(messages *hostMessages, hostState *state.State, ids idRequest) (string, instanceOrigin, error) {
	stored := hostState.InstanceID
	if stored != "" && !instanceid.Validate(stored) {
		return "", instanceStored, &storedInstanceInvalidError{path: hostState.Path(), value: stored}
	}
	resolved, err := instanceid.Resolve(ids.instance.Value, ids.owner.Value)
	switch {
	case errors.Is(err, instanceid.ErrUnconfigured):
		if stored != "" {
			return stored, instanceStored, nil
		}
		return instanceid.Generate(), instanceGenerated, nil
	case err != nil:
		return "", instanceStored, requestedIDError(messages, ids, err)
	case stored == "":
		return resolved, instanceConfigured, nil
	case stored != resolved:
		return "", instanceStored, &instanceIDMismatchError{messages: messages, Have: stored, Want: resolved, Sessions: len(hostState.SnapshotSessions()), sourceKey: ids.requestKey(), remedyKey: ids.remedyKey()}
	}
	return stored, instanceStored, nil
}

type stateAnnouncer struct {
	cliMessages *clitext.Messages
	lang        i18n.Language
	log         *slog.Logger
	out         io.Writer
	progress    *migrationProgress
	rebindKinds []string
}

func (a stateAnnouncer) announce(key clitext.Key, params clitext.Params) {
	a.progress.record(key, params)
	text := renderMigrationText(a.cliMessages, a.lang, key, params)
	a.log.Info("state migration", "key", string(key), "change", text)
	logWriteFailure(fmt.Fprintln(warningWriter(a.out), text))
}

func renderMigrationText(cliMessages *clitext.Messages, lang i18n.Language, key clitext.Key, params clitext.Params) string {
	text, err := cliMessages.Text(i18n.Resolve(lang), key, clitext.Printable(params))
	if err != nil {
		return string(key)
	}
	return text
}

type migrationInputs struct {
	ids             idRequest
	defaultGateways []string
	unbuiltGateways []string
	defersBinding   bool
	gatewayFailures []string
	rebindKinds     []string
	configWorkspace string
	forge           contracts.ForgeCredentials
	claim           func(instID string) (func(), error)
}

type instanceClaim struct {
	release func()
}

func (c instanceClaim) held() bool { return c.release != nil }

func (c instanceClaim) drop() {
	if c.release != nil {
		c.release()
	}
}

func migrateHubState(ctx context.Context, messages *hostMessages, announcer stateAnnouncer, store *state.State, inputs migrationInputs) error {
	claim, err := migrateHubStateClaimed(ctx, messages, announcer, store, inputs)
	claim.drop()
	return err
}

func migrateHubStateClaimed(ctx context.Context, messages *hostMessages, announcer stateAnnouncer, store *state.State, inputs migrationInputs) (instanceClaim, error) {
	if !store.Outdated() {
		return instanceClaim{}, nil
	}
	instID, origin, err := chooseInstanceID(messages, store, inputs.ids)
	if err != nil {
		return instanceClaim{}, migrationCheckRefusal(announcer.cliMessages, err, nil)
	}
	claim, err := claimMigrationInstance(announcer.cliMessages, inputs.claim, instID)
	if err != nil {
		return instanceClaim{}, markPinned(err, origin)
	}
	if migrateErr := migrateClaimed(ctx, announcer, store, inputs, instID, origin); migrateErr != nil {
		claim.drop()
		return instanceClaim{}, markPinned(migrateErr, origin)
	}
	return claim, nil
}

func markPinned(err error, origin instanceOrigin) error {
	if refusal, ok := errors.AsType[*stateMigrationRefusedError](err); ok && origin == instanceStored {
		refusal.pinned = true
	}
	return err
}

func claimMigrationInstance(cliMessages *clitext.Messages, claim func(string) (func(), error), instID string) (instanceClaim, error) {
	if claim == nil {
		return instanceClaim{}, nil
	}
	release, err := claim(instID)
	if err != nil && !errors.Is(err, errInstanceLocked) && !errors.Is(err, errSocketTaken) {
		return instanceClaim{}, err
	}
	if err != nil {
		return instanceClaim{}, &stateMigrationRefusedError{messages: cliMessages, key: clitext.MigrationInstanceRunning, params: clitext.Params{clitext.ParamValue: instID, clitext.ParamErr: err.Error()}, cause: err}
	}
	return instanceClaim{release: release}, nil
}

func migrateClaimed(ctx context.Context, announcer stateAnnouncer, store *state.State, inputs migrationInputs, instID string, origin instanceOrigin) error {
	migration := state.FormatMigration{InstanceID: instID, DefaultGateways: inputs.defaultGateways, UnbuiltGateways: inputs.unbuiltGateways, DefersBinding: inputs.defersBinding, ConfigWorkspace: inputs.configWorkspace}
	if checkErr := store.CheckMigration(migration); checkErr != nil {
		return migrationCheckRefusal(announcer.cliMessages, checkErr, inputs.gatewayFailures)
	}
	worktrees := worktree.NewWorktreer(announcer.cliMessages, instID)
	sessions := store.SnapshotSessions()
	if sharedErr := refuseSharedWorktrees(announcer.cliMessages, store.Path(), sessions); sharedErr != nil {
		return sharedErr
	}
	plans, err := planSessionRelocations(ctx, announcer.cliMessages, worktrees, sessions, inputs.forge)
	if err != nil {
		return err
	}
	if inUseErr := refuseInstanceInUse(ctx, announcer.cliMessages, worktrees, instID, sessions, plans); inUseErr != nil {
		return inUseErr
	}
	rekeys, err := planCheckpointRekeys(ctx, announcer.cliMessages, sessions)
	if err != nil {
		return err
	}
	backup, err := store.Backup()
	if missing, ok := errors.AsType[*state.BackupMissingError](err); ok {
		return &stateMigrationRefusedError{messages: announcer.cliMessages, key: clitext.MigrationBackupMissing, params: clitext.Params{clitext.ParamPath: missing.Path, clitext.ParamFile: missing.File}, cause: err}
	}
	if err != nil {
		return &stateMigrationRefusedError{messages: announcer.cliMessages, key: clitext.MigrationBackupFailed, params: clitext.Params{clitext.ParamPath: store.Path(), clitext.ParamErr: err.Error()}, cause: err}
	}
	announcer.announce(clitext.MigrationStarted, clitext.Params{clitext.ParamPath: store.Path(), clitext.ParamFrom: store.Format, clitext.ParamTo: state.CurrentFormat, clitext.ParamFile: backup})
	if pinErr := pinMigrationIdentity(announcer, store, instID, origin); pinErr != nil {
		return pinErr
	}
	announcer.progress = &migrationProgress{}
	announcer.rebindKinds = inputs.rebindKinds
	if err := carryOutMigration(ctx, worktrees, announcer, store, migration, sessions, plans, rekeys); err != nil {
		return &stateMigrationInterruptedError{messages: announcer.cliMessages, done: announcer.progress.steps, backup: backup, cause: err}
	}
	announcer.announce(clitext.MigrationDone, clitext.Params{clitext.ParamPath: store.Path(), clitext.ParamTo: state.CurrentFormat})
	return nil
}

func refuseInstanceInUse(ctx context.Context, cliMessages *clitext.Messages, worktrees *worktree.Worktreer, instID string, sessions []state.Session, plans map[string]sessionRelocation) error {
	ownedPaths := make([]string, 0, len(sessions)+len(plans))
	for idx := range sessions {
		ownedPaths = append(ownedPaths, sessions[idx].Worktree)
	}
	ownedBranches := make([]string, 0, len(plans))
	repos := make(map[string]bool)
	for name := range plans {
		plan, remote := plans[name].plan, plans[name].remote
		ownedPaths = append(ownedPaths, plan.ToPath)
		ownedBranches = append(ownedBranches, plan.ToBranch)
		if !remote && !plan.Scratch && (plan.MovesDir() || plan.DirAtTarget() || plan.RenamesBranch()) {
			repos[plan.Repo] = true
		}
	}
	for _, repo := range slices.Sorted(maps.Keys(repos)) {
		foreign, err := worktrees.ForeignInstanceEntries(ctx, repo, ownedPaths, ownedBranches)
		if err != nil {
			return &stateMigrationRefusedError{messages: cliMessages, cause: err}
		}
		if len(foreign) > 0 {
			return &stateMigrationRefusedError{messages: cliMessages, key: clitext.MigrationInstanceInUse, params: clitext.Params{clitext.ParamValue: instID, clitext.ParamRepo: repo, clitext.ParamTarget: strings.Join(foreign, ", ")}}
		}
	}
	return nil
}

func carryOutMigration(ctx context.Context, worktrees *worktree.Worktreer, announcer stateAnnouncer, store *state.State, migration state.FormatMigration, sessions []state.Session, plans map[string]sessionRelocation, rekeys []checkpointRekey) error {
	if err := rekeyCheckpoints(ctx, announcer, rekeys); err != nil {
		return err
	}
	relocated, statePointers, err := relocateSessions(ctx, worktrees, announcer, sessions, plans)
	if err != nil {
		return err
	}
	migration.Relocated = relocated
	changes, err := store.MigrateFormat(migration)
	if err != nil {
		return err
	}
	var dormant []string
	for _, change := range changes {
		announceFormatChange(announcer, change)
		if change.Kind == state.ChangeSessionDormant {
			dormant = append(dormant, change.Session)
		}
	}
	if len(dormant) > 0 {
		announcer.announce(clitext.MigrationDormantSummary, clitext.Params{clitext.ParamName: strings.Join(dormant, ", ")})
	}
	for _, pointer := range statePointers {
		announcer.announce(pointer.key, pointer.params)
	}
	return nil
}

func migrationCheckRefusal(cliMessages *clitext.Messages, err error, gatewayFailures []string) error {
	if deferred, ok := errors.AsType[*state.BindingDeferredError](err); ok {
		return bindingDeferredRefusal(cliMessages, deferred.Session, gatewayFailures)
	}
	if unbuilt, ok := errors.AsType[*state.GatewaysUnbuiltError](err); ok {
		return gatewaysUnbuiltRefusal(cliMessages, unbuilt, gatewayFailures)
	}
	if invalid, ok := errors.AsType[*storedInstanceInvalidError](err); ok {
		return &stateMigrationRefusedError{messages: cliMessages, key: clitext.InstanceStoredInvalid, params: invalid.params(), cause: err}
	}
	return err
}

func gatewaysUnbuiltRefusal(cliMessages *clitext.Messages, unbuilt *state.GatewaysUnbuiltError, gatewayFailures []string) error {
	params := clitext.Params{clitext.ParamName: strconv.Quote(unbuilt.Session), clitext.ParamKind: strings.Join(unbuilt.Gateways, ", ")}
	if len(gatewayFailures) == 0 {
		return &stateMigrationRefusedError{messages: cliMessages, key: clitext.MigrationGatewaysUnbuilt, params: params}
	}
	params[clitext.ParamFailure] = strings.Join(gatewayFailures, "; ")
	return &stateMigrationRefusedError{messages: cliMessages, key: clitext.MigrationGatewaysUnbuiltFailed, params: params}
}

func bindingDeferredRefusal(cliMessages *clitext.Messages, session string, gatewayFailures []string) error {
	params := clitext.Params{clitext.ParamName: strconv.Quote(session)}
	if len(gatewayFailures) == 0 {
		return &stateMigrationRefusedError{messages: cliMessages, key: clitext.MigrationBindingDeferred, params: params}
	}
	params[clitext.ParamFailure] = strings.Join(gatewayFailures, "; ")
	return &stateMigrationRefusedError{messages: cliMessages, key: clitext.MigrationBindingDeferredFailed, params: params}
}

func announceFormatChange(announcer stateAnnouncer, change state.FormatChange) {
	switch change.Kind {
	case state.ChangeWorkspaceFromRepo:
		announcer.announce(clitext.MigrationWorkspaceFromRepo, clitext.Params{clitext.ParamPath: change.Value})
	case state.ChangeRepoDropped:
		announcer.announce(clitext.MigrationRepoDropped, clitext.Params{clitext.ParamPath: change.Value})
	case state.ChangeGatewaysBound:
		announcer.announce(clitext.MigrationGatewaysBound, clitext.Params{clitext.ParamName: change.Session, clitext.ParamKind: change.Value})
	case state.ChangeSessionDormant:
		announceDormant(announcer, change.Session)
	}
}

func announceDormant(announcer stateAnnouncer, session string) {
	if len(announcer.rebindKinds) == 0 {
		announcer.announce(clitext.MigrationSessionDormantNoChannel, clitext.Params{clitext.ParamName: session})
		return
	}
	command := append([]string{"herrscher", paramSession, "gateways", session}, announcer.rebindKinds...)
	announcer.announce(clitext.MigrationSessionDormant, clitext.Params{clitext.ParamName: session, clitext.ParamCommand: commandLine(command)})
}

func commandLine(argv []string) string {
	words := make([]string, len(argv))
	for idx, word := range argv {
		words[idx] = word
		if !plainShellWord.MatchString(word) {
			words[idx] = shellquote.Quote(word)
		}
	}
	return strings.Join(words, " ")
}

type sessionRelocation struct {
	plan   worktree.Relocation
	remote bool
}

func planSessionRelocations(ctx context.Context, cliMessages *clitext.Messages, worktrees *worktree.Worktreer, sessions []state.Session, creds contracts.ForgeCredentials) (map[string]sessionRelocation, error) {
	plans := make(map[string]sessionRelocation)
	for idx := range sessions {
		sess := sessions[idx]
		if !worktree.InBareLayout(sess.Worktree, sess.Scratch) {
			continue
		}
		bare := worktree.BareSession{Name: sess.Name, Path: sess.Worktree, Scratch: sess.Scratch, PullRequest: sess.PullRequest}
		plan, err := worktrees.BareTarget(bare)
		if err == nil && sess.Host == "" {
			plan, err = planLocalBareRelocation(ctx, worktrees, creds, plan.Repo, bare, sessionPRForgeLimit)
		}
		if hidden, ok := errors.AsType[*worktree.HiddenRepositoryError](err); ok {
			return nil, repositoryDiscoveryRefusal(cliMessages, sess.Name, hidden.Dir, err)
		}
		if err != nil {
			return nil, &stateMigrationRefusedError{messages: cliMessages, cause: err}
		}
		plans[sess.Name] = sessionRelocation{plan: plan, remote: sess.Host != ""}
	}
	return plans, nil
}

func relocateSessions(ctx context.Context, worktrees *worktree.Worktreer, announcer stateAnnouncer, sessions []state.Session, plans map[string]sessionRelocation) (map[string]state.Relocation, []migrationStep, error) {
	relocated := make(map[string]state.Relocation, len(plans))
	var statePointers []migrationStep
	for idx := range sessions {
		sess := sessions[idx]
		planned, ok := plans[sess.Name]
		if !ok {
			continue
		}
		plan := planned.plan
		if planned.remote {
			statePointers = append(statePointers, remoteRelocation(sess, plan))
		} else if err := relocateLocal(ctx, worktrees, announcer, sess, plan); err != nil {
			return nil, nil, err
		}
		if !planned.remote && !plan.DirAtTarget() {
			continue
		}
		moved := state.Relocation{Worktree: plan.ToPath, Dir: retargetDir(sess.Dir, plan.FromPath, plan.ToPath)}
		relocated[sess.Name] = moved
		if sess.ResumeToken != "" && moved.Dir != sess.Dir {
			statePointers = append(statePointers, migrationStep{key: clitext.MigrationConversationReset, params: clitext.Params{clitext.ParamName: sess.Name, clitext.ParamPath: moved.Dir}})
		}
	}
	return relocated, statePointers, nil
}

func relocateLocal(ctx context.Context, worktrees *worktree.Worktreer, announcer stateAnnouncer, sess state.Session, plan worktree.Relocation) error {
	if err := worktrees.Relocate(ctx, plan); err != nil {
		return &stateMigrationRefusedError{messages: announcer.cliMessages, cause: err}
	}
	if plan.MovesDir() {
		announcer.announce(clitext.MigrationWorktreeRelocated, clitext.Params{clitext.ParamName: sess.Name, clitext.ParamFrom: plan.FromPath, clitext.ParamTo: plan.ToPath})
	}
	if plan.RenamesBranch() {
		announcer.announce(clitext.MigrationBranchRenamed, clitext.Params{clitext.ParamName: sess.Name, clitext.ParamFrom: plan.FromBranch, clitext.ParamTo: plan.ToBranch})
	}
	return nil
}

func remoteRelocation(sess state.Session, plan worktree.Relocation) migrationStep {
	quote := shellquote.Quote
	params := clitext.Params{clitext.ParamName: sess.Name, clitext.ParamHost: sess.Host, clitext.ParamFrom: quote(plan.FromPath), clitext.ParamTo: quote(plan.ToPath), clitext.ParamWhere: quote(filepath.Dir(plan.ToPath))}
	if plan.Scratch {
		return migrationStep{key: clitext.MigrationRemoteScratch, params: params}
	}
	params[clitext.ParamRepo] = quote(plan.Repo)
	params[clitext.ParamBranch] = quote(plan.FromBranch)
	params[clitext.ParamTarget] = quote(plan.ToBranch)
	return migrationStep{key: clitext.MigrationRemoteWorktree, params: params}
}

func retargetDir(dir, oldRoot, newRoot string) string {
	if dir == oldRoot {
		return newRoot
	}
	rest, ok := strings.CutPrefix(dir, oldRoot+string(filepath.Separator))
	if !ok {
		return dir
	}
	return filepath.Join(newRoot, rest)
}

type stateMigrationRefusedError struct {
	messages *clitext.Messages
	key      clitext.Key
	params   clitext.Params
	cause    error
	pinned   bool
}

func pinnedRefusalKeys() map[clitext.Key]clitext.Key {
	return map[clitext.Key]clitext.Key{
		clitext.MigrationInstanceRunning:          clitext.MigrationInstanceRunningPinned,
		clitext.MigrationInstanceInUse:            clitext.MigrationInstanceInUsePinned,
		clitext.WorktreeRelocateNameIsInstance:    clitext.WorktreeRelocateNameIsInstancePinned,
		clitext.WorktreeRelocateBranchBlocked:     clitext.WorktreeRelocateBranchBlockedPinned,
		clitext.WorktreeRelocateInstanceFolder:    clitext.WorktreeRelocateInstanceFolderPinned,
		clitext.WorktreeRelocateForeignRepository: clitext.WorktreeRelocateForeignRepositoryPinned,
		clitext.WorktreeRelocateForeignUnlinked:   clitext.WorktreeRelocateForeignUnlinkedPinned,
	}
}

func (e *stateMigrationRefusedError) shownKey(key clitext.Key) clitext.Key {
	if !e.pinned {
		return key
	}
	if pinned, ok := pinnedRefusalKeys()[key]; ok {
		return pinned
	}
	return key
}

func (e *stateMigrationRefusedError) Error() string {
	return e.text(e.messages, i18n.English)
}

func (e *stateMigrationRefusedError) Unwrap() error { return e.cause }

func (e *stateMigrationRefusedError) text(cliMessages *clitext.Messages, lang i18n.Language) string {
	return renderMigrationText(cliMessages, lang, clitext.MigrationRefused, clitext.Params{clitext.ParamErr: e.reason(cliMessages, lang)})
}

func (e *stateMigrationRefusedError) reason(cliMessages *clitext.Messages, lang i18n.Language) string {
	if e.key != "" {
		return renderMigrationText(cliMessages, lang, e.shownKey(e.key), e.params)
	}
	if failure, ok := errors.AsType[worktree.FailureError](e.cause); ok {
		return failure.WithKey(e.shownKey(failure.Key)).Text(lang)
	}
	return e.cause.Error()
}

func stateFormatText(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, bool) {
	if interrupted, ok := errors.AsType[*stateMigrationInterruptedError](err); ok {
		return interrupted.text(cliMessages, lang), true
	}
	if refusal, ok := errors.AsType[*stateMigrationRefusedError](err); ok {
		return refusal.text(cliMessages, lang), true
	}
	if invalid, ok := errors.AsType[*storedInstanceInvalidError](err); ok {
		return renderMigrationText(cliMessages, lang, clitext.InstanceStoredInvalid, invalid.params()), true
	}
	if newer, ok := errors.AsType[*state.NewerFormatError](err); ok {
		return renderMigrationText(cliMessages, lang, clitext.MigrationNewerFormat, clitext.Params{clitext.ParamPath: newer.Path, clitext.ParamHave: newer.Found, clitext.ParamWant: newer.Supported}), true
	}
	if pending, ok := errors.AsType[*statePendingMigrationError](err); ok {
		return renderMigrationText(cliMessages, lang, clitext.MigrationPending, clitext.Params{clitext.ParamPath: pending.path}), true
	}
	if pending, ok := errors.AsType[*statePendingServeError](err); ok {
		return renderMigrationText(cliMessages, lang, clitext.MigrationPendingServe, clitext.Params{clitext.ParamPath: pending.path}), true
	}
	return "", false
}

func localizeStateFormatError(cliMessages *clitext.Messages, lang i18n.Language, err error) error {
	text, ok := stateFormatText(cliMessages, lang, err)
	if !ok {
		return err
	}
	return localizedHostError{text: text, cause: err}
}

type statePendingMigrationError struct {
	path string
}

func (e *statePendingMigrationError) Error() string {
	return "state " + e.path + " has an old format: run herrscher serve once to migrate it"
}

type statePendingServeError struct {
	path string
}

func (e *statePendingServeError) Error() string {
	return "state " + e.path + " has an old format: run herrscher serve once with the env file of the gateway settings to migrate it"
}

type instanceUnsetError struct {
	path string
}

func (e *instanceUnsetError) Error() string {
	return "state " + e.path + " records no instance id and none is configured: run herrscher serve once"
}

type sessionsWithoutInstanceError struct {
	messages *hostMessages
	path     string
}

func operatorInstanceID(ctx context.Context, messages *hostMessages, announcer stateAnnouncer, hostState *state.State, options Options) (string, error) {
	if options.OwnsState {
		claim := func(instID string) (func(), error) {
			return claimOperatorInstance(ctx, messages, options.Runtime, options.idRequest(), instID)
		}
		instID, release, err := resolveInstanceID(messages, announcer, hostState, options.idRequest(), claim)
		if err != nil {
			return "", err
		}
		release()
		return instID, nil
	}
	instID, origin, err := chooseInstanceID(messages, hostState, options.idRequest())
	switch {
	case err != nil:
		return "", err
	case origin == instanceGenerated:
		return "", &instanceUnsetError{path: hostState.Path()}
	case origin == instanceConfigured:
		hostState.AdoptInstanceID(instID)
	}
	return instID, nil
}

func resolveInstanceID(messages *hostMessages, announcer stateAnnouncer, hostState *state.State, ids idRequest, claim func(instID string) (func(), error)) (string, func(), error) {
	instID, origin, err := pickInstanceID(messages, hostState, ids)
	if err != nil {
		return "", nil, err
	}
	release := func() {}
	if claim != nil && origin != instanceStored {
		release, err = claim(instID)
		if err != nil {
			return "", nil, err
		}
	}
	if err := persistInstanceID(messages, announcer, hostState, instID, origin); err != nil {
		release()
		return "", nil, err
	}
	return instID, release, nil
}

func claimOperatorInstance(ctx context.Context, messages *hostMessages, layout RuntimeLayout, ids idRequest, instID string) (func(), error) {
	release, err := claimInstance(ctx, messages, layout, instID)
	if !instanceLockUnusable(err) {
		return release, err
	}
	socket, probeErr := probeInstanceSockets(ctx, layout, instID)
	if socket != "" {
		return nil, &socketInUnusableDirError{messages: messages, socket: socket, probeErr: probeErr, dirErr: err, remedyKey: ids.socketTakenRemedyKey()}
	}
	if instanceLockHeldElsewhere(layout, instID) {
		return nil, wrapHost(messages, errInstanceLocked, "daemon.instance_locked", map[string]any{pathParam: layout.Lock(instID)})
	}
	return func() {}, nil
}

type socketInUnusableDirError struct {
	messages  *hostMessages
	socket    string
	probeErr  error
	dirErr    error
	remedyKey string
}

func (e *socketInUnusableDirError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.render(e.messages, i18n.English)
}

func (e *socketInUnusableDirError) Unwrap() []error {
	if e.probeErr != nil {
		return []error{e.probeErr, e.dirErr}
	}
	return []error{errSocketTaken, e.dirErr}
}

func (e *socketInUnusableDirError) render(messages *hostMessages, lang i18n.Language) string {
	params := map[string]any{
		pathParam:   e.socket,
		detailParam: errorTextIn(messages, lang, e.dirErr),
		"Remedy":    messages.text(lang, e.remedyKey, nil),
	}
	if e.probeErr == nil {
		return messages.text(lang, "serve.socket_taken.unusable_dir", params)
	}
	params["Probe"] = e.probeErr.Error()
	return messages.text(lang, "serve.socket_unprobed.unusable_dir", params)
}

func instanceLockUnusable(err error) bool {
	if unsafe, isUnsafe := errors.AsType[*runtimedir.UnsafeError](err); isUnsafe {
		return unsafe.Kind == runtimedir.KindOpenAccess || unsafe.Kind == runtimedir.KindOther
	}
	_, unopenable := errors.AsType[*lockOpenError](err)
	return unopenable
}

func pickInstanceID(messages *hostMessages, hostState *state.State, ids idRequest) (string, instanceOrigin, error) {
	instID, origin, err := chooseInstanceID(messages, hostState, ids)
	if err != nil {
		return "", origin, err
	}
	if origin != instanceStored && len(hostState.SnapshotSessions()) > 0 && ids.instance.Value == "" {
		return "", origin, &sessionsWithoutInstanceError{messages: messages, path: hostState.Path()}
	}
	return instID, origin, nil
}

func persistInstanceID(messages *hostMessages, announcer stateAnnouncer, hostState *state.State, instID string, origin instanceOrigin) error {
	if origin == instanceStored {
		return nil
	}
	if err := hostState.SetInstanceID(instID); err != nil {
		return wrapHost(messages, err, "serve.instance_persist", nil)
	}
	if origin == instanceGenerated {
		announcer.announce(clitext.InstanceGenerated, clitext.Params{clitext.ParamValue: instID})
	}
	return nil
}

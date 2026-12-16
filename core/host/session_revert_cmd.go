package host

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	paramRevertPath   = "path"
	paramRevertHash   = "hash"
	fingerprintSHA1   = 40
	fingerprintSHA256 = 64
	revertTempPrefix  = ".herrscher-revert-"
	gitModeRegular    = "100644"
	gitModeExecutable = "100755"
	gitModeSymlink    = "120000"
	gitModeSubmodule  = "160000"
	gitTreeFields     = 3
	revertFilePerm    = 0o666
	revertExecPerm    = 0o777
)

var (
	errSessionRevertPath          = sessionPRError{clitext.SessionRevertBadPath}
	errSessionRevertGitDir        = sessionPRError{clitext.SessionRevertGitDir}
	errSessionRevertBadHash       = sessionPRError{clitext.SessionRevertBadHash}
	errSessionRevertAbsent        = sessionPRError{clitext.SessionRevertAbsent}
	errSessionRevertSymlink       = sessionPRError{clitext.SessionRevertSymlink}
	errSessionRevertSubmodule     = sessionPRError{clitext.SessionRevertSubmodule}
	errSessionRevertUntracked     = sessionPRError{clitext.SessionRevertUntracked}
	errSessionRevertStale         = sessionPRError{clitext.SessionRevertStale}
	errSessionRevertFailed        = sessionPRError{clitext.SessionRevertFailed}
	errSessionRevertUnstaged      = sessionPRError{clitext.SessionRevertUnstaged}
	errRevertUnsupportedMode      = sessionPRError{clitext.SessionRevertUnsupportedMode}
	errRevertMalformedTree        = sessionPRError{clitext.SessionRevertMalformedTree}
	errSessionRevertKept          = sessionPRError{clitext.SessionRevertKept}
	errSessionRevertRestoreFailed = sessionPRError{clitext.SessionRevertRestoreFailed}
	errSessionRevertLateWrite     = sessionPRError{clitext.SessionRevertLateWrite}
)

type revertSeams struct {
	beforeFingerprint func(file string)
	beforeFolder      func(file string)
	afterStage        func(file string)
	beforeFill        func(file string)
	beforeRename      func(file string)
	beforeRootHash    func(file string)
	beforeRootOpen    func(file string)
	afterSwap         func(file string)
	beforeSettle      func(file string)
	beforeExchange    func(file string)
	beforeRestore     func(file string)
}

type sessionRevertView struct {
	Session string `json:"session"`
	Path    string `json:"path"`
}

func revertPathErrors() sessionPathErrors {
	return sessionPathErrors{
		outside: errSessionRevertPath,
		gitDir:  errSessionRevertGitDir,
		symlink: errSessionRevertSymlink,
		absent:  errSessionRevertAbsent,
	}
}

func sessionRevertVerb(messages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return revertVerb(messages, lang, store, revertSeams{})
}

func revertVerb(messages *clitext.Messages, lang languageSource, store *state.State, seams revertSeams) contracts.Cmd {
	return contracts.New(nsSession, "revert").Access(nsSession, contracts.LevelWrite).Reach(contracts.UIReachAll()).
		Help(clitext.CmdHelpSessionRevert).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramRevertPath, clitext.CmdParamSessionRevertPath, true).
		ValueParam(paramRevertHash, clitext.CmdParamSessionRevertHash, true).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			target, err := resolveSessionGit(ctx, messages, lang, store, input.Get(paramName))
			if err != nil {
				return contracts.Result{}, err
			}
			view, err := revertSessionFile(ctx, target, input.Get(paramRevertPath), input.Get(paramRevertHash), seams)
			if err != nil {
				return contracts.Result{}, localizeFailure(messages, target.language, revertFailureParams(target, input.Get(paramRevertPath), err), err, sessionRevertFailures())
			}
			b, err := json.Marshal(view)
			return contracts.DataResult(string(b)), err
		})
}

func sessionRevertFailures() []failureCause {
	return []failureCause{
		{errSessionRevertPath, clitext.SessionRevertBadPath},
		{errSessionRevertGitDir, clitext.SessionRevertGitDir},
		{errSessionRevertBadHash, clitext.SessionRevertBadHash},
		{errSessionRevertAbsent, clitext.SessionRevertAbsent},
		{errSessionRevertSymlink, clitext.SessionRevertSymlink},
		{errSessionRevertSubmodule, clitext.SessionRevertSubmodule},
		{errSessionRevertUntracked, clitext.SessionRevertUntracked},
		{errSessionRevertStale, clitext.SessionRevertStale},
		{errRevertUnsupportedMode, clitext.SessionRevertUnsupportedMode},
		{errRevertMalformedTree, clitext.SessionRevertMalformedTree},
		{errSessionRevertKept, clitext.SessionRevertKept},
		{errSessionRevertRestoreFailed, clitext.SessionRevertRestoreFailed},
		{errSessionRevertLateWrite, clitext.SessionRevertLateWrite},
		{errSessionRevertFailed, clitext.SessionRevertFailed},
		{errSessionRevertUnstaged, clitext.SessionRevertUnstaged},
	}
}

func revertFailureParams(target sessionGitTarget, rawPath string, err error) clitext.Params {
	params := maps.Clone(target.params)
	params[clitext.ParamPath] = escapeLine(rawPath)
	var kept revertKeptError
	if errors.As(err, &kept) {
		params[clitext.ParamTemp] = escapeLine(kept.temp)
	}
	return params
}

func revertSessionFile(ctx context.Context, target sessionGitTarget, rawPath, rawHash string, seams revertSeams) (sessionRevertView, error) {
	clean, err := relativeSessionPath(rawPath, revertPathErrors())
	if err != nil {
		return sessionRevertView{}, err
	}
	fingerprint, err := parseFingerprint(rawHash)
	if err != nil {
		return sessionRevertView{}, err
	}
	mode, blob, err := headEntry(ctx, target.dir, clean)
	if err != nil {
		return sessionRevertView{}, gitFailure(errSessionRevertFailed, err)
	}
	if mode == "" {
		return sessionRevertView{}, errSessionRevertUntracked
	}
	if mode == gitModeSubmodule {
		return sessionRevertView{}, errSessionRevertSubmodule
	}
	if linkErr := refuseLinkedSessionPath(target.dir, clean, revertPathErrors()); linkErr != nil {
		return sessionRevertView{}, linkErr
	}
	root, err := os.OpenRoot(target.dir)
	if err != nil {
		return sessionRevertView{}, gitFailure(errSessionRevertFailed, err)
	}
	defer func() { logCleanup(root.Close()) }()
	if err := requireFingerprint(ctx, target.dir, root, clean, fingerprint, seams); err != nil {
		return sessionRevertView{}, err
	}
	if err := replaceWithStaged(ctx, target.dir, root, clean, fingerprint, mode, blob, seams); err != nil {
		return sessionRevertView{}, err
	}
	if _, err := prGit(ctx, target.dir, nil, "--literal-pathspecs", "restore", "--source=HEAD", "--staged", "--", clean); err != nil {
		return sessionRevertView{}, gitFailure(errSessionRevertUnstaged, err)
	}
	return sessionRevertView{Session: target.name, Path: clean}, nil
}

func requireFingerprint(ctx context.Context, dir string, root *os.Root, clean, fingerprint string, seams revertSeams) error {
	if seams.beforeFingerprint != nil {
		seams.beforeFingerprint(filepath.Join(dir, filepath.FromSlash(clean)))
	}
	current, err := hashRootEntry(ctx, dir, root, clean, clean, nil)
	if err != nil {
		return revertEntryError(dir, clean, err)
	}
	if current != fingerprint {
		return errSessionRevertStale
	}
	return nil
}

func replaceWithStaged(ctx context.Context, repo string, root *os.Root, clean, fingerprint, mode, blob string, seams revertSeams) (err error) {
	if seams.beforeFolder != nil {
		seams.beforeFolder(filepath.Join(repo, filepath.FromSlash(clean)))
	}
	dir := path.Dir(clean)
	parent, err := root.OpenRoot(dir)
	if err != nil {
		return revertEntryError(repo, clean, err)
	}
	defer func() { logCleanup(parent.Close()) }()
	folder, err := root.Stat(dir)
	if err != nil {
		return revertEntryError(repo, clean, err)
	}
	staged := newRevertTemp(root, parent, repo, clean, folder, seams)
	defer func() {
		if discardErr := staged.discard(); discardErr != nil {
			err = errors.Join(err, discardErr)
		}
	}()
	if seams.beforeFill != nil {
		seams.beforeFill(staged.file)
	}
	if err := staged.fill(ctx, repo, clean, mode, blob); err != nil {
		return gitFailure(errSessionRevertFailed, err)
	}
	if seams.afterStage != nil {
		seams.afterStage(staged.file)
	}
	if err := staged.requireTarget(ctx, fingerprint); err != nil {
		return err
	}
	if seams.beforeRename != nil {
		seams.beforeRename(staged.file)
	}
	return staged.place(ctx, fingerprint)
}

func revertEntryError(dir, clean string, err error) error {
	if errors.Is(err, errSessionRevertStale) || errors.Is(err, fs.ErrNotExist) {
		return errSessionRevertStale
	}
	if linkErr := refuseLinkedSessionPath(dir, clean, revertPathErrors()); errors.Is(linkErr, errSessionRevertSymlink) {
		return linkErr
	}
	return gitFailure(errSessionRevertFailed, err)
}

type revertTemp struct {
	root    *os.Root
	parent  *os.Root
	repo    string
	clean   string
	file    string
	dir     string
	base    string
	folder  os.FileInfo
	name    string
	seams   revertSeams
	created bool
	kept    bool
	placed  bool
}

func newRevertTemp(root, parent *os.Root, repo, clean string, folder os.FileInfo, seams revertSeams) *revertTemp {
	return &revertTemp{
		root:   root,
		parent: parent,
		repo:   repo,
		clean:  clean,
		file:   filepath.Join(repo, filepath.FromSlash(clean)),
		dir:    path.Dir(clean),
		base:   path.Base(clean),
		folder: folder,
		name:   revertTempPrefix + rand.Text(),
		seams:  seams,
	}
}

func (t *revertTemp) fill(ctx context.Context, repo, clean, mode, blob string) error {
	switch mode {
	case gitModeSymlink:
		return t.linkTo(ctx, repo, blob)
	case gitModeRegular:
		return t.writeContent(ctx, repo, clean, blob, revertFilePerm)
	case gitModeExecutable:
		return t.writeContent(ctx, repo, clean, blob, revertExecPerm)
	}
	return errRevertUnsupportedMode
}

func (t *revertTemp) linkTo(ctx context.Context, repo, blob string) error {
	target, err := headLinkTarget(ctx, repo, blob)
	if err != nil {
		return err
	}
	if err := t.root.Symlink(target, t.name); err != nil {
		return err
	}
	t.created = true
	return nil
}

func (t *revertTemp) writeContent(ctx context.Context, repo, clean, blob string, perm os.FileMode) error {
	file, err := t.root.OpenFile(t.name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	t.created = true
	streamErr := streamHeadBlob(ctx, repo, clean, blob, file)
	syncErr := file.Sync()
	closeErr := file.Close()
	return errors.Join(streamErr, syncErr, closeErr)
}

func (t *revertTemp) requireTarget(ctx context.Context, fingerprint string) error {
	if t.seams.beforeRootHash != nil {
		t.seams.beforeRootHash(t.file)
	}
	if err := t.requireRootFingerprint(ctx, fingerprint); err != nil {
		return err
	}
	return t.requireSameFolder()
}

func (t *revertTemp) requireSameFolder() error {
	current, err := t.root.Stat(t.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return errSessionRevertStale
	}
	if err != nil {
		return gitFailure(errSessionRevertFailed, err)
	}
	if !os.SameFile(t.folder, current) {
		return errSessionRevertStale
	}
	return nil
}

func (t *revertTemp) requireRootFingerprint(ctx context.Context, fingerprint string) error {
	current, err := t.hashTarget(ctx)
	if err != nil {
		return revertEntryError(t.repo, t.clean, err)
	}
	if current != fingerprint {
		return errSessionRevertStale
	}
	return nil
}

func (t *revertTemp) hashTarget(ctx context.Context) (string, error) {
	return hashRootEntry(ctx, t.repo, t.parent, t.base, t.clean, func() {
		if t.seams.beforeRootOpen != nil {
			t.seams.beforeRootOpen(t.file)
		}
	})
}

func hashRootEntry(ctx context.Context, repo string, root *os.Root, entry, clean string, beforeOpen func()) (string, error) {
	info, err := root.Lstat(entry)
	if err != nil {
		return "", err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		target, linkErr := root.Readlink(entry)
		if linkErr != nil {
			return "", linkErr
		}
		return hashStdin(ctx, repo, clean, strings.NewReader(target))
	}
	if !info.Mode().IsRegular() {
		return "", errSessionRevertStale
	}
	if beforeOpen != nil {
		beforeOpen()
	}
	file, err := root.OpenFile(entry, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer func() { logCleanup(file.Close()) }()
	opened, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return "", errSessionRevertStale
	}
	return hashStdin(ctx, repo, clean, file)
}

func hashStdin(ctx context.Context, repo, clean string, content io.Reader) (string, error) {
	var out bytes.Buffer
	if err := gitPipe(ctx, repo, "hash-object", content, &out, "hash-object", "--stdin", "--path="+clean); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

type revertKeptError struct {
	sentinel error
	cause    error
	temp     string
}

func (e revertKeptError) Error() string { return e.sentinel.Error() }

func (e revertKeptError) Unwrap() []error { return []error{e.sentinel, e.cause} }

func (t *revertTemp) keep(sentinel, cause error) error {
	t.kept = true
	return revertKeptError{sentinel: sentinel, cause: cause, temp: t.name}
}

func (t *revertTemp) discard() error {
	if !t.created || t.kept || t.placed {
		return nil
	}
	return t.root.Remove(t.name)
}

func headEntry(ctx context.Context, dir, clean string) (string, string, error) {
	out, err := prGit(ctx, dir, nil, "--literal-pathspecs", "ls-tree", "-z", "HEAD", "--", clean)
	if err != nil || out == "" {
		return "", "", err
	}
	fields := strings.Fields(out)
	if len(fields) < gitTreeFields {
		return "", "", errRevertMalformedTree
	}
	return fields[0], fields[2], nil
}

func streamHeadBlob(ctx context.Context, repo, clean, blob string, out io.Writer) error {
	return gitPipe(ctx, repo, "cat-file", nil, out, "cat-file", "--filters", "--path="+clean, blob)
}

func gitPipe(ctx context.Context, repo, verb string, content io.Reader, out io.Writer, args ...string) error {
	stderr := newPRGitStderr()
	cmd := runner.Local{}.Command(ctx, repo, append([]string{"git"}, args...)...)
	gitenv.Extend(cmd, nil)
	gitenv.Untraced(cmd)
	cmd.Stdin = content
	cmd.Stdout = out
	cmd.Stderr = stderr
	err := cmd.Run()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return prGitInterruptedError{verb: verb, cause: ctx.Err()}
	}
	var exited *exec.ExitError
	if errors.As(err, &exited) {
		return prGitFailedError{verb: verb, code: exited.ExitCode(), output: prGitOutput(stderr), cause: err}
	}
	return err
}

func headLinkTarget(ctx context.Context, repo, blob string) (string, error) {
	cmd := runner.Local{}.Command(ctx, repo, "git", "cat-file", "blob", blob)
	gitenv.Extend(cmd, nil)
	gitenv.Untraced(cmd)
	target, err := cmd.Output()
	return string(target), err
}

func parseFingerprint(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if len(normalized) != fingerprintSHA1 && len(normalized) != fingerprintSHA256 {
		return "", errSessionRevertBadHash
	}
	if _, err := hex.DecodeString(normalized); err != nil {
		return "", errSessionRevertBadHash
	}
	return normalized, nil
}

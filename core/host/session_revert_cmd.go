package host

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"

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
	revertTempPattern = ".herrscher-revert-*"
)

var (
	errSessionRevertPath      = sessionPRError{clitext.SessionRevertBadPath}
	errSessionRevertGitDir    = sessionPRError{clitext.SessionRevertGitDir}
	errSessionRevertBadHash   = sessionPRError{clitext.SessionRevertBadHash}
	errSessionRevertAbsent    = sessionPRError{clitext.SessionRevertAbsent}
	errSessionRevertSymlink   = sessionPRError{clitext.SessionRevertSymlink}
	errSessionRevertUntracked = sessionPRError{clitext.SessionRevertUntracked}
	errSessionRevertStale     = sessionPRError{clitext.SessionRevertStale}
	errSessionRevertFailed    = sessionPRError{clitext.SessionRevertFailed}
	errRevertUnsupportedMode  = errors.New("the last commit records neither a regular file nor an executable file")
	errRevertMalformedTree    = errors.New("git printed a tree entry without an object id")
)

var revertFileModes = map[string]os.FileMode{
	"100644": 0o644,
	"100755": 0o755,
}

type revertSeams struct {
	beforeRecheck func(file string)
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
	return contracts.New(nsSession, "revert").Access(nsSession, contracts.LevelWrite).
		Help(clitext.CmdHelpSessionRevert).
		Param(paramName, clitext.CmdParamSessionRevertName, true).
		ValueParam(paramRevertPath, clitext.CmdParamSessionRevertPath, true).
		ValueParam(paramRevertHash, clitext.CmdParamSessionRevertHash, true).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			target, err := resolveSessionGit(ctx, messages, lang, store, input.Get(paramName))
			if err != nil {
				return contracts.Result{}, err
			}
			view, err := revertSessionFile(ctx, target, input.Get(paramRevertPath), input.Get(paramRevertHash), seams)
			if err != nil {
				return contracts.Result{}, localizeFailure(messages, target.language, revertFailureParams(target, input.Get(paramRevertPath)), err, sessionRevertFailures())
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
		{errSessionRevertUntracked, clitext.SessionRevertUntracked},
		{errSessionRevertStale, clitext.SessionRevertStale},
		{errSessionRevertFailed, clitext.SessionRevertFailed},
	}
}

func revertFailureParams(target sessionGitTarget, rawPath string) clitext.Params {
	params := maps.Clone(target.params)
	params[clitext.ParamPath] = escapeLine(rawPath)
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
	if linkErr := refuseLinkedSessionPath(target.dir, clean, revertPathErrors()); linkErr != nil {
		return sessionRevertView{}, linkErr
	}
	if err := requireFingerprint(ctx, target.dir, clean, fingerprint); err != nil {
		return sessionRevertView{}, err
	}
	perm, ok := revertFileModes[mode]
	if !ok {
		return sessionRevertView{}, gitFailure(errSessionRevertFailed, errRevertUnsupportedMode)
	}
	content, err := headBlob(ctx, target.dir, clean, blob)
	if err != nil {
		return sessionRevertView{}, gitFailure(errSessionRevertFailed, err)
	}
	staged, err := stageRevertFile(filepath.Join(target.dir, filepath.FromSlash(path.Dir(clean))), content, perm)
	if err != nil {
		return sessionRevertView{}, gitFailure(errSessionRevertFailed, err)
	}
	if err := replaceIfUnchanged(ctx, target.dir, clean, fingerprint, staged, seams); err != nil {
		return sessionRevertView{}, err
	}
	if _, err := prGit(ctx, target.dir, nil, "--literal-pathspecs", "restore", "--source=HEAD", "--staged", "--", clean); err != nil {
		return sessionRevertView{}, gitFailure(errSessionRevertFailed, err)
	}
	return sessionRevertView{Session: target.name, Path: clean}, nil
}

func requireFingerprint(ctx context.Context, dir, clean, fingerprint string) error {
	current, err := prGit(ctx, dir, nil, "hash-object", "--", clean)
	if err != nil {
		return gitFailure(errSessionRevertFailed, err)
	}
	if current != fingerprint {
		return errSessionRevertStale
	}
	return nil
}

func replaceIfUnchanged(ctx context.Context, dir, clean, fingerprint, staged string, seams revertSeams) error {
	file := filepath.Join(dir, filepath.FromSlash(clean))
	if seams.beforeRecheck != nil {
		seams.beforeRecheck(file)
	}
	if err := requireFingerprint(ctx, dir, clean, fingerprint); err != nil {
		return errors.Join(err, os.Remove(staged))
	}
	if err := os.Rename(staged, file); err != nil {
		return errors.Join(gitFailure(errSessionRevertFailed, err), os.Remove(staged))
	}
	return nil
}

func stageRevertFile(dir string, content []byte, perm os.FileMode) (string, error) {
	file, err := os.CreateTemp(dir, revertTempPattern)
	if err != nil {
		return "", err
	}
	staged := file.Name()
	_, writeErr := file.Write(content)
	syncErr := file.Sync()
	closeErr := file.Close()
	chmodErr := os.Chmod(staged, perm)
	if err := errors.Join(writeErr, syncErr, closeErr, chmodErr); err != nil {
		return "", errors.Join(err, os.Remove(staged))
	}
	return staged, nil
}

func headEntry(ctx context.Context, dir, clean string) (string, string, error) {
	out, err := prGit(ctx, dir, nil, "--literal-pathspecs", "ls-tree", "-z", "HEAD", "--", clean)
	if err != nil || out == "" {
		return "", "", err
	}
	fields := strings.Fields(out)
	if len(fields) < 3 {
		return "", "", errRevertMalformedTree
	}
	return fields[0], fields[2], nil
}

func headBlob(ctx context.Context, dir, clean, blob string) ([]byte, error) {
	cmd := runner.Local{}.Command(ctx, dir, "git", "cat-file", "--filters", "--path="+clean, blob)
	gitenv.Extend(cmd, nil)
	gitenv.Untraced(cmd)
	return cmd.Output()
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

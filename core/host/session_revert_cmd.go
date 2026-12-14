package host

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	paramRevertPath   = "path"
	paramRevertHash   = "hash"
	parentDirName     = ".."
	gitDirName        = ".git"
	fingerprintSHA1   = 40
	fingerprintSHA256 = 64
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
)

type sessionRevertView struct {
	Session string `json:"session"`
	Path    string `json:"path"`
}

func sessionRevertVerb(messages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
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
			view, err := revertSessionFile(ctx, target, input.Get(paramRevertPath), input.Get(paramRevertHash))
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

func revertSessionFile(ctx context.Context, target sessionGitTarget, rawPath, rawHash string) (sessionRevertView, error) {
	clean, err := revertPath(rawPath)
	if err != nil {
		return sessionRevertView{}, err
	}
	fingerprint, err := parseFingerprint(rawHash)
	if err != nil {
		return sessionRevertView{}, err
	}
	tracked, err := trackedInHead(ctx, target.dir, clean)
	if err != nil {
		return sessionRevertView{}, gitFailure(errSessionRevertFailed, err)
	}
	if !tracked {
		return sessionRevertView{}, errSessionRevertUntracked
	}
	if err := refuseUnsafeTarget(target.dir, clean); err != nil {
		return sessionRevertView{}, err
	}
	current, err := prGit(ctx, target.dir, nil, "hash-object", "--", clean)
	if err != nil {
		return sessionRevertView{}, gitFailure(errSessionRevertFailed, err)
	}
	if current != fingerprint {
		return sessionRevertView{}, errSessionRevertStale
	}
	if _, err := prGit(ctx, target.dir, nil, "--literal-pathspecs", "restore", "--source=HEAD", "--staged", "--worktree", "--", clean); err != nil {
		return sessionRevertView{}, gitFailure(errSessionRevertFailed, err)
	}
	return sessionRevertView{Session: target.name, Path: clean}, nil
}

func revertPath(raw string) (string, error) {
	if raw == "" || filepath.IsAbs(raw) || slices.Contains(strings.Split(filepath.ToSlash(raw), "/"), parentDirName) {
		return "", errSessionRevertPath
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(raw)))
	if clean == "." || !filepath.IsLocal(filepath.FromSlash(clean)) {
		return "", errSessionRevertPath
	}
	if slices.ContainsFunc(strings.Split(clean, "/"), isGitDirName) {
		return "", errSessionRevertGitDir
	}
	return clean, nil
}

func isGitDirName(part string) bool {
	return strings.EqualFold(part, gitDirName)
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

func trackedInHead(ctx context.Context, dir, clean string) (bool, error) {
	out, err := prGit(ctx, dir, nil, "--literal-pathspecs", "ls-tree", "-z", "--name-only", "HEAD", "--", clean)
	return out != "", err
}

func refuseUnsafeTarget(dir, clean string) error {
	current := dir
	var info fs.FileInfo
	for part := range strings.SplitSeq(clean, "/") {
		current = filepath.Join(current, part)
		var err error
		info, err = os.Lstat(current)
		if err != nil {
			return fmt.Errorf("%w: %w", errSessionRevertAbsent, err)
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return errSessionRevertSymlink
		}
	}
	if !info.Mode().IsRegular() {
		return errSessionRevertAbsent
	}
	return nil
}

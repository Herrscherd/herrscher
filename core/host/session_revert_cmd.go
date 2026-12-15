package host

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"maps"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	paramRevertPath   = "path"
	paramRevertHash   = "hash"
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

func revertPathErrors() sessionPathErrors {
	return sessionPathErrors{
		outside: errSessionRevertPath,
		gitDir:  errSessionRevertGitDir,
		symlink: errSessionRevertSymlink,
		absent:  errSessionRevertAbsent,
	}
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
	return append(gitRefusalFailures(),
		failureCause{errSessionRevertPath, clitext.SessionRevertBadPath},
		failureCause{errSessionRevertGitDir, clitext.SessionRevertGitDir},
		failureCause{errSessionRevertBadHash, clitext.SessionRevertBadHash},
		failureCause{errSessionRevertAbsent, clitext.SessionRevertAbsent},
		failureCause{errSessionRevertSymlink, clitext.SessionRevertSymlink},
		failureCause{errSessionRevertUntracked, clitext.SessionRevertUntracked},
		failureCause{errSessionRevertStale, clitext.SessionRevertStale},
		failureCause{errSessionRevertFailed, clitext.SessionRevertFailed},
	)
}

func revertFailureParams(target sessionGitTarget, rawPath string) clitext.Params {
	params := maps.Clone(target.params)
	params[clitext.ParamPath] = escapeLine(rawPath)
	return params
}

func revertSessionFile(ctx context.Context, target sessionGitTarget, rawPath, rawHash string) (sessionRevertView, error) {
	clean, err := relativeSessionPath(rawPath, revertPathErrors())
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
	if linkErr := refuseLinkedSessionPath(target.dir, clean, revertPathErrors()); linkErr != nil {
		return sessionRevertView{}, linkErr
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

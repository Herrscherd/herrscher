#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

export GOTMPDIR="${GOTMPDIR:-$HOME/.cache/herrscher-gotmp}"
export GOTOOLCHAIN=local
export GOWORK=off

LOCK="${HERRSCHER_GO_LOCK:?set HERRSCHER_GO_LOCK to the shared Go lock file}"
HOST_PKG=./core/host/
STATE_PKG=./core/internal/state/
HOST_PATTERN='LearnedSkills|ApproveDefaults'
STATE_PATTERN='LearnedSkills|AnUnknownStoredLearned'

fail() {
	echo "learned_skills_mutants: $*" >&2
	exit 1
}

gotest() {
	flock "$LOCK" systemd-run --user --scope -q -p MemoryMax=4G go test -count=1 "$@"
}

if ! gotest "$HOST_PKG" -run "$HOST_PATTERN" >/dev/null 2>&1; then
	fail "the unmutated code does not pass its tests"
fi
if ! gotest "$STATE_PKG" -run "$STATE_PATTERN" >/dev/null 2>&1; then
	fail "the unmutated state code does not pass its tests"
fi

killed=0

mutant() {
	local name=$1 file=$2 old=$3 new=$4 pkg=$5 pattern=$6
	local backup
	backup=$(mktemp)
	cp "$file" "$backup"
	python3 -I - "$file" "$old" "$new" <<'PY'
import sys

path, old, new = sys.argv[1], sys.argv[2], sys.argv[3]
with open(path, encoding="utf-8") as source:
    text = source.read()
if text.count(old) != 1:
    sys.exit(f"mutant anchor found {text.count(old)} times in {path}: {old!r}")
with open(path, "w", encoding="utf-8") as target:
    target.write(text.replace(old, new))
PY
	local status=0
	gotest "$pkg" -run "$pattern" >/dev/null 2>&1 || status=$?
	cp "$backup" "$file"
	rm -f "$backup"
	if [ "$status" -eq 0 ]; then
		fail "mutant survived: $name"
	fi
	killed=$((killed + 1))
	echo "killed: $name"
}

mutant "explicit env ignored" core/host/orchestrator_scope.go \
	'if daemonDefault == "" || cfg.Get(learnedSkillsKey) != "" {' \
	'if daemonDefault == "" {' \
	"$HOST_PKG" 'LearnedSkillsDaemonDefault'

mutant "empty daemon default injects a value" core/host/orchestrator_scope.go \
	'if daemonDefault == "" || cfg.Get(learnedSkillsKey) != "" {' \
	'if cfg.Get(learnedSkillsKey) != "" {' \
	"$HOST_PKG" 'LearnedSkillsDaemonDefault'

mutant "daemon on and off inverted" core/host/orchestrator_scope.go \
	'strconv.FormatBool(daemonDefault == state.LearnedSkillsOn)' \
	'strconv.FormatBool(daemonDefault == state.LearnedSkillsOff)' \
	"$HOST_PKG" 'LearnedSkillsDaemonDefault'

mutant "daemon default not read from the state file" core/host/orchestrator_scope.go \
	'return store.ExecutionDefaults().LearnedSkills, nil' \
	'return "", nil' \
	"$HOST_PKG" 'LearnedSkillsDefaultIsRead'

mutant "change not stored" core/internal/state/execution_defaults.go \
	's.LearnedSkills = next.LearnedSkills' \
	's.LearnedSkills = s.LearnedSkills' \
	"$STATE_PKG" 'ALearnedSkillsDefaultSurvivesAReload'

mutant "unknown stored value not revalidated" core/internal/state/execution_defaults.go \
	'	s.revalidateLearnedSkills()' \
	'' \
	"$STATE_PKG" 'AnUnknownStoredLearnedSkills'

mutant "default word does not clear the value" core/host/execution_defaults_cmd.go \
	'		next.LearnedSkills = ""' \
	'		next.LearnedSkills = state.LearnedSkillsOff' \
	"$HOST_PKG" 'ApproveDefaultsSetsTheDaemonLearnedSkillsDefault'

echo "learned_skills_mutants: $killed mutants killed"
echo "learned_skills_mutants: not covered by a mutant: the call sites in seed_orchestrator.go and bridge.go (wiring only)"

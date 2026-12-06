#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

fail() {
	echo "check_only_test: $*" >&2
	exit 1
}

if out=$(CI=1 HERRSCHER_CHECK_ONLY=race-core-hots scripts/check.sh 2>&1); then
	fail "a misspelled job name in HERRSCHER_CHECK_ONLY passed"
fi
if ! grep -qF "race-core-hots" <<<"$out"; then
	fail "the error does not name the misspelled job: $out"
fi

if out=$(CI=1 HERRSCHER_CHECK_ONLY= scripts/check.sh 2>&1); then
	fail "an empty HERRSCHER_CHECK_ONLY passed and would run nothing"
fi

catalogue=$(CI=1 HERRSCHER_CHECK_LIST=1 scripts/check.sh | sort)
matrix=$(python3 -I - .github/workflows/ci.yml <<'PY' | sort
import re
import sys

with open(sys.argv[1], encoding="utf-8") as workflow:
    for line in workflow:
        found = re.match(r"\s+jobs: (\S+)$", line)
        if found:
            for name in found.group(1).split(","):
                print(name)
PY
)
if ! diff <(printf '%s\n' "$catalogue") <(printf '%s\n' "$matrix") > /dev/null; then
	diff <(printf '%s\n' "$catalogue") <(printf '%s\n' "$matrix") >&2 || true
	fail "the matrix of book-quality in ci.yml does not list each check.sh job exactly once (left: check.sh, right: matrix)"
fi

echo "check_only_test: every check.sh job is in exactly one group, and a misspelled or empty name fails"

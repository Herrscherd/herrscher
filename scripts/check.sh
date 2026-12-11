#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
export GOWORK=off

if [ -z "${CI:-}" ] && [ -z "${HERRSCHER_CHECK_SCOPED:-}" ]; then
	exec systemd-run --user --scope -q -p MemoryMax="${HERRSCHER_CHECK_MEMORY:-6G}" -p MemorySwapMax=0 \
		env HERRSCHER_CHECK_SCOPED=1 bash "$(pwd)/scripts/check.sh" "$@"
fi

if [ -z "${CI:-}" ]; then
	check_lock=${HERRSCHER_CHECK_LOCK:-${XDG_RUNTIME_DIR:-/tmp}/herrscher-check.lock}
	exec {check_lock_fd}>>"$check_lock"
	if ! flock -n "$check_lock_fd"; then
		echo "waiting for $check_lock, held by another run" >&2
		if ! flock -w "${HERRSCHER_CHECK_LOCK_WAIT:-3600}" "$check_lock_fd"; then
			echo "$check_lock is still held after ${HERRSCHER_CHECK_LOCK_WAIT:-3600} s, giving up" >&2
			exit 1
		fi
	fi
fi

capped() {
	if [ -n "${CI:-}" ] || [ -n "${HERRSCHER_CHECK_SCOPED:-}" ]; then
		"$@"
	else
		systemd-run --user --scope -p MemoryMax=6G -q "$@"
	fi
}

e2e_budget_ms=240000
e2e_cgroup_env=(PATH HOME GOPATH GOCACHE GOMODCACHE GOFLAGS GOWORK CGO_ENABLED GOTOOLCHAIN)

e2e_capped() {
	if [ -z "${CI:-}" ]; then
		capped "$@"
		return
	fi
	local name assignments=()
	for name in "${e2e_cgroup_env[@]}"; do
		if [ -n "${!name+x}" ]; then
			assignments+=("$name=${!name}")
		fi
	done
	sudo env "${assignments[@]}" /usr/bin/systemd-run --scope --quiet -p MemoryMax=6G -p MemorySwapMax=0 --uid="$(id -u)" --gid="$(id -g)" -- "$@"
}

e2e_cgroup_control() {
	e2e_capped sh -c 'test "$(cat "/sys/fs/cgroup$(sed -n "s/^0:://p" /proc/self/cgroup)/memory.max")" = 6442450944'
}

regenerated_copy=$(mktemp -d)
lint_tools=$(mktemp -d)
golangci_bin_dir=${HERRSCHER_LINT_CACHE:-$lint_tools}
job_logs=$(mktemp -d)

stop_process_tree() {
	local child
	for child in $(pgrep -P "$1"); do
		stop_process_tree "$child"
	done
	kill "$1" 2>/dev/null || true
}

stop_running_jobs() {
	local pid
	for pid in $(jobs -p); do
		stop_process_tree "$pid"
	done
}

trap 'stop_running_jobs; rm -rf "$regenerated_copy" "$lint_tools" "$job_logs"' EXIT
trap 'exit 130' INT TERM

job_names=()
job_pids=()

timed() {
	local name=$1 started=$SECONDS
	shift
	"$@"
	echo "$name took $((SECONDS - started)) s"
}

default_jobs=1
if [ -n "${CI:-}" ]; then
	default_jobs=5
fi
max_jobs=${HERRSCHER_CHECK_JOBS:-$default_jobs}
local_test_parallelism=${HERRSCHER_CHECK_TEST_PARALLELISM:-3}

capped_parallelism() {
	if [ -n "${CI:-}" ] || [ "$1" -le "$local_test_parallelism" ]; then
		echo "$1"
	else
		echo "$local_test_parallelism"
	fi
}

declared_names=()
declared_specs=()

start_job() {
	declared_names+=("$1")
	declared_specs+=("$(printf '%q ' "$@")")
}

launch_job() {
	local name=$1
	shift
	while [ "$(jobs -rp | wc -l)" -ge "$max_jobs" ]; do
		wait -n || true
	done
	timed "$name" "$@" > "$job_logs/$name.log" 2>&1 &
	job_names+=("$name")
	job_pids+=("$!")
}

launch_declared_jobs() {
	local index name
	for index in "${!declared_names[@]}"; do
		name=${declared_names[$index]}
		if [ -n "${HERRSCHER_CHECK_ONLY:-}" ] && [[ ",$HERRSCHER_CHECK_ONLY," != *",$name,"* ]]; then
			continue
		fi
		eval "launch_job ${declared_specs[$index]}"
	done
}

wait_jobs() {
	local index name status=0 failed=()
	for index in "${!job_pids[@]}"; do
		name=${job_names[$index]}
		if ! wait "${job_pids[$index]}"; then
			failed+=("$name")
			status=1
		fi
	done
	for name in "${failed[@]}"; do
		echo "=== $name failed" >&2
		cat "$job_logs/$name.log" >&2
	done
	for name in "${job_names[@]}"; do
		tail -n 1 "$job_logs/$name.log"
	done
	return "$status"
}

regenerated_from_scratch() {
	cp -a . "$regenerated_copy"
	local generated_file
	find "$regenerated_copy" -name '*.go' -type f -not -path '*/.git/*' -exec awk '
		FNR == 1 { before_package = 1 }
		/^package / { before_package = 0 }
		before_package && /^\/\/ Code generated .* DO NOT EDIT\.$/ { print FILENAME; nextfile }
	' {} + | while IFS= read -r generated_file; do
		rm -- "$generated_file"
	done
	(cd "$regenerated_copy" && capped go generate ./...)
	diff -r --exclude=.git . "$regenerated_copy"
}

no_dash_punctuation() {
	if git grep -nP '[\x{2013}\x{2014}]' -- ':!go.sum'; then
		echo "em or en dash used as punctuation" >&2
		return 1
	fi
}

e2e_only_tests() {
	local pkg=$1
	local untagged tagged only
	if ! untagged=$(capped go test -list '^Test' "$pkg"); then
		echo "$pkg: go test -list failed without tags" >&2
		return 1
	fi
	if ! tagged=$(capped go test -tags e2e -list '^Test' "$pkg"); then
		echo "$pkg: go test -list failed with -tags e2e" >&2
		return 1
	fi
	only=$(comm -13 <(grep '^Test' <<<"$untagged" | sort -u) <(grep '^Test' <<<"$tagged" | sort -u))
	if [ -z "$only" ]; then
		echo "$pkg: no test exists only under -tags e2e, the e2e pass would run nothing" >&2
		return 1
	fi
	printf '%s\n' "$only"
}

runs_without_skip() {
	local pattern=$1 pkg=$2 log
	if ! log=$(capped go test -count=1 -v -run "$pattern" "$pkg"); then
		printf '%s\n' "$log"
		return 1
	fi
	if grep -- '--- SKIP' <<<"$log" >&2; then
		echo "$pkg: a test that needs a folder outside every git repository was skipped, point TMPDIR outside any repository" >&2
		return 1
	fi
	if ! grep -q -- '--- PASS' <<<"$log"; then
		echo "$pkg: no test matches $pattern" >&2
		return 1
	fi
}

test_shards=(./plugins/terminal/tui/:6 ./core/internal/manager/:3 ./manage/:3 ./:3)
hash_shards=(./core/host/:12:3)

race_batch() {
	local dir=$1 binary=$2 pattern=$3 log
	log=$(mktemp "$binary.XXXXXX.log")
	if ! (cd "$dir" && capped "$binary" -test.paniconexit0 -test.shuffle=on -test.timeout=30m -test.run "^($pattern)\$") > "$log" 2>&1; then
		cat "$log"
		return 1
	fi
}

names_in_part() {
	local part=$1 parts=$2 name
	while IFS= read -r name; do
		if [ $(( $(printf '%s' "$name" | cksum | cut -d' ' -f1) % parts )) -eq $(( part - 1 )) ]; then
			printf '%s\n' "$name"
		fi
	done
}

race_tests_in_shards() {
	local pkg=$1 workers part=${3:-} parts=${4:-} dir binary names batch_size
	workers=$(capped_parallelism "$2")
	dir=$(go list -f '{{.Dir}}' "$pkg")
	binary="$job_logs/$(package_label "$pkg").test"
	capped go test -race -c -o "$binary" "$pkg"
	names=$(cd "$dir" && "$binary" -test.list '^(Test|Example|Fuzz)' | grep -E '^(Test|Example|Fuzz)')
	if [ -n "$parts" ]; then
		names=$(names_in_part "$part" "$parts" <<<"$names")
	fi
	if [ -z "$names" ]; then
		echo "no test of $pkg in this part"
		return 0
	fi
	batch_size=$(( ($(wc -l <<<"$names") + workers * 8 - 1) / (workers * 8) ))
	export -f capped race_batch
	shuf <<<"$names" | xargs -d '\n' -n "$batch_size" | tr ' ' '|' |
		xargs -d '\n' -P "$workers" -n 1 bash -c 'race_batch "$@"' race_batch "$dir" "$binary"
}

whole_repository_readers=(./internal/productionlayout/ ./tools/i18ncheck/ ./tools/commentcheck/ ./tools/membench/)
full_run_triggers='^(go\.mod|go\.sum|scripts/|\.golangci\.yml$)'
files_read_by_tests=(docs/terminal-ui.md:./plugins/terminal/tui/ plugins.go:./manage/ core/:./ e2e/:./ internal/:./ manage/:./ platformtext/:./ plugins/:./ tools/:./)

changed_files() {
	local base
	base=$(git merge-base HEAD "${HERRSCHER_CHECK_BASE:-origin/master}") || return 1
	git diff --name-only --no-renames "$base" || return 1
	git ls-files --others --exclude-standard || return 1
}

package_of_each_file() {
	local root module
	root=$(pwd -P) || return 1
	module=$(go list -m) || return 1
	go list -f '{{.Dir}} {{.ImportPath}}' ./... > "$job_logs/package-dirs" || return 1
	awk -v root="$root" -v module="$module" '
		NR != FNR && $0 == "" { next }
		NR == FNR {
			dir = $1
			if (dir == root) dir = "."
			else if (index(dir, root "/") == 1) dir = substr(dir, length(root) + 2)
			packages[dir] = $2
			next
		}
		{
			dir = $0
			while (1) {
				if (index(dir, "/") == 0) { dir = "."; break }
				sub("/[^/]*$", "", dir)
				if (dir in packages) break
			}
			print (dir in packages) ? packages[dir] : module
		}' "$job_logs/package-dirs" -
}

packages_reading_changed_files() {
	local entry file
	while IFS= read -r file; do
		for entry in "${files_read_by_tests[@]}"; do
			case $file in
			"${entry%%:*}"*) go list "${entry#*:}" || return 1 ;;
			esac
		done
	done
}

touched_packages() {
	package_of_each_file <<<"$1" || return 1
	packages_reading_changed_files <<<"$1" || return 1
}

selected_packages() {
	local changed touched every_package
	every_package=$(go list -f '{{.ImportPath}}|{{join .Deps " "}}|{{join .TestImports " "}} {{join .XTestImports " "}}' ./...) || return 1
	if ! changed=$(changed_files); then
		echo "no merge base with ${HERRSCHER_CHECK_BASE:-origin/master}, running every package" >&2
		cut -d'|' -f1 <<<"$every_package"
		return
	fi
	if [ -n "${HERRSCHER_CHECK_FULL:-}" ] || [ -z "$changed" ] || grep -qE "$full_run_triggers" <<<"$changed"; then
		cut -d'|' -f1 <<<"$every_package"
		return
	fi
	touched=$(touched_packages "$changed") || return 1
	go list "${whole_repository_readers[@]}" || return 1
	awk -F'|' -v changed="$touched" '
		BEGIN { split(changed, list, "\n"); for (i in list) touched[list[i]] = 1 }
		{
			path[NR] = $1; tests[NR] = $3
			reached = ($1 in touched)
			split($2, deps, " ")
			for (i in deps) if (deps[i] in touched) reached = 1
			if (reached) affected[$1] = 1
		}
		END {
			for (n = 1; n <= NR; n++) {
				hit = (path[n] in affected)
				split(tests[n], imports, " ")
				for (i in imports) if (imports[i] in affected) hit = 1
				if (hit) print path[n]
			}
		}' <<<"$every_package"
}

race_tests_unsharded() {
	local entry sharded=() sharded_paths unsharded_list grep_status=0 unsharded=() parallelism=()
	for entry in "${test_shards[@]}" "${hash_shards[@]}"; do
		sharded+=("${entry%%:*}")
	done
	sharded_paths=$(go list "${sharded[@]}")
	unsharded_list=$(grep -vxF "$sharded_paths" "$job_logs/selected-packages") || grep_status=$?
	if [ "$grep_status" -gt 1 ]; then
		return "$grep_status"
	fi
	if [ -z "$unsharded_list" ]; then
		echo "no other package touched by the change"
		return
	fi
	mapfile -t unsharded <<<"$unsharded_list"
	if [ -z "${CI:-}" ]; then
		parallelism=(-p "$local_test_parallelism")
	fi
	capped go test -race "${parallelism[@]}" -shuffle=on -timeout 30m "${unsharded[@]}"
}

e2e_scenarios() {
	local host_only membench_only started_ms elapsed_ms
	host_only=$(e2e_only_tests ./core/host/)
	membench_only=$(e2e_only_tests ./tools/membench/)
	e2e_only_tests ./e2e/... > /dev/null
	if [ -n "${CI:-}" ]; then
		e2e_cgroup_control
	fi
	e2e_capped go test -tags e2e -run '^$' ./e2e/... ./core/host/ ./tools/membench/ .
	e2e_capped env CGO_ENABLED=0 GOWORK=off go build -tags e2e -o "$lint_tools/herrscher" .
	started_ms=$(date +%s%3N)
	e2e_capped go test -tags e2e -count=1 -timeout 2m ./e2e/...
	e2e_capped go test -tags e2e -count=1 -timeout 2m -v -run "^($(paste -sd'|' <<<"$host_only"))\$" ./core/host/
	e2e_capped go test -tags e2e -count=1 -timeout 2m -v -run "^($(paste -sd'|' <<<"$membench_only"))\$" ./tools/membench/
	e2e_capped go test -tags e2e -count=1 -timeout 2m -run '^TestE2EAttachedWindow' .
	elapsed_ms=$(( $(date +%s%3N) - started_ms ))
	if [ "$elapsed_ms" -gt "$e2e_budget_ms" ]; then
		echo "the e2e suite took ${elapsed_ms} ms, over the ${e2e_budget_ms} ms budget" >&2
		return 1
	fi
}

source_rules() {
	go mod tidy -diff
	go mod verify
	go run ./tools/commentcheck .
	go run ./tools/i18ncheck .
	no_dash_punctuation
}

lint_windows() {
	GOOS=windows capped "$golangci_bin_dir/golangci-lint" run --allow-parallel-runners ./...
}

package_label() {
	local label
	label=$(tr -s '/.' '--' <<<"$1")
	label=${label#-}
	label=${label%-}
	echo "${label:-root}"
}

cross_builds() {
	CGO_ENABLED=0 capped go build -p 8 ./...
	CGO_ENABLED=0 GOOS=windows capped go vet -p 8 ./...
	CGO_ENABLED=0 GOOS=darwin capped go build -p 8 ./...
}

golangci_lint=github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
govulncheck=golang.org/x/vuln/cmd/govulncheck@v1.10.0

check_only_names() {
	local name job known requested
	if [ -z "${HERRSCHER_CHECK_ONLY+x}" ]; then
		return 0
	fi
	if [ -z "$HERRSCHER_CHECK_ONLY" ]; then
		echo "HERRSCHER_CHECK_ONLY is set but names no job: the group would run nothing" >&2
		return 1
	fi
	IFS=, read -r -a requested <<<"$HERRSCHER_CHECK_ONLY"
	for name in "${requested[@]}"; do
		known=
		for job in "${declared_names[@]}"; do
			if [ "$name" = "$job" ]; then
				known=1
			fi
		done
		if [ -z "$known" ]; then
			echo "HERRSCHER_CHECK_ONLY names '$name', which is no job of check.sh. The jobs are: ${declared_names[*]}" >&2
			return 1
		fi
	done
}

check_only_started() {
	local name started_name started requested
	if [ -z "${HERRSCHER_CHECK_ONLY+x}" ]; then
		return 0
	fi
	IFS=, read -r -a requested <<<"$HERRSCHER_CHECK_ONLY"
	for name in "${requested[@]}"; do
		started=
		for started_name in "${job_names[@]}"; do
			if [ "$name" = "$started_name" ]; then
				started=1
			fi
		done
		if [ -z "$started" ]; then
			echo "HERRSCHER_CHECK_ONLY requested job '$name', which check.sh did not start on this runner" >&2
			return 1
		fi
	done
}

race_shard() {
	local pkg=$1 workers=$2 part=${3:-} parts=${4:-} shard_path
	shard_path=$(go list "$pkg")
	if grep -qxF "$shard_path" "$job_logs/selected-packages"; then
		race_tests_in_shards "$pkg" "$workers" "$part" "$parts"
	else
		echo "no package of $shard_path touched by the change"
	fi
}

write_selected_packages() {
	local selected
	selected=$(selected_packages)
	sort -u <<<"$selected" > "$job_logs/selected-packages"
	echo "race tests on $(wc -l < "$job_logs/selected-packages") of $(go list ./... | wc -l) packages"
}

if [ "$(uname -s)" = Linux ]; then
	start_job e2e e2e_scenarios
else
	echo "skipping the e2e scenarios: they run on Linux only" >&2
fi
for entry in "${test_shards[@]}"; do
	start_job "race-$(package_label "${entry%:*}")" race_shard "${entry%:*}" "${entry##*:}"
done
for entry in "${hash_shards[@]}"; do
	pkg=${entry%%:*}
	workers=${entry#*:}
	workers=${workers%%:*}
	parts=${entry##*:}
	for ((part = 1; part <= parts; part++)); do
		start_job "race-$(package_label "$pkg")-$part" race_shard "$pkg" "$workers" "$part" "$parts"
	done
done
start_job race-others race_tests_unsharded
start_job lint-fmt capped "$golangci_bin_dir/golangci-lint" fmt --diff
start_job lint-e2e capped "$golangci_bin_dir/golangci-lint" run --allow-parallel-runners --build-tags e2e ./...
start_job lint capped "$golangci_bin_dir/golangci-lint" run --allow-parallel-runners ./...
start_job lint-windows lint_windows
start_job source-rules source_rules
start_job regenerate regenerated_from_scratch
start_job worktree-skip runs_without_skip '^TestOutsideAnyRepositoryTellsAFolderOfNoRepositoryFromAFolderOfOne$' ./core/internal/worktree/
start_job cross-builds cross_builds
start_job govulncheck capped go run "$govulncheck" ./...

if [ -n "${HERRSCHER_CHECK_LIST:-}" ]; then
	printf '%s\n' "${declared_names[@]}"
	exit 0
fi
check_only_names || exit 1

if [ ! -x "$golangci_bin_dir/golangci-lint" ]; then
	mkdir -p "$golangci_bin_dir"
	GOBIN=$golangci_bin_dir capped go install "$golangci_lint"
fi

write_selected_packages
launch_declared_jobs
check_only_started || exit 1
status=0
wait_jobs || status=$?
memory_peak_file="/sys/fs/cgroup$(sed -n 's/^0:://p' /proc/self/cgroup)/memory.peak"
if [ -n "${HERRSCHER_CHECK_SCOPED:-}" ] && [ -r "$memory_peak_file" ]; then
	echo "memory peak $(( $(cat "$memory_peak_file") / 1048576 )) MiB"
fi
exit "$status"

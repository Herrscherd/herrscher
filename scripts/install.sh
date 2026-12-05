#!/bin/sh
set -eu

repo=Herrscherd/herrscher

fail() {
	echo "herrscher install: $*" >&2
	exit 1
}

if [ -z "${HERRSCHER_INSTALL_DIR:-}" ] && [ -z "${HOME:-}" ]; then
	fail "HOME is not set: set HERRSCHER_INSTALL_DIR to the directory to install into"
fi
dir=${HERRSCHER_INSTALL_DIR:-$HOME/.local/bin}

need() {
	command -v "$1" >/dev/null 2>&1 || fail "$1 is required"
}

need tar
need uname

releases=${HERRSCHER_RELEASES_URL:-}
if [ -n "$releases" ]; then
	need curl
else
	need gh
	gh auth status >/dev/null 2>&1 || fail "gh is not signed in: run gh auth login with an account that can read $repo"
fi

case $(uname -s) in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) fail "no prebuilt binary for $(uname -s): use go install github.com/$repo@latest" ;;
esac

case $(uname -m) in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) fail "no prebuilt binary for $(uname -m): use go install github.com/$repo@latest" ;;
esac

tag=${HERRSCHER_VERSION:-}
if [ -z "$tag" ]; then
	[ -z "$releases" ] || fail "HERRSCHER_RELEASES_URL needs HERRSCHER_VERSION"
	tag=$(gh release view -R "$repo" --json tagName -q .tagName) ||
		fail "could not reach the latest release of $repo: set HERRSCHER_VERSION to a tag"
fi
case $tag in
v[0-9]*) ;;
*) fail "could not find the latest release (got '$tag')" ;;
esac

if command -v sha256sum >/dev/null 2>&1; then
	sum="sha256sum"
elif command -v shasum >/dev/null 2>&1; then
	sum="shasum -a 256"
else
	fail "sha256sum or shasum is required"
fi

name="herrscher_${tag}_${os}_${arch}"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

fetch() {
	if [ -n "$releases" ]; then
		curl -fsSL -o "$work/$1" "$releases/download/$tag/$1"
	else
		gh release download "$tag" -R "$repo" -D "$work" -p "$1"
	fi
}

fetch "$name.tar.gz" || fail "no archive $name.tar.gz in $tag"
fetch checksums.txt || fail "no checksums.txt in $tag"

expected=$(awk -v file="$name.tar.gz" '$2 == file { print $1 }' "$work/checksums.txt")
[ -n "$expected" ] || fail "checksums.txt has no line for $name.tar.gz"
actual=$(cd "$work" && $sum "$name.tar.gz" | awk '{ print $1 }')
[ "$expected" = "$actual" ] || fail "checksum mismatch for $name.tar.gz"

tar -C "$work" -xzf "$work/$name.tar.gz"
mkdir -p "$dir"
install -m 755 "$work/$name/herrscher" "$dir/herrscher"

echo "herrscher $tag installed in $dir"
case ":$PATH:" in
*":$dir:"*) ;;
*) echo "add $dir to your PATH" ;;
esac
echo "next: herrscher setup"

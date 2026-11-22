#!/usr/bin/env bash
# Installs or updates OpenLune for the current user on macOS or Linux:
#
#   curl -fsSL https://openlune.io/install.sh | bash
#
# It replaces only the openlune binary in ~/.local/bin. Set OPENLUNE_VERSION to
# a release tag, such as v0.1.0, to install that release instead of the latest.

set -euo pipefail

releases="https://github.com/dominikbraun/openlune/releases"
install_dir="$HOME/.local/bin"
work=""

fail() {
	echo "openlune install: $*" >&2
	exit 1
}

host_platform() {
	local os arch
	os="$(uname -s)"
	arch="$(uname -m)"

	case "$os/$arch" in
	Darwin/arm64) echo darwin_arm64 ;;
	Darwin/x86_64) echo darwin_amd64 ;;
	Linux/x86_64) echo linux_amd64 ;;
	*) fail "OpenLune has no release for $os $arch; see $releases for the supported platforms" ;;
	esac
}

release_version() {
	if [ -n "${OPENLUNE_VERSION:-}" ]; then
		echo "$OPENLUNE_VERSION"
		return
	fi

	# GitHub redirects the latest release to its tag page.
	local latest
	latest="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "$releases/latest")" ||
		fail "find the latest release at $releases/latest"

	case "$latest" in
	*/releases/tag/*) echo "${latest##*/}" ;;
	*) fail "find the latest release: $releases/latest led to $latest" ;;
	esac
}

sha256() {
	if command -v sha256sum >/dev/null; then
		sha256sum "$1" | awk '{ print $1 }'
	else
		shasum -a 256 "$1" | awk '{ print $1 }'
	fi
}

main() {
	local platform version archive base expected actual target installed
	platform="$(host_platform)"
	version="$(release_version)"
	archive="openlune_${version}_${platform}.tar.gz"
	base="$releases/download/$version"

	work="$(mktemp -d)"
	trap 'rm -rf "$work"' EXIT

	echo "Downloading OpenLune $version for $platform"
	curl -fsSL -o "$work/$archive" "$base/$archive" ||
		fail "download $base/$archive; see $releases for available releases"
	curl -fsSL -o "$work/checksums.txt" "$base/checksums.txt" ||
		fail "download $base/checksums.txt"

	expected="$(awk -v name="$archive" '$2 == name { print $1 }' "$work/checksums.txt")"
	[ -n "$expected" ] || fail "$base/checksums.txt has no entry for $archive"

	actual="$(sha256 "$work/$archive")"
	[ "$actual" = "$expected" ] ||
		fail "checksum mismatch for $archive: expected $expected, got $actual"

	mkdir -p "$work/extract"
	tar -xzf "$work/$archive" -C "$work/extract" || fail "extract $archive"

	# Stage next to the target so the final rename is atomic and replaces a
	# binary that MCP servers started by an AI client may still be running.
	target="$install_dir/openlune"
	mkdir -p "$install_dir" || fail "create $install_dir"
	cp "$work/extract/openlune" "$target.new" || fail "write $target.new"
	chmod 755 "$target.new"
	mv -f "$target.new" "$target" || fail "replace $target"

	installed="$("$target" version)" || fail "run $target version"
	echo "Installed OpenLune $installed to $target"

	case ":$PATH:" in
	*":$install_dir:"*)
		if [ "$(command -v openlune)" != "$target" ]; then
			echo "Note: $(command -v openlune) comes first on your PATH; remove it to use $target."
		fi
		;;
	*)
		echo "Add $install_dir to your PATH, for example in ~/.zshrc or ~/.bashrc:"
		echo "  export PATH=\"$install_dir:\$PATH\""
		;;
	esac
}

# Running only after the whole script has arrived protects against executing a
# truncated download.
main "$@"

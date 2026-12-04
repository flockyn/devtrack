#!/bin/bash
# DevTrack installer for Linux and macOS.
#
#   curl -fsSL https://flockyn.github.io/devtrack/install.sh | bash
#
# Options (environment variables):
#   DEVTRACK_VERSION       version to install, such as v0.1.0 (default: latest)
#   DEVTRACK_INSTALL_DIR   where to put the binary (default: /usr/local/bin)
#   DEVTRACK_REPO          GitHub repository to download from (default: flockyn/devtrack)
#   DEVTRACK_DOWNLOAD_URL  base URL of the releases (default: https://github.com/$DEVTRACK_REPO/releases)

set -eu

# Everything runs inside main, so a download cut off halfway runs nothing.
main() {
	repo="${DEVTRACK_REPO:-flockyn/devtrack}"
	version="${DEVTRACK_VERSION:-latest}"
	releases="${DEVTRACK_DOWNLOAD_URL:-https://github.com/$repo/releases}"
	bin_dir="${DEVTRACK_INSTALL_DIR:-/usr/local/bin}"

	os=$(uname -s | tr '[:upper:]' '[:lower:]')
	case "$os" in
	linux | darwin) ;;
	mingw* | msys* | cygwin*)
		die "on Windows run in PowerShell: iwr https://flockyn.github.io/devtrack/install.ps1 | iex"
		;;
	*) die "unsupported OS: $os" ;;
	esac

	arch=$(uname -m)
	case "$arch" in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) die "unsupported architecture: $arch" ;;
	esac

	if [ "$version" = latest ]; then
		base="$releases/latest/download"
	else
		version="v${version#v}"
		base="$releases/download/$version"
	fi
	asset="devtrack_${os}_${arch}.tar.gz"

	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT INT TERM

	say "🚀 Starting DevTrack installation..."
	say "📥 Fetching $asset ($version)..."
	fetch "$base/$asset" "$tmp/$asset"
	fetch "$base/checksums.txt" "$tmp/checksums.txt"

	expected=$(awk -v f="$asset" '$2 == f { print $1 }' "$tmp/checksums.txt")
	[ -n "$expected" ] || die "$asset is not listed in checksums.txt"
	actual=$(sha256 "$tmp/$asset")
	[ "$expected" = "$actual" ] || die "checksum mismatch for $asset (expected $expected, got $actual)"
	say "🔒 Checksum verified"

	tar -xzf "$tmp/$asset" -C "$tmp" devtrack
	sudo=""
	if ! mkdir -p "$bin_dir" 2>/dev/null || [ ! -w "$bin_dir" ]; then
		command -v sudo >/dev/null 2>&1 || die "$bin_dir is not writable; set DEVTRACK_INSTALL_DIR=\$HOME/.local/bin"
		sudo="sudo"
		say "🔑 $bin_dir needs sudo"
		$sudo mkdir -p "$bin_dir"
	fi
	$sudo install -m 755 "$tmp/devtrack" "$bin_dir/devtrack"
	say "✅ Installed $("$bin_dir/devtrack" --version 2>/dev/null || echo devtrack) to $bin_dir/devtrack"

	cat <<EOF

Next:
  devtrack init      # write the config (readable only by you) and open it
  devtrack install   # set up the Git hooks
EOF
}

say() { printf '%s\n' "$*"; }

die() {
	printf '❌ %s\n' "$*" >&2
	exit 1
}

fetch() {
	curl -fsSL --retry 3 -o "$2" "$1" || die "download failed: $1"
}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | awk '{ print $1 }'
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | awk '{ print $1 }'
	else
		die "sha256sum or shasum is required"
	fi
}

main "$@"

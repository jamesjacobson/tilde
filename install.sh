#!/bin/sh
# Install tilde into ~/.local/bin and, if given a dotfiles repo URL, run
# `tilde init` with it. Any further arguments are passed to `tilde init`.
#
#   curl -fsSL https://github.com/jamesjacobson/tilde/releases/latest/download/install.sh | sh -s -- <git-url> [--yes]
#
# Environment:
#   TILDE_BASE_URL     where release files are downloaded from
#                      (default: the latest GitHub release)
#   TILDE_INSTALL_DIR  where the binary goes (default: ~/.local/bin)
set -eu

TILDE_REPO=jamesjacobson/tilde
BASE_URL=${TILDE_BASE_URL:-https://github.com/$TILDE_REPO/releases/latest/download}
INSTALL_DIR=${TILDE_INSTALL_DIR:-$HOME/.local/bin}

die() {
	echo "install.sh: $*" >&2
	exit 1
}

have() { command -v "$1" >/dev/null 2>&1; }

detect_os() {
	case $(uname -s) in
	Linux) echo linux ;;
	Darwin) echo darwin ;;
	*) die "unsupported OS: $(uname -s)" ;;
	esac
}

detect_arch() {
	case $(uname -m) in
	x86_64 | amd64) echo amd64 ;;
	aarch64 | arm64) echo arm64 ;;
	*) die "unsupported architecture: $(uname -m)" ;;
	esac
}

download() { # url dest
	if have curl; then
		curl -fsSL -o "$2" "$1"
	elif have wget; then
		wget -q -O "$2" "$1"
	else
		die "curl or wget is required"
	fi
}

sha256() {
	if have sha256sum; then
		sha256sum "$1" | cut -d' ' -f1
	elif have shasum; then
		shasum -a 256 "$1" | cut -d' ' -f1
	else
		die "sha256sum or shasum is required"
	fi
}

main() {
	# Check for git first, so a bootstrap fails before downloading anything.
	if [ $# -gt 0 ] && ! have git; then
		die "git is required to clone your dotfiles; install it and run this again"
	fi

	os=$(detect_os)
	arch=$(detect_arch)
	archive="tilde_${os}_${arch}.tar.gz"

	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT INT TERM

	echo "Downloading $archive from $BASE_URL"
	download "$BASE_URL/$archive" "$tmp/$archive" || die "download failed: $BASE_URL/$archive"
	download "$BASE_URL/checksums.txt" "$tmp/checksums.txt" || die "download failed: $BASE_URL/checksums.txt"

	want=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1 }' "$tmp/checksums.txt")
	[ -n "$want" ] || die "no checksum for $archive in checksums.txt"
	got=$(sha256 "$tmp/$archive")
	[ "$got" = "$want" ] || die "checksum mismatch for $archive (expected $want, got $got)"

	tar -xzf "$tmp/$archive" -C "$tmp" tilde
	mkdir -p "$INSTALL_DIR"
	# Install via a temp name and rename, so a running tilde is never truncated.
	cp "$tmp/tilde" "$INSTALL_DIR/.tilde.new"
	chmod 755 "$INSTALL_DIR/.tilde.new"
	mv -f "$INSTALL_DIR/.tilde.new" "$INSTALL_DIR/tilde"
	echo "Installed $INSTALL_DIR/tilde"

	case ":$PATH:" in
	*":$INSTALL_DIR:"*) ;;
	*) echo "Note: $INSTALL_DIR is not in your PATH; add it to your shell profile." ;;
	esac

	[ $# -gt 0 ] || return 0

	# Under `curl | sh`, stdin is the script itself, so read answers from the
	# terminal if there is one. Without a terminal, tilde refuses to apply
	# unless --yes is passed through.
	if [ -t 0 ]; then
		"$INSTALL_DIR/tilde" init "$@"
	elif (: </dev/tty) 2>/dev/null; then
		"$INSTALL_DIR/tilde" init "$@" </dev/tty
	else
		"$INSTALL_DIR/tilde" init "$@" </dev/null
	fi
}

main "$@"

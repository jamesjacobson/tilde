#!/bin/sh
# Bootstrap end-to-end test: in a fresh Debian container, run install.sh
# against locally built release archives and a fixture dotfiles repo, with
# --yes passed through to tilde init. Requires docker (or podman as docker).
#
#   make bootstrap-test
set -eu

cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

arch=$(go env GOARCH)
archive="tilde_linux_${arch}.tar.gz"

# Release files, named as .goreleaser.yaml names them.
mkdir -p "$work/release"
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$work/tilde" .
tar -czf "$work/release/$archive" -C "$work" tilde
(cd "$work/release" && sha256sum "$archive" >checksums.txt)

# Fixture dotfiles repo.
mkdir -p "$work/dotfiles/home"
echo '# fixture zshrc' >"$work/dotfiles/home/.zshrc"
git -C "$work/dotfiles" init -q
git -C "$work/dotfiles" add -A
git -C "$work/dotfiles" -c user.name=t -c user.email=t@example.invalid commit -q -m fixture

docker run --rm \
	-v "$PWD/install.sh:/src/install.sh:ro" \
	-v "$work/release:/release:ro" \
	-v "$work/dotfiles:/dotfiles:ro" \
	debian:stable-slim sh -euc '
		apt-get update -qq >/dev/null
		apt-get install -y -qq curl git ca-certificates >/dev/null
		useradd -m tester
		su tester -c "
			set -eu
			git config --global --add safe.directory /dotfiles/.git
			TILDE_BASE_URL=file:///release sh /src/install.sh file:///dotfiles --yes
			test \"\$(readlink ~/.zshrc)\" = \"\$HOME/.dotfiles/home/.zshrc\"
			echo bootstrap-test: OK
		"
	'

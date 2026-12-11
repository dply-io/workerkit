#!/bin/sh
# Install workerkit into ~/.local/bin (no sudo, no telemetry). Verifies the tarball's sha256
# against checksums.txt from the same place before unpacking.
#
#   curl -fsSL https://raw.githubusercontent.com/dply-io/workerkit/main/install.sh | sh
#
# WORKERKIT_BASE overrides where the release comes from (a URL or a directory holding
# checksums.txt and the tarballs); the default is the latest GitHub release.
#
# WORKERKIT_PREFIX changes the install root (default ~/.local). Needs curl or wget (URLs only), tar, and sha256sum or shasum.
set -eu

BASE=${WORKERKIT_BASE:-https://github.com/dply-io/workerkit/releases/latest/download}
PREFIX=${WORKERKIT_PREFIX:-$HOME/.local}

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in linux|darwin) ;; *) echo "unsupported OS: $os" >&2; exit 1 ;; esac
arch=$(uname -m)
case "$arch" in x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; *) echo "unsupported CPU: $arch" >&2; exit 1 ;; esac

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

fetch() { # fetch NAME: a file from BASE into $tmp
  case "$BASE" in
    http://*|https://*)
      if command -v curl >/dev/null 2>&1; then curl -fsSL "$BASE/$1" -o "$tmp/$1"
      elif command -v wget >/dev/null 2>&1; then wget -q "$BASE/$1" -O "$tmp/$1"
      else echo "need curl or wget" >&2; exit 1; fi ;;
    *) cp "$BASE/$1" "$tmp/$1" ;;
  esac
}

fetch checksums.txt
line=$(grep "_${os}_${arch}\.tar\.gz\$" "$tmp/checksums.txt" | head -n 1 || true)
[ -n "$line" ] || { echo "no ${os}/${arch} build in checksums.txt" >&2; exit 1; }
want=${line%% *}
file=${line##* }
file=${file#\*}   # sha256sum -b marks binary files with a leading *
fetch "$file"

if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$tmp/$file" | cut -d' ' -f1)
elif command -v shasum >/dev/null 2>&1; then got=$(shasum -a 256 "$tmp/$file" | cut -d' ' -f1)
else echo "need sha256sum or shasum" >&2; exit 1; fi
[ "$got" = "$want" ] || { echo "checksum mismatch for $file: expected $want, got $got" >&2; exit 1; }

mkdir -p "$PREFIX/bin"
tar -xzf "$tmp/$file" -C "$tmp" workerkit
mv "$tmp/workerkit" "$PREFIX/bin/workerkit"
chmod 755 "$PREFIX/bin/workerkit"
echo "installed $PREFIX/bin/workerkit"
case ":$PATH:" in *":$PREFIX/bin:"*) ;; *) echo "add $PREFIX/bin to your PATH" ;; esac

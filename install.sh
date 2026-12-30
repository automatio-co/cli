#!/bin/sh
# Installs the automatio command from its GitHub release and checks its checksum.
#   AUTOMATIO_VERSION  a version such as 1.0.0 (default: the newest)
#   AUTOMATIO_BIN_DIR  where to put it (default: ~/.local/bin)
set -eu

fail() {
  echo "install.sh: $1" >&2
  exit 1
}

main() {
  case "$(uname -s)" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) fail "no build for $(uname -s) here; on Windows use Scoop or npm: https://github.com/automatio-co/cli#install" ;;
  esac
  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) fail "no build for $(uname -m)" ;;
  esac

  releases=https://github.com/automatio-co/cli/releases
  if [ -n "${AUTOMATIO_VERSION:-}" ] && [ "$AUTOMATIO_VERSION" != latest ]; then
    from="$releases/download/v${AUTOMATIO_VERSION#v}"
  else
    from="$releases/latest/download"
  fi
  archive="automatio_${os}_${arch}.tar.gz"
  bin_dir="${AUTOMATIO_BIN_DIR:-$HOME/.local/bin}"

  work="$(mktemp -d)"
  trap 'rm -rf "$work"' EXIT
  fetch "$from/$archive" "$work/$archive"
  fetch "$from/checksums.txt" "$work/checksums.txt"
  want="$(awk -v name="$archive" '$2 == name { print $1 }' "$work/checksums.txt")"
  [ -n "$want" ] || fail "checksums.txt does not name $archive"
  if command -v sha256sum >/dev/null 2>&1; then
    got="$(sha256sum "$work/$archive")"
  else
    got="$(shasum -a 256 "$work/$archive")"
  fi
  [ "${got%% *}" = "$want" ] || fail "the checksum of $archive is wrong; nothing was installed"

  tar -xzf "$work/$archive" -C "$work" automatio
  mkdir -p "$bin_dir"
  # A new file and a rename: a running automatio is not overwritten.
  cp "$work/automatio" "$bin_dir/.automatio.new"
  chmod 755 "$bin_dir/.automatio.new"
  mv -f "$bin_dir/.automatio.new" "$bin_dir/automatio"
  echo "Installed $("$bin_dir/automatio" --version) in $bin_dir"
  case ":$PATH:" in
    *":$bin_dir:"*) ;;
    *) echo "Add $bin_dir to your PATH to use it." ;;
  esac
}

fetch() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --retry 3 -o "$2" "$1" || fail "could not load $1"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO "$2" "$1" || fail "could not load $1"
  else
    fail "needs curl or wget"
  fi
}

# Called on the last line, so that a half-loaded script does nothing.
main

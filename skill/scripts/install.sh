#!/bin/bash
set -euo pipefail

if [[ "$(uname -s)" != Darwin ]]; then
  echo "This installer requires macOS." >&2
  exit 1
fi

case "$(uname -m)" in
  arm64) arch=arm64 ;;
  x86_64)
    arch=amd64
    # An Intel shell running under Rosetta can still install the native binary.
    if [[ "$(sysctl -in sysctl.proc_translated 2>/dev/null || true)" == 1 ]]; then
      arch=arm64
    fi
    ;;
  *) echo "Unsupported Mac architecture." >&2; exit 1 ;;
esac

bin_dir="$HOME/.local/bin"
mkdir -p "$bin_dir"
work="$(mktemp -d "$bin_dir/.gearbox.XXXXXXXX")"
trap 'rm -rf "$work"' EXIT

url="https://github.com/tianyl1984/gearbox/releases/latest/download/gearbox-darwin-$arch.zip"
curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --connect-timeout 15 --max-time 120 \
  -o "$work/cli.zip" "$url"
if [[ "$(unzip -Z1 "$work/cli.zip")" != gearbox ]]; then
  echo "Expected a ZIP containing only gearbox." >&2
  exit 1
fi
unzip -p "$work/cli.zip" gearbox > "$work/gearbox"
chmod 755 "$work/gearbox"
help_json=$("$work/gearbox" --help)
if [[ "$help_json" != *'"usage":"gearbox '* ]]; then
  echo "Unexpected Gearbox help output." >&2
  exit 1
fi
if [[ -d "$bin_dir/gearbox" ]]; then
  echo "Cannot replace a directory at $bin_dir/gearbox." >&2
  exit 1
fi
mv -f "$work/gearbox" "$bin_dir/gearbox"
echo "Installed $bin_dir/gearbox"

if [[ ":$PATH:" != *":$bin_dir:"* ]]; then
  profile=
  case "${SHELL:-}" in
    */zsh) profile="${ZDOTDIR:-$HOME}/.zshrc" ;;
    */bash)
      for file in .bash_profile .bash_login .profile; do
        profile="$HOME/$file"
        [[ -f "$profile" ]] && break
      done
      ;;
  esac
  # Expand HOME and PATH when the user's shell starts.
  # shellcheck disable=SC2016
  line='export PATH="$HOME/.local/bin:$PATH"'
  if [[ -n "$profile" ]] && ! grep -Fqx "$line" "$profile" 2>/dev/null; then
    printf '\n%s\n' "$line" >> "$profile"
    echo "Updated $profile"
  fi
  echo "Run this in the current shell to update PATH"
  echo "$line"
fi

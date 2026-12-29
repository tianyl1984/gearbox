#!/bin/bash
set -euo pipefail

if [[ "$(uname -s)" != Darwin ]]; then
  echo "This installer requires macOS." >&2
  exit 1
fi

if [[ $# != 2 || "$1" != --skill-dir || "$2" != /* ]]; then
  echo "Usage: install.sh --skill-dir /absolute/path/to/gearbox" >&2
  exit 1
fi
skill_dir=$(cd -P -- "$2" && pwd -P)
temp_root=$(cd -P -- "${TMPDIR:-/tmp}" && pwd -P)
case "$skill_dir/" in
  "$temp_root/"*|/tmp/*|/private/tmp/*|/var/tmp/*|/private/var/tmp/*)
    echo "Move the Skill to its permanent directory before installing." >&2
    exit 1 ;;
esac
doc="$skill_dir/SKILL.md"
if [[ "${skill_dir##*/}" != gearbox || ! -f "$doc" || -L "$doc" ]]; then
  echo "Expected a permanent gearbox directory containing SKILL.md." >&2
  exit 1
fi
# Read only the frontmatter of the published Skill, never examples in the body.
tag=$(awk '
  { sub(/\r$/, "") }
  NR == 1 { if ($0 != "---") exit; next }
  /^---$/ { if (name && version) print version; exit }
  /^name: gearbox$/ { name = 1 }
  /^[^ ]/ { metadata = ($0 == "metadata:") }
  metadata && /^  version: "v[0-9]+\.[0-9]+\.[0-9]+"$/ { version = $2; gsub(/"/, "", version) }
' "$doc")
if [[ -z "$tag" ]]; then
  echo "Expected a published Gearbox Skill with name and metadata.version." >&2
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

url="https://github.com/tianyl1984/gearbox/releases/download/$tag/gearbox-darwin-$arch.zip"
curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --connect-timeout 15 --max-time 120 \
  -o "$work/cli.zip" "$url"
if [[ "$(unzip -Z1 "$work/cli.zip")" != gearbox ]]; then
  echo "Expected a ZIP containing only gearbox." >&2
  exit 1
fi
unzip -p "$work/cli.zip" gearbox > "$work/gearbox"
chmod 755 "$work/gearbox"
version_json=$("$work/gearbox" --version)
if [[ "$version_json" != *"\"cli\":\"$tag\""* ]]; then
  echo "Expected Gearbox CLI $tag." >&2
  exit 1
fi
config_dir="$HOME/.config/gearbox"
(umask 077 && mkdir -p "$config_dir")
record="$config_dir/install.json"
if [[ -d "$bin_dir/gearbox" || -d "$record" || "$config_dir" -ef "$skill_dir" ]]; then
  echo "Invalid Gearbox installation paths." >&2
  exit 1
fi
plutil -create xml1 "$work/install.plist"
plutil -insert skill_dir -string "$skill_dir" "$work/install.plist"
temp_record=$(mktemp "$config_dir/.install.XXXXXXXX")
trap 'rm -rf "$work"; rm -f "$temp_record"' EXIT
plutil -convert json -o - "$work/install.plist" > "$temp_record"
if [[ -f "$bin_dir/gearbox" ]]; then
  ln "$bin_dir/gearbox" "$work/previous"
fi
mv -f "$work/gearbox" "$bin_dir/gearbox"
if ! mv -f "$temp_record" "$record"; then
  if [[ -e "$work/previous" ]]; then
    mv -f "$work/previous" "$bin_dir/gearbox"
  else
    rm -f "$bin_dir/gearbox"
  fi
  exit 1
fi
echo "Installed $bin_dir/gearbox $tag with Skill $skill_dir"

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

#!/bin/sh
# Installs Agent Notifier from the latest GitHub release into ~/.local/bin and sets it up.
#   curl -fsSL https://raw.githubusercontent.com/marvindepping/agent-notifier/main/install.sh | sh
# AGENT_NOTIFIER_VERSION=v0.1.0 picks a release; AGENT_NOTIFIER_INSTALL_DIR picks the folder;
# AGENT_NOTIFIER_DOWNLOAD_BASE points to a mirror of the release files.
set -eu

repo="marvindepping/agent-notifier"
version="${AGENT_NOTIFIER_VERSION:-latest}"
dir="${AGENT_NOTIFIER_INSTALL_DIR:-$HOME/.local/bin}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  darwin | linux) ;;
  *) echo "Agent Notifier: unsupported system $os (on Windows use install.ps1)" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) echo "Agent Notifier: unsupported processor $(uname -m)" >&2; exit 1 ;;
esac

if [ -n "${AGENT_NOTIFIER_DOWNLOAD_BASE:-}" ]; then
  base="$AGENT_NOTIFIER_DOWNLOAD_BASE"
elif [ "$version" = latest ]; then
  base="https://github.com/$repo/releases/latest/download"
else
  base="https://github.com/$repo/releases/download/$version"
fi
archive="agent-notifier_${os}_${arch}.tar.gz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

curl -fsSL "$base/$archive" -o "$tmp/$archive"
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt"
expected=$(awk -v f="$archive" '$2 == f { print $1 }' "$tmp/checksums.txt")
if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$tmp/$archive" | awk '{ print $1 }')
else
  actual=$(shasum -a 256 "$tmp/$archive" | awk '{ print $1 }')
fi
if [ -z "$expected" ] || [ "$expected" != "$actual" ]; then
  echo "Agent Notifier: checksum mismatch for $archive" >&2
  exit 1
fi

tar -xzf "$tmp/$archive" -C "$tmp" agent-notifier
mkdir -p "$dir"
install -m 0755 "$tmp/agent-notifier" "$dir/agent-notifier"
echo "Installed $dir/agent-notifier"
case ":$PATH:" in
  *":$dir:"*) ;;
  *) echo "Add $dir to your PATH to run agent-notifier from any terminal." ;;
esac

# Under "curl | sh" stdin is this script, so questions are read from the terminal when there is one.
if (exec </dev/tty) 2>/dev/null; then
  "$dir/agent-notifier" install </dev/tty
else
  "$dir/agent-notifier" install
fi

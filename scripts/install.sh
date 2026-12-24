#!/bin/sh
set -eu
fail() { echo "$*" >&2; exit 1; }
case $(uname -s) in Linux) os=linux;; Darwin) os=darwin;; *) fail 'Unsupported OS';; esac
case $(uname -m) in x86_64) arch=amd64;; arm64|aarch64) arch=arm64;; *) fail 'Unsupported CPU';; esac
dir=${JSA_INSTALL_DIR:-"$HOME/.local/bin"}
v=${1:-latest}
base=https://github.com/bovinphang/jumpserver-agent-cli/releases
if [ "$v" = latest ]; then
  url=$base/latest/download
else
  v=${v#v}
  case $v in *[!0-9a-z.-]*) fail 'Invalid version';; esac
  printf '%s\n' "$v" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-(rc|beta)\.[0-9]+)?$' || fail 'Invalid version'
  url=$base/download/v$v
fi
mkdir -p "$dir"
tmp=$(mktemp -d "$dir/.jsa.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
fetch() {
  if [ -n "${JSA_RELEASE_DIR:-}" ]; then cp "$JSA_RELEASE_DIR/$1" "$tmp/$1"
  else curl -q -fsSL --proto '=https' --max-time 180 -o "$tmp/$1" "$url/$1"; fi
}
fetch checksums.txt
suffix="-$os-$arch.tar.gz"
row=$(awk -v s="$suffix" -v v="$v" '
  NF == 2 && length($1)==64 && $1 ~ /^[a-f0-9]+$/ && substr($2,length($2)-length(s)+1)==s {
    x=substr($2,5,length($2)-length(s)-4)
    if ($2=="jsa-" x s && x ~ /^[0-9]+\.[0-9]+\.[0-9]+(-(rc|beta)\.[0-9]+)?$/ && (v=="latest" || v==x)) {
      print $1, x; n++
    }
  }
  END { if (n!=1) exit 1 }
' "$tmp/checksums.txt") || fail 'Invalid checksum manifest'
v=${row#* }
name=jsa-$v$suffix
url=$base/download/v$v
fetch "$name"
if command -v sha256sum >/dev/null; then hash=$(sha256sum < "$tmp/$name")
else hash=$(shasum -a 256 < "$tmp/$name"); fi
[ "${hash%% *}" = "${row%% *}" ] || fail 'SHA-256 mismatch'
tar -xzf "$tmp/$name" -C "$tmp" jsa
[ -f "$tmp/jsa" ] && [ ! -L "$tmp/jsa" ] || fail 'Invalid archive'
chmod 755 "$tmp/jsa"
actual=$("$tmp/jsa" version)
[ "$actual" = "jsa $v" ] || fail 'Version mismatch'
"$tmp/jsa" doctor --check-storage >/dev/null || fail 'Incompatible local data'
[ ! -d "$dir/jsa" ] || fail 'Invalid destination'
mv -f "$tmp/jsa" "$dir/jsa"
case :$PATH: in *:"$dir":*) ;; *) echo "Add $dir to PATH";; esac
echo "Installed jsa $v. Run jsa doctor."

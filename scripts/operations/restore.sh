#!/usr/bin/env bash
set -euo pipefail
umask 077

legacy=false
positional=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    --legacy) legacy=true; shift ;;
    -*) printf 'unknown option: %s\n' "$1" >&2; exit 64 ;;
    *) positional+=("$1"); shift ;;
  esac
done
if [[ ${#positional[@]} -ne 2 ]]; then
  printf 'Usage: %s [--legacy] BACKUP_DIRECTORY OUTPUT_DIRECTORY\n' "$0" >&2
  exit 64
fi
archive=${positional[0]}
output=${positional[1]}
: "${BACKUP_PASSPHRASE:?BACKUP_PASSPHRASE is required}"
for command in tar shasum find; do
  command -v "$command" >/dev/null || { printf 'required command not found: %s\n' "$command" >&2; exit 69; }
done

if $legacy; then
  cipher_name=base.tar.gz.enc
  command -v openssl >/dev/null || { printf 'required command not found: openssl\n' >&2; exit 69; }
else
  cipher_name=base.tar.gz.gcm
fi
cipher="$archive/$cipher_name"
[[ -f "$cipher" && -f "$archive/SHA256SUMS" ]] || { printf 'backup payload or SHA256SUMS is missing\n' >&2; exit 66; }
[[ ! -e "$output" ]] || { printf 'output already exists: %s\n' "$output" >&2; exit 73; }

manifest_lines=$(wc -l <"$archive/SHA256SUMS")
[[ "$manifest_lines" -eq 1 ]] || { printf 'SHA256SUMS must contain exactly one payload entry\n' >&2; exit 65; }
read -r expected_hash manifest_name <"$archive/SHA256SUMS"
[[ "$expected_hash" =~ ^[0-9a-f]{64}$ && "$manifest_name" == "$cipher_name" ]] || { printf 'invalid SHA256SUMS entry\n' >&2; exit 65; }
actual_hash=$(shasum -a 256 "$cipher")
actual_hash=${actual_hash%% *}
[[ "$actual_hash" == "$expected_hash" ]] || { printf 'SHA256SUMS mismatch\n' >&2; exit 74; }

parent=$(dirname "$output")
mkdir -p "$parent"
stage=$(mktemp -d "$parent/.guliangiam-restore.XXXXXX")
trap 'rm -rf "$stage"' EXIT
crypto=${BACKUP_CRYPTO_BIN:-}
if [[ -z "$crypto" ]]; then
  command -v go >/dev/null || { printf 'go is required to build backup_crypto (or set BACKUP_CRYPTO_BIN)\n' >&2; exit 69; }
  root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
  crypto="$stage/.backup_crypto"
  (cd "$root" && go build -o "$crypto" ./scripts/operations)
fi
if $legacy; then
  printf 'warning: legacy AES-CBC backup has no authentication; use only a trusted source\n' >&2
  openssl enc -d -aes-256-cbc -pbkdf2 -iter 600000 \
    -pass fd:3 -in "$cipher" -out "$stage/base.tar.gz" 3<<<"$BACKUP_PASSPHRASE"
else
  "$crypto" decrypt "$cipher" "$stage/base.tar.gz"
fi

"$crypto" validate "$stage/base.tar.gz"
mkdir "$stage/base"
tar -xzf "$stage/base.tar.gz" -C "$stage/base"
if [[ -n $(find "$stage/base" -type l -print -quit) ]]; then
  printf 'restored payload contains symbolic links; tablespace remapping is required\n' >&2
  exit 65
fi
[[ -f "$stage/base/backup_label" ]] || { printf 'restored payload is not a complete physical base backup\n' >&2; exit 65; }
"$crypto" publish "$stage/base" "$output"
rm -rf "$stage"
trap - EXIT
printf 'backup restored: %s\n' "$output"

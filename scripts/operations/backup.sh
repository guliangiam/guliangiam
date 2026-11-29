#!/usr/bin/env bash
set -euo pipefail
umask 077

if [[ $# -ne 1 ]]; then
  printf 'Usage: %s OUTPUT_DIRECTORY\n' "$0" >&2
  exit 64
fi
: "${BACKUP_PASSPHRASE:?BACKUP_PASSPHRASE is required}"
for command in pg_basebackup tar shasum find; do
  command -v "$command" >/dev/null || { printf 'required command not found: %s\n' "$command" >&2; exit 69; }
done

output=$1
[[ ! -e "$output" ]] || { printf 'output already exists: %s\n' "$output" >&2; exit 73; }
parent=$(dirname "$output")
mkdir -p "$parent"
stage=$(mktemp -d "$parent/.guliangiam-backup.XXXXXX")
trap 'rm -rf "$stage"' EXIT

crypto=${BACKUP_CRYPTO_BIN:-}
if [[ -z "$crypto" ]]; then
  command -v go >/dev/null || { printf 'go is required to build backup_crypto (or set BACKUP_CRYPTO_BIN)\n' >&2; exit 69; }
  root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
  crypto="$stage/.backup_crypto"
  (cd "$root" && go build -o "$crypto" ./scripts/operations)
fi

PGSSLMODE=require pg_basebackup --dbname='sslmode=require' --pgdata="$stage/base" --format=plain --wal-method=stream --checkpoint=fast
if [[ -n $(find "$stage/base" -type l -print -quit) ]]; then
  printf 'base backup contains symbolic links; tablespace mapping is required\n' >&2
  exit 65
fi
tar -czf "$stage/base.tar.gz" -C "$stage/base" .
"$crypto" encrypt "$stage/base.tar.gz" "$stage/base.tar.gz.gcm"
rm -f "$stage/base.tar.gz"
(cd "$stage" && shasum -a 256 base.tar.gz.gcm > SHA256SUMS)
rm -rf "$stage/base"
mkdir "$stage/payload"
mv "$stage/base.tar.gz.gcm" "$stage/SHA256SUMS" "$stage/payload/"
"$crypto" publish "$stage/payload" "$output"
rm -rf "$stage"
trap - EXIT
printf 'backup written: %s\n' "$output"

#!/usr/bin/env bash
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
BACKUP="$ROOT/scripts/operations/backup.sh"
RESTORE="$ROOT/scripts/operations/restore.sh"
TMP=$(mktemp -d "${TMPDIR:-/tmp}/guliangiam-backup-test.XXXXXX")
trap 'rm -rf "$TMP"' EXIT
PASSPHRASE='backup test passphrase 2026'
export BACKUP_PASSPHRASE="$PASSPHRASE"

mkdir -p "$TMP/bin"
cat >"$TMP/bin/pg_basebackup" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
pgdata=
explicit_tls=false
for arg in "$@"; do
  case "$arg" in
    --pgdata=*) pgdata=${arg#*=} ;;
    --dbname=sslmode=require) explicit_tls=true ;;
  esac
done
[[ -n "$pgdata" && $explicit_tls == true ]]
if [[ ${BACKUP_TEST_SSLMODE_LOG:-} ]]; then
  printf '%s\n' "${PGSSLMODE:-unset}" >"$BACKUP_TEST_SSLMODE_LOG"
fi
if [[ ${BACKUP_TEST_OUTPUT_RACE:-} == 1 ]]; then
  mkdir -p "$BACKUP_TEST_OUTPUT"
  printf 'concurrent publisher\n' >"$BACKUP_TEST_OUTPUT/marker"
fi
mkdir -p "$pgdata/base" "$pgdata/global" "$pgdata/pg_wal"
if [[ ${BACKUP_TEST_TABLESPACE_LINK:-} == 1 ]]; then
  mkdir -p "$BACKUP_TEST_TABLESPACE_TARGET" "$pgdata/pg_tblspc"
  printf 'outside data\n' >"$BACKUP_TEST_TABLESPACE_TARGET/1"
  ln -s "$BACKUP_TEST_TABLESPACE_TARGET" "$pgdata/pg_tblspc/1"
fi
printf 'START WAL LOCATION: 0/2000028\nCHECKPOINT LOCATION: 0/2000028\n' >"$pgdata/backup_label"
printf '17\n' >"$pgdata/PG_VERSION"
printf 'tenant data\n' >"$pgdata/base/1"
printf 'control data\n' >"$pgdata/global/pg_control"
printf 'wal data\n' >"$pgdata/pg_wal/000000010000000000000002"
STUB
chmod +x "$TMP/bin/pg_basebackup"
export PATH="$TMP/bin:$PATH"

fail() {
  printf 'FAIL: %s\n' "$1" >&2
  exit 1
}

assert_rejected() {
  local name=$1
  shift
  if "$@" >"$TMP/reject.out" 2>"$TMP/reject.err"; then
    fail "$name was accepted"
  fi
}

make_backup() {
  local destination=$1
  "$BACKUP" "$destination"
}

fixture="$TMP/fixture"
make_backup "$fixture" || fail 'backup command is missing or failed'

# A valid encrypted physical backup must restore byte-for-byte.
"$RESTORE" "$fixture" "$TMP/roundtrip"
printf 'START WAL LOCATION: 0/2000028\nCHECKPOINT LOCATION: 0/2000028\n' >"$TMP/expected-backup-label"
cmp "$TMP/roundtrip/backup_label" "$TMP/expected-backup-label"
cmp "$TMP/roundtrip/base/1" <(printf 'tenant data\n')
printf 'PASS: restore roundtrip\n'

# A different passphrase must never yield a restored backup.
BACKUP_PASSPHRASE='definitely the wrong passphrase' \
  assert_rejected 'wrong passphrase' "$RESTORE" "$fixture" "$TMP/wrong-key"
[[ ! -e "$TMP/wrong-key" ]] || fail 'wrong passphrase left restored output'
printf 'PASS: wrong passphrase rejected\n'

# Damage the ciphertext without updating the unkeyed checksum manifest.
cp -R "$fixture" "$TMP/corrupt"
cipher=$(find "$TMP/corrupt" -maxdepth 1 -type f \( -name '*.gcm' -o -name '*.enc' \) -print -quit)
python3 - "$cipher" <<'PY'
import pathlib
import sys
path = pathlib.Path(sys.argv[1])
data = bytearray(path.read_bytes())
data[len(data) // 2] ^= 0x01
path.write_bytes(data)
PY
assert_rejected 'damaged ciphertext' "$RESTORE" "$TMP/corrupt" "$TMP/corrupt-out"
printf 'PASS: damaged ciphertext rejected\n'

# An attacker can rewrite SHA256SUMS. Authentication must still reject the
# modified ciphertext; this is the regression the old CBC format missed.
cp -R "$fixture" "$TMP/attacker"
cipher=$(find "$TMP/attacker" -maxdepth 1 -type f \( -name '*.gcm' -o -name '*.enc' \) -print -quit)
python3 - "$cipher" <<'PY'
import pathlib
import sys
path = pathlib.Path(sys.argv[1])
data = bytearray(path.read_bytes())
data[len(data) // 2] ^= 0x01
path.write_bytes(data)
PY
(cd "$TMP/attacker" && shasum -a 256 "$(basename "$cipher")" > SHA256SUMS)
assert_rejected 'ciphertext with recomputed checksum' "$RESTORE" "$TMP/attacker" "$TMP/attacker-out"
[[ ! -e "$TMP/attacker-out" ]] || fail 'unauthenticated ciphertext left restored output'
printf 'PASS: recomputed checksum cannot bypass authentication\n'

# A malformed/tampered checksum manifest must fail before decryption.
cp -R "$fixture" "$TMP/bad-sums"
printf '%064d  %s\n' 0 "$(find "$TMP/bad-sums" -maxdepth 1 -type f \( -name '*.gcm' -o -name '*.enc' \) -exec basename {} \;)" >"$TMP/bad-sums/SHA256SUMS"
assert_rejected 'tampered checksum manifest' "$RESTORE" "$TMP/bad-sums" "$TMP/bad-sums-out"
printf 'PASS: tampered checksum manifest rejected\n'

# Historical AES-CBC backups remain readable only through an explicit,
# warned legacy path; they must never be accepted by the default restore.
legacy="$TMP/legacy"
mkdir -p "$legacy/base"
printf 'START WAL LOCATION: 0/2000028\nCHECKPOINT LOCATION: 0/2000028\n' >"$legacy/base/backup_label"
printf 'legacy tenant data\n' >"$legacy/base/1"
tar -czf "$legacy/base.tar.gz" -C "$legacy/base" .
openssl enc -aes-256-cbc -salt -pbkdf2 -iter 600000 \
  -pass fd:3 -in "$legacy/base.tar.gz" -out "$legacy/base.tar.gz.enc" 3<<<"$BACKUP_PASSPHRASE"
(cd "$legacy" && shasum -a 256 base.tar.gz.enc > SHA256SUMS)
assert_rejected 'implicit legacy fallback' "$RESTORE" "$legacy" "$TMP/legacy-default-out"
"$RESTORE" --legacy "$legacy" "$TMP/legacy-out" 2>"$TMP/legacy.err"
grep -q 'legacy AES-CBC backup has no authentication' "$TMP/legacy.err"
cmp "$TMP/legacy-out/1" <(printf 'legacy tenant data\n')
printf 'PASS: explicit legacy read boundary\n'

# The script must enforce TLS even when the caller disables libpq TLS.
PGSSLMODE=disable BACKUP_TEST_SSLMODE_LOG="$TMP/sslmode" \
  make_backup "$TMP/tls-backup"
[[ $(<"$TMP/sslmode") == require ]] || fail 'backup did not enforce sslmode=require'
printf 'PASS: TLS enforced\n'

# Plain base backups represent tablespaces as links. Refuse them rather than
# publishing a backup that omits data or restores links outside the target.
BACKUP_TEST_TABLESPACE_LINK=1 BACKUP_TEST_TABLESPACE_TARGET="$TMP/outside" \
  assert_rejected 'tablespace link' "$BACKUP" "$TMP/link-backup"
[[ ! -e "$TMP/link-backup" ]] || fail 'tablespace link left a published backup'
printf 'PASS: backup tablespace links rejected\n'

# Restoration must also reject links in an archive, including an explicitly
# trusted legacy source, before publishing any output.
linked="$TMP/linked-legacy"
mkdir -p "$linked/base/pg_tblspc" "$TMP/legacy-outside"
printf 'START WAL LOCATION: 0/2000028\nCHECKPOINT LOCATION: 0/2000028\n' >"$linked/base/backup_label"
ln -s "$TMP/legacy-outside" "$linked/base/pg_tblspc/1"
tar -czf "$linked/base.tar.gz" -C "$linked/base" .
openssl enc -aes-256-cbc -salt -pbkdf2 -iter 600000 \
  -pass fd:3 -in "$linked/base.tar.gz" -out "$linked/base.tar.gz.enc" 3<<<"$BACKUP_PASSPHRASE"
(cd "$linked" && shasum -a 256 base.tar.gz.enc > SHA256SUMS)
assert_rejected 'restore archive link' "$RESTORE" --legacy "$linked" "$TMP/linked-out"
[[ ! -e "$TMP/linked-out" ]] || fail 'archive link left restored output'
printf 'PASS: restore archive links rejected\n'

# A physical backup must contain only directories and regular files. Special
# nodes survive the existing symlink check and must be rejected before publish.
special="$TMP/special-legacy"
mkdir -p "$special/base"
printf 'START WAL LOCATION: 0/2000028\nCHECKPOINT LOCATION: 0/2000028\n' >"$special/base/backup_label"
python3 - "$special/base" <<'PY'
import os
import pathlib
import sys
import tarfile
base = pathlib.Path(sys.argv[1])
os.mkfifo(base / "unexpected-fifo")
with tarfile.open(base.parent / "base.tar.gz", "w:gz") as archive:
    archive.add(base, arcname=".")
PY
openssl enc -aes-256-cbc -salt -pbkdf2 -iter 600000 \
  -pass fd:3 -in "$special/base.tar.gz" -out "$special/base.tar.gz.enc" 3<<<"$BACKUP_PASSPHRASE"
(cd "$special" && shasum -a 256 base.tar.gz.enc > SHA256SUMS)
assert_rejected 'restore archive special file' "$RESTORE" --legacy "$special" "$TMP/special-out"
[[ ! -e "$TMP/special-out" ]] || fail 'special archive left restored output'
printf 'PASS: restore archive special files rejected\n'

# A target created while work is in progress must never turn into a nested
# stage that is falsely reported as a successful atomic publication.
BACKUP_TEST_OUTPUT_RACE=1 BACKUP_TEST_OUTPUT="$TMP/backup-race" \
  assert_rejected 'backup publish race' "$BACKUP" "$TMP/backup-race"
[[ -f "$TMP/backup-race/marker" && ! -e "$TMP/backup-race/SHA256SUMS" ]] || fail 'backup publish race nested the stage'
printf 'PASS: backup publish race rejected\n'

(cd "$ROOT" && go build -o "$TMP/bin/backup_crypto" ./scripts/operations)
cat >"$TMP/bin/race_crypto" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
if [[ $1 == decrypt ]]; then
  mkdir -p "$BACKUP_TEST_OUTPUT"
  printf 'concurrent publisher\n' >"$BACKUP_TEST_OUTPUT/marker"
fi
exec "$BACKUP_TEST_REAL_CRYPTO" "$@"
STUB
chmod +x "$TMP/bin/race_crypto"
BACKUP_TEST_REAL_CRYPTO="$TMP/bin/backup_crypto" BACKUP_CRYPTO_BIN="$TMP/bin/race_crypto" \
  BACKUP_TEST_OUTPUT="$TMP/restore-race" \
  assert_rejected 'restore publish race' "$RESTORE" "$fixture" "$TMP/restore-race"
[[ -f "$TMP/restore-race/marker" && ! -e "$TMP/restore-race/backup_label" ]] || fail 'restore publish race nested the stage'
printf 'PASS: restore publish race rejected\n'

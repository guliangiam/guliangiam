// Package passwordhistory 是口令历史哈希的唯一算法来源。
//
// 写入与校验必须调用同一组函数：历史行存的是 argon2id(pepper+password)，
// 不是用户凭据行里的口令哈希。历史上写入方存凭据哈希、校验方按
// pepper+明文 计算，两者永不相等，导致口令复用校验静默失效。
package passwordhistory

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	"github.com/alexedwards/argon2id"
	"github.com/guliangiam/guliangiam/internal/platform/config"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"golang.org/x/crypto/argon2"
)

const (
	// Argon2IDPrefix is the encoded prefix of an argon2id hash.
	Argon2IDPrefix = "$argon2id$"

	// DefaultPepper is the fallback pepper used when PASSWORD_HISTORY_PEPPER is
	// unset. It is shared with config so production fail-fast and the runtime
	// fallback cannot drift.
	DefaultPepper = config.DefaultPasswordHistoryPepper

	argon2Memory      = 64 * 1024
	argon2Iterations  = 3
	argon2Parallelism = 2
	argon2SaltLength  = 16
	argon2KeyLength   = 32

	maxArgon2HashLength        = 256
	maxArgon2ParamsLength      = len("m=262144,t=10,p=32")
	minArgon2SaltEncodedLength = 11
	maxArgon2SaltEncodedLength = 86
	minArgon2KeyEncodedLength  = 22
	maxArgon2KeyEncodedLength  = 86
)

// Pepper returns the pepper for password history hashing.
// It reads PASSWORD_HISTORY_PEPPER; if unset it falls back to the shared
// development sentinel and logs a warning. Thread-safe via sync.Once.
var Pepper = func() func() string {
	var (
		once sync.Once
		val  string
	)
	return func() string {
		once.Do(func() {
			// Defense in depth: startup validation should already have rejected
			// this. A binary that bypasses config.ValidateOrPanic must not silently
			// hash password history with the shared development sentinel.
			if issue := config.PasswordHistoryPepperIssue(); issue != "" {
				slog.Error("password history pepper rejected", "error", issue)
				panic(issue)
			}
			if p := config.PasswordHistoryPepper(); p != "" {
				val = p
				return
			}
			slog.Warn("PASSWORD_HISTORY_PEPPER environment variable not set; using default pepper. " +
				"Set PASSWORD_HISTORY_PEPPER for production deployments.")
			val = DefaultPepper
		})
		return val
	}
}()

// Hash hashes a plaintext password for storage in the password history table.
// The argon2id hash embeds its own random salt, so the same password produces
// a different hash on each call.
func Hash(password string) (string, error) {
	return argon2id.CreateHash(Pepper()+password, &argon2id.Params{
		Memory:      argon2Memory,
		Iterations:  argon2Iterations,
		Parallelism: argon2Parallelism,
		SaltLength:  argon2SaltLength,
		KeyLength:   argon2KeyLength,
	})
}

// DecodeHash uses Sscanf, which accepts trailing data and non-canonical numbers.
func hasValidArgon2Params(encoded string) bool {
	memoryField, rest, ok := strings.Cut(encoded, ",")
	iterationsField, parallelismField, ok := strings.Cut(rest, ",")
	if !ok || strings.Contains(parallelismField, ",") {
		return false
	}
	memoryText, memoryOK := strings.CutPrefix(memoryField, "m=")
	iterationsText, iterationsOK := strings.CutPrefix(iterationsField, "t=")
	parallelismText, parallelismOK := strings.CutPrefix(parallelismField, "p=")
	if !memoryOK || !iterationsOK || !parallelismOK {
		return false
	}
	memory, memoryErr := strconv.ParseUint(memoryText, 10, 32)
	iterations, iterationsErr := strconv.ParseUint(iterationsText, 10, 32)
	parallelism, parallelismErr := strconv.ParseUint(parallelismText, 10, 32)
	return memoryErr == nil && iterationsErr == nil && parallelismErr == nil &&
		strconv.FormatUint(memory, 10) == memoryText &&
		strconv.FormatUint(iterations, 10) == iterationsText &&
		strconv.FormatUint(parallelism, 10) == parallelismText
}

// Bound untrusted encoded material before DecodeHash allocates decoded salt/key buffers.
func hasValidArgon2Envelope(storedHash string) bool {
	if len(storedHash) > maxArgon2HashLength {
		return false
	}
	parts := strings.Split(storedHash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false
	}
	return len(parts[3]) <= maxArgon2ParamsLength && hasValidArgon2Params(parts[3]) &&
		len(parts[4]) >= minArgon2SaltEncodedLength && len(parts[4]) <= maxArgon2SaltEncodedLength &&
		len(parts[5]) >= minArgon2KeyEncodedLength && len(parts[5]) <= maxArgon2KeyEncodedLength
}

// Verify compares a plaintext password against a stored history hash.
// It supports both:
//   - Legacy SHA-256 hashes (64-char hex string, no prefix)
//   - Argon2id hashes (prefixed with "$argon2id$")
func Verify(password, storedHash string) (bool, error) {
	if strings.HasPrefix(storedHash, Argon2IDPrefix) {
		if !hasValidArgon2Envelope(storedHash) {
			return false, apperrors.NewInternal("invalid password history hash")
		}
		params, salt, key, err := argon2id.DecodeHash(storedHash)
		if err != nil || params.Iterations < 1 || params.Iterations > 10 ||
			params.Parallelism < 1 || params.Parallelism > 32 ||
			params.Memory < 8*uint32(params.Parallelism) || params.Memory > 256*1024 ||
			params.SaltLength < 8 || params.SaltLength > 64 ||
			params.KeyLength < 16 || params.KeyLength > 64 {
			return false, apperrors.NewInternal("invalid password history hash")
		}
		otherKey := argon2.IDKey([]byte(Pepper()+password), salt, params.Iterations, params.Memory, params.Parallelism, params.KeyLength)
		return subtle.ConstantTimeCompare(key, otherKey) == 1, nil
	}
	if len(storedHash) != hex.EncodedLen(sha256.Size) {
		return false, apperrors.NewInternal("invalid password history hash")
	}
	storedDigest, err := hex.DecodeString(storedHash)
	if err != nil || len(storedDigest) != sha256.Size {
		return false, apperrors.NewInternal("invalid password history hash")
	}
	expected := sha256.Sum256([]byte(DefaultPepper + password))
	return subtle.ConstantTimeCompare(storedDigest, expected[:]) == 1, nil
}

// LegacySHA256 returns the legacy peppered SHA-256 hash. It exists only for
// backward-compatible verification of old history entries.
//
// Deprecated: use Hash / Verify instead.
func LegacySHA256(password string) string {
	sum := sha256.Sum256([]byte(DefaultPepper + password))
	return hex.EncodeToString(sum[:])
}

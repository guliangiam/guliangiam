package passwordhistory

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerifyRejectsMalformedStoredHash(t *testing.T) {
	for _, storedHash := range []string{
		"",
		"not-a-hash",
		strings.Repeat("z", 64),
		"$argon2i$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$%%%",
		"$argon2id$v=19$m=65536,t=0,p=2$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=65536,t=3,p=0$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=4294967295,t=4294967295,p=255$$aGFzaA",
		"$argon2id$v=19$m=65536,t=3,p=2$$aGFzaA",
		"$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$",
		"$argon2id$v=19$m=7,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=65536,t=11,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=65536,t=1,p=33$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=65536,t=3,p=2$" + strings.Repeat("A", 87) + "$aGFzaA",
		"$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$" + strings.Repeat("A", 87),
	} {
		t.Run(storedHash, func(t *testing.T) {
			matched, err := Verify("Hist0ry!A2026Lp4$", storedHash)
			require.Error(t, err)
			assert.False(t, matched)
		})
	}
}

func TestVerifyRejectsMalformedArgon2Params(t *testing.T) {
	const password = "Hist0ry!A2026Lp4$"
	storedHash, err := Hash(password)
	require.NoError(t, err)

	for _, params := range []string{
		"m=65536x,t=3,p=2",
		"m=65536,t=3x,p=2",
		"m=65536,t=3,p=2x",
		"m=065536,t=3,p=2",
		"m=65536,t=+3,p=2",
		"m=65536,t=3,p=02",
	} {
		t.Run(params, func(t *testing.T) {
			candidate := strings.Replace(storedHash, "m=65536,t=3,p=2", params, 1)
			matched, err := Verify(password, candidate)
			require.Error(t, err)
			assert.False(t, matched)
		})
	}
}

func TestVerifyBoundsArgon2DecodeAllocation(t *testing.T) {
	storedHash := "$argon2id$v=19$m=65536,t=3,p=2$" + strings.Repeat("A", 64*1024) + "$" + strings.Repeat("A", 86)
	result := testing.Benchmark(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			matched, err := Verify("Hist0ry!A2026Lp4$", storedHash)
			if matched || err == nil {
				b.Fatalf("oversized Argon2id material must be rejected: matched=%v err=%v", matched, err)
			}
		}
	})
	if allocated := result.AllocedBytesPerOp(); allocated > 16*1024 {
		t.Fatalf("oversized Argon2id hash allocated %d bytes before rejection, want <= 16384", allocated)
	}
}

func TestVerifyLegacySHA256(t *testing.T) {
	const password = "Hist0ry!A2026Lp4$"
	storedHash := LegacySHA256(password)

	for _, candidate := range []string{storedHash, strings.ToUpper(storedHash)} {
		matched, err := Verify(password, candidate)
		require.NoError(t, err)
		assert.True(t, matched)
	}

	matched, err := Verify("Hist0ry!B2026Lp4$", storedHash)
	require.NoError(t, err)
	assert.False(t, matched)
}

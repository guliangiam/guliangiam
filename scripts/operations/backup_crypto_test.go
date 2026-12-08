package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeCryptoFixture(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPublishDirectoryDoesNotReplaceExistingTarget(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source")
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(source, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "payload"), []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := publishDirectory(source, target); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(source); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still exists after publication: %v", err)
	}

	replacement := filepath.Join(dir, "replacement")
	if err := os.Mkdir(replacement, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(replacement, "payload"), []byte("second"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := publishDirectory(replacement, target); err == nil {
		t.Fatal("publication replaced an existing target")
	}
	got, err := os.ReadFile(filepath.Join(target, "payload"))
	if err != nil || string(got) != "first" {
		t.Fatalf("existing target changed: payload=%q err=%v", got, err)
	}
	if _, err := os.Stat(filepath.Join(replacement, "payload")); err != nil {
		t.Fatalf("rejected source was lost: %v", err)
	}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	t.Setenv("BACKUP_PASSPHRASE", "correct backup passphrase")
	dir := t.TempDir()
	plaintext := []byte("physical backup payload\x00with binary data\n")
	input := writeCryptoFixture(t, dir, "plain", plaintext)
	encrypted := filepath.Join(dir, "encrypted")
	decrypted := filepath.Join(dir, "decrypted")

	if err := encryptFile(input, encrypted); err != nil {
		t.Fatal(err)
	}
	if err := decryptFile(encrypted, decrypted); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(decrypted)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(plaintext) {
		t.Fatalf("roundtrip mismatch: got %q", got)
	}
}

func TestDecryptRejectsCorruptedCiphertext(t *testing.T) {
	t.Setenv("BACKUP_PASSPHRASE", "correct backup passphrase")
	dir := t.TempDir()
	input := writeCryptoFixture(t, dir, "plain", []byte("authenticated physical backup payload"))
	encrypted := filepath.Join(dir, "encrypted")
	if err := encryptFile(input, encrypted); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(encrypted)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)/2] ^= 0x01
	if err := os.WriteFile(encrypted, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := decryptFile(encrypted, filepath.Join(dir, "decrypted")); err == nil {
		t.Fatal("corrupted ciphertext was accepted")
	}
}

func TestDecryptRejectsWrongPassphrase(t *testing.T) {
	t.Setenv("BACKUP_PASSPHRASE", "correct backup passphrase")
	dir := t.TempDir()
	input := writeCryptoFixture(t, dir, "plain", []byte("authenticated physical backup payload"))
	encrypted := filepath.Join(dir, "encrypted")
	if err := encryptFile(input, encrypted); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BACKUP_PASSPHRASE", "wrong backup passphrase")
	if err := decryptFile(encrypted, filepath.Join(dir, "decrypted")); err == nil {
		t.Fatal("wrong passphrase was accepted")
	}
}

func TestDecryptRejectsTruncatedAuthenticatedStream(t *testing.T) {
	t.Setenv("BACKUP_PASSPHRASE", "correct backup passphrase")
	dir := t.TempDir()
	input := writeCryptoFixture(t, dir, "plain", []byte("authenticated physical backup payload"))
	encrypted := filepath.Join(dir, "encrypted")
	if err := encryptFile(input, encrypted); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(encrypted)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(encrypted, data[:len(data)-1], 0o600); err != nil {
		t.Fatal(err)
	}
	if err := decryptFile(encrypted, filepath.Join(dir, "decrypted")); err == nil {
		t.Fatal("truncated ciphertext was accepted")
	}
}

package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

const (
	pbkdf2Iterations = 600000
	maxChunkSize     = 1024 * 1024
	headerSize       = 8 + 4 + 16
	recordHeaderSize = 8 + 4 + 12
	gcmTagSize       = 16
)

var formatMagic = [8]byte{'G', 'L', 'I', 'A', 'M', 'A', 'E', '1'}

func backupPassphrase() ([]byte, error) {
	passphrase := []byte(os.Getenv("BACKUP_PASSPHRASE"))
	defer clear(passphrase)
	if len(passphrase) == 0 {
		return nil, errors.New("BACKUP_PASSPHRASE is required")
	}
	return append([]byte(nil), passphrase...), nil
}

func deriveKey(passphrase, salt []byte) ([]byte, error) {
	key, err := pbkdf2.Key(sha256.New, string(passphrase), salt, pbkdf2Iterations, 32)
	if err != nil {
		return nil, err
	}
	return key, nil
}

func recordAssociatedData(header, recordHeader []byte) []byte {
	aad := make([]byte, 0, len(header)+len(recordHeader))
	aad = append(aad, header...)
	return append(aad, recordHeader...)
}

func encryptFile(inputPath, outputPath string) error {
	passphrase, err := backupPassphrase()
	if err != nil {
		return err
	}
	defer clear(passphrase)
	input, err := os.Open(inputPath)
	if err != nil {
		return err
	}
	defer input.Close()

	header := make([]byte, headerSize)
	copy(header, formatMagic[:])
	binary.BigEndian.PutUint32(header[8:12], pbkdf2Iterations)
	if _, err := io.ReadFull(rand.Reader, header[12:28]); err != nil {
		return err
	}
	key, err := deriveKey(passphrase, header[12:28])
	if err != nil {
		return err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	output, err := os.OpenFile(outputPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	complete := false
	defer func() {
		output.Close()
		if !complete {
			os.Remove(outputPath)
		}
	}()
	if _, err := output.Write(header); err != nil {
		return err
	}

	buffer := make([]byte, maxChunkSize)
	var counter uint64
	for {
		n, readErr := input.Read(buffer)
		if readErr != nil && readErr != io.EOF {
			return readErr
		}
		if n > 0 {
			recordHeader := make([]byte, recordHeaderSize)
			binary.BigEndian.PutUint64(recordHeader, counter)
			binary.BigEndian.PutUint32(recordHeader[8:], uint32(n))
			if _, err := io.ReadFull(rand.Reader, recordHeader[12:]); err != nil {
				return err
			}
			nonce := recordHeader[12:]
			sealed := gcm.Seal(nil, nonce, buffer[:n], recordAssociatedData(header, recordHeader))
			if _, err := output.Write(recordHeader); err != nil {
				return err
			}
			if _, err := output.Write(sealed); err != nil {
				return err
			}
			counter++
			if counter == 0 {
				return errors.New("backup is too large")
			}
		}
		if readErr == io.EOF {
			break
		}
	}

	// An authenticated empty final record binds the stream length and prevents
	// an attacker from truncating complete chunks without detection.
	recordHeader := make([]byte, recordHeaderSize)
	binary.BigEndian.PutUint64(recordHeader, counter)
	if _, err := io.ReadFull(rand.Reader, recordHeader[12:]); err != nil {
		return err
	}
	nonce := recordHeader[12:]
	sealed := gcm.Seal(nil, nonce, nil, recordAssociatedData(header, recordHeader))
	if _, err := output.Write(recordHeader); err != nil {
		return err
	}
	if _, err := output.Write(sealed); err != nil {
		return err
	}
	if err := output.Close(); err != nil {
		return err
	}
	complete = true
	return nil
}

func decryptFile(inputPath, outputPath string) error {
	passphrase, err := backupPassphrase()
	if err != nil {
		return err
	}
	defer clear(passphrase)
	input, err := os.Open(inputPath)
	if err != nil {
		return err
	}
	defer input.Close()

	header := make([]byte, headerSize)
	if _, err := io.ReadFull(input, header); err != nil {
		return errors.New("invalid authenticated backup header")
	}
	if string(header[:8]) != string(formatMagic[:]) || binary.BigEndian.Uint32(header[8:12]) != pbkdf2Iterations {
		return errors.New("unsupported authenticated backup format")
	}
	key, err := deriveKey(passphrase, header[12:28])
	if err != nil {
		return err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	output, err := os.OpenFile(outputPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	complete := false
	defer func() {
		output.Close()
		if !complete {
			os.Remove(outputPath)
		}
	}()

	var expectedCounter uint64
	for {
		recordHeader := make([]byte, recordHeaderSize)
		if _, err := io.ReadFull(input, recordHeader); err != nil {
			return errors.New("authenticated backup is truncated")
		}
		counter := binary.BigEndian.Uint64(recordHeader)
		length := binary.BigEndian.Uint32(recordHeader[8:])
		if counter != expectedCounter || length > maxChunkSize {
			return errors.New("invalid authenticated backup record")
		}
		sealed := make([]byte, int(length)+gcmTagSize)
		if _, err := io.ReadFull(input, sealed); err != nil {
			return errors.New("authenticated backup is truncated")
		}
		nonce := recordHeader[12:]
		plaintext, err := gcm.Open(nil, nonce, sealed, recordAssociatedData(header, recordHeader))
		if err != nil {
			return errors.New("backup authentication failed")
		}
		if length == 0 {
			var trailing [1]byte
			if n, err := input.Read(trailing[:]); n != 0 || err != io.EOF {
				return errors.New("unexpected data after authenticated backup")
			}
			if err := output.Close(); err != nil {
				return err
			}
			complete = true
			return nil
		}
		if _, err := output.Write(plaintext); err != nil {
			return err
		}
		expectedCounter++
	}
}

func main() {
	if len(os.Args) == 4 && os.Args[1] == "publish" {
		if err := publishDirectory(os.Args[2], os.Args[3]); err != nil {
			fmt.Fprintln(os.Stderr, "backup directory publication failed")
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "validate" {
		if err := validateArchive(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, "backup archive validation failed")
			os.Exit(1)
		}
		return
	}
	if len(os.Args) != 4 || (os.Args[1] != "encrypt" && os.Args[1] != "decrypt") {
		fmt.Fprintln(os.Stderr, "Usage: backup_crypto encrypt|decrypt|publish INPUT OUTPUT")
		fmt.Fprintln(os.Stderr, "       backup_crypto validate ARCHIVE")
		os.Exit(64)
	}
	var err error
	if os.Args[1] == "encrypt" {
		err = encryptFile(os.Args[2], os.Args[3])
	} else {
		err = decryptFile(os.Args[2], os.Args[3])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "backup cryptographic operation failed")
		os.Exit(1)
	}
}

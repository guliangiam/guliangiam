package main

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func writeArchiveFixture(t *testing.T, headers ...*tar.Header) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "base.tar.gz")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	compressed := gzip.NewWriter(file)
	archive := tar.NewWriter(compressed)
	for _, header := range headers {
		header.Format = tar.FormatPAX
		if err := archive.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if header.Typeflag == tar.TypeReg || header.Typeflag == tar.TypeRegA {
			if _, err := archive.Write([]byte("payload")); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestValidateArchiveAcceptsPhysicalBackupMembers(t *testing.T) {
	path := writeArchiveFixture(t,
		&tar.Header{Name: "./", Typeflag: tar.TypeDir, Mode: 0o700},
		&tar.Header{Name: "./backup_label", Typeflag: tar.TypeReg, Mode: 0o600, Size: 7},
		&tar.Header{Name: "./base/1", Typeflag: tar.TypeReg, Mode: 0o600, Size: 7},
	)
	if err := validateArchive(path); err != nil {
		t.Fatal(err)
	}
}

func TestValidateArchiveRejectsUnsafeMembers(t *testing.T) {
	tests := []struct {
		name   string
		header tar.Header
	}{
		{name: "parent traversal", header: tar.Header{Name: "../outside", Typeflag: tar.TypeReg, Size: 7}},
		{name: "nested traversal", header: tar.Header{Name: "./base/../../outside", Typeflag: tar.TypeReg, Size: 7}},
		{name: "absolute path", header: tar.Header{Name: "/outside", Typeflag: tar.TypeReg, Size: 7}},
		{name: "symbolic link", header: tar.Header{Name: "./link", Typeflag: tar.TypeSymlink, Linkname: "../outside"}},
		{name: "hard link", header: tar.Header{Name: "./hardlink", Typeflag: tar.TypeLink, Linkname: "../outside"}},
		{name: "fifo", header: tar.Header{Name: "./fifo", Typeflag: tar.TypeFifo}},
		{name: "character device", header: tar.Header{Name: "./device", Typeflag: tar.TypeChar}},
		{name: "block device", header: tar.Header{Name: "./device", Typeflag: tar.TypeBlock}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			header := test.header
			if err := validateArchive(writeArchiveFixture(t, &header)); err == nil {
				t.Fatal("unsafe archive member was accepted")
			}
		})
	}
}

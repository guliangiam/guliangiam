package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
)

func validateArchive(inputPath string) error {
	input, err := os.Open(inputPath)
	if err != nil {
		return err
	}
	defer input.Close()
	compressed, err := gzip.NewReader(input)
	if err != nil {
		return fmt.Errorf("invalid compressed backup archive: %w", err)
	}
	defer compressed.Close()
	archive := tar.NewReader(compressed)
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("invalid backup archive: %w", err)
		}
		if header.Typeflag != tar.TypeDir && header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
			return fmt.Errorf("unsupported backup archive member type %q for %q", header.Typeflag, header.Name)
		}
		if header.Name == "" || path.IsAbs(header.Name) {
			return fmt.Errorf("unsafe backup archive member path %q", header.Name)
		}
		cleanName := path.Clean(header.Name)
		if cleanName == ".." || strings.HasPrefix(cleanName, "../") {
			return fmt.Errorf("unsafe backup archive member path %q", header.Name)
		}
		if cleanName == "." && header.Typeflag != tar.TypeDir {
			return fmt.Errorf("unsafe backup archive member path %q", header.Name)
		}
	}
}

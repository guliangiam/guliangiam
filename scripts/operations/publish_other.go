//go:build !darwin && !linux

package main

import "errors"

func publishDirectory(string, string) error {
	return errors.New("atomic directory publication is unsupported on this platform")
}

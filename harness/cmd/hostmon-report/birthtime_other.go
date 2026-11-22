//go:build !darwin

package main

import (
	"fmt"
	"os"
)

// birthTime is the creation time of a file, which only macOS records here.
func birthTime(fi os.FileInfo) (int64, error) {
	return 0, fmt.Errorf("hostmon-report: the creation time of %s needs macOS", fi.Name())
}

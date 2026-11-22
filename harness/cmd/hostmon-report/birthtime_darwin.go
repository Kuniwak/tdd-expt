package main

import (
	"fmt"
	"os"
	"syscall"
)

// birthTime is the creation time of a file, in epoch seconds.
func birthTime(fi os.FileInfo) (int64, error) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, fmt.Errorf("hostmon-report: no creation time for %s", fi.Name())
	}
	return st.Birthtimespec.Sec, nil
}

package main

import (
	"os"
	"path/filepath"
	"syscall"
)

const installNoFollow = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

// Pin both directories for cross-root publication; never resolve the destination
// again through an absolute path after the download.
func assetRename(src *os.Root, name string, dst *os.Root, target string) error {
	source, err := src.Open(".")
	if err != nil {
		return err
	}
	defer source.Close()
	parent, err := dst.Open(filepath.Dir(target))
	if err != nil {
		return err
	}
	defer parent.Close()
	return syscall.Renameat(int(source.Fd()), name, int(parent.Fd()), filepath.Base(target))
}

func installLinked(s os.FileInfo) bool {
	st, ok := s.Sys().(*syscall.Stat_t)
	return !ok || st.Nlink != 1
}

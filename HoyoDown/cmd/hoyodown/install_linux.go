package main

import (
	"os"
	"syscall"
)

const installNoFollow = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

func installLinked(s os.FileInfo) bool {
	st, ok := s.Sys().(*syscall.Stat_t)
	return !ok || st.Nlink != 1
}

package main

import "syscall"

func installTestFIFO(p string) error { return syscall.Mkfifo(p, 0600) }

package main

import (
	"os"
	"syscall"
)

func activateUpgrade(exe, next string) error {
	if e := os.Rename(next, exe); e != nil {
		return e
	}
	return syscall.Exec(exe, os.Args, os.Environ())
}

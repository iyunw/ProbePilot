package main

import (
	"os"
	"os/exec"
	"syscall"
)

func activateUpgrade(exe, next string) error {
	cmd := exec.Command(next, os.Args[1:]...)
	cmd.Env = os.Environ()
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if e := cmd.Start(); e != nil {
		return e
	}
	cmd.Process.Release()
	os.Exit(0)
	return nil
}

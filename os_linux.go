package main

import (
	"io/fs"
	"os/exec"
	"syscall"
)

func markedHidden(fs.FileInfo) bool { return false }

func systemFolders() []string {
	return []string{"/bin", "/boot", "/dev", "/etc", "/lib", "/lib64", "/proc", "/run", "/sbin", "/sys", "/usr"}
}

func privateFolders(string) []string { return nil } // They all start with a dot here.

// startTied makes the child end when pocketlink does, even if it is killed.
func startTied(command *exec.Cmd) (func(), error) {
	return startGroup(command, &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL})
}

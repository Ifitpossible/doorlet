//go:build unix

package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const openNonblock = syscall.O_NONBLOCK // Opening a pipe must not wait.

func isMountPoint(folder, parent fs.FileInfo) bool {
	a, ok := folder.Sys().(*syscall.Stat_t)
	b, ok2 := parent.Sys().(*syscall.Stat_t)
	return ok && ok2 && a.Dev != b.Dev
}

// realPath follows every link.
func realPath(name string) (string, error) { return filepath.EvalSymlinks(name) }

// checkPrivate refuses a program folder that somebody else could change.
func checkPrivate(folder string) error {
	info, err := os.Lstat(folder)
	if err != nil {
		return err
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || int(owner.Uid) != os.Geteuid() || info.Mode().Perm()&0o022 != 0 {
		return errors.New("refusing to run programs from " + folder + ": it must be a real folder that only you can change (chmod 700)")
	}
	return nil
}

// endGroup also ends what the child started, in case it is only a wrapper.
func endGroup(command *exec.Cmd) error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }

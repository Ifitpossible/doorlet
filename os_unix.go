//go:build unix

package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"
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
// More than once, because macOS can miss a child that is being born just then.
func endGroup(command *exec.Cmd) error {
	err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	for range 5 {
		if syscall.Kill(-command.Process.Pid, syscall.SIGKILL) == syscall.ESRCH {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return err
}

// startGroup starts the child in its own session, so that it cannot read the
// keyboard here: only pocketlink may ask the person something. The returned
// function ends what the child left behind.
func startGroup(command *exec.Cmd, attributes *syscall.SysProcAttr) (func(), error) {
	attributes.Setsid = true
	command.SysProcAttr = attributes
	command.Cancel = func() error { return endGroup(command) }
	return func() { _ = endGroup(command) }, command.Start()
}

func shellName() string { return filepath.Base(lookShell("bash", "sh")) }

func shellCommand(ctx context.Context, text string) *exec.Cmd {
	return exec.CommandContext(ctx, lookShell("bash", "sh"), "-c", text)
}

func isAdministrator() bool { return os.Geteuid() == 0 }

func localText(text string) string {
	return strings.ToValidUTF8(text, string(unicode.ReplacementChar))
}

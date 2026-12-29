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

	"golang.org/x/sys/unix"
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
// More than once, because a child may be born just then.
func endGroup(command *exec.Cmd) error {
	err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	endSession(command.Process.Pid, 10)
	return err
}

// endSession ends every process of a session, and reports whether none is
// left. Unlike a process group, a session also holds what "timeout" or a shell
// with job control started. Only a program that asks for a session of its own
// gets away, as a system service does. It must see none several times in a row,
// because macOS does not show the session of a process that is being born.
func endSession(id, rounds int) bool {
	none := 0
	for range rounds {
		left := false
		for _, process := range liveProcesses() {
			if session, err := unix.Getsid(process); err == nil && session == id {
				left = true
				_ = syscall.Kill(process, syscall.SIGKILL)
			}
		}
		if left {
			none = 0
		} else if none++; none == 3 {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// startGroup starts the child in its own session, so that it cannot read the
// keyboard here: only pocketlink may ask the person something. The returned
// function ends what the child left behind, and reports whether that worked.
func startGroup(command *exec.Cmd, attributes *syscall.SysProcAttr) (func() bool, error) {
	attributes.Setsid = true
	command.SysProcAttr = attributes
	command.Cancel = func() error { return endGroup(command) }
	return func() bool {
		_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL) // Enough for most, and works without /proc.
		return endSession(command.Process.Pid, 50)
	}, command.Start()
}

const shellHint = "that shell"

func shellName() string { return filepath.Base(lookShell("bash", "sh")) }

func shellCommand(ctx context.Context, text string) *exec.Cmd {
	return exec.CommandContext(ctx, lookShell("bash", "sh"), "-c", text)
}

func shellEnvironment() []string { return os.Environ() }

func isAdministrator() bool { return os.Geteuid() == 0 }

func localText(text string) string {
	return strings.ToValidUTF8(text, string(unicode.ReplacementChar))
}

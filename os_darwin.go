package main

import (
	"io/fs"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

func markedHidden(info fs.FileInfo) bool {
	const hidden = 0x8000 // UF_HIDDEN
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Flags&hidden != 0
}

func systemFolders() []string {
	return []string{"/bin", "/dev", "/etc", "/sbin", "/usr", "/Library", "/System", "/Applications"}
}

func privateFolders(home string) []string { return []string{filepath.Join(home, "Library")} }

// liveProcesses skips those that have ended but were not collected yet.
func liveProcesses() []int {
	const zombie = 5 // SZOMB
	all, _ := unix.SysctlKinfoProcSlice("kern.proc.all")
	var found []int
	for _, process := range all {
		if process.Proc.P_stat != zombie {
			found = append(found, int(process.Proc.P_pid))
		}
	}
	return found
}

// macOS cannot tie a child to its parent: see the README about forced kills.
func startTied(command *exec.Cmd) (func() bool, error) {
	return startGroup(command, &syscall.SysProcAttr{})
}

package main

import (
	"io/fs"
	"os/exec"
	"path/filepath"
	"syscall"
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

// macOS cannot tie a child to its parent: see the README about forced kills.
func startTied(command *exec.Cmd) error {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return endGroup(command) }
	return command.Start()
}

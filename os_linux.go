package main

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

func markedHidden(fs.FileInfo) bool { return false }

func systemFolders() []string {
	return []string{"/bin", "/boot", "/dev", "/etc", "/lib", "/lib64", "/proc", "/run", "/sbin", "/sys", "/usr"}
}

func privateFolders(string) []string { return nil } // They all start with a dot here.

// liveProcesses skips those that have ended but were not collected yet.
func liveProcesses() []int {
	entries, _ := os.ReadDir("/proc")
	var found []int
	for _, entry := range entries {
		id, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile("/proc/" + entry.Name() + "/stat") // 12 (name) S ...
		if end := bytes.LastIndexByte(stat, ')'); err == nil && end >= 0 && !bytes.HasPrefix(stat[end:], []byte(") Z")) {
			found = append(found, id)
		}
	}
	return found
}

// startTied makes the child end when pocketlink does, even if it is killed.
func startTied(command *exec.Cmd) (func() bool, error) {
	return startGroup(command, &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL})
}

package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"
)

const openNonblock = 0

func markedHidden(info fs.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && data.FileAttributes&(syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM) != 0
}

func isMountPoint(fs.FileInfo, fs.FileInfo) bool { return false }

func systemFolders() []string {
	return []string{os.Getenv("SystemRoot"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramData")}
}

func privateFolders(home string) []string {
	return []string{os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA"), filepath.Join(home, "AppData", "LocalLow")}
}

// realPath asks Windows itself, because filepath.EvalSymlinks does not follow
// junctions.
func realPath(name string) (string, error) {
	file, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	buffer := make([]uint16, 32*1024)
	length, _, err := syscall.NewLazyDLL("kernel32.dll").NewProc("GetFinalPathNameByHandleW").Call(
		file.Fd(), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), 0)
	if length == 0 || int(length) >= len(buffer) {
		return "", err
	}
	real := syscall.UTF16ToString(buffer)
	if share, ok := strings.CutPrefix(real, `\\?\UNC\`); ok {
		return `\\` + share, nil
	}
	return strings.TrimPrefix(real, `\\?\`), nil
}

// checkPrivate relies on the default folder being inside the user's profile.
func checkPrivate(folder string) error {
	info, err := os.Lstat(folder)
	if err == nil && !info.IsDir() {
		err = errors.New("not a real folder: " + folder)
	}
	return err
}

// jobLimits is JOBOBJECT_EXTENDED_LIMIT_INFORMATION.
type jobLimits struct {
	perProcessTime, perJobTime int64
	flags                      uint32
	minSet, maxSet             uintptr
	activeProcesses            uint32
	affinity                   uintptr
	priority, scheduling       uint32
	io                         [6]atomic.Uint64 // Atomic for its 8-byte alignment, which 32-bit Windows needs too.
	memory                     [4]uintptr
}

// The build fails if the size is not what Windows expects: 144 bytes, or 112 on 32-bit.
var _ = [1]struct{}{}[unsafe.Sizeof(jobLimits{})-80-8*unsafe.Sizeof(uintptr(0))]

// startTied puts the child in a job that Windows ends when pocketlink ends,
// even if it is killed. Whatever the child starts is in the job as well.
func startTied(command *exec.Cmd) error {
	const extendedLimits, killOnClose = 9, 0x2000
	kernel := syscall.NewLazyDLL("kernel32.dll")
	job, _, err := kernel.NewProc("CreateJobObjectW").Call(0, 0)
	if job == 0 {
		return err
	}
	// The job handle stays open on purpose: closing it ends the child.
	info := jobLimits{flags: killOnClose}
	ok, _, err := kernel.NewProc("SetInformationJobObject").Call(job, extendedLimits, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if ok == 0 {
		return err
	}
	command.Cancel = func() error {
		if ok, _, err := kernel.NewProc("TerminateJobObject").Call(job, 1); ok == 0 {
			return err
		}
		return nil
	}
	if err := command.Start(); err != nil {
		return err
	}
	var failed error
	if err := command.Process.WithHandle(func(handle uintptr) {
		if ok, _, err := kernel.NewProc("AssignProcessToJobObject").Call(job, handle); ok == 0 {
			failed = err
		}
	}); err != nil {
		failed = err
	}
	if failed != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
	}
	return failed
}

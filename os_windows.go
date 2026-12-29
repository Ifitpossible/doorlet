package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"unicode/utf16"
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
// even if it is killed. Whatever the child starts is in the job as well. The
// returned function ends what the child left behind.
func startTied(command *exec.Cmd) (func() bool, error) {
	const extendedLimits, killOnClose = 9, 0x2000
	kernel := syscall.NewLazyDLL("kernel32.dll")
	job, _, err := kernel.NewProc("CreateJobObjectW").Call(0, 0)
	if job == 0 {
		return nil, err
	}
	// Closing the job handle ends the child, so it stays open until then.
	closeJob := func() bool { return syscall.CloseHandle(syscall.Handle(job)) == nil }
	info := jobLimits{flags: killOnClose}
	ok, _, err := kernel.NewProc("SetInformationJobObject").Call(job, extendedLimits, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if ok == 0 {
		closeJob()
		return nil, err
	}
	command.Cancel = func() error {
		if ok, _, err := kernel.NewProc("TerminateJobObject").Call(job, 1); ok == 0 {
			return err
		}
		return nil
	}
	if err := command.Start(); err != nil {
		closeJob()
		return nil, err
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
		closeJob()
		return nil, failed
	}
	return closeJob, nil
}

// Windows PowerShell is on every supported Windows; PowerShell 7 is not.
func shellName() string { return "Windows PowerShell 5.1" }

const shellHint = "that shell. It has no && or ||, and needs -Encoding UTF8 to read and write text files as UTF-8"

func shellCommand(ctx context.Context, text string) *exec.Cmd {
	const (
		// Its own invisible console, so it cannot read the keyboard here or
		// change this window.
		noWindow = 0x08000000
		before   = "try { [Console]::OutputEncoding = $OutputEncoding = [Text.UTF8Encoding]::new($false) } catch {}\n$ProgressPreference = 'SilentlyContinue'\n$global:LASTEXITCODE = $null\n"
		// PowerShell 5.1 calls it a failure when a program with exit code 0 wrote
		// to a redirected error output (2>&1), so that one is let through.
		after = "\nif ($?) { exit 0 }\nif ($LASTEXITCODE) { exit $LASTEXITCODE }\nif ($LASTEXITCODE -eq 0 -and $Error.Count -and $Error[0].FullyQualifiedErrorId -like 'NativeCommandError*') { exit 0 }\nexit 1"
	)
	program := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	command := exec.CommandContext(ctx, program, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", before+text+after)
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: noWindow}
	return command
}

// shellEnvironment leaves out where PowerShell 7 looks for modules: with that,
// Windows PowerShell cannot load its own. It finds them by itself.
func shellEnvironment() []string {
	return slices.DeleteFunc(os.Environ(), func(setting string) bool {
		return strings.HasPrefix(strings.ToUpper(setting), "PSMODULEPATH=")
	})
}

func isAdministrator() bool {
	const tokenElevation = 20
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return false
	}
	defer token.Close()
	var elevated, size uint32
	err = syscall.GetTokenInformation(token, tokenElevation, (*byte)(unsafe.Pointer(&elevated)), 4, &size)
	return err == nil && elevated != 0
}

// localText reads text in the older encoding of this Windows, such as Big5.
func localText(text string) string {
	convert := syscall.NewLazyDLL("kernel32.dll").NewProc("MultiByteToWideChar")
	data := []byte(text)
	wide := make([]uint16, len(data))
	n, _, _ := convert.Call(0, 0, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), uintptr(unsafe.Pointer(&wide[0])), uintptr(len(wide)))
	return string(utf16.Decode(wide[:n]))
}

package platform

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The flags of SHELLEXECUTEINFOW that RunElevated sets: keep the handle
// of the process to wait for it, start it before ShellExecuteExW returns,
// and show no dialog when it cannot start.
const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
	seeMaskFlagNoUI       = 0x00000400
)

// shellExecuteInfo is SHELLEXECUTEINFOW, which golang.org/x/sys/windows
// does not declare. Its blank fields are those RunElevated leaves empty.
type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	_          windows.HWND
	verb       *uint16
	file       *uint16
	parameters *uint16
	_          *uint16
	show       int32
	_          windows.Handle
	_          uintptr
	_          *uint16
	_          windows.Handle
	_          uint32
	_          windows.Handle
	process    windows.Handle
}

// RunElevated runs the program at path with args as administrator, waits
// until it ends, and returns its exit code. For a user who is not an
// administrator yet, Windows shows the UAC prompt first; a prompt the
// user refuses is an error that matches windows.ERROR_CANCELLED.
//
// ShellExecuteExW needs COM only for the shell extensions that open a
// file; a program with the runas verb uses none, so RunElevated does not
// initialize it.
func RunElevated(path string, args []string) (int, error) {
	info, err := runAsInfo(path, args)
	if err != nil {
		return 0, fmt.Errorf("run %s as administrator: %w", path, err)
	}

	shellExecuteEx := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")
	if err := shellExecuteEx.Find(); err != nil {
		return 0, fmt.Errorf("run %s as administrator: %w", path, err)
	}

	if ok, _, err := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		return 0, fmt.Errorf("run %s as administrator: %w", path, err)
	}

	if info.process == 0 {
		return 0, fmt.Errorf("run %s as administrator: Windows started no process", path)
	}

	code, err := exitCode(info.process)
	if closeErr := windows.CloseHandle(info.process); closeErr != nil {
		err = errors.Join(err, fmt.Errorf("close the process: %w", closeErr))
	}

	if err != nil {
		return 0, fmt.Errorf("run %s as administrator: %w", path, err)
	}

	return code, nil
}

// runAsInfo returns the SHELLEXECUTEINFOW that runs path with args as
// administrator, in a window of its own.
func runAsInfo(path string, args []string) (shellExecuteInfo, error) {
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return shellExecuteInfo{}, err
	}

	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return shellExecuteInfo{}, err
	}

	parameters, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err != nil {
		return shellExecuteInfo{}, err
	}

	info := shellExecuteInfo{
		mask:       seeMaskNoCloseProcess | seeMaskNoAsync | seeMaskFlagNoUI,
		verb:       verb,
		file:       file,
		parameters: parameters,
		show:       windows.SW_SHOWNORMAL,
	}
	info.size = uint32(unsafe.Sizeof(info))

	return info, nil
}

// exitCode waits until process ends and returns its exit code.
func exitCode(process windows.Handle) (int, error) {
	if _, err := windows.WaitForSingleObject(process, windows.INFINITE); err != nil {
		return 0, fmt.Errorf("wait for the process: %w", err)
	}

	var code uint32
	if err := windows.GetExitCodeProcess(process, &code); err != nil {
		return 0, fmt.Errorf("read the exit code: %w", err)
	}

	return int(code), nil
}

//go:build windows

package platform

import (
	"strings"
	"syscall"
	"unsafe"
)

const singleInstanceMutexName = `Local\StandUpReminder_SingleInstance_Mutex`

// AcquireSingleInstance returns (handle, true) if this is the first running instance.
func AcquireSingleInstance() (uintptr, bool) {
	h, _, err := procCreateMutexW.Call(
		0,
		0,
		uintptr(unsafe.Pointer(utf16Ptr(singleInstanceMutexName))),
	)
	if h == 0 {
		return 0, false
	}
	if err == syscall.Errno(errorAlreadyExists) {
		procCloseHandle.Call(h)
		return 0, false
	}
	return h, true
}

// NormalizeAction parses either a raw command ("start") or protocol URI ("standup-reminder://start/").
func NormalizeAction(raw string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	s = strings.TrimPrefix(s, protocolScheme+"://")
	s = strings.Trim(s, "/")
	if idx := strings.IndexAny(s, "?#/"); idx >= 0 {
		s = s[:idx]
	}
	return s
}

func actionToCode(action string) uintptr {
	switch NormalizeAction(action) {
	case "start":
		return ipcActionStart
	case "snooze":
		return ipcActionSnooze
	case "skip":
		return ipcActionSkip
	default:
		return 0
	}
}

// ForwardActionToRunningInstance posts a typed action code to the running tray window.
func ForwardActionToRunningInstance(action string) bool {
	code := actionToCode(action)
	if code == 0 {
		return false
	}
	hwnd, _, _ := procFindWindowW.Call(
		uintptr(unsafe.Pointer(utf16Ptr(windowClassName))),
		0,
	)
	if hwnd == 0 {
		return false
	}
	procPostMessageW.Call(hwnd, wmIPCAction, code, 0)
	return true
}

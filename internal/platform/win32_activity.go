//go:build windows

package platform

import (
	"time"
	"unsafe"
)

// GetIdleDuration queries Win32 GetLastInputInfo to determine how long
// the user has been inactive (no keyboard or mouse input).
func GetIdleDuration() time.Duration {
	var lii lastInputInfo
	lii.CbSize = uint32(unsafe.Sizeof(lii))
	ok, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&lii)))
	if ok == 0 {
		return 0
	}
	nowTick, _, _ := procGetTickCount.Call()
	// Unsigned 32-bit subtraction safely handles the ~49.7-day wrap-around.
	elapsedMs := uint32(nowTick) - lii.DwTime
	return time.Duration(elapsedMs) * time.Millisecond
}

// RegisterSessionNotifications subscribes hwnd to Windows Lock/Unlock events (WM_WTSSESSION_CHANGE).
func RegisterSessionNotifications(hwnd uintptr) {
	procWTSRegisterSessionNotification.Call(hwnd, notifyForThisSession)
}

// UnregisterSessionNotifications unsubscribes hwnd from session lock/unlock events.
func UnregisterSessionNotifications(hwnd uintptr) {
	procWTSUnRegisterSessionNotification.Call(hwnd)
}

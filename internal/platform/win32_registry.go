//go:build windows

package platform

import (
	"fmt"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	runRegPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName = "StandUpReminder"
)

func regSetString(subKey, valueName, value string) error {
	var hKey uintptr
	r, _, _ := procRegCreateKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(utf16Ptr(subKey))),
		0,
		0,
		0,
		keyWrite,
		0,
		uintptr(unsafe.Pointer(&hKey)),
		0,
	)
	if r != 0 {
		return fmt.Errorf("RegCreateKeyExW(%s) failed: %d", subKey, r)
	}
	defer procRegCloseKey.Call(hKey)

	u16 := utf16.Encode([]rune(value))
	u16 = append(u16, 0)
	var namePtr uintptr
	if valueName != "" {
		namePtr = uintptr(unsafe.Pointer(utf16Ptr(valueName)))
	}
	r, _, _ = procRegSetValueExW.Call(
		hKey,
		namePtr,
		0,
		regSZ,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)*2),
	)
	if r != 0 {
		return fmt.Errorf("RegSetValueExW(%s\\%s) failed: %d", subKey, valueName, r)
	}
	return nil
}

// IsAutoStartEnabled checks whether StandUpReminder is registered in HKCU\...\Run.
func IsAutoStartEnabled() bool {
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(utf16Ptr(runRegPath))),
		0,
		keyRead,
		uintptr(unsafe.Pointer(&hKey)),
	)
	if r != 0 {
		return false
	}
	defer procRegCloseKey.Call(hKey)

	var dataType uint32
	var dataLen uint32
	r, _, _ = procRegQueryValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(utf16Ptr(runValueName))),
		0,
		uintptr(unsafe.Pointer(&dataType)),
		0,
		uintptr(unsafe.Pointer(&dataLen)),
	)
	return r == 0 && dataLen > 0
}

// SetAutoStart enables or disables user-level Windows startup without admin privileges.
func SetAutoStart(exePath string, enabled bool) error {
	if enabled {
		return regSetString(runRegPath, runValueName, fmt.Sprintf(`"%s"`, exePath))
	}
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(utf16Ptr(runRegPath))),
		0,
		keySetValue,
		uintptr(unsafe.Pointer(&hKey)),
	)
	if r != 0 {
		return nil
	}
	defer procRegCloseKey.Call(hKey)
	procRegDeleteValueW.Call(hKey, uintptr(unsafe.Pointer(utf16Ptr(runValueName))))
	return nil
}

// RegisterProtocolHandler registers standup-reminder:// under HKCU\Software\Classes
// so clicking Toast notification action buttons invokes this exe with --action.
func RegisterProtocolHandler(exePath string) error {
	base := `Software\Classes\` + protocolScheme
	if err := regSetString(base, "", "URL:StandUp Reminder Protocol"); err != nil {
		return err
	}
	if err := regSetString(base, "URL Protocol", ""); err != nil {
		return err
	}
	cmdKey := base + `\shell\open\command`
	cmdVal := fmt.Sprintf(`"%s" --action "%%1"`, exePath)
	return regSetString(cmdKey, "", cmdVal)
}

// RegisterAppUserModelID registers the display name for Windows 10/11 Toast notifications.
func RegisterAppUserModelID() error {
	key := `Software\Classes\AppUserModelId\` + appUserModelID
	return regSetString(key, "DisplayName", appDisplayName)
}

// OpenFileWithDefaultApp opens a local file (e.g. config.json or app.log) with
// Windows' default editor, falling back to notepad.exe if no file association exists.
func OpenFileWithDefaultApp(path string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	file, _ := syscall.UTF16PtrFromString(path)
	r, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		0,
		0,
		swShow,
	)
	if r > 32 {
		return nil
	}
	notepad, _ := syscall.UTF16PtrFromString("notepad.exe")
	params, _ := syscall.UTF16PtrFromString(fmt.Sprintf(`"%s"`, path))
	r2, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(notepad)),
		uintptr(unsafe.Pointer(params)),
		0,
		swShow,
	)
	if r2 <= 32 {
		return fmt.Errorf("ShellExecuteW(%s) failed: default=%d, notepad=%d", path, r, r2)
	}
	return nil
}

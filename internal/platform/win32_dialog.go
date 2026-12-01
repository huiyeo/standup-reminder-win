//go:build windows

package platform

import (
	"fmt"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	dlgClassName = "StandUpReminderIntervalDlg"
	idEditSit    = 201
	idEditStand  = 202
	idBtnOK      = 203
	idBtnCancel  = 204
)

type intervalDialogState struct {
	hwnd         uintptr
	editSit      uintptr
	editStand    uintptr
	sitMinutes   int
	standMinutes int
	confirmed    bool
	done         bool
}

var activeDlg *intervalDialogState
var dlgClassRegistered bool

func dlgWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) (ret uintptr) {
	defer func() {
		if r := recover(); r != nil {
			if globalApp != nil {
				globalApp.logger.Errorf("panic in dlgWndProc(msg=0x%x): %v\n%s", message, r, debug.Stack())
			}
			ret = 0
		}
	}()
	switch message {
	case wmCommand:
		id := loword(wParam)
		switch id {
		case idBtnOK:
			if activeDlg != nil {
				sitStr := getWindowText(activeDlg.editSit)
				standStr := getWindowText(activeDlg.editStand)
				sitVal, err1 := strconv.Atoi(strings.TrimSpace(sitStr))
				standVal, err2 := strconv.Atoi(strings.TrimSpace(standStr))
				if err1 != nil || sitVal < 1 || sitVal > 240 || err2 != nil || standVal < 1 || standVal > 60 {
					procMessageBoxW.Call(
						hwnd,
						uintptr(unsafe.Pointer(utf16Ptr("请输入有效数字：\n久坐间隔 1~240 分钟，站立时长 1~60 分钟。"))),
						uintptr(unsafe.Pointer(utf16Ptr("输入无效"))),
						mbOK|mbIconWarn,
					)
					return 0
				}
				activeDlg.sitMinutes = sitVal
				activeDlg.standMinutes = standVal
				activeDlg.confirmed = true
				activeDlg.done = true
				procDestroyWindow.Call(hwnd)
			}
			return 0
		case idBtnCancel:
			if activeDlg != nil {
				activeDlg.done = true
				procDestroyWindow.Call(hwnd)
			}
			return 0
		}
	case wmClose:
		if activeDlg != nil {
			activeDlg.done = true
		}
		procDestroyWindow.Call(hwnd)
		return 0
	}
	ret, _, _ = procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func getWindowText(hwnd uintptr) string {
	buf := make([]uint16, 64)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf)
}

func setControlFont(hwnd, font uintptr) {
	procSendMessageW.Call(hwnd, wmSetFont, font, 1)
}

// ShowCustomIntervalDialog opens a lightweight native Win32 dialog to customize
// sitting interval and standing duration in minutes.
func ShowCustomIntervalDialog(parentHwnd uintptr, curSit, curStand int) (int, int, bool) {
	if activeDlg != nil {
		if activeDlg.hwnd != 0 {
			procSetForegroundWindow.Call(activeDlg.hwnd)
		}
		return curSit, curStand, false
	}
	hInst := getModuleHandle()
	if !dlgClassRegistered {
		wc := wndClassExW{
			Size:       uint32(unsafe.Sizeof(wndClassExW{})),
			WndProc:    syscall.NewCallback(dlgWndProc),
			Instance:   hInst,
			Background: colorBtnFace + 1,
			ClassName:  utf16Ptr(dlgClassName),
		}
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		dlgClassRegistered = true
	}

	const dlgW, dlgH = 310, 175
	screenW, _, _ := procGetSystemMetrics.Call(smCXScreen)
	screenH, _, _ := procGetSystemMetrics.Call(smCYScreen)
	x := (int32(screenW) - dlgW) / 2
	y := (int32(screenH) - dlgH) / 2

	st := &intervalDialogState{
		sitMinutes:   curSit,
		standMinutes: curStand,
	}
	activeDlg = st
	defer func() { activeDlg = nil }()

	hwnd, _, _ := procCreateWindowExW.Call(
		wsExDlgModalFrame|wsExTopmost,
		uintptr(unsafe.Pointer(utf16Ptr(dlgClassName))),
		uintptr(unsafe.Pointer(utf16Ptr("自定义提醒间隔"))),
		wsOverlapped|wsCaption|wsSysMenu,
		uintptr(x), uintptr(y), dlgW, dlgH,
		parentHwnd, 0, hInst, 0,
	)
	if hwnd == 0 {
		return curSit, curStand, false
	}
	st.hwnd = hwnd

	font, _, _ := procGetStockObject.Call(defaultGUIFont)

	createCtrl := func(exStyle uint32, className, text string, style uint32, cx, cy, cw, ch int32, id uintptr) uintptr {
		h, _, _ := procCreateWindowExW.Call(
			uintptr(exStyle),
			uintptr(unsafe.Pointer(utf16Ptr(className))),
			uintptr(unsafe.Pointer(utf16Ptr(text))),
			uintptr(style),
			uintptr(cx), uintptr(cy), uintptr(cw), uintptr(ch),
			hwnd, id, hInst, 0,
		)
		setControlFont(h, font)
		return h
	}

	createCtrl(0, "STATIC", "久坐间隔（分钟，1-240）：", wsChild|wsVisible, 20, 20, 175, 22, 0)
	st.editSit = createCtrl(wsExClientEdge, "EDIT", fmt.Sprintf("%d", curSit), wsChild|wsVisible|wsBorder|wsTabStop|esNumber, 200, 17, 75, 24, idEditSit)

	createCtrl(0, "STATIC", "站立时长（分钟，1-60）：", wsChild|wsVisible, 20, 56, 175, 22, 0)
	st.editStand = createCtrl(wsExClientEdge, "EDIT", fmt.Sprintf("%d", curStand), wsChild|wsVisible|wsBorder|wsTabStop|esNumber, 200, 53, 75, 24, idEditStand)

	createCtrl(0, "BUTTON", "保存", wsChild|wsVisible|wsTabStop|bsDefPushButton, 110, 98, 78, 28, idBtnOK)
	createCtrl(0, "BUTTON", "取消", wsChild|wsVisible|wsTabStop|bsPushButton, 198, 98, 78, 28, idBtnCancel)

	procShowWindow.Call(hwnd, swShow)
	procUpdateWindow.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)
	procSetFocus.Call(st.editSit)

	var m msg
	for !st.done {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	return st.sitMinutes, st.standMinutes, st.confirmed
}

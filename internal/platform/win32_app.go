//go:build windows

package platform

import (
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"

	"standup-reminder/internal/config"
	"standup-reminder/internal/engine"
)

const (
	trayIconID = 1
	timerID    = 1

	cmdStartStand      = 1001
	cmdFinishStand     = 1002
	cmdSnooze          = 1003
	cmdSkip            = 1004
	cmdTogglePause     = 1005
	cmdReset           = 1006
	cmdPreset30        = 1010
	cmdPreset45        = 1011
	cmdPreset60        = 1012
	cmdPreset90        = 1013
	cmdCustomInterval  = 1014
	cmdToggleSound     = 1020
	cmdToggleAutoStart = 1021
	cmdOpenConfig      = 1022
	cmdExit            = 1099
)

type trayApp struct {
	hwnd              uintptr
	exePath           string
	cfgPath           string
	cfg               config.Config
	cfgModTime        time.Time
	eng               *engine.Engine
	taskbarCreatedMsg uint32

	iconSitting  uintptr
	iconWaiting  uintptr
	iconStanding uintptr
	iconPaused   uintptr
	lastIcon     uintptr
	lastTip      string
}

var globalApp *trayApp

// Run starts the single-instance Windows tray application and blocks until exit.
func Run(cfgPath string) error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}

	mutex, ok := AcquireSingleInstance()
	if !ok {
		return nil
	}
	defer procCloseHandle.Call(mutex)

	cfg, _ := config.Load(cfgPath)
	var modTime time.Time
	if fi, err := os.Stat(cfgPath); err == nil {
		modTime = fi.ModTime()
	}

	// Register HKCU protocol handler, AppUserModelID, and Start Menu shortcut (no admin needed)
	_ = RegisterProtocolHandler(exePath)
	_ = RegisterAppUserModelID()
	EnsureStartMenuShortcut(exePath)

	app := &trayApp{
		exePath:      exePath,
		cfgPath:      cfgPath,
		cfg:          cfg,
		cfgModTime:   modTime,
		eng:          engine.New(cfg, time.Now()),
		iconSitting:  createStatusIcon(16, 185, 129),  // Teal
		iconWaiting:  createStatusIcon(245, 158, 11),  // Amber
		iconStanding: createStatusIcon(59, 130, 246),  // Blue
		iconPaused:   createStatusIcon(148, 163, 184), // Slate Gray
	}
	defer app.destroyIcons()
	globalApp = app

	hInst := getModuleHandle()
	wc := wndClassExW{
		Size:      uint32(unsafe.Sizeof(wndClassExW{})),
		WndProc:   syscall.NewCallback(appWndProc),
		Instance:  hInst,
		ClassName: utf16Ptr(windowClassName),
	}
	if atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return fmt.Errorf("RegisterClassExW failed: %v", err)
	}

	hwnd, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr(windowClassName))),
		uintptr(unsafe.Pointer(utf16Ptr(appDisplayName))),
		0,
		0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW failed: %v", err)
	}
	app.hwnd = hwnd

	tbMsg, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(utf16Ptr("TaskbarCreated"))))
	app.taskbarCreatedMsg = uint32(tbMsg)

	RegisterSessionNotifications(hwnd)
	defer UnregisterSessionNotifications(hwnd)

	app.addTrayIcon()
	defer app.removeTrayIcon()

	// 1-second heartbeat timer
	procSetTimer.Call(hwnd, timerID, 1000, 0)
	defer procKillTimer.Call(hwnd, timerID)

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}

func appWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	app := globalApp
	if app != nil && app.taskbarCreatedMsg != 0 && message == app.taskbarCreatedMsg {
		app.addTrayIcon()
		return 0
	}

	switch message {
	case wmTimer:
		if app != nil && wParam == timerID {
			app.onTick()
		}
		return 0

	case wmTrayIcon:
		if app != nil {
			switch lParam {
			case wmRButtonUp, wmLButtonUp:
				app.showContextMenu()
			}
		}
		return 0

	case wmWTSSessionChange:
		if app != nil {
			switch wParam {
			case wtsSessionLock:
				app.eng.OnAway(time.Now())
				app.syncTray(false)
			case wtsSessionUnlock:
				ev := app.eng.OnReturn(time.Now())
				app.handleEvent(ev)
				app.syncTray(false)
			}
		}
		return 0

	case wmPowerBroadcast:
		if app != nil {
			switch wParam {
			case pbtAPMSuspend:
				app.eng.OnAway(time.Now())
			case pbtAPMResumeAutomatic, pbtAPMResumeSuspend:
				ev := app.eng.OnReturn(time.Now())
				app.handleEvent(ev)
				app.syncTray(false)
			}
		}
		return 1

	case wmIPCAction:
		if app != nil {
			app.handleIPCActionCode(wParam)
		}
		return 0

	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func (a *trayApp) onTick() {
	a.maybeReloadConfig()
	idle := GetIdleDuration()
	ev := a.eng.Tick(time.Now(), idle)
	a.handleEvent(ev)
	a.syncTray(false)
}

func (a *trayApp) maybeReloadConfig() {
	fi, err := os.Stat(a.cfgPath)
	if err != nil {
		return
	}
	if !fi.ModTime().Equal(a.cfgModTime) {
		a.cfgModTime = fi.ModTime()
		if reloaded, err := config.Load(a.cfgPath); err == nil {
			a.cfg = reloaded
			a.eng.UpdateConfig(reloaded)
		}
	}
}

func (a *trayApp) handleEvent(ev engine.Event) {
	switch ev.Type {
	case engine.EventNotifyStandUp:
		ShowStandUpToast(a.cfg, ev.IsNag)
	case engine.EventNotifyStandComplete:
		ShowStandCompleteToast(a.cfg)
	}
}

func (a *trayApp) handleIPCActionCode(code uintptr) {
	now := time.Now()
	switch code {
	case ipcActionStart:
		a.eng.StartStand(now)
	case ipcActionSnooze:
		a.eng.Snooze(now)
	case ipcActionSkip:
		a.eng.Skip(now)
	}
	a.syncTray(true)
}

func (a *trayApp) iconForState(st engine.State) uintptr {
	switch st {
	case engine.StateWaitingForStand:
		return a.iconWaiting
	case engine.StateStanding:
		return a.iconStanding
	case engine.StatePaused:
		return a.iconPaused
	default:
		return a.iconSitting
	}
}

func (a *trayApp) addTrayIcon() {
	snap := a.eng.Snapshot()
	icon := a.iconForState(snap.State)
	tip := snap.TooltipText()

	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.Hwnd = a.hwnd
	nid.UID = trayIconID
	nid.UFlags = nifMessage | nifIcon | nifTip
	nid.UCallbackMessage = wmTrayIcon
	nid.HIcon = icon
	copyUTF16(nid.SzTip[:], tip)

	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	a.lastIcon = icon
	a.lastTip = tip
}

func (a *trayApp) syncTray(force bool) {
	snap := a.eng.Snapshot()
	icon := a.iconForState(snap.State)
	tip := snap.TooltipText()
	if !force && icon == a.lastIcon && tip == a.lastTip {
		return
	}

	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.Hwnd = a.hwnd
	nid.UID = trayIconID
	nid.UFlags = nifIcon | nifTip
	nid.HIcon = icon
	copyUTF16(nid.SzTip[:], tip)

	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	a.lastIcon = icon
	a.lastTip = tip
}

func (a *trayApp) removeTrayIcon() {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.Hwnd = a.hwnd
	nid.UID = trayIconID
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func (a *trayApp) destroyIcons() {
	for _, h := range []uintptr{a.iconSitting, a.iconWaiting, a.iconStanding, a.iconPaused} {
		if h != 0 {
			procDestroyIcon.Call(h)
		}
	}
}

func (a *trayApp) saveConfig(cfg config.Config) {
	cfg.Normalize()
	a.cfg = cfg
	a.eng.UpdateConfig(cfg)
	if err := config.Save(a.cfgPath, cfg); err == nil {
		if fi, err := os.Stat(a.cfgPath); err == nil {
			a.cfgModTime = fi.ModTime()
		}
	}
	a.syncTray(true)
}

func appendMenuItem(menu uintptr, flags uintptr, id uintptr, text string) {
	var ptr uintptr
	if text != "" {
		ptr = uintptr(unsafe.Pointer(utf16Ptr(text)))
	}
	procAppendMenuW.Call(menu, flags, id, ptr)
}

func (a *trayApp) showContextMenu() {
	snap := a.eng.Snapshot()
	menu, _, _ := procCreatePopupMenu.Call()
	defer procDestroyMenu.Call(menu)

	// Header status line (read-only)
	appendMenuItem(menu, mfString|mfGrayed|mfDisabled, 0, snap.TooltipText())
	appendMenuItem(menu, mfSeparator, 0, "")

	// Primary action depending on state
	if snap.State == engine.StateStanding {
		appendMenuItem(menu, mfString, cmdFinishStand, "提前结束站立（坐下）")
	} else {
		appendMenuItem(menu, mfString, cmdStartStand, fmt.Sprintf("立即开始站立 (%d分钟)", a.cfg.StandMinutes))
	}

	if snap.State == engine.StateWaitingForStand {
		appendMenuItem(menu, mfString, cmdSnooze, fmt.Sprintf("推迟 %d 分钟", a.cfg.SnoozeMinutes))
		appendMenuItem(menu, mfString, cmdSkip, "跳过本次")
	}

	if snap.State == engine.StatePaused {
		appendMenuItem(menu, mfString, cmdTogglePause, "恢复提醒")
	} else {
		appendMenuItem(menu, mfString, cmdTogglePause, "暂停提醒")
	}
	appendMenuItem(menu, mfString, cmdReset, "重置本轮计时")
	appendMenuItem(menu, mfSeparator, 0, "")

	// Interval submenu
	subMenu, _, _ := procCreatePopupMenu.Call()
	presets := []struct {
		id   uintptr
		mins int
	}{
		{cmdPreset30, 30},
		{cmdPreset45, 45},
		{cmdPreset60, 60},
		{cmdPreset90, 90},
	}
	for _, p := range presets {
		flags := uintptr(mfString)
		if a.cfg.SitMinutes == p.mins {
			flags |= mfChecked
		}
		appendMenuItem(subMenu, flags, p.id, fmt.Sprintf("%d 分钟", p.mins))
	}
	appendMenuItem(subMenu, mfSeparator, 0, "")
	appendMenuItem(subMenu, mfString, cmdCustomInterval, fmt.Sprintf("自定义间隔... (当前 %d/%d 分钟)", a.cfg.SitMinutes, a.cfg.StandMinutes))
	appendMenuItem(menu, mfPopup, subMenu, fmt.Sprintf("久坐间隔 (%d分钟)", a.cfg.SitMinutes))

	soundFlags := uintptr(mfString)
	if a.cfg.SoundEnabled {
		soundFlags |= mfChecked
	}
	appendMenuItem(menu, soundFlags, cmdToggleSound, "提醒提示音")

	autoFlags := uintptr(mfString)
	if IsAutoStartEnabled() {
		autoFlags |= mfChecked
	}
	appendMenuItem(menu, autoFlags, cmdToggleAutoStart, "开机自启")

	appendMenuItem(menu, mfString, cmdOpenConfig, "打开配置文件")
	appendMenuItem(menu, mfSeparator, 0, "")
	appendMenuItem(menu, mfString, cmdExit, "退出")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(a.hwnd)

	cmd, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmRightAlign|tpmBottomAlign|tpmReturnCmd,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		a.hwnd,
		0,
	)
	procPostMessageW.Call(a.hwnd, 0, 0, 0)

	if cmd != 0 {
		a.handleMenuCommand(cmd)
	}
}

func (a *trayApp) handleMenuCommand(cmd uintptr) {
	now := time.Now()
	switch cmd {
	case cmdStartStand:
		a.eng.StartStand(now)
		a.syncTray(true)
	case cmdFinishStand:
		a.eng.FinishStandEarly(now)
		a.syncTray(true)
	case cmdSnooze:
		a.eng.Snooze(now)
		a.syncTray(true)
	case cmdSkip:
		a.eng.Skip(now)
		a.syncTray(true)
	case cmdTogglePause:
		if a.eng.Snapshot().State == engine.StatePaused {
			a.eng.Resume(now)
		} else {
			a.eng.Pause(now)
		}
		a.syncTray(true)
	case cmdReset:
		a.eng.Reset(now)
		a.syncTray(true)
	case cmdPreset30:
		cfg := a.cfg
		cfg.SitMinutes = 30
		a.saveConfig(cfg)
	case cmdPreset45:
		cfg := a.cfg
		cfg.SitMinutes = 45
		a.saveConfig(cfg)
	case cmdPreset60:
		cfg := a.cfg
		cfg.SitMinutes = 60
		a.saveConfig(cfg)
	case cmdPreset90:
		cfg := a.cfg
		cfg.SitMinutes = 90
		a.saveConfig(cfg)
	case cmdCustomInterval:
		sit, stand, ok := ShowCustomIntervalDialog(a.hwnd, a.cfg.SitMinutes, a.cfg.StandMinutes)
		if ok {
			cfg := a.cfg
			cfg.SitMinutes = sit
			cfg.StandMinutes = stand
			a.saveConfig(cfg)
		}
	case cmdToggleSound:
		cfg := a.cfg
		cfg.SoundEnabled = !cfg.SoundEnabled
		a.saveConfig(cfg)
	case cmdToggleAutoStart:
		_ = SetAutoStart(a.exePath, !IsAutoStartEnabled())
	case cmdOpenConfig:
		OpenFileWithDefaultApp(a.cfgPath)
	case cmdExit:
		procDestroyWindow.Call(a.hwnd)
	}
}

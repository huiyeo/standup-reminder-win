//go:build windows

package platform

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os/exec"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"

	"standup-reminder/internal/config"
	"standup-reminder/internal/logging"
)

const (
	createNoWindow    = 0x08000000
	powerShellTimeout = 15 * time.Second
)

// encodePowerShellUTF16LE encodes a PowerShell script as Base64 UTF-16LE for -EncodedCommand,
// avoiding all shell-escaping and codepage (GBK/UTF-8) issues with Chinese characters.
func encodePowerShellUTF16LE(script string) string {
	u16 := utf16.Encode([]rune(script))
	b := make([]byte, len(u16)*2)
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(b[i*2:], v)
	}
	return base64.StdEncoding.EncodeToString(b)
}

func runHiddenPowerShell(logger *logging.Logger, actionName, script string) {
	defer func() {
		if r := recover(); r != nil {
			logger.Errorf("powershell(%s) panic: %v\n%s", actionName, r, debug.Stack())
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), powerShellTimeout)
	defer cancel()

	encoded := encodePowerShellUTF16LE(script)
	cmd := exec.CommandContext(
		ctx,
		"powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-WindowStyle", "Hidden",
		"-ExecutionPolicy", "Bypass",
		"-EncodedCommand", encoded,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		trimmed := strings.TrimSpace(string(out))
		if trimmed != "" {
			logger.Errorf("powershell(%s) failed: %v (output: %s)", actionName, err, trimmed)
		} else {
			logger.Errorf("powershell(%s) failed: %v", actionName, err)
		}
	}
}

// EnsureStartMenuShortcut creates a Start Menu .lnk with our AppUserModelID if needed
// (standard Microsoft requirement for Win32 desktop Toast notifications on Windows 10/11).
func EnsureStartMenuShortcut(exePath string, logger *logging.Logger) {
	escapedExe := strings.ReplaceAll(exePath, "'", "''")
	script := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
$shortcutPath = Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs\%s.lnk'
$shell = New-Object -ComObject WScript.Shell
$sc = $shell.CreateShortcut($shortcutPath)
$sc.TargetPath = '%s'
$sc.Description = '%s'
$sc.Save()
`, appDisplayName, escapedExe, appDisplayName)
	go runHiddenPowerShell(logger, "shortcut", script)
}

func escapeXML(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
}

func audioTag(soundEnabled bool) string {
	if !soundEnabled {
		return `<audio silent="true" />`
	}
	return `<audio src="ms-winsoundevent:Notification.Default" />`
}

func showToastXML(logger *logging.Logger, toastXML string) {
	escapedXML := strings.ReplaceAll(toastXML, "'", "''")
	script := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null
$xml = New-Object Windows.Data.Xml.Dom.XmlDocument
$xml.LoadXml('%s')
$toast = [Windows.UI.Notifications.ToastNotification]::new($xml)
$notifier = [Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('%s')
$notifier.Show($toast)
`, escapedXML, appUserModelID)
	go runHiddenPowerShell(logger, "toast", script)
}

// ShowStandUpToast displays a native Windows Toast notification with action buttons
// (Start Stand, Snooze, Skip) routed back via the standup-reminder:// protocol.
func ShowStandUpToast(cfg config.Config, isNag bool, sittingElapsed time.Duration, logger *logging.Logger) {
	sitMins := int(sittingElapsed.Minutes() + 0.5)
	if sitMins <= 0 {
		sitMins = cfg.SitMinutes
	}
	title := "久坐提醒 · 该站起来活动了"
	body := fmt.Sprintf("你已经连续坐了 %d 分钟，建议起身站立 %d 分钟放松一下。", sitMins, cfg.StandMinutes)
	if isNag {
		title = "久坐提醒 · 还在座位上吗？"
		body = fmt.Sprintf("你已超过 %d 分钟未起身，点击下方按钮开始 %d 分钟站立休息。", sitMins, cfg.StandMinutes)
	}

	toastXML := fmt.Sprintf(
		`<toast scenario="reminder"><visual><binding template="ToastGeneric"><text>%s</text><text>%s</text></binding></visual><actions><action content="开始站立 (%d分钟)" arguments="%s://start" activationType="protocol" /><action content="推迟 %d 分钟" arguments="%s://snooze" activationType="protocol" /><action content="跳过本次" arguments="%s://skip" activationType="protocol" /></actions>%s</toast>`,
		escapeXML(title),
		escapeXML(body),
		cfg.StandMinutes, protocolScheme,
		cfg.SnoozeMinutes, protocolScheme,
		protocolScheme,
		audioTag(cfg.SoundEnabled),
	)
	showToastXML(logger, toastXML)
}

// ShowStandCompleteToast notifies the user that the 5-minute standing session is complete.
func ShowStandCompleteToast(cfg config.Config, logger *logging.Logger) {
	title := "站立完成 · 可以坐下了"
	body := fmt.Sprintf("已顺利站立 %d 分钟！新一轮 %d 分钟久坐计时已自动开始。", cfg.StandMinutes, cfg.SitMinutes)
	toastXML := fmt.Sprintf(
		`<toast><visual><binding template="ToastGeneric"><text>%s</text><text>%s</text></binding></visual>%s</toast>`,
		escapeXML(title),
		escapeXML(body),
		audioTag(cfg.SoundEnabled),
	)
	showToastXML(logger, toastXML)
}

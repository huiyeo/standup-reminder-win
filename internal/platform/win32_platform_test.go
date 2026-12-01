//go:build windows

package platform

import (
	"encoding/base64"
	"encoding/binary"
	"testing"
	"unicode/utf16"
	"unsafe"
)

func TestNormalizeAction(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"start", "start"},
		{"  STANDUP-REMINDER://START/  ", "start"},
		{"standup-reminder://snooze?source=toast", "snooze"},
		{"standup-reminder://skip#frag", "skip"},
		{"standup-reminder://start/extra", "start"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := NormalizeAction(tc.raw); got != tc.want {
			t.Errorf("NormalizeAction(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestActionToCode(t *testing.T) {
	if got := actionToCode("standup-reminder://start/"); got != ipcActionStart {
		t.Fatalf("start code = %d, want %d", got, ipcActionStart)
	}
	if got := actionToCode("standup-reminder://snooze"); got != ipcActionSnooze {
		t.Fatalf("snooze code = %d, want %d", got, ipcActionSnooze)
	}
	if got := actionToCode("skip"); got != ipcActionSkip {
		t.Fatalf("skip code = %d, want %d", got, ipcActionSkip)
	}
	if got := actionToCode("unknown"); got != 0 {
		t.Fatalf("unknown code = %d, want 0", got)
	}
}

func TestEncodePowerShellUTF16LEPreservesChinese(t *testing.T) {
	input := "Write-Output '久坐提醒'"
	encoded := encodePowerShellUTF16LE(input)
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("DecodeString failed: %v", err)
	}
	if len(raw)%2 != 0 {
		t.Fatalf("expected even UTF-16LE byte length, got %d", len(raw))
	}
	u16 := make([]uint16, len(raw)/2)
	for i := range u16 {
		u16[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	if got := string(utf16.Decode(u16)); got != input {
		t.Fatalf("round-trip decoded %q, want %q", got, input)
	}
}

func TestEscapeXMLAndAudioTag(t *testing.T) {
	if got := escapeXML(`a & b < "c" > 'd'`); got != "a &amp; b &lt; &quot;c&quot; &gt; &apos;d&apos;" {
		t.Fatalf("escapeXML mismatch: %q", got)
	}
	if got := audioTag(false); got != `<audio silent="true" />` {
		t.Fatalf("audioTag(false) = %q", got)
	}
	if got := audioTag(true); got != `<audio src="ms-winsoundevent:Notification.Default" />` {
		t.Fatalf("audioTag(true) = %q", got)
	}
}

func TestWin32StructSizes64Bit(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("64-bit Win32 ABI size check only")
	}
	if got := unsafe.Sizeof(msg{}); got != 48 {
		t.Fatalf("sizeof(msg) = %d, want 48", got)
	}
	if got := unsafe.Sizeof(lastInputInfo{}); got != 8 {
		t.Fatalf("sizeof(lastInputInfo) = %d, want 8", got)
	}
}

func TestAcquireSingleInstanceMutualExclusion(t *testing.T) {
	h1, ok1 := AcquireSingleInstance()
	if !ok1 || h1 == 0 {
		t.Fatalf("first AcquireSingleInstance failed: handle=%d ok=%v", h1, ok1)
	}
	h2, ok2 := AcquireSingleInstance()
	if ok2 || h2 != 0 {
		if h2 != 0 {
			procCloseHandle.Call(h2)
		}
		procCloseHandle.Call(h1)
		t.Fatalf("expected second AcquireSingleInstance to fail while first holds mutex")
	}
	procCloseHandle.Call(h1)

	h3, ok3 := AcquireSingleInstance()
	if !ok3 || h3 == 0 {
		t.Fatalf("expected AcquireSingleInstance to succeed after releasing first handle")
	}
	procCloseHandle.Call(h3)
}

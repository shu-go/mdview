//go:build windows

package main

import (
	"os/exec"
	"syscall"
	"unsafe"
)

// hideConsole prevents a console window from flashing for console programs.
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	imm32                        = syscall.NewLazyDLL("imm32.dll")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetGUIThreadInfo         = user32.NewProc("GetGUIThreadInfo")
	procSendMessageTimeoutW      = user32.NewProc("SendMessageTimeoutW")
	procImmGetDefaultIMEWnd      = imm32.NewProc("ImmGetDefaultIMEWnd")
)

type guiThreadInfo struct {
	cbSize        uint32
	flags         uint32
	hwndActive    uintptr
	hwndFocus     uintptr
	hwndCapture   uintptr
	hwndMenuOwner uintptr
	hwndMoveSize  uintptr
	hwndCaret     uintptr
	rcCaret       [4]int32
}

const (
	wmIMEControl      = 0x0283
	imcSetOpenStatus  = 0x0006
	smtoAbortIfHung   = 0x0002
	imeMessageTimeout = 200 // ms
)

// imeOff closes the input method of the window's focused child. The WebView2
// child windows belong to another process, so the open status is set through
// the default IME window (WM_IME_CONTROL), which works across processes.
func imeOff(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	target := hwnd
	tid, _, _ := procGetWindowThreadProcessId.Call(hwnd, 0)
	gti := guiThreadInfo{}
	gti.cbSize = uint32(unsafe.Sizeof(gti))
	if r, _, _ := procGetGUIThreadInfo.Call(tid, uintptr(unsafe.Pointer(&gti))); r != 0 && gti.hwndFocus != 0 {
		target = gti.hwndFocus
	}
	ime, _, _ := procImmGetDefaultIMEWnd.Call(target)
	if ime == 0 {
		return
	}
	var result uintptr
	procSendMessageTimeoutW.Call(ime, wmIMEControl, imcSetOpenStatus, 0,
		smtoAbortIfHung, imeMessageTimeout, uintptr(unsafe.Pointer(&result)))
}

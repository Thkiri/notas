//go:build windows

package platform

import (
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	vkShift    = 0x10
	vkControl  = 0x11
	vkMenu     = 0x12 // Alt
	vkSpace    = 0x20
	vkN        = 0x4E
	vkLShift   = 0xA0
	vkRShift   = 0xA1
	vkLControl     = 0xA2
	vkRControl     = 0xA3
	swShow         = 5
	swRestore      = 9
	swpNoSize      = 0x0001
	swpNoMove      = 0x0002
	swpShowWindow  = 0x0040
	hwndTopMost    = ^uintptr(0)     // (HWND)-1
	hwndNoTopMost  = ^uintptr(1)     // (HWND)-2
)

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	procGetAsyncKeyState         = user32.NewProc("GetAsyncKeyState")
	procFindWindowW              = user32.NewProc("FindWindowW")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procAttachThreadInput        = user32.NewProc("AttachThreadInput")
	procIsIconic                 = user32.NewProc("IsIconic")
	procShowWindow               = user32.NewProc("ShowWindow")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procBringWindowToTop         = user32.NewProc("BringWindowToTop")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procGetCurrentThreadId       = kernel32.NewProc("GetCurrentThreadId")
)

func isKeyDown(vk uintptr) bool {
	ret, _, _ := procGetAsyncKeyState.Call(vk)
	return (ret & 0x8000) != 0
}

func NormalizeHotkeyPreset(preset string) string {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "rctrl+rshift", "alt+space", "ctrl+alt+n", "ctrl+shift+space", "disabled":
		return strings.ToLower(strings.TrimSpace(preset))
	default:
		return "rctrl+rshift"
	}
}

func HotkeyPresetLabel(preset string) string {
	switch NormalizeHotkeyPreset(preset) {
	case "alt+space":
		return "Alt + Espacio"
	case "ctrl+alt+n":
		return "Ctrl + Alt + N"
	case "ctrl+shift+space":
		return "Ctrl + Shift + Espacio"
	case "disabled":
		return "Atajo global desactivado"
	default:
		return "Ctrl Der + Shift Der"
	}
}

func isPresetDown(preset string) bool {
	switch preset {
	case "disabled":
		return false
	case "alt+space":
		return isKeyDown(vkMenu) && isKeyDown(vkSpace) && !isKeyDown(vkControl)
	case "ctrl+alt+n":
		return isKeyDown(vkControl) && isKeyDown(vkMenu) && isKeyDown(vkN)
	case "ctrl+shift+space":
		return isKeyDown(vkControl) && isKeyDown(vkShift) && isKeyDown(vkSpace)
	default:
		return isKeyDown(vkRControl) && isKeyDown(vkRShift) && !isKeyDown(vkLControl) && !isKeyDown(vkLShift)
	}
}

// IsWindowForeground returns true only when our process's window with the given title
// is currently the active foreground window.
func IsWindowForeground(title string) bool {
	ptr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return false
	}
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(ptr)))
	if hwnd == 0 {
		return false
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if int(pid) != os.Getpid() {
		return false
	}
	fgHwnd, _, _ := procGetForegroundWindow.Call()
	return fgHwnd == hwnd
}

// FocusWindowByTitle brings our window cleanly to the foreground when opened/summoned.
// When keepOnTop is false, it pulses HWND_TOPMOST -> HWND_NOTOPMOST so it pops in front
// immediately, then behaves like a normal window that other apps can cover afterwards.
func FocusWindowByTitle(title string, keepOnTop bool) {
	ptr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(ptr)))
	if hwnd == 0 {
		return
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if int(pid) != os.Getpid() {
		return
	}

	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	} else {
		procShowWindow.Call(hwnd, swShow)
	}

	fgHwnd, _, _ := procGetForegroundWindow.Call()
	fgThread, _, _ := procGetWindowThreadProcessId.Call(fgHwnd, 0)
	curThread, _, _ := procGetCurrentThreadId.Call()
	attached := false
	if fgThread != 0 && fgThread != curThread {
		if ret, _, _ := procAttachThreadInput.Call(curThread, fgThread, 1); ret != 0 {
			attached = true
		}
	}

	flags := uintptr(swpNoMove | swpNoSize | swpShowWindow)
	procSetWindowPos.Call(hwnd, hwndTopMost, 0, 0, 0, 0, flags)
	if !keepOnTop {
		procSetWindowPos.Call(hwnd, hwndNoTopMost, 0, 0, 0, 0, flags)
	}
	procBringWindowToTop.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)

	if attached {
		procAttachThreadInput.Call(curThread, fgThread, 0)
	}
}

type HotkeyListener struct {
	mu     sync.RWMutex
	preset string
	stopCh chan struct{}
}

func StartHotkeyListener(preset string, onTrigger func()) *HotkeyListener {
	h := &HotkeyListener{
		preset: NormalizeHotkeyPreset(preset),
		stopCh: make(chan struct{}),
	}
	go func() {
		ticker := time.NewTicker(25 * time.Millisecond)
		defer ticker.Stop()

		wasDown := false
		var lastTrigger time.Time
		const debounce = 350 * time.Millisecond

		for {
			select {
			case <-h.stopCh:
				return
			case <-ticker.C:
				h.mu.RLock()
				cur := h.preset
				h.mu.RUnlock()

				comboDown := isPresetDown(cur)
				now := time.Now()
				if comboDown && !wasDown && now.Sub(lastTrigger) >= debounce {
					lastTrigger = now
					onTrigger()
				}
				wasDown = comboDown
			}
		}
	}()
	return h
}

func (h *HotkeyListener) SetPreset(preset string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.preset = NormalizeHotkeyPreset(preset)
	h.mu.Unlock()
}

func (h *HotkeyListener) Stop() {
	if h != nil && h.stopCh != nil {
		select {
		case <-h.stopCh:
		default:
			close(h.stopCh)
		}
	}
}

//go:build windows

package platform

import (
	"os"
	"syscall"
	"time"
	"unsafe"
)

const (
	vkLShift   = 0xA0
	vkRShift   = 0xA1
	vkLControl = 0xA2
	vkRControl = 0xA3
	swShow     = 5
)

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	procGetAsyncKeyState         = user32.NewProc("GetAsyncKeyState")
	procFindWindowW              = user32.NewProc("FindWindowW")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procShowWindow               = user32.NewProc("ShowWindow")
	procBringWindowToTop         = user32.NewProc("BringWindowToTop")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
)

func isKeyDown(vk uintptr) bool {
	ret, _, _ := procGetAsyncKeyState.Call(vk)
	return (ret & 0x8000) != 0
}

func FocusWindowByTitle(title string) {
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
	procShowWindow.Call(hwnd, swShow)
	procBringWindowToTop.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)
}

type HotkeyListener struct {
	stopCh chan struct{}
}

func StartRightCtrlShiftListener(onTrigger func()) *HotkeyListener {
	h := &HotkeyListener{stopCh: make(chan struct{})}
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
				comboDown := isKeyDown(vkRControl) && isKeyDown(vkRShift) && !isKeyDown(vkLControl) && !isKeyDown(vkLShift)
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

func (h *HotkeyListener) Stop() {
	if h != nil && h.stopCh != nil {
		select {
		case <-h.stopCh:
		default:
			close(h.stopCh)
		}
	}
}

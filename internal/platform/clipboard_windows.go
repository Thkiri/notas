//go:build windows

package platform

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

var (
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
	procRtlMoveMemory    = kernel32.NewProc("RtlMoveMemory")
)

// CopyToClipboard puts UTF-16 text into the Windows clipboard using Win32 APIs.
func CopyToClipboard(text string) error {
	utf16Data, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	byteLen := uintptr(len(utf16Data) * 2)

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	ret, _, callErr := procOpenClipboard.Call(0)
	if ret == 0 {
		return fmt.Errorf("OpenClipboard falló: %v", callErr)
	}
	defer procCloseClipboard.Call()

	procEmptyClipboard.Call()

	hMem, _, allocErr := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc falló: %v", allocErr)
	}

	ptr, _, lockErr := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("GlobalLock falló: %v", lockErr)
	}

	procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&utf16Data[0])), byteLen)
	procGlobalUnlock.Call(hMem)

	res, _, setErr := procSetClipboardData.Call(cfUnicodeText, hMem)
	if res == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("SetClipboardData falló: %v", setErr)
	}
	// Once SetClipboardData succeeds, Windows owns hMem; do not free it.
	return nil
}

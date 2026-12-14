//go:build windows

package platform

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	shell32          = syscall.NewLazyDLL("shell32.dll")
	procShellExecute = shell32.NewProc("ShellExecuteW")
)

// ShellOpen opens a local path or URL using Windows ShellExecuteW directly,
// avoiding cmd.exe and preventing shell metacharacter / command injection (&, |, ^).
func ShellOpen(target string) error {
	verbPtr, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	targetPtr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	ret, _, _ := procShellExecute.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(targetPtr)),
		0,
		0,
		swShow,
	)
	if ret <= 32 {
		return fmt.Errorf("Windows ShellExecuteW error code %d al abrir %q", ret, target)
	}
	return nil
}

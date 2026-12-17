//go:build windows

package platform

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

const (
	hkeyCurrentUser = uintptr(0x80000001)
	keyQueryValue   = 0x0001
	keySetValue     = 0x0002
	regSZ           = 1
	autoStartSubKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartVal    = "Velt"
)

var (
	advapi32            = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW   = advapi32.NewProc("RegOpenKeyExW")
	procRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW = advapi32.NewProc("RegDeleteValueW")
	procRegQueryValueEx = advapi32.NewProc("RegQueryValueExW")
	procRegCloseKey     = advapi32.NewProc("RegCloseKey")
)

// SetAutoStartWindows registers or removes Velt from HKCU\...\Run so it launches silently in the tray on Windows login.
func SetAutoStartWindows(enabled bool) error {
	subKeyPtr, err := syscall.UTF16PtrFromString(autoStartSubKey)
	if err != nil {
		return err
	}
	valNamePtr, err := syscall.UTF16PtrFromString(autoStartVal)
	if err != nil {
		return err
	}

	var hKey uintptr
	r1, _, _ := procRegOpenKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(subKeyPtr)),
		0,
		uintptr(keySetValue|keyQueryValue),
		uintptr(unsafe.Pointer(&hKey)),
	)
	if r1 != 0 {
		return fmt.Errorf("no se pudo abrir registro de inicio de Windows (código %d)", r1)
	}
	defer procRegCloseKey.Call(hKey)

	if !enabled {
		r1, _, _ := procRegDeleteValueW.Call(hKey, uintptr(unsafe.Pointer(valNamePtr)))
		// ERROR_FILE_NOT_FOUND (2) is fine when disabling
		if r1 != 0 && r1 != 2 {
			return fmt.Errorf("no se pudo desactivar inicio con Windows (código %d)", r1)
		}
		return nil
	}

	exePath, err := os.Executable()
	if err != nil || strings.TrimSpace(exePath) == "" {
		return fmt.Errorf("no se pudo resolver la ruta del ejecutable")
	}
	// Never register temporary go test binaries into Windows startup.
	low := strings.ToLower(exePath)
	if strings.HasSuffix(low, ".test.exe") || strings.Contains(low, `\go-build`) {
		return nil
	}

	cmdValue := fmt.Sprintf(`"%s" --minimized`, exePath)
	utf16Val, err := syscall.UTF16FromString(cmdValue)
	if err != nil {
		return err
	}
	byteLen := uint32(len(utf16Val) * 2)
	r1, _, _ = procRegSetValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(valNamePtr)),
		0,
		uintptr(regSZ),
		uintptr(unsafe.Pointer(&utf16Val[0])),
		uintptr(byteLen),
	)
	if r1 != 0 {
		return fmt.Errorf("no se pudo guardar inicio con Windows (código %d)", r1)
	}
	return nil
}

// IsAutoStartWindowsEnabled checks whether Velt is registered in HKCU\...\Run.
func IsAutoStartWindowsEnabled() bool {
	subKeyPtr, err := syscall.UTF16PtrFromString(autoStartSubKey)
	if err != nil {
		return false
	}
	valNamePtr, err := syscall.UTF16PtrFromString(autoStartVal)
	if err != nil {
		return false
	}

	var hKey uintptr
	r1, _, _ := procRegOpenKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(subKeyPtr)),
		0,
		uintptr(keyQueryValue),
		uintptr(unsafe.Pointer(&hKey)),
	)
	if r1 != 0 {
		return false
	}
	defer procRegCloseKey.Call(hKey)

	var dataType uint32
	var dataLen uint32
	r1, _, _ = procRegQueryValueEx.Call(
		hKey,
		uintptr(unsafe.Pointer(valNamePtr)),
		0,
		uintptr(unsafe.Pointer(&dataType)),
		0,
		uintptr(unsafe.Pointer(&dataLen)),
	)
	return r1 == 0 && dataLen > 0
}

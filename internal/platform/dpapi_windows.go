//go:build windows

package platform

import (
	"encoding/base64"
	"fmt"
	"syscall"
	"unsafe"
)

var (
	crypt32                = syscall.NewLazyDLL("crypt32.dll")
	procCryptProtectData   = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
	procLocalFree          = kernel32.NewProc("LocalFree")
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

// ProtectSecret encrypts a string using Windows DPAPI (bound to the current Windows user)
// and returns a base64-encoded string safe to store in a local config file.
func ProtectSecret(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	inBytes := []byte(plain)
	inBlob := dataBlob{
		cbData: uint32(len(inBytes)),
		pbData: &inBytes[0],
	}
	var outBlob dataBlob
	ret, _, err := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0,
		0,
		0,
		0,
		0,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	if ret == 0 {
		return "", fmt.Errorf("CryptProtectData falló: %v", err)
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(outBlob.pbData)))

	out := unsafe.Slice(outBlob.pbData, outBlob.cbData)
	copied := make([]byte, len(out))
	copy(copied, out)
	return base64.StdEncoding.EncodeToString(copied), nil
}

// UnprotectSecret decrypts a base64 string previously encrypted with ProtectSecret.
func UnprotectSecret(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	inBytes, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("base64 inválido en secreto DPAPI: %w", err)
	}
	if len(inBytes) == 0 {
		return "", nil
	}
	inBlob := dataBlob{
		cbData: uint32(len(inBytes)),
		pbData: &inBytes[0],
	}
	var outBlob dataBlob
	ret, _, callErr := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0,
		0,
		0,
		0,
		0,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	if ret == 0 {
		return "", fmt.Errorf("CryptUnprotectData falló: %v", callErr)
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(outBlob.pbData)))

	out := unsafe.Slice(outBlob.pbData, outBlob.cbData)
	return string(out), nil
}

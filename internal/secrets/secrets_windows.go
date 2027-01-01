// Package secrets encrypts passwords with Windows DPAPI, so a saved project
// file can only be decrypted by the same Windows user on the same machine.
package secrets

import (
	"encoding/base64"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const prefix = "dpapi:"

// Protect encrypts s. Empty values, already protected values and values that
// contain a ${placeholder} are returned as they are.
func Protect(s string) (string, error) {
	if s == "" || strings.HasPrefix(s, prefix) || strings.Contains(s, "${") {
		return s, nil
	}
	return encrypt(s)
}

func encrypt(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	in := []byte(s)
	blob := windows.DataBlob{Size: uint32(len(in)), Data: &in[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&blob, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", fmt.Errorf("encrypt password: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return prefix + base64.StdEncoding.EncodeToString(unsafe.Slice(out.Data, out.Size)), nil
}

// Reveal is the reverse of Protect. Plain values are returned unchanged.
func Reveal(s string) (string, error) {
	if !strings.HasPrefix(s, prefix) {
		return s, nil
	}
	in, err := base64.StdEncoding.DecodeString(s[len(prefix):])
	if err != nil || len(in) == 0 {
		return "", fmt.Errorf("saved password is damaged; enter it again")
	}
	blob := windows.DataBlob{Size: uint32(len(in)), Data: &in[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&blob, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", fmt.Errorf("saved password belongs to another Windows user or PC; enter it again")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return string(unsafe.Slice(out.Data, out.Size)), nil
}

// ProtectAlways encrypts any value, also one that contains ${ or looks encrypted.
func ProtectAlways(s string) (string, error) {
	return encrypt(s)
}

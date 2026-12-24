//go:build windows

package vault

import (
	"errors"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/ayoisaiah/fob/internal/vaultfile"
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
	credFlagNoUI            = 0
	credTargetPrefix        = "fob:"
)

var (
	advapi32       = windows.NewLazySystemDLL("advapi32.dll")
	procCredWriteW = advapi32.NewProc("CredWriteW")
	procCredReadW  = advapi32.NewProc("CredReadW")
	procCredDelete = advapi32.NewProc("CredDeleteW")
	procCredFree   = advapi32.NewProc("CredFree")
)

//nolint:govet // Field order must match CREDENTIALW in wincred.h.
type winCredential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

type osKeychain struct{}

func (osKeychain) Set(account string, key []byte) error {
	target, err := windows.UTF16PtrFromString(credTargetPrefix + account)
	if err != nil {
		return err
	}

	user, err := windows.UTF16PtrFromString(account)
	if err != nil {
		return err
	}

	cred := winCredential{
		Type:               credTypeGeneric,
		TargetName:         target,
		UserName:           user,
		CredentialBlobSize: uint32(len(key)), //nolint:gosec // Key length is 32 bytes.
		CredentialBlob:     &key[0],
		Persist:            credPersistLocalMachine,
	}

	r1, _, callErr := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	if r1 == 0 {
		return fmt.Errorf("%w: %w", ErrKeychainUnavailable, callErr)
	}

	return nil
}

func (osKeychain) Get(account string) ([]byte, error) {
	target, err := windows.UTF16PtrFromString(credTargetPrefix + account)
	if err != nil {
		return nil, err
	}

	var credPtr *winCredential

	r1, _, callErr := procCredReadW.Call(
		uintptr(unsafe.Pointer(target)),
		credTypeGeneric,
		credFlagNoUI,
		uintptr(unsafe.Pointer(&credPtr)),
	)
	if r1 == 0 && errors.Is(callErr, windows.ERROR_NOT_FOUND) {
		return nil, os.ErrNotExist
	}

	if r1 == 0 || credPtr == nil {
		return nil, ErrKeychainUnavailable
	}
	defer func() { _, _, _ = procCredFree.Call(uintptr(unsafe.Pointer(credPtr))) }()

	if credPtr.CredentialBlobSize != vaultfile.DEKLen || credPtr.CredentialBlob == nil {
		return nil, ErrKeychainUnavailable
	}

	blob := unsafe.Slice(credPtr.CredentialBlob, credPtr.CredentialBlobSize)
	out := make([]byte, len(blob))
	copy(out, blob)

	return out, nil
}

func (osKeychain) Delete(account string) error {
	target, err := windows.UTF16PtrFromString(credTargetPrefix + account)
	if err != nil {
		return err
	}

	r1, _, callErr := procCredDelete.Call(
		uintptr(unsafe.Pointer(target)),
		credTypeGeneric,
		0,
	)
	if r1 == 0 && !errors.Is(callErr, windows.ERROR_NOT_FOUND) {
		return ErrKeychainUnavailable
	}

	return nil
}

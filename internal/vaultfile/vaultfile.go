package vaultfile

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/argon2"

	"github.com/ayoisaiah/fob/internal/cryptox"
)

const (
	VaultMagic       = "FOBV"
	VaultFileVersion = byte(3)
	kdfArgon2id      = byte(1)

	IDLen            = 16
	DEKLen           = 32
	GCMNonceLen      = 12
	GCMTagLen        = 16
	WrappedDEKLen    = DEKLen + GCMTagLen
	HeaderPrefixSize = 4 + 1 + IDLen + 1 // magic + ver + file_id + slot_count
	slotAADSize      = IDLen + IDLen + 1 // file_id + slot_id + type
	MaxSlotCount     = 32
	PasswordKDFSize  = 1 + 4 + 4 + 1 + 1 // kdf + time + memory + threads + salt_len

	DefaultArgonTime    uint32 = 3
	DefaultArgonMemory  uint32 = 64 * 1024 // 64 MiB in KiB
	DefaultArgonThreads uint8  = 4
	defaultKeyLen       uint32 = 32 // AES-256
	DefaultSaltLen             = 16

	minArgonTime    uint32 = 1
	maxArgonTime    uint32 = 10
	minArgonMemory  uint32 = 19 * 1024   // 19 MiB in KiB
	maxArgonMemory  uint32 = 1024 * 1024 // 1 GiB in KiB
	minArgonThreads uint8  = 1
	maxArgonThreads uint8  = 16

	MaxBackupArgonTime   uint32 = 4
	MaxBackupArgonMemory uint32 = 256 * 1024 // 256 MiB in KiB

	minSaltLen = 16
	maxSaltLen = 64
)

var (
	ErrCorruptVault = errors.New("corrupt vault file")
	ErrUnlockFailed = errors.New("failed to decrypt vault (wrong password or tampered file)")
	ErrNotFobVault  = errors.New("not a fob vault")
)

// SlotType identifies how a key slot wraps the vault data key.
type SlotType uint8

const (
	// SlotTypePassword wraps the DEK with an Argon2id key derived from the master password.
	SlotTypePassword SlotType = 1
	// SlotTypeKeychain wraps the DEK with a random 32-byte key stored in the OS keychain.
	SlotTypeKeychain SlotType = 2
)

// Argon2Params holds the Argon2id parameters stored in a password slot.
type Argon2Params struct {
	Time    uint32
	Memory  uint32
	Threads uint8
}

// Slot holds the parsed binary header representation of a single key slot.
type Slot struct {
	Salt       []byte
	Nonce      []byte
	WrappedDEK []byte
	KDFParams  Argon2Params
	ID         [IDLen]byte
	Type       SlotType
}

// IsEncrypted reports whether raw starts with the fob v3 encrypted container magic and version.
func IsEncrypted(raw []byte) bool {
	return len(raw) > len(VaultMagic) &&
		bytes.Equal(raw[0:4], []byte(VaultMagic)) &&
		raw[4] == VaultFileVersion
}

// DefaultArgon2Params returns the default Argon2id cost parameters for new vaults and backups.
func DefaultArgon2Params() Argon2Params {
	return Argon2Params{
		Time:    DefaultArgonTime,
		Memory:  DefaultArgonMemory,
		Threads: DefaultArgonThreads,
	}
}

// ValidateArgon2Params validates Argon2id parameters for local vault files.
func ValidateArgon2Params(p Argon2Params) error {
	if p.Time < minArgonTime || p.Time > maxArgonTime {
		return fmt.Errorf("%w: invalid kdf time parameter", ErrCorruptVault)
	}

	if p.Memory < minArgonMemory || p.Memory > maxArgonMemory {
		return fmt.Errorf("%w: invalid kdf memory parameter", ErrCorruptVault)
	}

	if p.Threads < minArgonThreads || p.Threads > maxArgonThreads {
		return fmt.Errorf("%w: invalid kdf threads parameter", ErrCorruptVault)
	}

	return nil
}

// ValidateBackupArgon2Params enforces a tighter Argon2id budget for imported encrypted backups.
func ValidateBackupArgon2Params(p Argon2Params) error {
	if err := ValidateArgon2Params(p); err != nil {
		return err
	}

	if p.Time > MaxBackupArgonTime || p.Memory > MaxBackupArgonMemory {
		return fmt.Errorf("%w: encrypted backup kdf parameters exceed safe limit", ErrCorruptVault)
	}

	return nil
}

// GenerateSalt returns a random salt for Argon2id key derivation.
func GenerateSalt() ([]byte, error) {
	return GenerateRandomBytes(DefaultSaltLen, "salt")
}

// GenerateRandomBytes returns n cryptographically random bytes.
func GenerateRandomBytes(n int, label string) ([]byte, error) {
	buf := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return nil, fmt.Errorf("failed to generate %s: %w", label, err)
	}

	return buf, nil
}

// GenerateID returns a random 16-byte file or slot identifier.
func GenerateID(label string) ([IDLen]byte, error) {
	var id [IDLen]byte
	if _, err := io.ReadFull(rand.Reader, id[:]); err != nil {
		return [IDLen]byte{}, fmt.Errorf("failed to generate %s: %w", label, err)
	}

	return id, nil
}

// DeriveArgon2idKey derives a 32-byte key from password and salt using p.
func DeriveArgon2idKey(password string, salt []byte, p Argon2Params) []byte {
	return argon2.IDKey(
		[]byte(password),
		salt,
		p.Time,
		p.Memory,
		p.Threads,
		defaultKeyLen,
	)
}

// EncodeHeader serializes fileID and slots into the authenticated v3 binary header.
func EncodeHeader(fileID [IDLen]byte, slots []Slot) []byte {
	size := HeaderPrefixSize
	for _, s := range slots {
		size += 1 + IDLen + GCMNonceLen + WrappedDEKLen
		if s.Type == SlotTypePassword {
			size += PasswordKDFSize + len(s.Salt)
		}
	}

	buf := make([]byte, size)
	copy(buf[0:4], VaultMagic)
	buf[4] = VaultFileVersion
	copy(buf[5:5+IDLen], fileID[:])
	buf[5+IDLen] = byte(len(slots)) //nolint:gosec // Bounded by MaxSlotCount.

	offset := HeaderPrefixSize
	for _, s := range slots {
		buf[offset] = byte(s.Type)
		offset++
		copy(buf[offset:offset+IDLen], s.ID[:])
		offset += IDLen

		if s.Type == SlotTypePassword {
			buf[offset] = kdfArgon2id
			offset++
			binary.BigEndian.PutUint32(buf[offset:offset+4], s.KDFParams.Time)
			offset += 4
			binary.BigEndian.PutUint32(buf[offset:offset+4], s.KDFParams.Memory)
			offset += 4
			buf[offset] = s.KDFParams.Threads
			offset++
			buf[offset] = byte(len(s.Salt)) //nolint:gosec // Bounded by maxSaltLen.
			offset++
			copy(buf[offset:offset+len(s.Salt)], s.Salt)
			offset += len(s.Salt)
		}

		copy(buf[offset:offset+GCMNonceLen], s.Nonce)
		offset += GCMNonceLen
		copy(buf[offset:offset+WrappedDEKLen], s.WrappedDEK)
		offset += WrappedDEKLen
	}

	return buf
}

// DecodeHeader parses and validates the v3 binary header and splits out the ciphertext.
func DecodeHeader(
	raw []byte,
) (header []byte, fileID [IDLen]byte, slots []Slot, ciphertext []byte, err error) {
	if !IsEncrypted(raw) {
		return nil, [IDLen]byte{}, nil, nil, ErrNotFobVault
	}

	if len(raw) < HeaderPrefixSize {
		return nil, [IDLen]byte{}, nil, nil, fmt.Errorf("%w: truncated header", ErrCorruptVault)
	}

	copy(fileID[:], raw[5:5+IDLen])

	slotCount := int(raw[5+IDLen])
	if slotCount == 0 || slotCount > MaxSlotCount {
		return nil, [IDLen]byte{}, nil, nil, fmt.Errorf("%w: invalid slot count", ErrCorruptVault)
	}

	offset := HeaderPrefixSize
	slots = make([]Slot, 0, slotCount)
	seenIDs := make(map[[IDLen]byte]struct{}, slotCount)
	passwordSlots := 0

	for range slotCount {
		slot, next, err := decodeSlot(raw, offset)
		if err != nil {
			return nil, [IDLen]byte{}, nil, nil, err
		}

		if slot.Type == SlotTypePassword {
			passwordSlots++
			if passwordSlots > 1 {
				return nil, [IDLen]byte{}, nil, nil, fmt.Errorf(
					"%w: multiple password slots",
					ErrCorruptVault,
				)
			}
		}

		if _, dup := seenIDs[slot.ID]; dup {
			return nil, [IDLen]byte{}, nil, nil, fmt.Errorf(
				"%w: duplicate slot id",
				ErrCorruptVault,
			)
		}

		seenIDs[slot.ID] = struct{}{}
		slots = append(slots, slot)
		offset = next
	}

	if passwordSlots != 1 {
		return nil, [IDLen]byte{}, nil, nil, fmt.Errorf(
			"%w: expected exactly one password slot",
			ErrCorruptVault,
		)
	}

	if len(raw)-offset < GCMNonceLen+GCMTagLen {
		return nil, [IDLen]byte{}, nil, nil, fmt.Errorf("%w: ciphertext too short", ErrCorruptVault)
	}

	return raw[:offset], fileID, slots, raw[offset:], nil
}

func decodeSlot(raw []byte, offset int) (Slot, int, error) {
	if len(raw)-offset < 1+IDLen {
		return Slot{}, 0, fmt.Errorf("%w: truncated slot", ErrCorruptVault)
	}

	slot := Slot{
		Type: SlotType(raw[offset]),
	}
	offset++
	copy(slot.ID[:], raw[offset:offset+IDLen])
	offset += IDLen

	switch slot.Type {
	case SlotTypePassword:
		if len(raw)-offset < PasswordKDFSize {
			return Slot{}, 0, fmt.Errorf("%w: truncated kdf params", ErrCorruptVault)
		}

		if raw[offset] != kdfArgon2id {
			return Slot{}, 0, fmt.Errorf("%w: unsupported kdf %d", ErrCorruptVault, raw[offset])
		}

		offset++

		params := Argon2Params{
			Time:    binary.BigEndian.Uint32(raw[offset : offset+4]),
			Memory:  binary.BigEndian.Uint32(raw[offset+4 : offset+8]),
			Threads: raw[offset+8],
		}
		if err := ValidateArgon2Params(params); err != nil {
			return Slot{}, 0, err
		}

		saltLen := int(raw[offset+9])
		offset += 10

		if saltLen < minSaltLen || saltLen > maxSaltLen || len(raw)-offset < saltLen {
			return Slot{}, 0, fmt.Errorf("%w: invalid salt", ErrCorruptVault)
		}

		slot.KDFParams = params
		slot.Salt = bytes.Clone(raw[offset : offset+saltLen])
		offset += saltLen
	case SlotTypeKeychain:
	default:
		return Slot{}, 0, fmt.Errorf("%w: unsupported slot type %d", ErrCorruptVault, slot.Type)
	}

	if len(raw)-offset < GCMNonceLen+WrappedDEKLen {
		return Slot{}, 0, fmt.Errorf("%w: truncated wrapped key", ErrCorruptVault)
	}

	slot.Nonce = bytes.Clone(raw[offset : offset+GCMNonceLen])
	offset += GCMNonceLen
	slot.WrappedDEK = bytes.Clone(raw[offset : offset+WrappedDEKLen])
	offset += WrappedDEKLen

	return slot, offset, nil
}

// NewPasswordSlot creates a password-wrapped key slot for dek.
func NewPasswordSlot(
	fileID [IDLen]byte,
	dek []byte,
	password string,
	params Argon2Params,
) (Slot, error) {
	if err := ValidateArgon2Params(params); err != nil {
		return Slot{}, err
	}

	slotID, err := GenerateID("slot id")
	if err != nil {
		return Slot{}, err
	}

	salt, err := GenerateSalt()
	if err != nil {
		return Slot{}, err
	}

	kek := DeriveArgon2idKey(password, salt, params)
	defer clear(kek)

	nonce, wrapped, err := WrapDEK(dek, kek, fileID, slotID, SlotTypePassword)
	if err != nil {
		return Slot{}, err
	}

	return Slot{
		Type:       SlotTypePassword,
		ID:         slotID,
		KDFParams:  params,
		Salt:       salt,
		Nonce:      nonce,
		WrappedDEK: wrapped,
	}, nil
}

// FindPasswordSlot returns the first password slot in slots.
func FindPasswordSlot(slots []Slot) (*Slot, error) {
	for i := range slots {
		if slots[i].Type == SlotTypePassword {
			return &slots[i], nil
		}
	}

	return nil, ErrUnlockFailed
}

// SlotAAD builds the authenticated additional data binding a slot to fileID, slotID, and slotType.
func SlotAAD(fileID, slotID [IDLen]byte, slotType SlotType) []byte {
	aad := make([]byte, slotAADSize)
	copy(aad[0:IDLen], fileID[:])
	copy(aad[IDLen:IDLen*2], slotID[:])
	aad[IDLen*2] = byte(slotType)

	return aad
}

// WrapDEK encrypts dek with kek bound to the slot's AAD.
func WrapDEK(
	dek, kek []byte,
	fileID, slotID [IDLen]byte,
	slotType SlotType,
) (nonce, wrapped []byte, err error) {
	return cryptox.SealDetached(kek, dek, SlotAAD(fileID, slotID, slotType))
}

// UnwrapDEK decrypts a slot's wrapped DEK using kek bound to the slot's AAD.
func UnwrapDEK(slot *Slot, fileID [IDLen]byte, kek []byte) ([]byte, error) {
	if len(slot.Nonce) != GCMNonceLen {
		return nil, fmt.Errorf("%w: invalid slot nonce", ErrCorruptVault)
	}

	return cryptox.OpenDetached(
		kek,
		slot.Nonce,
		slot.WrappedDEK,
		SlotAAD(fileID, slot.ID, slot.Type),
	)
}

// Seal encrypts plaintext using key with header as AAD and returns header || nonce || ciphertext.
func Seal(header, plaintext, key []byte) ([]byte, error) {
	ciphertext, err := cryptox.Seal(key, plaintext, header)
	if err != nil {
		return nil, err
	}

	out := make([]byte, 0, len(header)+len(ciphertext))
	out = append(out, header...)
	out = append(out, ciphertext...)

	return out, nil
}

// Open decrypts ciphertext produced by Seal using key and header as AAD.
func Open(header, ciphertext, key []byte) ([]byte, error) {
	if len(ciphertext) < GCMNonceLen {
		return nil, fmt.Errorf("%w: ciphertext too short", ErrCorruptVault)
	}

	return cryptox.Open(key, ciphertext, header)
}

package vaultfile_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"testing"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/vaultfile"
)

const (
	testIssuer  = "github"
	testAccount = "work"
	testSecret  = "JBSWY3DPEHPK3PXP"
)

func TestRejectUnsupportedKDF(t *testing.T) {
	t.Parallel()

	salt := make([]byte, vaultfile.DefaultSaltLen)
	nonce := make([]byte, vaultfile.GCMNonceLen)
	wrapped := make([]byte, vaultfile.WrappedDEKLen)
	payload := make([]byte, vaultfile.GCMNonceLen+vaultfile.GCMTagLen)

	var fileID, slotID [vaultfile.IDLen]byte

	tests := []struct {
		name   string
		params vaultfile.Argon2Params
	}{
		{
			"time too low",
			vaultfile.Argon2Params{
				Time:    0,
				Memory:  vaultfile.DefaultArgonMemory,
				Threads: vaultfile.DefaultArgonThreads,
			},
		},
		{
			"time too high",
			vaultfile.Argon2Params{
				Time:    11,
				Memory:  vaultfile.DefaultArgonMemory,
				Threads: vaultfile.DefaultArgonThreads,
			},
		},
		{
			"memory too low",
			vaultfile.Argon2Params{
				Time:    vaultfile.DefaultArgonTime,
				Memory:  18 * 1024,
				Threads: vaultfile.DefaultArgonThreads,
			},
		},
		{
			"memory too high",
			vaultfile.Argon2Params{
				Time:    vaultfile.DefaultArgonTime,
				Memory:  1024*1024 + 1,
				Threads: vaultfile.DefaultArgonThreads,
			},
		},
		{
			"threads too low",
			vaultfile.Argon2Params{
				Time:    vaultfile.DefaultArgonTime,
				Memory:  vaultfile.DefaultArgonMemory,
				Threads: 0,
			},
		},
		{
			"threads too high",
			vaultfile.Argon2Params{
				Time:    vaultfile.DefaultArgonTime,
				Memory:  vaultfile.DefaultArgonMemory,
				Threads: 17,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			slot := vaultfile.Slot{
				Type:       vaultfile.SlotTypePassword,
				ID:         slotID,
				KDFParams:  tc.params,
				Salt:       salt,
				Nonce:      nonce,
				WrappedDEK: wrapped,
			}
			raw := append(vaultfile.EncodeHeader(fileID, []vaultfile.Slot{slot}), payload...)

			if _, _, _, _, err := vaultfile.DecodeHeader(raw); !errors.Is(
				err,
				vaultfile.ErrCorruptVault,
			) {
				t.Errorf("accepted invalid KDF params %+v: got %v", tc.params, err)
			}
		})
	}
}

func TestEncryptedBackupRoundTrip(t *testing.T) {
	t.Parallel()

	entries := []account.Entry{
		{
			Issuer:    testIssuer,
			Account:   testAccount,
			Secret:    testSecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
	}

	raw, err := vaultfile.MarshalEncryptedBackup(entries, "backup-secret")
	if err != nil {
		t.Fatalf("MarshalEncryptedBackup: %v", err)
	}

	if !bytes.HasPrefix(raw, []byte(vaultfile.VaultMagic)) ||
		raw[4] != vaultfile.VaultFileVersion {
		t.Fatal("expected encrypted backup to use FOBV v3 format")
	}

	_, _, slots, _, err := vaultfile.DecodeHeader(raw) //nolint:dogsled // Only slots are needed.
	if err != nil {
		t.Fatalf("DecodeHeader: %v", err)
	}

	if len(slots) != 1 || slots[0].Type != vaultfile.SlotTypePassword {
		t.Fatalf("expected single password slot, got %+v", slots)
	}

	got, err := vaultfile.UnmarshalEncryptedBackup(raw, func() (string, error) {
		return "backup-secret", nil
	})
	if err != nil {
		t.Fatalf("UnmarshalEncryptedBackup: %v", err)
	}

	if len(got) != 1 || got[0].Issuer != testIssuer || got[0].Secret != testSecret {
		t.Fatalf("unexpected imported entries: %+v", got)
	}

	if _, err := vaultfile.UnmarshalEncryptedBackup(raw, func() (string, error) {
		return "wrong-backup-secret", nil
	}); !errors.Is(err, vaultfile.ErrUnlockFailed) {
		t.Fatalf("expected ErrUnlockFailed for wrong backup password, got %v", err)
	}
}

func TestEncryptedBackupValidation(t *testing.T) {
	t.Parallel()

	fileID, err := vaultfile.GenerateID("file id")
	if err != nil {
		t.Fatal(err)
	}

	dek, err := vaultfile.GenerateRandomBytes(vaultfile.DEKLen, "data key")
	if err != nil {
		t.Fatal(err)
	}

	slot, err := vaultfile.NewPasswordSlot(
		fileID,
		dek,
		"backup-secret",
		vaultfile.DefaultArgon2Params(),
	)
	if err != nil {
		t.Fatal(err)
	}

	header := vaultfile.EncodeHeader(fileID, []vaultfile.Slot{slot})

	for _, tc := range []struct {
		name  string
		item  account.Entry
		valid bool
	}{
		{"empty label", account.Entry{Issuer: " "}, false},
		{"control character", account.Entry{Issuer: "a\nb"}, false},
		{"algorithm", account.Entry{Issuer: testIssuer, Algorithm: "unknown"}, false},
		{
			"normalized",
			account.Entry{Issuer: " " + testIssuer + " ", Secret: testSecret, Algorithm: "sha-256"},
			true,
		},
	} {
		plaintext, err := json.Marshal(struct {
			Items map[string]account.Entry `json:"items"`
		}{
			Items: map[string]account.Entry{testIssuer: tc.item},
		})
		if err != nil {
			t.Fatal(err)
		}

		raw, err := vaultfile.Seal(header, plaintext, dek)
		if err != nil {
			t.Fatal(err)
		}

		got, err := vaultfile.UnmarshalEncryptedBackup(
			raw,
			func() (string, error) { return "backup-secret", nil },
		)
		if (err == nil) != tc.valid {
			t.Fatalf("%s: unexpected validation result: %v", tc.name, err)
		}

		if tc.valid &&
			(len(got) != 1 || got[0].Issuer != testIssuer || got[0].Algorithm != account.AlgoSHA256) {
			t.Fatal("expected one normalized TOTP entry")
		}
	}
}

func TestUnmarshalEncryptedBackupRejectsExcessiveArgon2BeforePrompt(t *testing.T) {
	t.Parallel()

	fileID, err := vaultfile.GenerateID("file id")
	if err != nil {
		t.Fatal(err)
	}

	slotID, err := vaultfile.GenerateID("slot id")
	if err != nil {
		t.Fatal(err)
	}

	raw := vaultfile.EncodeHeader(fileID, []vaultfile.Slot{{
		Type: vaultfile.SlotTypePassword,
		ID:   slotID,
		KDFParams: vaultfile.Argon2Params{
			Time:    vaultfile.MaxBackupArgonTime + 1,
			Memory:  vaultfile.MaxBackupArgonMemory + 1024,
			Threads: 1,
		},
		Salt:       make([]byte, vaultfile.DefaultSaltLen),
		Nonce:      make([]byte, vaultfile.GCMNonceLen),
		WrappedDEK: make([]byte, vaultfile.WrappedDEKLen),
	}})

	prompted := false

	_, err = vaultfile.UnmarshalEncryptedBackup(raw, func() (string, error) {
		prompted = true
		return "secret", nil
	})
	if err == nil || !errors.Is(err, vaultfile.ErrCorruptVault) {
		t.Fatalf("expected ErrCorruptVault for excessive backup KDF params, got %v", err)
	}

	if prompted {
		t.Fatal("passwordFn must not be called when backup Argon2 params exceed budget")
	}
}

func FuzzDecodeHeader(f *testing.F) {
	// Seed with empty, invalid magic, unsupported versions, valid v3 password slot,
	// valid v3 keychain slot, and malicious KDF parameters.
	salt := bytes.Repeat([]byte{0x11}, vaultfile.DefaultSaltLen)
	nonce := bytes.Repeat([]byte{0x22}, vaultfile.GCMNonceLen)
	wrapped := bytes.Repeat([]byte{0x33}, vaultfile.WrappedDEKLen)
	payload := bytes.Repeat([]byte{0x44}, vaultfile.GCMNonceLen+vaultfile.GCMTagLen)

	var fileID, slotID [vaultfile.IDLen]byte

	fileID[0] = 0xAA
	slotID[0] = 0xBB

	validPass := append(vaultfile.EncodeHeader(fileID, []vaultfile.Slot{{
		Type:       vaultfile.SlotTypePassword,
		ID:         slotID,
		KDFParams:  vaultfile.DefaultArgon2Params(),
		Salt:       salt,
		Nonce:      nonce,
		WrappedDEK: wrapped,
	}}), payload...)

	validKC := append(vaultfile.EncodeHeader(fileID, []vaultfile.Slot{{
		Type:       vaultfile.SlotTypeKeychain,
		ID:         slotID,
		Nonce:      nonce,
		WrappedDEK: wrapped,
	}}), payload...)

	maliciousKDF := bytes.Clone(validPass)
	maliciousKDF[vaultfile.HeaderPrefixSize+1+vaultfile.IDLen+5] = 0xFF // huge memory

	f.Add([]byte{})
	f.Add([]byte("NOTFOB"))
	f.Add([]byte("FOBV\x02"))
	f.Add([]byte("FOBV\x04"))
	f.Add(validPass)
	f.Add(validKC)
	f.Add(maliciousKDF)

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _, slots, _, err := vaultfile.DecodeHeader(data)
		if err != nil {
			return
		}

		for _, s := range slots {
			if s.Type == vaultfile.SlotTypePassword {
				if err := vaultfile.ValidateArgon2Params(s.KDFParams); err != nil {
					t.Fatalf(
						"DecodeHeader accepted out-of-bounds KDF params %+v: %v",
						s.KDFParams,
						err,
					)
				}
			}
		}
	})
}

func TestDecodeHeaderInvalidMagicAndVersion(t *testing.T) {
	t.Parallel()

	for _, content := range [][]byte{
		[]byte("FOBV\x01rest"),
		[]byte("FOBV\x02rest-of-file"),
		[]byte("FOBV\x04rest"),
		[]byte("FOBV\x63rest"),
		[]byte("NOTFOB"),
		[]byte("FOBV"),
		{},
	} {
		if _, _, _, _, err := vaultfile.DecodeHeader(content); !errors.Is(
			err,
			vaultfile.ErrNotFobVault,
		) {
			t.Errorf("content %q: expected ErrNotFobVault, got %v", content, err)
		}
	}
}

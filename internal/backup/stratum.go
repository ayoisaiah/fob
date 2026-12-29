package backup

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"fmt"
	"math"
	"slices"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/cryptox"
)

const (
	stratumHeaderStrong = "AUTHENTICATORPRO"
	stratumHeaderLegacy = "AuthenticatorPro"
	stratumHeaderLen    = 16
	stratumSaltLen      = 16
	stratumIVLen        = 12
	stratumTagLen       = 16
	stratumKeyLen       = 32
	stratumArgon2MemKiB = 64 << 10 // 64 MiB
	stratumArgon2Time   = 3
	stratumArgon2Thread = 4

	stratumLegacySaltLen = 20
	stratumLegacyIVLen   = 16
	stratumLegacyIter    = 64_000
)

// Stratum uses numeric OTP type IDs starting at one (index 3 is unused mOTP).
var stratumTypes = []account.Type{
	"",
	account.TypeHOTP,
	account.TypeTOTP,
	"",
	account.TypeSteam,
	account.TypeYandex,
}

var stratumFormat = Format{
	Name:       FormatStratum,
	Aliases:    []string{"authenticator-pro"},
	Types:      allOTPTypes,
	MaxCounter: math.MaxInt64,
	checkExport: func(e *account.Entry) error {
		const minPIN, maxPIN = 4, 16

		if e.EffectiveType() == account.TypeSteam {
			return checkDefaultSettings(e)
		}

		if e.EffectiveType() == account.TypeYandex && (len(e.PIN) < minPIN || len(e.PIN) > maxPIN) {
			return errInvalidYandexPINLen
		}

		return checkYandexExport(e)
	},
	Parse:   parseStratumBackup,
	Write:   formatStratumBackup,
	Encrypt: encryptStratumBackup,
}

func isEncryptedStratum(data []byte) bool {
	if bytes.HasPrefix(data, []byte(stratumHeaderStrong)) {
		return len(data) >= stratumHeaderLen+stratumSaltLen+stratumIVLen+stratumTagLen
	}

	if bytes.HasPrefix(data, []byte(stratumHeaderLegacy)) {
		return len(data) >= stratumHeaderLen+stratumLegacySaltLen+stratumLegacyIVLen+aes.BlockSize
	}

	return false
}

func parseStratumBackup(
	data []byte,
	passwordFn PasswordFunc,
) ([]account.Entry, []SkippedEntry, error) {
	jsonData := data

	if bytes.HasPrefix(data, []byte(stratumHeaderStrong)) ||
		bytes.HasPrefix(data, []byte(stratumHeaderLegacy)) {
		if passwordFn == nil {
			return nil, nil, errEncStratumUnsup
		}

		var err error

		jsonData, err = decryptStratumBackup(data, passwordFn)
		if err != nil {
			return nil, nil, err
		}
		defer clear(jsonData)
	}

	var backup struct {
		Authenticators []struct {
			Counter   *uint64
			Digits    *int
			Period    *int
			Issuer    string
			Username  string
			Secret    string
			Pin       string
			Type      int
			Algorithm int
		}
	}
	if unmarshalBackupJSON(jsonData, &backup) != nil || backup.Authenticators == nil {
		return nil, nil, errInvalidStratumJSON
	}

	algorithms := [...]account.Algorithm{account.AlgoSHA1, account.AlgoSHA256, account.AlgoSHA512}

	var (
		entries []account.Entry
		skipped []SkippedEntry
	)

	for i, a := range backup.Authenticators {
		name := entryName(a.Issuer, a.Username, i+1)

		if a.Type <= 0 || a.Type >= len(stratumTypes) || stratumTypes[a.Type] == "" {
			skipped = append(skipped, SkippedEntry{Name: name, Reason: unsupportedOTPType})
			continue
		}

		if stratumTypes[a.Type] == account.TypeHOTP && a.Counter == nil {
			skipped = append(
				skipped,
				SkippedEntry{Name: name, Reason: "missing counter for HOTP account"},
			)

			continue
		}

		if a.Algorithm < 0 || a.Algorithm >= len(algorithms) {
			skipped = append(
				skipped,
				SkippedEntry{Name: name, Reason: "unsupported hashing algorithm"},
			)

			continue
		}

		entry := account.Entry{
			Type:      stratumTypes[a.Type],
			PIN:       a.Pin,
			Issuer:    strings.TrimSpace(a.Issuer),
			Account:   strings.TrimSpace(a.Username),
			Secret:    a.Secret,
			Algorithm: algorithms[a.Algorithm],
		}
		if entry.Type == account.TypeSteam || entry.Type == account.TypeYandex {
			// Stratum ignores the saved digits and period for fixed schemes.
			a.Digits, a.Period = nil, nil
		}

		applyBackupSettings(&entry, a.Digits, a.Period, a.Counter)
		entries = append(entries, entry)
	}

	return entries, skipped, nil
}

func formatStratumBackup(entries []account.Entry) ([]byte, error) {
	//nolint:tagliatelle // Stratum / Authenticator Pro uses PascalCase keys.
	type stratumAuth struct {
		Pin       string `json:"Pin,omitempty"`
		Issuer    string `json:"Issuer"`
		Username  string `json:"Username,omitempty"`
		Secret    string `json:"Secret"`
		Counter   uint64 `json:"Counter"`
		Type      int    `json:"Type"`
		Algorithm int    `json:"Algorithm"`
		Digits    int    `json:"Digits"`
		Period    int    `json:"Period"`
	}

	//nolint:tagliatelle // Stratum / Authenticator Pro uses PascalCase keys.
	out := struct {
		Authenticators []stratumAuth `json:"Authenticators"`
	}{
		Authenticators: make([]stratumAuth, len(entries)),
	}

	for i := range entries {
		e := &entries[i]

		algoIdx := 0

		switch e.Algorithm {
		case account.AlgoSHA1, "":
			algoIdx = 0
		case account.AlgoSHA256:
			algoIdx = 1
		case account.AlgoSHA512:
			algoIdx = 2
		}

		out.Authenticators[i] = stratumAuth{
			Type:      slices.Index(stratumTypes, e.EffectiveType()),
			Pin:       e.PIN,
			Counter:   e.Counter,
			Issuer:    e.Issuer,
			Username:  e.Account,
			Secret:    e.Secret,
			Algorithm: algoIdx,
			Digits:    e.Digits,
			Period:    e.Period,
		}
	}

	return marshalIndentedJSON(out)
}

func decryptStratumBackup(data []byte, passwordFn PasswordFunc) ([]byte, error) {
	isStrong := bytes.HasPrefix(data, []byte(stratumHeaderStrong))
	if isStrong {
		if len(data) < stratumHeaderLen+stratumSaltLen+stratumIVLen+stratumTagLen {
			return nil, errInvalidEncStratum
		}
	} else {
		minLen := stratumHeaderLen + stratumLegacySaltLen + stratumLegacyIVLen + aes.BlockSize
		if len(data) < minLen {
			return nil, errInvalidEncStratum
		}
	}

	password, err := passwordFn()
	if err != nil {
		return nil, err
	}

	if password == "" {
		return nil, errBackupPasswordEmpty
	}

	if isStrong {
		return decryptStratumStrong(data, password)
	}

	return decryptStratumLegacy(data, password)
}

func decryptStratumStrong(data []byte, password string) ([]byte, error) {
	saltEnd := stratumHeaderLen + stratumSaltLen
	ivEnd := saltEnd + stratumIVLen
	salt := data[stratumHeaderLen:saltEnd]
	iv := data[saltEnd:ivEnd]
	ciphertext := data[ivEnd:]

	key := argon2.IDKey(
		[]byte(password),
		salt,
		stratumArgon2Time,
		stratumArgon2MemKiB,
		stratumArgon2Thread,
		stratumKeyLen,
	)
	defer clear(key)

	plaintext, err := cryptox.OpenDetached(key, iv, ciphertext, nil)
	if err != nil {
		return nil, errStratumDecryptFailed
	}

	return plaintext, nil
}

func decryptStratumLegacy(data []byte, password string) ([]byte, error) {
	saltEnd := stratumHeaderLen + stratumLegacySaltLen
	ivEnd := saltEnd + stratumLegacyIVLen
	salt := data[stratumHeaderLen:saltEnd]
	iv := data[saltEnd:ivEnd]
	ciphertext := data[ivEnd:]

	if len(ciphertext)%aes.BlockSize != 0 {
		return nil, errInvalidEncStratum
	}

	key, err := pbkdf2.Key(sha1.New, password, salt, stratumLegacyIter, stratumKeyLen)
	if err != nil {
		return nil, fmt.Errorf("derive Authenticator Pro key: %w", err)
	}
	defer clear(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errStratumDecryptFailed
	}

	plaintext := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plaintext, ciphertext)

	unpadded, ok := pkcs7Unpad(plaintext, aes.BlockSize)
	if !ok {
		clear(plaintext)
		return nil, errStratumDecryptFailed
	}

	return unpadded, nil
}

func encryptStratumBackup(entries []account.Entry, password string) ([]byte, error) {
	if password == "" {
		return nil, errBackupPasswordEmpty
	}

	plaintext, err := formatStratumBackup(entries)
	if err != nil {
		return nil, err
	}
	defer clear(plaintext)

	salt := make([]byte, stratumSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generate Authenticator Pro salt: %w", err)
	}

	key := argon2.IDKey(
		[]byte(password),
		salt,
		stratumArgon2Time,
		stratumArgon2MemKiB,
		stratumArgon2Thread,
		stratumKeyLen,
	)
	defer clear(key)

	iv, ciphertext, err := cryptox.SealDetached(key, plaintext, nil)
	if err != nil {
		return nil, fmt.Errorf("encrypt Authenticator Pro backup: %w", err)
	}

	headerLen := stratumHeaderLen + stratumSaltLen + stratumIVLen
	out := make([]byte, headerLen, headerLen+len(ciphertext))
	copy(out[:stratumHeaderLen], stratumHeaderStrong)
	copy(out[stratumHeaderLen:stratumHeaderLen+stratumSaltLen], salt)
	copy(out[stratumHeaderLen+stratumSaltLen:headerLen], iv)

	return append(out, ciphertext...), nil
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, bool) {
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, false
	}

	padByte := data[len(data)-1]

	padLen := int(padByte)
	if padLen == 0 || padLen > blockSize || padLen > len(data) {
		return nil, false
	}

	var bad byte
	for _, b := range data[len(data)-padLen:] {
		bad |= b ^ padByte
	}

	if bad != 0 {
		return nil, false
	}

	return data[:len(data)-padLen], true
}

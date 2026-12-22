package backup

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/ayoisaiah/fob/internal/account"
)

const (
	andOTPIterationsLen = 4
	andOTPSaltLen       = 12
	andOTPIVLen         = 12
	andOTPHeaderLen     = andOTPIterationsLen + andOTPSaltLen + andOTPIVLen
	andOTPKeyLen        = 32
	andOTPDefaultIter   = 100000
	andOTPMaxIterations = 10_000_000
)

type andOTPEntry struct {
	Counter   *uint64 `json:"counter"`
	Digits    *int    `json:"digits"`
	Period    *int    `json:"period"`
	Secret    string  `json:"secret"`
	Issuer    string  `json:"issuer"`
	Label     string  `json:"label"`
	Type      string  `json:"type"`
	Algorithm string  `json:"algorithm"`
}

var andOTPFormat = Format{
	Name:       FormatAndOTP,
	Types:      totpHOTPSteamTypes,
	MaxCounter: math.MaxInt64,
	Parse:      parseAndOTPBackup,
	Write:      formatAndOTPBackup,
	Encrypt:    encryptAndOTPBackup,
}

func isEncryptedAndOTP(data []byte) bool {
	// The binary header is followed by ciphertext and a 16-byte GCM tag.
	if len(data) < andOTPHeaderLen+16 {
		return false
	}

	iterations := binary.BigEndian.Uint32(data)

	return iterations > 0 && iterations <= andOTPMaxIterations
}

func parseAndOTPBackup(
	data []byte,
	passwordFn PasswordFunc,
) ([]account.Entry, []SkippedEntry, error) {
	jsonData := data

	if !bytes.HasPrefix(data, []byte("[")) {
		if passwordFn == nil {
			return nil, nil, errors.New("encrypted andOTP backups are not supported")
		}

		var err error

		jsonData, err = decryptAndOTPBackup(data, passwordFn)
		if err != nil {
			return nil, nil, err
		}
		defer clear(jsonData)
	}

	var raw []andOTPEntry
	if unmarshalBackupJSON(jsonData, &raw) != nil {
		return nil, nil, errors.New("invalid andOTP JSON backup")
	}

	var (
		entries []account.Entry
		skipped []SkippedEntry
	)

	for i, item := range raw {
		name := entryName(item.Issuer, item.Label, i+1)

		typ, reason := parseBackupType(totpHOTPSteamTypes, item.Type, item.Counter)
		if reason != "" {
			skipped = append(skipped, SkippedEntry{Name: name, Reason: reason})
			continue
		}

		var algo account.Algorithm

		if item.Algorithm != "" {
			var err error

			algo, err = account.ParseAlgorithm(item.Algorithm)
			if err != nil {
				skipped = append(skipped, SkippedEntry{Name: name, Reason: err.Error()})
				continue
			}
		}

		entry := account.Entry{
			Type:      typ,
			Issuer:    strings.TrimSpace(item.Issuer),
			Account:   strings.TrimSpace(item.Label),
			Secret:    item.Secret,
			Algorithm: algo,
		}
		applyBackupSettings(&entry, item.Digits, item.Period, item.Counter)
		entries = append(entries, entry)
	}

	return entries, skipped, nil
}

func formatAndOTPBackup(entries []account.Entry) ([]byte, error) {
	type exportEntry struct {
		Counter   *uint64 `json:"counter,omitempty"`
		Secret    string  `json:"secret"`
		Issuer    string  `json:"issuer"`
		Label     string  `json:"label"`
		Type      string  `json:"type"`
		Algorithm string  `json:"algorithm"`
		Thumbnail string  `json:"thumbnail"`
		Digits    int     `json:"digits"`
		Period    int     `json:"period,omitzero"`
	}

	out := make([]exportEntry, len(entries))
	for i := range entries {
		e := &entries[i]
		out[i] = exportEntry{
			Secret:    e.Secret,
			Issuer:    e.Issuer,
			Label:     e.Account,
			Digits:    e.Digits,
			Type:      strings.ToUpper(string(e.EffectiveType())),
			Counter:   exportCounter(e),
			Algorithm: string(e.Algorithm),
			Period:    e.Period,
			Thumbnail: "Default",
		}
	}

	return marshalIndentedJSON(out)
}

func decryptAndOTPBackup(data []byte, passwordFn PasswordFunc) ([]byte, error) {
	if len(data) <= andOTPHeaderLen {
		return nil, errors.New("invalid encrypted andOTP backup")
	}

	iterations := binary.BigEndian.Uint32(data[:andOTPIterationsLen])
	if iterations == 0 || iterations > andOTPMaxIterations {
		return nil, errors.New("andOTP backup exceeds PBKDF2 iteration limit")
	}

	salt := data[andOTPIterationsLen : andOTPIterationsLen+andOTPSaltLen]
	iv := data[andOTPIterationsLen+andOTPSaltLen : andOTPHeaderLen]
	ciphertext := data[andOTPHeaderLen:]

	password, err := passwordFn()
	if err != nil {
		return nil, err
	}

	if password == "" {
		return nil, errors.New("backup password cannot be empty")
	}

	key, err := pbkdf2.Key(sha1.New, password, salt, int(iterations), andOTPKeyLen)
	if err != nil {
		return nil, fmt.Errorf("derive andOTP key: %w", err)
	}
	defer clear(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("initialize AES cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("initialize AES-GCM: %w", err)
	}

	if len(ciphertext) < gcm.Overhead() {
		return nil, errors.New("invalid encrypted andOTP backup")
	}

	plaintext, err := gcm.Open(nil, iv, ciphertext, nil)
	if err != nil {
		return nil, errors.New(
			"failed to decrypt andOTP backup: invalid password or corrupted data",
		)
	}

	return plaintext, nil
}

func encryptAndOTPBackup(entries []account.Entry, password string) ([]byte, error) {
	if password == "" {
		return nil, errors.New("backup password cannot be empty")
	}

	plaintext, err := formatAndOTPBackup(entries)
	if err != nil {
		return nil, err
	}
	defer clear(plaintext)

	salt := make([]byte, andOTPSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generate andOTP salt: %w", err)
	}

	iv := make([]byte, andOTPIVLen)
	if _, err := rand.Read(iv); err != nil {
		return nil, fmt.Errorf("generate andOTP IV: %w", err)
	}

	key, err := pbkdf2.Key(sha1.New, password, salt, andOTPDefaultIter, andOTPKeyLen)
	if err != nil {
		return nil, fmt.Errorf("derive andOTP key: %w", err)
	}
	defer clear(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("initialize AES cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("initialize AES-GCM: %w", err)
	}

	out := make([]byte, andOTPHeaderLen, andOTPHeaderLen+len(plaintext)+gcm.Overhead())
	binary.BigEndian.PutUint32(out[:andOTPIterationsLen], andOTPDefaultIter)
	copy(out[andOTPIterationsLen:andOTPIterationsLen+andOTPSaltLen], salt)
	copy(out[andOTPIterationsLen+andOTPSaltLen:andOTPHeaderLen], iv)

	return gcm.Seal(out, iv, plaintext, nil), nil
}

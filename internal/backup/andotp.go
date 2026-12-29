package backup

import (
	"bytes"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"math"
	"strings"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/cryptox"
)

const (
	andOTPIterationsLen = 4
	andOTPSaltLen       = 12
	andOTPIVLen         = 12
	andOTPTagLen        = 16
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
	if len(data) < andOTPHeaderLen+andOTPTagLen {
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
			return nil, nil, errEncAndOTPUnsupport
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
		return nil, nil, errInvalidAndOTPJSON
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
		return nil, errInvalidEncAndOTP
	}

	iterations := binary.BigEndian.Uint32(data[:andOTPIterationsLen])
	if iterations == 0 || iterations > andOTPMaxIterations {
		return nil, errAndOTPPBKDF2Limit
	}

	salt := data[andOTPIterationsLen : andOTPIterationsLen+andOTPSaltLen]
	iv := data[andOTPIterationsLen+andOTPSaltLen : andOTPHeaderLen]
	ciphertext := data[andOTPHeaderLen:]

	password, err := passwordFn()
	if err != nil {
		return nil, err
	}

	if password == "" {
		return nil, errBackupPasswordEmpty
	}

	key, err := pbkdf2.Key(sha1.New, password, salt, int(iterations), andOTPKeyLen)
	if err != nil {
		return nil, fmt.Errorf("derive andOTP key: %w", err)
	}
	defer clear(key)

	if len(ciphertext) < andOTPTagLen {
		return nil, errInvalidEncAndOTP
	}

	plaintext, err := cryptox.OpenDetached(key, iv, ciphertext, nil)
	if err != nil {
		return nil, errAndOTPDecryptFailed
	}

	return plaintext, nil
}

func encryptAndOTPBackup(entries []account.Entry, password string) ([]byte, error) {
	if password == "" {
		return nil, errBackupPasswordEmpty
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

	key, err := pbkdf2.Key(sha1.New, password, salt, andOTPDefaultIter, andOTPKeyLen)
	if err != nil {
		return nil, fmt.Errorf("derive andOTP key: %w", err)
	}
	defer clear(key)

	iv, ciphertext, err := cryptox.SealDetached(key, plaintext, nil)
	if err != nil {
		return nil, fmt.Errorf("encrypt andOTP backup: %w", err)
	}

	out := make([]byte, andOTPHeaderLen, andOTPHeaderLen+len(ciphertext))
	binary.BigEndian.PutUint32(out[:andOTPIterationsLen], andOTPDefaultIter)
	copy(out[andOTPIterationsLen:andOTPIterationsLen+andOTPSaltLen], salt)
	copy(out[andOTPIterationsLen+andOTPSaltLen:andOTPHeaderLen], iv)

	return append(out, ciphertext...), nil
}

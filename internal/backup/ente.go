package backup

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"math"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"

	"github.com/ayoisaiah/fob/internal/account"
)

const (
	enteExportVersion = 1
	// Default interactive-tier Argon2id parameters matching Ente Auth (64 MiB, 3 passes).
	enteMemLimit    = 64 << 20
	enteOpsLimit    = 3
	enteMaxMemLimit = 512 << 20
	enteMinMemLimit = 8 << 10
	enteMaxOpsLimit = 32
	enteKeyLen      = 32
	enteSaltLen     = 16
	enteThreads     = 1
	bytesPerKiB     = 1024
)

//nolint:tagliatelle // Ente Auth uses camelCase JSON keys.
type enteKDFParams struct {
	Salt     string `json:"salt"`
	MemLimit int    `json:"memLimit"`
	OpsLimit int    `json:"opsLimit"`
}

//nolint:tagliatelle // Ente Auth uses camelCase JSON keys.
type enteEncryptedExport struct {
	KDFParams       *enteKDFParams `json:"kdfParams"`
	EncryptedData   string         `json:"encryptedData"`
	EncryptionNonce string         `json:"encryptionNonce"`
	Version         int            `json:"version"`
}

var enteFormat = Format{
	Name:       FormatEnte,
	Aliases:    []string{"ente-auth"},
	Types:      totpHOTPSteamTypes,
	MaxCounter: math.MaxInt64,
	Parse:      parseEnteBackup,
	Write: func(entries []account.Entry) ([]byte, error) {
		return formatOTPAuthBackup(entries), nil
	},
	Encrypt: encryptEnteBackup,
}

func parseEnteBackup(
	data []byte,
	passwordFn PasswordFunc,
) ([]account.Entry, []SkippedEntry, error) {
	if !bytes.HasPrefix(data, []byte("{")) {
		return parseLineBackup(data, FormatOTPAuth)
	}

	var export enteEncryptedExport
	if unmarshalBackupJSON(data, &export) != nil {
		return nil, nil, errors.New("invalid Ente Auth JSON backup")
	}

	if export.KDFParams == nil || export.EncryptedData == "" || export.EncryptionNonce == "" {
		return nil, nil, errors.New("invalid encrypted Ente Auth JSON backup")
	}

	if passwordFn == nil {
		return nil, nil, errors.New("encrypted Ente Auth backups are not supported")
	}

	plaintext, err := decryptEnteExport(&export, passwordFn)
	if err != nil {
		return nil, nil, err
	}
	defer clear(plaintext)

	return parseLineBackup(plaintext, FormatOTPAuth)
}

func decryptEnteExport(
	export *enteEncryptedExport,
	passwordFn PasswordFunc,
) ([]byte, error) {
	params := export.KDFParams
	if params.MemLimit < enteMinMemLimit || params.MemLimit > enteMaxMemLimit ||
		params.OpsLimit <= 0 || params.OpsLimit > enteMaxOpsLimit {
		return nil, errors.New("Ente Auth backup exceeds Argon2id resource limits")
	}

	salt, err := base64.StdEncoding.DecodeString(params.Salt)
	if err != nil || len(salt) == 0 || len(salt) > 64 {
		return nil, errors.New("invalid encrypted Ente Auth JSON backup")
	}

	nonce, err := base64.StdEncoding.DecodeString(export.EncryptionNonce)
	if err != nil || len(nonce) != chacha20poly1305.NonceSizeX {
		return nil, errors.New("invalid encrypted Ente Auth JSON backup")
	}

	ciphertext, err := base64.StdEncoding.DecodeString(export.EncryptedData)
	if err != nil || len(ciphertext) == 0 {
		return nil, errors.New("invalid encrypted Ente Auth JSON backup")
	}

	password, err := passwordFn()
	if err != nil {
		return nil, err
	}

	if password == "" {
		return nil, errors.New("backup password cannot be empty")
	}

	// Ente stores memLimit in bytes (libsodium convention); argon2.IDKey expects KiB.
	memKiB := uint32(params.MemLimit / bytesPerKiB)

	key := argon2.IDKey(
		[]byte(password),
		salt,
		uint32(params.OpsLimit),
		memKiB,
		enteThreads,
		enteKeyLen,
	)
	defer clear(key)

	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, fmt.Errorf("initialize XChaCha20-Poly1305: %w", err)
	}

	plaintext, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, errors.New(
			"failed to decrypt Ente Auth backup: invalid password or corrupted data",
		)
	}

	return plaintext, nil
}

func encryptEnteBackup(entries []account.Entry, password string) ([]byte, error) {
	if password == "" {
		return nil, errors.New("backup password cannot be empty")
	}

	plaintext := formatOTPAuthBackup(entries)
	defer clear(plaintext)

	salt := make([]byte, enteSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generate Ente Auth salt: %w", err)
	}

	key := argon2.IDKey(
		[]byte(password),
		salt,
		enteOpsLimit,
		enteMemLimit/bytesPerKiB,
		enteThreads,
		enteKeyLen,
	)
	defer clear(key)

	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, fmt.Errorf("initialize XChaCha20-Poly1305: %w", err)
	}

	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate Ente Auth nonce: %w", err)
	}

	ciphertext := aead.Seal(nil, nonce, plaintext, nil)

	out := enteEncryptedExport{
		Version: enteExportVersion,
		KDFParams: &enteKDFParams{
			MemLimit: enteMemLimit,
			OpsLimit: enteOpsLimit,
			Salt:     base64.StdEncoding.EncodeToString(salt),
		},
		EncryptedData:   base64.StdEncoding.EncodeToString(ciphertext),
		EncryptionNonce: base64.StdEncoding.EncodeToString(nonce),
	}

	return marshalIndentedJSON(out)
}

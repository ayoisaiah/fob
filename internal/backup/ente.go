package backup

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20"

	//nolint:staticcheck // SA1019: required for libsodium crypto_secretstream_xchacha20poly1305 compatibility with Ente Auth.
	"golang.org/x/crypto/poly1305"

	"github.com/ayoisaiah/fob/internal/account"
)

const (
	enteExportVersion = 1
	// Default interactive-tier Argon2id parameters matching Ente Auth (64 MiB, 3 passes).
	enteMemLimit = 64 << 20
	enteOpsLimit = 3
	// Allow up to libsodium's sensitive tier (1 GiB), which Ente Auth exports use.
	enteMaxMemLimit = 1 << 30
	enteMinMemLimit = 8 << 10
	enteMaxOpsLimit = 32
	enteKeyLen      = 32
	enteSaltLen     = 16
	enteThreads     = 1
	enteHeaderLen   = 24 // crypto_secretstream_xchacha20poly1305_HEADERBYTES
	enteTagBytes    = 1
	enteTagMessage  = 0 // crypto_secretstream_xchacha20poly1305_TAG_MESSAGE
	enteABytes      = enteTagBytes + poly1305.TagSize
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
		return nil, nil, errInvalidEnteJSON
	}

	if export.KDFParams == nil || export.EncryptedData == "" || export.EncryptionNonce == "" {
		return nil, nil, errInvalidEncEnteJSON
	}

	if passwordFn == nil {
		return nil, nil, errEncEnteUnsup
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
		return nil, errEnteArgon2Limits
	}

	salt, err := base64.StdEncoding.DecodeString(params.Salt)
	if err != nil || len(salt) == 0 || len(salt) > 64 {
		return nil, errInvalidEncEnteJSON
	}

	nonce, err := base64.StdEncoding.DecodeString(export.EncryptionNonce)
	if err != nil || len(nonce) != enteHeaderLen {
		return nil, errInvalidEncEnteJSON
	}

	ciphertext, err := base64.StdEncoding.DecodeString(export.EncryptedData)
	if err != nil || len(ciphertext) < enteABytes {
		return nil, errInvalidEncEnteJSON
	}

	password, err := passwordFn()
	if err != nil {
		return nil, err
	}

	if password == "" {
		return nil, errBackupPasswordEmpty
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

	return enteSecretstreamOpen(key, nonce, ciphertext)
}

func encryptEnteBackup(entries []account.Entry, password string) ([]byte, error) {
	if password == "" {
		return nil, errBackupPasswordEmpty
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

	nonce := make([]byte, enteHeaderLen)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate Ente Auth nonce: %w", err)
	}

	ciphertext, err := enteSecretstreamSeal(key, nonce, plaintext)
	if err != nil {
		return nil, err
	}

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

// initEnteStream initializes libsodium's crypto_secretstream_xchacha20poly1305
// state for a single message (counter starts at 1, Poly1305 key from block 0).
func initEnteStream(key, header []byte) (*chacha20.Cipher, [32]byte, error) {
	var polyKey [32]byte

	subkey, err := chacha20.HChaCha20(key, header[:16])
	if err != nil {
		return nil, polyKey, fmt.Errorf("initialize XChaCha20-Poly1305: %w", err)
	}
	defer clear(subkey)

	var nonce [12]byte
	binary.LittleEndian.PutUint32(nonce[0:4], 1)
	copy(nonce[4:12], header[16:24])

	cipher, err := chacha20.NewUnauthenticatedCipher(subkey, nonce[:])
	if err != nil {
		return nil, polyKey, fmt.Errorf("initialize XChaCha20-Poly1305: %w", err)
	}

	var block [64]byte
	cipher.XORKeyStream(block[:], block[:])
	copy(polyKey[:], block[:32])
	clear(block[:])

	return cipher, polyKey, nil
}

// computeEnteMAC computes the Poly1305 tag for a secretstream message with no AD.
func computeEnteMAC(
	polyKey *[32]byte,
	tagBlock *[64]byte,
	cbody []byte,
) [poly1305.TagSize]byte {
	mac := poly1305.New(polyKey)
	_, _ = mac.Write(tagBlock[:])
	_, _ = mac.Write(cbody)

	var pad0 [16]byte
	// libsodium pads by len(c) % 16, not up to the next multiple of 16.
	if pad := len(cbody) & 0xf; pad > 0 {
		_, _ = mac.Write(pad0[:pad])
	}

	var lens [16]byte
	binary.LittleEndian.PutUint64(lens[8:16], uint64(len(tagBlock)+len(cbody)))
	_, _ = mac.Write(lens[:])

	var tag [poly1305.TagSize]byte
	mac.Sum(tag[:0])

	return tag
}

func enteSecretstreamSeal(key, header, plaintext []byte) ([]byte, error) {
	cipher, polyKey, err := initEnteStream(key, header)
	if err != nil {
		return nil, err
	}
	defer clear(polyKey[:])

	var tagBlock [64]byte

	tagBlock[0] = enteTagMessage
	cipher.XORKeyStream(tagBlock[:], tagBlock[:])

	ct := make([]byte, enteTagBytes+len(plaintext)+poly1305.TagSize)
	ct[0] = tagBlock[0]

	cbody := ct[enteTagBytes : enteTagBytes+len(plaintext)]
	cipher.XORKeyStream(cbody, plaintext)

	mac := computeEnteMAC(&polyKey, &tagBlock, cbody)
	copy(ct[enteTagBytes+len(plaintext):], mac[:])

	return ct, nil
}

func enteSecretstreamOpen(key, header, ciphertext []byte) ([]byte, error) {
	if len(ciphertext) < enteABytes {
		return nil, errEnteDecryptFailed
	}

	cipher, polyKey, err := initEnteStream(key, header)
	if err != nil {
		return nil, err
	}
	defer clear(polyKey[:])

	mlen := len(ciphertext) - enteABytes
	cbody := ciphertext[enteTagBytes : enteTagBytes+mlen]
	macData := ciphertext[enteTagBytes+mlen:]

	var tagBlock [64]byte
	cipher.XORKeyStream(tagBlock[:], tagBlock[:])
	tagBlock[0] = ciphertext[0]

	expected := computeEnteMAC(&polyKey, &tagBlock, cbody)
	if subtle.ConstantTimeCompare(expected[:], macData) != 1 {
		return nil, errEnteDecryptFailed
	}

	plaintext := make([]byte, mlen)
	cipher.XORKeyStream(plaintext, cbody)

	return plaintext, nil
}

package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/crypto/scrypt"
)

const (
	aegisPasswordSlotType = 1
	aegisScryptN          = 32768
	aegisScryptR          = 8
	aegisScryptP          = 1
	aegisKeyLen           = 32
	aegisSaltLen          = 32
	aegisNonceLen         = 12
	aegisMaxScryptN       = 1 << 20
	aegisMaxScryptR       = 64
	aegisMaxScryptP       = 16
	aegisMaxPasswordSlots = 16

	// Budget four default slots of memory and eight default derivations of work.
	aegisMaxScryptBlocks = 4 * aegisScryptR * (aegisScryptN + aegisScryptP + 2)
	aegisMaxScryptWork   = 8 * aegisScryptN * aegisScryptR * aegisScryptP
)

type aegisGCMParams struct {
	Nonce string `json:"nonce"`
	Tag   string `json:"tag"`
}

type aegisSlot struct {
	Type      int             `json:"type"`
	UUID      string          `json:"uuid"`
	Key       string          `json:"key"`
	KeyParams *aegisGCMParams `json:"key_params"`
	N         int             `json:"n"`
	R         int             `json:"r"`
	P         int             `json:"p"`
	Salt      string          `json:"salt"`
}

type aegisInfo struct {
	Secret string `json:"secret"`
	Algo   string `json:"algo"`
	Digits int    `json:"digits"`
	Period int    `json:"period"`
}

type aegisExportEntry struct {
	Type     string    `json:"type"`
	UUID     string    `json:"uuid"`
	Name     string    `json:"name"`
	Issuer   string    `json:"issuer"`
	Favorite bool      `json:"favorite"`
	Info     aegisInfo `json:"info"`
}

type aegisExportDB struct {
	Version int                `json:"version"`
	Entries []aegisExportEntry `json:"entries"`
}

func encryptAegisBackup(dbJSON []byte, password string) ([]byte, error) {
	if password == "" {
		return nil, errors.New("backup password cannot be empty")
	}

	masterKey := make([]byte, aegisKeyLen)
	if _, err := rand.Read(masterKey); err != nil {
		return nil, fmt.Errorf("generate Aegis master key: %w", err)
	}

	salt := make([]byte, aegisSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generate Aegis salt: %w", err)
	}

	kek, err := scrypt.Key(
		[]byte(password),
		salt,
		aegisScryptN,
		aegisScryptR,
		aegisScryptP,
		aegisKeyLen,
	)
	if err != nil {
		return nil, fmt.Errorf("derive Aegis key: %w", err)
	}

	keyCiphertext, keyParams, err := sealAegisGCM(kek, masterKey)
	if err != nil {
		return nil, fmt.Errorf("encrypt Aegis master key: %w", err)
	}

	dbCiphertext, dbParams, err := sealAegisGCM(masterKey, dbJSON)
	if err != nil {
		return nil, fmt.Errorf("encrypt Aegis database: %w", err)
	}

	out := struct {
		Version int `json:"version"`
		Header  struct {
			Slots  []aegisSlot     `json:"slots"`
			Params *aegisGCMParams `json:"params"`
		} `json:"header"`
		DB string `json:"db"`
	}{
		Version: 1,
		DB:      base64.StdEncoding.EncodeToString(dbCiphertext),
	}
	out.Header.Slots = []aegisSlot{
		{
			Type:      aegisPasswordSlotType,
			UUID:      newUUIDv4(),
			Key:       hex.EncodeToString(keyCiphertext),
			KeyParams: &keyParams,
			N:         aegisScryptN,
			R:         aegisScryptR,
			P:         aegisScryptP,
			Salt:      hex.EncodeToString(salt),
		},
	}
	out.Header.Params = &dbParams

	return marshalIndentedJSON(out)
}

func decryptAegisBackup(
	slots []aegisSlot,
	params *aegisGCMParams,
	rawDB json.RawMessage,
	passwordFn func() (string, error),
) ([]byte, error) {
	if passwordFn == nil {
		return nil, errors.New("encrypted Aegis backups are not supported")
	}

	if params == nil {
		return nil, errors.New("invalid encrypted Aegis JSON backup")
	}

	var encodedDB string
	if json.Unmarshal(rawDB, &encodedDB) != nil || encodedDB == "" {
		return nil, errors.New("invalid encrypted Aegis JSON backup")
	}

	dbCiphertext, err := base64.StdEncoding.DecodeString(encodedDB)
	if err != nil {
		return nil, errors.New("invalid encrypted Aegis JSON backup")
	}

	passwordSlots, err := aegisPasswordSlots(slots)
	if err != nil {
		return nil, err
	}

	password, err := passwordFn()
	if err != nil {
		return nil, err
	}

	if password == "" {
		return nil, errors.New("backup password cannot be empty")
	}

	masterKey, err := unlockAegisMasterKey(passwordSlots, password)
	if err != nil {
		return nil, err
	}

	dbJSON, err := openAegisGCM(masterKey, dbCiphertext, *params)
	if err != nil {
		return nil, errors.New("failed to decrypt Aegis backup: invalid password or corrupted data")
	}

	return dbJSON, nil
}

func aegisPasswordSlots(slots []aegisSlot) ([]aegisSlot, error) {
	var (
		valid        []aegisSlot
		blocks, work int64
	)

	for _, slot := range slots {
		if slot.Type != aegisPasswordSlotType || slot.KeyParams == nil ||
			slot.N <= 1 || slot.N&(slot.N-1) != 0 || slot.N > aegisMaxScryptN ||
			slot.R <= 0 || slot.R > aegisMaxScryptR ||
			slot.P <= 0 || slot.P > aegisMaxScryptP {
			continue
		}

		// The bounds above keep products within int64. V, B and XY use 128-byte blocks.
		n, r, p := int64(slot.N), int64(slot.R), int64(slot.P)
		blocks += r * (n + p + 2)

		work += n * r * p

		// PBKDF2 hashes the supplied salt repeatedly before the memory-hard step.
		if len(slot.Salt) > hex.EncodedLen(aegisSaltLen) || len(valid) >= aegisMaxPasswordSlots ||
			blocks > aegisMaxScryptBlocks || work > aegisMaxScryptWork {
			return nil, errors.New("Aegis backup exceeds scrypt resource limits")
		}

		valid = append(valid, slot)
	}

	if len(valid) == 0 {
		return nil, errors.New("encrypted Aegis backup has no password slot")
	}

	return valid, nil
}

func unlockAegisMasterKey(slots []aegisSlot, password string) ([]byte, error) {
	for _, slot := range slots {
		salt, err := hex.DecodeString(slot.Salt)
		if err != nil || len(salt) == 0 {
			continue
		}

		keyCiphertext, err := hex.DecodeString(slot.Key)
		if err != nil || len(keyCiphertext) == 0 {
			continue
		}

		kek, err := scrypt.Key([]byte(password), salt, slot.N, slot.R, slot.P, aegisKeyLen)
		if err != nil {
			continue
		}

		masterKey, err := openAegisGCM(kek, keyCiphertext, *slot.KeyParams)
		if err == nil {
			return masterKey, nil
		}
	}

	return nil, errors.New("failed to decrypt Aegis backup: invalid password or corrupted data")
}

func sealAegisGCM(key, plaintext []byte) ([]byte, aegisGCMParams, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, aegisGCMParams{}, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, aegisGCMParams{}, err
	}

	nonce := make([]byte, aegisNonceLen)
	if _, err := rand.Read(nonce); err != nil {
		return nil, aegisGCMParams{}, err
	}

	sealed := gcm.Seal(nil, nonce, plaintext, nil)
	tagStart := len(sealed) - gcm.Overhead()

	return sealed[:tagStart], aegisGCMParams{
		Nonce: hex.EncodeToString(nonce),
		Tag:   hex.EncodeToString(sealed[tagStart:]),
	}, nil
}

func openAegisGCM(key, ciphertext []byte, params aegisGCMParams) ([]byte, error) {
	nonce, err := hex.DecodeString(params.Nonce)
	if err != nil {
		return nil, err
	}

	tag, err := hex.DecodeString(params.Tag)
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	if len(nonce) != gcm.NonceSize() || len(tag) != gcm.Overhead() {
		return nil, errors.New("invalid Aegis GCM parameters")
	}

	combined := make([]byte, 0, len(ciphertext)+len(tag))
	combined = append(combined, ciphertext...)
	combined = append(combined, tag...)

	return gcm.Open(nil, nonce, combined, nil)
}

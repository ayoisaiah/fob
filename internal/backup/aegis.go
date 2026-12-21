package backup

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"uuid"

	"golang.org/x/crypto/scrypt"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otp"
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
	PIN     string  `json:"pin,omitempty"`
	Counter *uint64 `json:"counter,omitempty"`
	Secret  string  `json:"secret"`
	Algo    string  `json:"algo"`
	Digits  int     `json:"digits"`
	Period  int     `json:"period,omitzero"`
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
	defer clear(masterKey)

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
	defer clear(kek)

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
			UUID:      uuid.NewV4().String(),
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
	rawDB jsontext.Value,
	passwordFn func() (string, error),
) ([]byte, error) {
	if passwordFn == nil {
		return nil, errors.New("encrypted Aegis backups are not supported")
	}

	if params == nil {
		return nil, errors.New("invalid encrypted Aegis JSON backup")
	}

	var encodedDB string
	if unmarshalBackupJSON(rawDB, &encodedDB) != nil || encodedDB == "" {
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
	defer clear(masterKey)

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
		clear(kek)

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

var aegisFormat = Format{
	Name: FormatAegis,
	Parse: func(data []byte, password PasswordFunc) ([]account.Entry, int, error) {
		return parseAegisBackup(data, password)
	},
	Write: formatAegisBackup,
	Encrypt: func(entries []account.Entry, password string) ([]byte, error) {
		db, err := buildAegisDB(entries)
		if err != nil {
			return nil, err
		}

		dbJSON, err := json.Marshal(db)
		if err != nil {
			return nil, err
		}
		defer clear(dbJSON)

		return encryptAegisBackup(dbJSON, password)
	},
}

func buildAegisDB(entries []account.Entry) (aegisExportDB, error) {
	aegisEntries := make([]aegisExportEntry, len(entries))
	for i := range entries {
		e := &entries[i]

		secret, algo := e.Secret, string(e.Algorithm)
		if e.EffectiveType() == account.TypeMOTP {
			key, err := otp.DecodeHexSecret(e.Secret)
			if err != nil {
				return aegisExportDB{}, fmt.Errorf("entry %d: %w", i+1, err)
			}

			secret = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(key)
			clear(key)

			algo = "MD5"
		}

		aegisEntries[i] = aegisExportEntry{
			Type:     string(e.EffectiveType()),
			UUID:     uuid.NewV4().String(),
			Name:     e.Account,
			Issuer:   e.Issuer,
			Favorite: e.IsPinned(),
			Info: aegisInfo{
				Secret:  secret,
				Algo:    algo,
				PIN:     e.PIN,
				Counter: exportCounter(e),
				Digits:  e.Digits,
				Period:  e.Period,
			},
		}
	}

	return aegisExportDB{
		Version: 2,
		Entries: aegisEntries,
	}, nil
}

func formatAegisBackup(entries []account.Entry) ([]byte, error) {
	db, err := buildAegisDB(entries)
	if err != nil {
		return nil, err
	}

	out := struct {
		Header struct {
			Slots  any `json:"slots"`
			Params any `json:"params"`
		} `json:"header"`
		DB      aegisExportDB `json:"db"`
		Version int           `json:"version"`
	}{
		Version: 1,
		DB:      db,
	}

	return marshalIndentedJSON(out)
}

func boolToPinOrder(pinned bool) int {
	if pinned {
		return 1
	}

	return 0
}

func parseAegisBackup(
	data []byte,
	passwordFn func() (string, error),
) ([]account.Entry, int, error) {
	type aegisDB struct {
		Entries []struct {
			Info struct {
				PIN     string  `json:"pin"`
				Counter *uint64 `json:"counter"`
				Digits  *int    `json:"digits"`
				Period  *int    `json:"period"`
				Secret  string  `json:"secret"`
				Algo    string  `json:"algo"`
			} `json:"info"`
			Type     string `json:"type"`
			Name     string `json:"name"`
			Issuer   string `json:"issuer"`
			Favorite bool   `json:"favorite"`
		} `json:"entries"`
		Version int `json:"version"`
	}

	var backup struct {
		Header *struct {
			Params *aegisGCMParams `json:"params"`
			Slots  jsontext.Value  `json:"slots"`
		} `json:"header"`
		DB      jsontext.Value `json:"db"`
		Version int            `json:"version"`
	}
	if unmarshalBackupJSON(data, &backup) != nil {
		return nil, 0, errors.New("invalid Aegis JSON backup")
	}

	dbBytes := bytes.TrimSpace(backup.DB)
	encrypted := false

	var (
		slots        []aegisSlot
		headerParams *aegisGCMParams
	)

	if backup.Header != nil {
		headerParams = backup.Header.Params

		rawSlots := bytes.TrimSpace(backup.Header.Slots)
		if len(rawSlots) > 0 && !bytes.Equal(rawSlots, []byte("null")) {
			if unmarshalBackupJSON(rawSlots, &slots) != nil {
				return nil, 0, errors.New("invalid Aegis JSON backup")
			}

			encrypted = len(slots) > 0
		}
	}

	if !encrypted && bytes.HasPrefix(dbBytes, []byte(`"`)) {
		encrypted = true
	}

	if encrypted {
		decrypted, err := decryptAegisBackup(slots, headerParams, dbBytes, passwordFn)
		if err != nil {
			return nil, 0, err
		}
		defer clear(decrypted)

		dbBytes = decrypted
	}

	var db aegisDB
	if len(dbBytes) == 0 || unmarshalBackupJSON(dbBytes, &db) != nil || db.Entries == nil {
		return nil, 0, errors.New("invalid Aegis JSON backup")
	}

	var entries []account.Entry

	skipped := 0

	for i := range db.Entries {
		e := &db.Entries[i]

		typ, ok := backupType(FormatAegis, e.Type, e.Info.Counter)
		if !ok || e.Type == "" {
			skipped++
			continue
		}

		entry := account.Entry{
			Type:      typ,
			Issuer:    e.Issuer,
			Account:   e.Name,
			Secret:    e.Info.Secret,
			Algorithm: account.Algorithm(e.Info.Algo),
			PIN:       e.Info.PIN,
			PinOrder:  boolToPinOrder(e.Favorite),
		}
		if typ == account.TypeMOTP {
			key, err := otp.DecodeSecret(entry.Secret)
			if err != nil {
				return nil, 0, fmt.Errorf("entry %d: %w", i+1, err)
			}

			entry.Secret = hex.EncodeToString(key)
			clear(key)
		}

		applyBackupSettings(&entry, e.Info.Digits, e.Info.Period, e.Info.Counter)
		entries = append(entries, entry)
	}

	return entries, skipped, nil
}

package backup

import (
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/ayoisaiah/fob/internal/account"

	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/otpauth"
)

const (
	googleProtoVarint  = 0
	googleProtoFixed64 = 1
	googleProtoBytes   = 2
	googleProtoFixed32 = 5

	googleFieldPayloadParams     = 1
	googleFieldPayloadVersion    = 2
	googleFieldPayloadBatchSize  = 3
	googleFieldPayloadBatchIndex = 4
	googleFieldPayloadBatchID    = 5

	googleFieldOTPParamsSecret    = 1
	googleFieldOTPParamsName      = 2
	googleFieldOTPParamsIssuer    = 3
	googleFieldOTPParamsAlgorithm = 4
	googleFieldOTPParamsDigits    = 5
	googleFieldOTPParamsType      = 6

	googleAlgoUnspecified = 0
	googleAlgoSHA1        = 1
	googleAlgoSHA256      = 2
	googleAlgoSHA512      = 3

	googleDigitsUnspecified = 0
	googleDigitsSix         = 1
	googleDigitsEight       = 2

	googleTypeUnspecified = 0
	googleTypeTOTP        = 2

	googleBatchSize     = 10
	googleFixed32Length = 4
	googleFixed64Length = 8
	googleWireTypeMask  = 0x07
	googleFieldNumShift = 3
)

var (
	errInvalidMigrationURI     = errors.New("invalid Google Authenticator migration URI")
	errInvalidMigrationPayload = errors.New("invalid Google Authenticator migration payload")
)

var googleFormat = Format{
	Name:    FormatGoogle,
	Aliases: []string{"otpauth-migration"},
	Types:   []account.Type{account.TypeTOTP},
	Parse: func(data []byte, _ PasswordFunc) ([]account.Entry, []SkippedEntry, error) {
		return parseLineBackup(data, FormatGoogle)
	},
	Write: encodeGoogleMigration,
}

type migrationBatch struct {
	seen map[uint64]bool
	size uint64
}

func parseGoogleMigrationURI(
	rawURI string,
	batches map[uint64]migrationBatch,
) ([]account.Entry, []SkippedEntry, error) {
	u, err := url.Parse(strings.TrimSpace(rawURI))
	if err != nil {
		return nil, nil, errInvalidMigrationURI
	}

	if u.Scheme != "otpauth-migration" || !strings.EqualFold(u.Host, "offline") {
		return nil, nil, errInvalidMigrationURI
	}

	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, nil, errInvalidMigrationURI
	}

	dataParam := q.Get("data")
	if dataParam == "" {
		return nil, nil, errInvalidMigrationURI
	}

	payload, err := decodeBase64Flexible(dataParam)
	if err != nil {
		return nil, nil, errInvalidMigrationPayload
	}

	return decodeMigrationPayload(payload, batches)
}

func decodeBase64Flexible(s string) ([]byte, error) {
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}

	for _, enc := range encodings {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}

	return nil, errInvalidMigrationPayload
}

func decodeMigrationPayload(
	data []byte,
	batches map[uint64]migrationBatch,
) ([]account.Entry, []SkippedEntry, error) {
	var (
		entries   []account.Entry
		skipped   []SkippedEntry
		index, id uint64
	)

	size := uint64(1)
	paramIdx := 0
	pos := 0

	for pos < len(data) {
		tag, n := binary.Uvarint(data[pos:])
		if n <= 0 {
			return nil, nil, errInvalidMigrationPayload
		}

		pos += n

		fieldNum := tag >> googleFieldNumShift
		wireType := tag & googleWireTypeMask

		if fieldNum == googleFieldPayloadParams && wireType == googleProtoBytes {
			msgBytes, nextPos, err := readLengthDelimited(data, pos)
			if err != nil {
				return nil, nil, errInvalidMigrationPayload
			}

			pos = nextPos
			paramIdx++

			entry, skipReason, err := decodeOtpParameters(msgBytes)
			if err != nil {
				return nil, nil, err
			}

			if skipReason != "" {
				skipped = append(skipped, SkippedEntry{
					Name:   entryName(entry.Issuer, entry.Account, paramIdx),
					Reason: skipReason,
				})
				continue
			}

			entries = append(entries, entry)

			continue
		}

		if fieldNum >= googleFieldPayloadBatchSize && fieldNum <= googleFieldPayloadBatchID {
			if wireType != googleProtoVarint {
				return nil, nil, errInvalidMigrationPayload
			}

			value, next, err := readVarint(data, pos)
			if err != nil {
				return nil, nil, err
			}

			pos = next

			switch fieldNum {
			case googleFieldPayloadBatchSize:
				size = value
			case googleFieldPayloadBatchIndex:
				index = value
			case googleFieldPayloadBatchID:
				id = value
			}

			continue
		}

		nextPos, err := skipProtoField(data, pos, wireType)
		if err != nil {
			return nil, nil, errInvalidMigrationPayload
		}

		pos = nextPos
	}

	if index >= size {
		return nil, nil, errInvalidMigrationPayload
	}

	if size > 1 || id != 0 {
		batch, ok := batches[id]
		if !ok {
			batch = migrationBatch{size: size, seen: make(map[uint64]bool)}
			batches[id] = batch
		}

		if batch.size != size || batch.seen[index] {
			return nil, nil, errors.New("inconsistent or duplicate Google migration batch")
		}

		batch.seen[index] = true
	}

	return entries, skipped, nil
}

func decodeOtpParameters(data []byte) (account.Entry, string, error) {
	var (
		secretBytes []byte
		name        string
		issuer      string
		algoVal     uint64
		digitsVal   uint64
		typeVal     uint64
	)

	pos := 0
	for pos < len(data) {
		tag, n := binary.Uvarint(data[pos:])
		if n <= 0 {
			return account.Entry{}, "", errInvalidMigrationPayload
		}

		pos += n

		fieldNum := tag >> googleFieldNumShift
		wireType := tag & googleWireTypeMask

		switch fieldNum {
		case googleFieldOTPParamsSecret:
			if wireType != googleProtoBytes {
				return account.Entry{}, "", errInvalidMigrationPayload
			}

			b, nextPos, err := readLengthDelimited(data, pos)
			if err != nil {
				return account.Entry{}, "", errInvalidMigrationPayload
			}

			secretBytes = b
			pos = nextPos
		case googleFieldOTPParamsName:
			if wireType != googleProtoBytes {
				return account.Entry{}, "", errInvalidMigrationPayload
			}

			b, nextPos, err := readLengthDelimited(data, pos)
			if err != nil {
				return account.Entry{}, "", errInvalidMigrationPayload
			}

			name = string(b)
			pos = nextPos
		case googleFieldOTPParamsIssuer:
			if wireType != googleProtoBytes {
				return account.Entry{}, "", errInvalidMigrationPayload
			}

			b, nextPos, err := readLengthDelimited(data, pos)
			if err != nil {
				return account.Entry{}, "", errInvalidMigrationPayload
			}

			issuer = string(b)
			pos = nextPos
		case googleFieldOTPParamsAlgorithm:
			if wireType != googleProtoVarint {
				return account.Entry{}, "", errInvalidMigrationPayload
			}

			v, nextPos, err := readVarint(data, pos)
			if err != nil {
				return account.Entry{}, "", errInvalidMigrationPayload
			}

			algoVal = v
			pos = nextPos
		case googleFieldOTPParamsDigits:
			if wireType != googleProtoVarint {
				return account.Entry{}, "", errInvalidMigrationPayload
			}

			v, nextPos, err := readVarint(data, pos)
			if err != nil {
				return account.Entry{}, "", errInvalidMigrationPayload
			}

			digitsVal = v
			pos = nextPos
		case googleFieldOTPParamsType:
			if wireType != googleProtoVarint {
				return account.Entry{}, "", errInvalidMigrationPayload
			}

			v, nextPos, err := readVarint(data, pos)
			if err != nil {
				return account.Entry{}, "", errInvalidMigrationPayload
			}

			typeVal = v
			pos = nextPos
		default:
			nextPos, err := skipProtoField(data, pos, wireType)
			if err != nil {
				return account.Entry{}, "", errInvalidMigrationPayload
			}

			pos = nextPos
		}
	}

	parsedIssuer, parsedAccount := splitMigrationLabel(issuer, name)
	label := account.Entry{Issuer: parsedIssuer, Account: parsedAccount}

	if typeVal != googleTypeTOTP && typeVal != googleTypeUnspecified {
		return label, "unsupported OTP type", nil
	}

	var algo account.Algorithm

	switch algoVal {
	case googleAlgoUnspecified, googleAlgoSHA1:
		algo = account.AlgoSHA1
	case googleAlgoSHA256:
		algo = account.AlgoSHA256
	case googleAlgoSHA512:
		algo = account.AlgoSHA512
	default:
		return label, "unsupported hashing algorithm", nil
	}

	var digits int

	switch digitsVal {
	case googleDigitsUnspecified, googleDigitsSix:
		digits = account.DefaultDigits
	case googleDigitsEight:
		digits = otp.MaxDigits
	default:
		return label, otp.ErrInvalidDigits.Error(), nil
	}

	if len(secretBytes) == 0 {
		return label, otpauth.ErrMissingSecret.Error(), nil
	}

	return account.Entry{
		Issuer:    parsedIssuer,
		Account:   parsedAccount,
		Secret:    base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secretBytes),
		Algorithm: algo,
		Digits:    digits,
		Period:    account.DefaultPeriod,
	}, "", nil
}

func splitMigrationLabel(issuer, name string) (parsedIssuer, parsedAccount string) {
	issuer = strings.TrimSpace(issuer)
	name = strings.TrimSpace(name)

	if issuer != "" {
		if after, ok := strings.CutPrefix(name, issuer+":"); ok {
			return issuer, strings.TrimSpace(after)
		}

		if name == issuer {
			return issuer, ""
		}

		return issuer, name
	}

	if before, after, ok := strings.Cut(name, ":"); ok {
		return strings.TrimSpace(before), strings.TrimSpace(after)
	}

	return name, ""
}

func encodeGoogleMigration(entries []account.Entry) ([]byte, error) {
	if len(entries) == 0 {
		return nil, nil
	}

	totalBatches := (len(entries) + googleBatchSize - 1) / googleBatchSize
	lines := make([]string, 0, totalBatches)
	batchIndex := 0

	var batchID [4]byte
	rand.Read(batchID[:])

	for chunk := range slices.Chunk(entries, googleBatchSize) {
		var payload []byte

		for i := range chunk {
			paramBytes, err := encodeOtpParameters(&chunk[i])
			if err != nil {
				return nil, err
			}

			payload = appendProtoBytes(payload, googleFieldPayloadParams, paramBytes)
		}

		payload = appendProtoVarint(payload, googleFieldPayloadVersion, 1)
		payload = appendProtoVarint(
			payload,
			googleFieldPayloadBatchSize,
			uint64(max(0, totalBatches)),
		)
		payload = appendProtoVarint(
			payload,
			googleFieldPayloadBatchIndex,
			uint64(max(0, batchIndex)),
		)
		payload = appendProtoVarint(
			payload,
			googleFieldPayloadBatchID,
			uint64(binary.LittleEndian.Uint32(batchID[:])>>1),
		)

		encoded := base64.StdEncoding.EncodeToString(payload)
		lines = append(lines, "otpauth-migration://offline?data="+url.QueryEscape(encoded))
		batchIndex++
	}

	return []byte(strings.Join(lines, "\n") + "\n"), nil
}

func encodeOtpParameters(entry *account.Entry) ([]byte, error) {
	secretBytes, err := otp.DecodeSecret(entry.Secret)
	if err != nil {
		return nil, fmt.Errorf("account %q: %w", entry.Label(), err)
	}

	var algoVal uint64

	switch entry.Algorithm {
	case "", account.AlgoSHA1:
		algoVal = googleAlgoSHA1
	case account.AlgoSHA256:
		algoVal = googleAlgoSHA256
	case account.AlgoSHA512:
		algoVal = googleAlgoSHA512
	default:
		return nil, fmt.Errorf(
			"account %q: unsupported algorithm %q",
			entry.Label(),
			entry.Algorithm,
		)
	}

	var digitsVal uint64

	switch entry.Digits {
	case 0, account.DefaultDigits:
		digitsVal = googleDigitsSix
	case otp.MaxDigits:
		digitsVal = googleDigitsEight
	default:
		return nil, fmt.Errorf(
			"Google Authenticator migration only supports 6 or 8 digits (account %q has %d)",
			entry.Label(),
			entry.Digits,
		)
	}

	if entry.Period != 0 && entry.Period != account.DefaultPeriod {
		return nil, fmt.Errorf(
			"Google Authenticator migration only supports a 30-second period (account %q has %d)",
			entry.Label(),
			entry.Period,
		)
	}

	var msg []byte

	msg = appendProtoBytes(msg, googleFieldOTPParamsSecret, secretBytes)
	msg = appendProtoBytes(msg, googleFieldOTPParamsName, []byte(entry.Label()))
	msg = appendProtoBytes(msg, googleFieldOTPParamsIssuer, []byte(entry.Issuer))
	msg = appendProtoVarint(msg, googleFieldOTPParamsAlgorithm, algoVal)
	msg = appendProtoVarint(msg, googleFieldOTPParamsDigits, digitsVal)
	msg = appendProtoVarint(msg, googleFieldOTPParamsType, googleTypeTOTP)

	return msg, nil
}

func readVarint(data []byte, pos int) (val uint64, nextPos int, err error) {
	v, n := binary.Uvarint(data[pos:])
	if n <= 0 {
		return 0, 0, errInvalidMigrationPayload
	}

	return v, pos + n, nil
}

func readLengthDelimited(data []byte, pos int) (chunk []byte, endPos int, err error) {
	length, nextPos, err := readVarint(data, pos)
	if err != nil {
		return nil, 0, err
	}

	rem := len(data) - nextPos
	if rem < 0 || length > uint64(rem) {
		return nil, 0, errInvalidMigrationPayload
	}

	end := nextPos + int(length) //nolint:gosec // Bounded by len(data)-nextPos above.

	return data[nextPos:end], end, nil
}

func skipProtoField(data []byte, pos int, wireType uint64) (int, error) {
	switch wireType {
	case googleProtoVarint:
		_, nextPos, err := readVarint(data, pos)
		return nextPos, err
	case googleProtoFixed64:
		if len(data)-pos < googleFixed64Length {
			return 0, errInvalidMigrationPayload
		}

		return pos + googleFixed64Length, nil
	case googleProtoBytes:
		_, nextPos, err := readLengthDelimited(data, pos)
		return nextPos, err
	case googleProtoFixed32:
		if len(data)-pos < googleFixed32Length {
			return 0, errInvalidMigrationPayload
		}

		return pos + googleFixed32Length, nil
	default:
		return 0, errInvalidMigrationPayload
	}
}

func appendProtoVarint(dst []byte, fieldNum, v uint64) []byte {
	dst = binary.AppendUvarint(dst, (fieldNum<<googleFieldNumShift)|googleProtoVarint)
	return binary.AppendUvarint(dst, v)
}

func appendProtoBytes(dst []byte, fieldNum uint64, b []byte) []byte {
	dst = binary.AppendUvarint(dst, (fieldNum<<googleFieldNumShift)|googleProtoBytes)
	dst = binary.AppendUvarint(dst, uint64(len(b)))

	return append(dst, b...)
}

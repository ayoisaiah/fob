//nolint:testpackage // Fuzz targets exercise unexported migration, KeePassXC, and andOTP parsers directly.
package backup

import (
	"errors"
	"testing"
)

var errFuzzNoPassword = errors.New("fuzz: no password")

func FuzzParseAuto(f *testing.F) {
	seeds := [][]byte{
		[]byte("otpauth://totp/GitHub:alice?secret=JBSWY3DPEHPK3PXP&issuer=GitHub\n"),
		[]byte(
			`{"version":1,"header":{"slots":null,"params":null},"db":{"version":3,"entries":[]}}`,
		),
		[]byte(
			`[{"secret":"JBSWY3DPEHPK3PXP","issuer":"GitHub","label":"alice","digits":6,"type":"TOTP","algorithm":"SHA1","period":30}]`,
		),
		[]byte(`{"items":[]}`),
		[]byte(`{"services":[]}`),
		[]byte(`"Group","Title","Username","Password","URL","Notes","TOTP"` + "\n"),
		[]byte(`<?xml version="1.0"?><KeePassFile><Root><Group/></Root></KeePassFile>`),
		{},
		{0, 0, 0, 1},
	}

	for _, s := range seeds {
		f.Add(s)
	}

	pwFn := func() (string, error) { return "", errFuzzNoPassword }

	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _, _ = Parse(data, FormatAuto, pwFn)
	})
}

func FuzzDecodeMigrationPayload(f *testing.F) {
	seeds := [][]byte{
		{0x0a, 0x00},
		{0x10, 0x01, 0x18, 0x02, 0x20, 0x00},
		{0xff, 0xff, 0xff, 0xff, 0x0f},
		{},
	}

	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(_ *testing.T, data []byte) {
		batches := make(map[uint64]migrationBatch)
		_, _, _ = decodeMigrationPayload(data, batches)
	})
}

func FuzzParseKeePassXC(f *testing.F) {
	seeds := [][]byte{
		[]byte(
			"Group,Title,Username,Password,URL,Notes,TOTP\nRoot,GitHub,alice,,, ,otpauth://totp/GitHub:alice?secret=JBSWY3DPEHPK3PXP\n",
		),
		[]byte(
			"Group,Title,Username,Password,URL,Notes,TOTP\nRoot,GitHub,alice,,, ,JBSWY3DPEHPK3PXP\n",
		),
		[]byte(
			`<?xml version="1.0"?><KeePassFile><Root><Group><Entry><String><Key>Title</Key><Value>GH</Value></String><String><Key>TimeOtp-Secret-Base32</Key><Value>JBSWY3DPEHPK3PXP</Value></String></Entry></Group></Root></KeePassFile>`,
		),
		{},
	}

	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _, _ = parseKeePassXCBackup(data)
	})
}

func FuzzParseAndOTP(f *testing.F) {
	seeds := [][]byte{
		[]byte(
			`[{"secret":"JBSWY3DPEHPK3PXP","issuer":"GitHub","label":"alice","digits":6,"type":"TOTP","algorithm":"SHA1","period":30}]`,
		),
		{0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00},
		{0x00, 0x00, 0x00, 0x01},
		{},
	}

	for _, s := range seeds {
		f.Add(s)
	}

	pwFn := func() (string, error) { return "", errFuzzNoPassword }

	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _, _ = parseAndOTPBackup(data, pwFn)
	})
}

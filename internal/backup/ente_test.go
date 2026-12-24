//nolint:testpackage // Exercise the secretstream primitives with fixed headers.
package backup

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"
)

func TestEnteSecretstream(t *testing.T) {
	t.Parallel()

	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	header := key[:24]

	for _, tc := range []struct{ message, sealed string }{
		{"fob secretstream test", "7ff899f8d13101d2138e8c8fdec5bf2e5d63bed3b416bfffeb46d2b0dcf55ccdcd0c669627ab"},
		{strings.Repeat("a", 15), "7fff97fb902305d0008a999dcbd6bb2e8149867274cb11c3d3c8adacd6fe9583"},
		{strings.Repeat("a", 24), "7fff97fb902305d0008a999dcbd6bb2e5122abd7a60311ad4a21b1ec294439242239e35529e30afb4f"},
	} {
		want, err := hex.DecodeString(tc.sealed)
		if err != nil {
			t.Fatal(err)
		}

		sealed, err := enteSecretstreamSeal(key, header, []byte(tc.message))
		if err != nil || !bytes.Equal(sealed, want) {
			t.Errorf("seal %q = %x, %v", tc.message, sealed, err)
		}

		opened, err := enteSecretstreamOpen(key, header, want)
		if err != nil || string(opened) != tc.message {
			t.Errorf("open %q = %q, %v", tc.message, opened, err)
		}

		for i := range want {
			want[i] ^= 1
			if _, err := enteSecretstreamOpen(key, header, want); err == nil {
				t.Errorf("opened %q after changing byte %d", tc.message, i)
			}

			want[i] ^= 1
		}
	}
}

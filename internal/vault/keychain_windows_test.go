package vault_test

import (
	"bytes"
	"crypto/rand"
	"testing"

	"github.com/ayoisaiah/fob/internal/vault"
)

func TestWindowsKeychainRoundTrip(t *testing.T) {
	t.Parallel()

	kc := vault.DefaultKeychain()
	account := "fob/test/" + rand.Text()
	key := bytes.Repeat([]byte{0, 0xff}, 16)

	if err := kc.Set(account, key); err != nil {
		t.Fatal(err)
	}

	got, err := kc.Get(account)
	if err != nil || !bytes.Equal(got, key) {
		t.Errorf("credential did not round trip: %v", err)
	}

	if err := kc.Delete(account); err != nil {
		t.Fatal(err)
	}

	if _, err := kc.Get(account); err == nil {
		t.Fatal("credential still readable after deletion")
	}
}

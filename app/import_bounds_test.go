//nolint:testpackage // Exercise unexported readBounded helper.
package app

import (
	"bytes"
	"strings"
	"testing"
)

func TestReadBounded(t *testing.T) {
	t.Parallel()

	const limit = 16

	exact := bytes.Repeat([]byte("a"), limit)

	got, err := readBounded(bytes.NewReader(exact), limit)
	if err != nil {
		t.Fatalf("exact limit failed: %v", err)
	}

	if !bytes.Equal(got, exact) {
		t.Fatalf("unexpected data at exact limit: %q", got)
	}

	over := []byte("super-secret-payload-over-limit")
	if _, err := readBounded(bytes.NewReader(over), limit); err == nil {
		t.Fatal("expected error when input exceeds limit")
	} else if strings.Contains(err.Error(), "super-secret") {
		t.Fatalf("error leaked input content: %v", err)
	}
}

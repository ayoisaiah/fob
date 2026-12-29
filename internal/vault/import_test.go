//nolint:testpackage // Exercise private vault operations.
package vault

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayoisaiah/fob/internal/account"
)

func TestStageImportRenameAndStrict(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "vault.enc")

	v, err := NewVault(path, "pass")
	if err != nil {
		t.Fatal(err)
	}

	if err := v.Add(account.Entry{Issuer: oldIssuer, Secret: testSecret3}, false); err != nil {
		t.Fatal(err)
	}

	entries := []account.Entry{
		{Issuer: "new", Secret: testSecret, Period: 30, Digits: 6},
		{Issuer: oldIssuer, Secret: testSecret2, Period: 30, Digits: 6},
	}

	// Strict mode aborts without modifying memory or disk when any entry would be renamed.
	if _, err := v.Import(entries, true); !errors.Is(err, ErrImportStrict) || len(v.Items) != 1 ||
		v.Items[oldIssuer].Secret != testSecret3 {
		t.Fatalf("strict import should fail atomically: err=%v items=%d", err, len(v.Items))
	}

	// Non-strict mode imports both, renaming the colliding label to old:2.
	res, err := v.Import(entries, false)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}

	if res.Imported != 2 || len(res.Renamed) != 1 || res.Renamed[0].From != oldIssuer ||
		res.Renamed[0].To != oldIssuer+":2" {
		t.Fatalf("unexpected ImportResult: %+v", res)
	}

	if v.Items[oldIssuer+":2"].Secret != testSecret2 {
		t.Fatalf("renamed entry not stored with expected secret")
	}
}

func TestStageImportDuplicateAndRenameRules(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

	items := map[string]account.Entry{
		ghMixed:      {Issuer: ghMixed, Secret: testSecret3},
		"GitHub:ayo": {Issuer: ghMixed, Account: "ayo", Secret: testSecret4},
	}

	entries := []account.Entry{
		// Same name (no account), different secret -> GitHub:2
		{Issuer: ghMixed, Secret: testSecret2, Period: 30, Digits: 6},
		// Same name (with account), different secret -> GitHub:ayo (2)
		{
			Issuer:  ghMixed,
			Account: "ayo",
			Secret:  "KRSXG5CTMVRXEZLU",
			Period:  30,
			Digits:  6,
		},
		// Same secret under a different name -> duplicate
		{Issuer: "alias", Secret: "mzxw6ytb", Period: 30, Digits: 6},
		// Invalid secret -> left out
		{Issuer: "Broken", Secret: "!!!not-base32!!!", Period: 30, Digits: 6},
		// Valid new entry
		{
			Issuer:    "fresh",
			Secret:    testSecret,
			Period:    30,
			Digits:    6,
			PinOrder:  1,
			CreatedAt: created,
		},
	}

	res, err := stageImport(items, entries)
	if err != nil {
		t.Fatalf("stageImport failed: %v", err)
	}

	if res.Imported != 3 || res.Duplicates != 1 || len(res.Renamed) != 2 || len(res.Skipped) != 1 {
		t.Fatalf("unexpected ImportResult: %+v", res)
	}

	if res.Renamed[0].To != "GitHub:2" || res.Renamed[1].To != "GitHub:ayo (2)" {
		t.Fatalf("unexpected renames: %+v", res.Renamed)
	}

	if res.Skipped[0].Name != "Broken" || strings.Contains(res.Skipped[0].Reason, "!!!") {
		t.Fatalf("unexpected skipped entry: %+v", res.Skipped[0])
	}

	item, ok := items["fresh"]
	if !ok || !item.IsPinned() || !item.CreatedAt.Equal(created) {
		t.Fatalf("expected pinned and createdAt preserved, got %+v", item)
	}
}

func TestStageImportRenumbersImportedPins(t *testing.T) {
	t.Parallel()

	items := map[string]account.Entry{
		"Existing": {
			Issuer:   "Existing",
			Secret:   testSecret,
			Digits:   6,
			Period:   30,
			PinOrder: 2,
		},
	}

	imported := []account.Entry{
		{Issuer: "FavA", Secret: testSecret4, Digits: 6, Period: 30, PinOrder: 1},
		{Issuer: "FavB", Secret: "GEZDGNBVGY3TQOJQ", Digits: 6, Period: 30, PinOrder: 1},
		{Issuer: "Plain", Secret: "KRSXG5CTMVRXEZLU", Digits: 6, Period: 30, PinOrder: 0},
	}

	if _, err := stageImport(items, imported); err != nil {
		t.Fatalf("stageImport: %v", err)
	}

	if got := items["Existing"].PinOrder; got != 2 {
		t.Errorf("Existing PinOrder = %d, want 2", got)
	}

	if got := items["FavA"].PinOrder; got != 3 {
		t.Errorf("FavA PinOrder = %d, want 3", got)
	}

	if got := items["FavB"].PinOrder; got != 4 {
		t.Errorf("FavB PinOrder = %d, want 4", got)
	}

	if got := items["Plain"].PinOrder; got != 0 {
		t.Errorf("Plain PinOrder = %d, want 0", got)
	}
}

func TestCompareImportMatchesImport(t *testing.T) {
	const homeAccount = "home"

	t.Parallel()

	v, err := NewVault(filepath.Join(t.TempDir(), "vault.enc"), "test-pass")
	if err != nil {
		t.Fatal(err)
	}

	existing := []account.Entry{
		{Issuer: "Google", Account: homeAccount, Secret: testSecret},
		{Issuer: "AWS", Account: "production", Secret: "MFRGGZDFMZTWQ2LKNNWG23TPOBYXE43U"},
	}
	for i := range existing {
		if err := v.Add(existing[i], false); err != nil {
			t.Fatal(err)
		}
	}

	incoming := []account.Entry{
		{Issuer: "Fastmail", Account: homeAccount, Secret: "KRSXG5CTMVRXEZLUKN2XAZLSKNSWG4TFOQ"},
		{Issuer: "GitLab", Account: "work", Secret: "GEZDGNBVGY3TQOJQ"},
		{Issuer: "Google", Account: homeAccount, Secret: testSecret},
		{Issuer: "AWS", Account: "production", Secret: "NB2W45DFOIZA"},
		{Issuer: "Other", Account: "dup-secret", Secret: testSecret},
		{Issuer: "Bad", Secret: "!!!invalid!!!"},
	}

	diff, err := v.CompareImport(incoming)
	if err != nil {
		t.Fatalf("CompareImport failed: %v", err)
	}

	if diff.New != 3 || diff.Duplicates != 2 || len(diff.Renamed) != 1 || len(diff.Skipped) != 1 {
		t.Fatalf("unexpected diff counts: %+v", diff)
	}

	if diff.Renamed[0].From != "AWS:production" || diff.Renamed[0].To != "AWS:production (2)" {
		t.Fatalf("unexpected rename: %+v", diff.Renamed[0])
	}

	// Vault must remain unmodified after CompareImport.
	if len(v.List()) != 2 {
		t.Fatalf("expected vault untouched with 2 entries, got %d", len(v.List()))
	}

	res, err := v.Import(incoming, false)
	if err != nil {
		t.Fatalf("Import failed: %v", err)
	}

	if res.Imported != diff.New || res.Duplicates != diff.Duplicates ||
		len(res.Renamed) != len(diff.Renamed) || len(res.Skipped) != len(diff.Skipped) {
		t.Fatalf("Import result %+v did not match CompareImport diff %+v", res, diff)
	}
}

func TestPreviewImportIntraBatch(t *testing.T) {
	const duplicateIssuer = "dup"

	t.Parallel()

	res, err := PreviewImport([]account.Entry{
		{Issuer: duplicateIssuer, Secret: testSecret},
		{Issuer: duplicateIssuer, Secret: testSecret},
		{Issuer: duplicateIssuer, Secret: testSecret2},
		{Issuer: "bad", Secret: "!!!invalid!!!"},
	})
	if err != nil {
		t.Fatalf("PreviewImport: %v", err)
	}

	if res.Imported != 2 || res.Duplicates != 1 || len(res.Renamed) != 1 || len(res.Skipped) != 1 {
		t.Fatalf("unexpected preview result: %+v", res)
	}
}

func TestSafeEntryNameStripsControlChars(t *testing.T) {
	t.Parallel()

	cases := []struct {
		want  string
		entry account.Entry
		index int
	}{
		{
			entry: account.Entry{Issuer: "Foo\x1b[31m", Account: "bar\r\nfake"},
			index: 1,
			want:  "Foo[31m:barfake",
		},
		{
			entry: account.Entry{Issuer: "\n", Account: "bar\t"},
			index: 2,
			want:  "bar",
		},
		{
			entry: account.Entry{Issuer: "\x1b\r\n", Account: "\t"},
			index: 3,
			want:  "entry 3",
		},
	}

	for _, tc := range cases {
		if got := account.SafeEntryName(tc.entry.Issuer, tc.entry.Account, tc.index); got != tc.want {
			t.Errorf("SafeEntryName(%+v, %d) = %q, want %q", tc.entry, tc.index, got, tc.want)
		}
	}
}

func TestAddBatchRenumbersPins(t *testing.T) {
	t.Parallel()

	v, err := NewVault(filepath.Join(t.TempDir(), "vault.enc"), "test-pass")
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	const (
		keptLabel  = "Kept"
		plainLabel = "Unpinned"
	)

	if err := v.Add(account.Entry{
		Issuer:   keptLabel,
		Secret:   testSecret,
		Digits:   6,
		Period:   30,
		PinOrder: 2,
	}, false); err != nil {
		t.Fatalf("Add: %v", err)
	}

	batch := []account.Entry{
		{Issuer: "MovedA", Secret: testSecret4, Digits: 6, Period: 30, PinOrder: 2},
		{Issuer: "MovedB", Secret: testSecret2, Digits: 6, Period: 30, PinOrder: 1},
		{Issuer: plainLabel, Secret: testSecret3, Digits: 6, Period: 30, PinOrder: 0},
	}

	if err := v.AddBatch(batch); err != nil {
		t.Fatalf("AddBatch: %v", err)
	}

	for label, want := range map[string]int{
		keptLabel:  2,
		"MovedB":   3,
		"MovedA":   4,
		plainLabel: 0,
	} {
		if got := v.Items[label].PinOrder; got != want {
			t.Errorf("%s PinOrder = %d, want %d", label, got, want)
		}
	}
}

// loadOrNew opens the vault at path, or returns a new unsaved one if it does not exist.

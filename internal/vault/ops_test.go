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

func TestVault_Operations(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	vaultPath := filepath.Join(dir, "vault.enc")

	v, err := loadOrNew(vaultPath, "pass")
	if err != nil {
		t.Fatal(err)
	}

	// Invalid secret rejected and not leaked
	secretBad := "!!!!!BADSECRET"

	err = v.Add(account.Entry{
		Issuer: "test",
		Secret: secretBad,
		Digits: 6,
		Period: 30,
	}, false)
	if err == nil {
		t.Fatal("expected error for invalid secret")
	}

	if strings.Contains(err.Error(), secretBad) {
		t.Errorf("error leaked secret: %v", err)
	}

	// Add two accounts under github
	if err := v.Add(account.Entry{
		Issuer:  testIssuer,
		Account: testAccount,
		Secret:  testSecret,
		Digits:  6,
		Period:  30,
	}, false); err != nil {
		t.Fatal(err)
	}

	if err := v.Add(account.Entry{
		Issuer:  testIssuer,
		Account: "personal",
		Secret:  testSecret2,
		Digits:  6,
		Period:  30,
	}, false); err != nil {
		t.Fatal(err)
	}

	// Duplicate label without --force
	err = v.Add(account.Entry{
		Issuer:  testIssuer,
		Account: testAccount,
		Secret:  testSecret4,
		Digits:  6,
		Period:  30,
	}, false)
	if err == nil {
		t.Fatal("expected duplicate auth error")
	}

	// Duplicate secret under different label
	err = v.Add(account.Entry{
		Issuer:  testGitLab,
		Account: testAccount,
		Secret:  "jbswy3dpehpk3pxp",
		Digits:  6,
		Period:  30,
	}, false)
	if err == nil {
		t.Fatal("expected duplicate secret error")
	}

	// Overwrite with --force
	if err := v.Add(account.Entry{
		Issuer:  testIssuer,
		Account: testAccount,
		Secret:  testSecret4,
		Digits:  6,
		Period:  30,
	}, true); err != nil {
		t.Fatalf("force overwrite failed: %v", err)
	}

	// Find & List sorted order
	matches := v.Find(testIssuer)
	if len(matches) != 2 || matches[0].Label() != "github:personal" ||
		matches[1].Label() != "github:work" {
		t.Fatalf("unexpected Find results: %+v", matches)
	}

	// Remove
	if err := v.Remove("github:personal"); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}

	if len(v.List()) != 1 {
		t.Fatalf("expected 1 item after Remove, got %d", len(v.List()))
	}

	if err := v.Remove("nonexistent"); !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("expected ErrItemNotFound, got %v", err)
	}
}

func TestFindTieredExact(t *testing.T) {
	const (
		ghMixed       = "GitHub"
		ghWorkMixed   = "GitHub:work"
		ghPersonalLow = "github:personal"
		glWork        = "gitlab:work"
	)

	v := &Vault{
		Items: map[string]account.Entry{
			ghMixed:       {Issuer: ghMixed},
			ghPersonalLow: {Issuer: testIssuer, Account: "personal"},
			ghWorkMixed:   {Issuer: ghMixed, Account: testAccount},
			glWork:        {Issuer: testGitLab, Account: testAccount},
		},
	}

	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{"empty query", "   ", nil},
		{"exact label wins over issuer", ghMixed, []string{ghMixed}},
		{"case-insensitive exact label wins over issuer", testIssuer, []string{ghMixed}},
		{"exact case-sensitive label with account", ghWorkMixed, []string{ghWorkMixed}},
		{"case-insensitive label with account", "github:WORK", []string{ghWorkMixed}},
		{"case-insensitive issuer returns all sorted", "GITLAB", []string{glWork}},
		{"partial prefix does not match", "git", nil},
		{"fuzzy query does not match", "ghwk", nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			matches := v.Find(tc.query)
			if len(matches) != len(tc.want) {
				t.Fatalf(
					"Find(%q) returned %d matches (%+v), want %v",
					tc.query,
					len(matches),
					matches,
					tc.want,
				)
			}

			for i, want := range tc.want {
				if matches[i].Label() != want {
					t.Errorf("Find(%q)[%d] = %q, want %q", tc.query, i, matches[i].Label(), want)
				}
			}
		})
	}

	// Case-insensitive issuer tie returns all matching issuer accounts.
	delete(v.Items, ghMixed)

	matches := v.Find(testIssuer)
	if len(matches) != 2 || matches[0].Label() != ghWorkMixed ||
		matches[1].Label() != ghPersonalLow {
		t.Fatalf("expected both github issuer accounts sorted, got %+v", matches)
	}
}

func TestLabelLimits(t *testing.T) {
	t.Parallel()

	issuer := strings.Repeat("界", account.MaxIssuerLength)
	acct := strings.Repeat("é", account.MaxAccountLength)
	entry := account.Entry{
		Issuer:  issuer,
		Account: acct,
		Secret:  testSecret,
		Period:  30,
		Digits:  6,
	}

	v := Vault{Items: make(map[string]account.Entry)}
	if _, err := stageImport(v.Items, []account.Entry{entry}); err != nil {
		t.Fatalf("at limits: %v", err)
	}

	for _, tc := range []struct{ field, issuer, account string }{
		{"issuer", issuer + "x", acct},
		{"account", issuer, acct + "x"},
	} {
		invalid := entry
		invalid.Issuer, invalid.Account = tc.issuer, tc.account

		if err := v.Add(invalid, true); err == nil || !strings.Contains(err.Error(), tc.field) {
			t.Fatalf("add with long %s: %v", tc.field, err)
		}

		res, err := PreviewImport([]account.Entry{invalid})
		if err != nil || len(res.Skipped) != 1 ||
			!strings.Contains(res.Skipped[0].Reason, tc.field) {
			t.Fatalf("import with long %s: res=%+v err=%v", tc.field, res, err)
		}

		renamed := v.Items[entry.Label()]
		renamed.Issuer, renamed.Account = tc.issuer, tc.account

		if _, err := v.Update(entry.Label(), renamed); err == nil ||
			!strings.Contains(err.Error(), tc.field) {
			t.Fatalf("rename with long %s: %v", tc.field, err)
		}
	}
}

func TestVault_Rename(t *testing.T) {
	t.Parallel()

	vaultPath := filepath.Join(t.TempDir(), "vault.enc")

	v, err := loadOrNew(vaultPath, "secret-pass")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := v.Add(account.Entry{
		Issuer:    testIssuer,
		Account:   testAccount,
		Secret:    testSecret,
		Digits:    8,
		Period:    60,
		Algorithm: account.AlgoSHA256,
		PinOrder:  1,
		CreatedAt: created,
	}, false); err != nil {
		t.Fatalf("Add primary: %v", err)
	}

	if err := v.Add(account.Entry{
		Issuer:    "other",
		Account:   "user",
		Secret:    testSecret2,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}, false); err != nil {
		t.Fatalf("Add secondary: %v", err)
	}

	rename := func(oldKey, issuer, acct string) (account.Entry, error) {
		it, ok := v.Get(oldKey)
		if !ok {
			return account.Entry{}, ErrItemNotFound
		}

		it.Issuer = issuer
		it.Account = acct

		return v.Update(oldKey, it)
	}

	// Rename issuer and account
	renamed, err := rename("github:work", testGitLab, "personal")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}

	if renamed.Label() != "gitlab:personal" || renamed.Secret != testSecret ||
		renamed.Digits != 8 || renamed.Period != 60 ||
		renamed.Algorithm != account.AlgoSHA256 || !renamed.IsPinned() ||
		!renamed.CreatedAt.Equal(created) {
		t.Fatalf("renamed item did not preserve fields: %+v", renamed)
	}

	if _, ok := v.Get("github:work"); ok {
		t.Fatal("old key still present after rename")
	}

	// Rename to issuer-only
	renamed, err = rename("gitlab:personal", testGitLab, "")
	if err != nil {
		t.Fatalf("Rename to issuer-only: %v", err)
	}

	if renamed.Label() != testGitLab {
		t.Fatalf("expected label 'gitlab', got %q", renamed.Label())
	}

	// No-op rename to same label
	same, err := rename(testGitLab, testGitLab, "")
	if err != nil || same.Label() != testGitLab {
		t.Fatalf("same-label rename failed: %v %+v", err, same)
	}

	// Reject duplicate target
	if _, err := rename(testGitLab, "other", "user"); err == nil {
		t.Fatal("expected error renaming onto existing account")
	}

	// Reject empty issuer
	if _, err := rename(testGitLab, "   ", "user"); err == nil {
		t.Fatal("expected error for empty issuer")
	}

	// Reject missing item
	if _, err := rename("missing", "new", ""); !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("expected ErrItemNotFound, got %v", err)
	}

	// Verify persistence on reload
	reloaded, err := OpenExisting(vaultPath, "secret-pass")
	if err != nil {
		t.Fatalf("OpenExisting: %v", err)
	}

	if _, ok := reloaded.Get(testGitLab); !ok {
		t.Fatal("renamed item not persisted on disk")
	}
}

func TestVault_UpdateItem(t *testing.T) {
	t.Parallel()

	vaultPath := filepath.Join(t.TempDir(), "vault.enc")

	v, err := loadOrNew(vaultPath, "secret-pass")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	created := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	if err := v.Add(account.Entry{
		Issuer:    testIssuer,
		Account:   testAccount,
		Secret:    testSecret,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
		PinOrder:  1,
		CreatedAt: created,
	}, false); err != nil {
		t.Fatalf("Add primary: %v", err)
	}

	if err := v.Add(account.Entry{
		Issuer:    "other",
		Account:   "user",
		Secret:    testSecret2,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}, false); err != nil {
		t.Fatalf("Add secondary: %v", err)
	}

	updated, err := v.Update("github:work", account.Entry{
		Issuer:    testGitLab,
		Account:   testAccount,
		Secret:    "mzxw 6ytb",
		Digits:    8,
		Period:    60,
		Algorithm: account.AlgoSHA512,
		PinOrder:  1,
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	if updated.Label() != "gitlab:work" || updated.Secret != testSecret3 ||
		updated.Digits != 8 || updated.Period != 60 ||
		updated.Algorithm != account.AlgoSHA512 || !updated.CreatedAt.Equal(created) {
		t.Fatalf("unexpected updated item: %+v", updated)
	}

	// Duplicate secret from another item must be rejected.
	if _, err := v.Update("gitlab:work", account.Entry{
		Issuer:    testGitLab,
		Account:   testAccount,
		Secret:    testSecret2,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}); err == nil {
		t.Fatal("expected error when updating secret to match another account")
	}

	// Invalid digits must be rejected.
	if _, err := v.Update("gitlab:work", account.Entry{
		Issuer:    testGitLab,
		Account:   testAccount,
		Secret:    testSecret3,
		Digits:    9,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}); err == nil {
		t.Fatal("expected error for invalid digits")
	}
}

func TestPinOrderPersistence(t *testing.T) {
	t.Parallel()

	vaultPath := filepath.Join(t.TempDir(), "vault.enc")

	v, err := NewVault(vaultPath, "correct-horse-battery")
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	items := []account.Entry{
		{
			Issuer:    "Alpha",
			Account:   "one",
			Secret:    testSecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
			PinOrder:  1,
		},
		{
			Issuer:    "Beta",
			Account:   "two",
			Secret:    "MFRGGZDFMZTWQ2LKNNWG23TPOBYXE43U",
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
			PinOrder:  1,
		},
		{
			Issuer:    "Gamma",
			Account:   "three",
			Secret:    "KRSXG5CTMVRXEZLUKN2XAZLSKNSWG4TFOQ",
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
	}

	for i := range items {
		if err := v.Add(items[i], false); err != nil {
			t.Fatalf("Add(%s): %v", items[i].Label(), err)
		}
	}

	const (
		alpha = "Alpha:one"
		beta  = "Beta:two"
		gamma = "Gamma:three"
	)

	if err := v.SetPins([]string{beta, alpha}); err != nil {
		t.Fatalf("SetPins: %v", err)
	}

	// Pinning a new account after explicit ordering appends at the end.
	if err := v.SetPins([]string{beta, alpha, gamma}); err != nil {
		t.Fatalf("SetPins(add Gamma): %v", err)
	}

	// Unpinning clears PinOrder and compacts remaining orders.
	if err := v.SetPins([]string{beta, gamma}); err != nil {
		t.Fatalf("SetPins(remove Alpha): %v", err)
	}

	reopened, err := loadOrNew(vaultPath, "correct-horse-battery")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	cases := []struct {
		label     string
		wantPin   bool
		wantOrder int
	}{
		{beta, true, 1},
		{gamma, true, 2},
		{alpha, false, 0},
	}

	for _, tc := range cases {
		it, ok := reopened.Get(tc.label)
		if !ok {
			t.Fatalf("missing item %q", tc.label)
		}

		if it.IsPinned() != tc.wantPin || it.PinOrder != tc.wantOrder {
			t.Fatalf("%s: got pinned=%v order=%d, want pinned=%v order=%d",
				tc.label, it.IsPinned(), it.PinOrder, tc.wantPin, tc.wantOrder)
		}
	}
}

func TestUpdateLeavesMemoryUnchangedOnSaveFailure(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "vault.enc")

	v, err := NewVault(path, "pass")
	if err != nil {
		t.Fatal(err)
	}

	initial := &account.Entry{
		Issuer:    "GitHub",
		Account:   "work",
		Secret:    testSecret,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}
	if err := v.Add(*initial, false); err != nil {
		t.Fatal(err)
	}

	// Simulate an external change so save fails on every platform (including Windows/root).
	other, err := OpenExisting(path, "pass")
	if err != nil {
		t.Fatal(err)
	}

	if err := other.Add(account.Entry{
		Issuer:    "External",
		Secret:    testSecret2,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}, false); err != nil {
		t.Fatal(err)
	}

	if err := v.Add(account.Entry{
		Issuer:    "New",
		Secret:    testSecret3,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}, false); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("Add: got %v, want ErrVaultChanged", err)
	}

	if err := v.Remove("GitHub:work"); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("Remove: got %v, want ErrVaultChanged", err)
	}

	renamed := v.Items["GitHub:work"]
	renamed.Issuer = "Renamed"

	if _, err := v.Update("GitHub:work", renamed); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("Update: got %v, want ErrVaultChanged", err)
	}

	if err := v.SetPins([]string{"GitHub:work"}); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("SetPins: got %v, want ErrVaultChanged", err)
	}

	if len(v.Items) != 1 {
		t.Fatalf("expected 1 item after failed saves, got %d", len(v.Items))
	}

	got, ok := v.Items["GitHub:work"]
	if !ok || got.Issuer != "GitHub" || got.IsPinned() || got.PinOrder != 0 {
		t.Fatalf("in-memory item was mutated after failed saves: %+v", got)
	}
}

func TestRemoveBatch(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "vault.enc")

	v, err := NewVault(path, "pass")
	if err != nil {
		t.Fatal(err)
	}

	const (
		lblOne   = "one"
		lblTwo   = "two"
		lblThree = "three"
	)

	for _, e := range []account.Entry{
		{Issuer: lblOne, Secret: testSecret},
		{Issuer: lblTwo, Secret: testSecret2},
		{Issuer: lblThree, Secret: testSecret3},
	} {
		if err := v.Add(e, false); err != nil {
			t.Fatal(err)
		}
	}

	// Empty selection is a no-op.
	if err := v.RemoveBatch(nil); err != nil {
		t.Fatalf("RemoveBatch(nil): %v", err)
	}

	// Repeated label aborts the whole batch.
	if err := v.RemoveBatch([]string{lblOne, lblOne}); err == nil {
		t.Fatal("expected error for repeated label in RemoveBatch")
	}

	// Missing label aborts the whole batch.
	if err := v.RemoveBatch([]string{lblOne, "missing"}); !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("expected ErrItemNotFound, got %v", err)
	}

	if len(v.Items) != 3 {
		t.Fatalf("expected failed RemoveBatch to leave 3 items, got %d", len(v.Items))
	}

	// Valid batch removes all selected labels in one update.
	if err := v.RemoveBatch([]string{lblOne, lblThree}); err != nil {
		t.Fatalf("RemoveBatch: %v", err)
	}

	reopened, err := OpenExisting(path, "pass")
	if err != nil {
		t.Fatal(err)
	}

	if len(reopened.Items) != 1 {
		t.Fatalf("expected 1 remaining item, got %d", len(reopened.Items))
	}

	if _, ok := reopened.Get(lblTwo); !ok {
		t.Fatalf("expected %s to remain", lblTwo)
	}

	// CheckFresh detects an external modification.
	other, err := OpenExisting(path, "pass")
	if err != nil {
		t.Fatal(err)
	}

	if err := other.Remove(lblTwo); err != nil {
		t.Fatal(err)
	}

	if err := v.CheckFresh(); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("CheckFresh: got %v, want ErrVaultChanged", err)
	}
}

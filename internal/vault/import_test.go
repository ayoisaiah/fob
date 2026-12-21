//nolint:testpackage // Exercise private vault operations.
package vault

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayoisaiah/fob/internal/account"
)

func TestStageImportAtomic(t *testing.T) {
	t.Parallel()

	v := Vault{Items: map[string]account.Entry{oldIssuer: {Issuer: oldIssuer, Secret: testSecret3}}}

	entries := []account.Entry{
		{Issuer: "new", Secret: testSecret, Period: 30, Digits: 6},
		{Issuer: oldIssuer, Secret: testSecret2, Period: 30, Digits: 6},
	}
	if _, err := v.Import(entries, false); err == nil || len(v.Items) != 1 ||
		v.Items[oldIssuer].Secret != testSecret3 {
		t.Fatal("conflicting import changed vault")
	}

	v2 := map[string]account.Entry{oldIssuer: {Issuer: oldIssuer, Secret: testSecret3}}
	if _, err := stageImport(v2, entries[:1], false); err != nil || len(v2) != 2 {
		t.Fatalf("stage: %v", err)
	}
}

func TestStageImportSkipDuplicates(t *testing.T) {
	t.Parallel()

	v := Vault{Items: map[string]account.Entry{
		oldIssuer: {Issuer: oldIssuer, Secret: testSecret3},
	}}

	created := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	entries := []account.Entry{
		{
			Issuer: oldIssuer,
			Secret: testSecret2,
			Period: 30,
			Digits: 6,
		}, // duplicate label
		{
			Issuer: "alias",
			Secret: "mzxw6ytb",
			Period: 30,
			Digits: 6,
		}, // duplicate secret
		{
			Issuer:    "fresh",
			Secret:    testSecret,
			Period:    30,
			Digits:    6,
			PinOrder:  1,
			CreatedAt: created,
		}, // new
	}

	res, err := stageImport(v.Items, entries, true)
	if err != nil {
		t.Fatalf("stageImport failed: %v", err)
	}

	if res.Imported != 1 || res.Duplicates != 2 {
		t.Fatalf("unexpected ImportResult: %+v", res)
	}

	item, ok := v.Items["fresh"]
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

	if _, err := stageImport(items, imported, false); err != nil {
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

func TestCompareImport(t *testing.T) {
	v, err := NewVault(filepath.Join(t.TempDir(), "vault.enc"), "test-pass")
	if err != nil {
		t.Fatal(err)
	}

	const (
		reasonNew = "New"
		homeAcct  = "home"
	)

	existing := []account.Entry{
		{Issuer: "Google", Account: homeAcct, Secret: testSecret},
		{Issuer: "AWS", Account: "production", Secret: "MFRGGZDFMZTWQ2LKNNWG23TPOBYXE43U"},
	}
	for i := range existing {
		if err := v.Add(existing[i], false); err != nil {
			t.Fatal(err)
		}
	}

	incoming := []account.Entry{
		{Issuer: "Fastmail", Account: homeAcct, Secret: "KRSXG5CTMVRXEZLUKN2XAZLSKNSWG4TFOQ"},
		{Issuer: "GitLab", Account: "work", Secret: "GEZDGNBVGY3TQOJQ"},
		{Issuer: "Google", Account: homeAcct, Secret: testSecret},
		{Issuer: "AWS", Account: "production", Secret: "NB2W45DFOIZA"},
		{Issuer: "Other", Account: "dup-secret", Secret: testSecret},
	}

	diff, err := v.CompareImport(incoming)
	if err != nil {
		t.Fatalf("CompareImport failed: %v", err)
	}

	if diff.New != 2 || diff.Duplicates != 1 || diff.Conflicts != 2 {
		t.Fatalf("unexpected counts: %+v", diff)
	}

	want := []ImportDiffEntry{
		{Label: "Fastmail:home", Reason: reasonNew, Status: ImportStatusNew},
		{Label: "GitLab:work", Reason: reasonNew, Status: ImportStatusNew},
		{Label: "Google:home", Reason: "Already exists", Status: ImportStatusDuplicate},
		{
			Label:  "AWS:production",
			Reason: "Same label, different secret",
			Status: ImportStatusConflict,
		},
		{
			Label:  "Other:dup-secret",
			Reason: "Same secret as Google:home",
			Status: ImportStatusConflict,
		},
	}

	if len(diff.Entries) != len(want) {
		t.Fatalf("got %d entries, want %d", len(diff.Entries), len(want))
	}

	for i := range want {
		if diff.Entries[i] != want[i] {
			t.Errorf("entry %d = %+v, want %+v", i, diff.Entries[i], want[i])
		}
	}

	// Vault must remain unmodified.
	if len(v.List()) != 2 {
		t.Fatalf("expected vault untouched with 2 entries, got %d", len(v.List()))
	}
}

func TestBatchImportMatcher(t *testing.T) {
	t.Parallel()

	const (
		alphaLabel       = "alpha"
		midLabel         = "mid"
		zetaLabel        = "zeta"
		existingLabel    = "existing"
		labelOwnerLabel  = "label-owner"
		secretOwnerLabel = "secret-owner"
	)

	t.Run("duplicate stored secrets resolve to smallest label", func(t *testing.T) {
		t.Parallel()

		v := &Vault{
			Items: map[string]account.Entry{
				zetaLabel:  {Issuer: zetaLabel, Secret: testSecret},
				alphaLabel: {Issuer: alphaLabel, Secret: testSecret},
				midLabel:   {Issuer: midLabel, Secret: testSecret},
			},
		}

		incoming := []account.Entry{
			{Issuer: "unrelated", Secret: testSecret},
		}

		for range 10 {
			diff, err := v.CompareImport(incoming)
			if err != nil {
				t.Fatalf("CompareImport: %v", err)
			}

			if len(diff.Entries) != 1 || diff.Entries[0].Reason != "Same secret as "+alphaLabel {
				t.Fatalf(
					"expected deterministic match against %s, got %+v",
					alphaLabel,
					diff.Entries,
				)
			}

			itemsCopy := map[string]account.Entry{
				zetaLabel:  {Issuer: zetaLabel, Secret: testSecret},
				alphaLabel: {Issuer: alphaLabel, Secret: testSecret},
				midLabel:   {Issuer: midLabel, Secret: testSecret},
			}

			_, err = stageImport(itemsCopy, incoming, false)
			if err == nil || !strings.Contains(err.Error(), alphaLabel) {
				t.Fatalf("expected duplicate secret error citing %s, got %v", alphaLabel, err)
			}
		}
	})

	t.Run("rejected entries do not pollute batch index", func(t *testing.T) {
		t.Parallel()

		v := &Vault{
			Items: map[string]account.Entry{
				existingLabel: {Issuer: existingLabel, Secret: testSecret},
			},
		}

		incoming := []account.Entry{
			{Issuer: existingLabel, Secret: testSecret2}, // conflict: label exists
			{
				Issuer: "fresh",
				Secret: testSecret2,
			}, // new: rejected entry must not claim testSecret2
		}

		diff, err := v.CompareImport(incoming)
		if err != nil {
			t.Fatalf("CompareImport: %v", err)
		}

		if diff.New != 1 || diff.Conflicts != 1 || diff.Duplicates != 0 {
			t.Fatalf("unexpected diff counts: %+v", diff)
		}

		if diff.Entries[1].Status != ImportStatusNew {
			t.Fatalf("expected fresh entry to be new, got %+v", diff.Entries[1])
		}

		itemsCopy := map[string]account.Entry{
			existingLabel: {Issuer: existingLabel, Secret: testSecret},
		}

		res, err := stageImport(itemsCopy, incoming, true)
		if err != nil {
			t.Fatalf("stageImport: %v", err)
		}

		if res.Imported != 1 || res.Duplicates != 1 {
			t.Fatalf("unexpected import result: %+v", res)
		}

		if _, ok := itemsCopy["fresh"]; !ok {
			t.Fatal("expected fresh entry to be imported")
		}
	})

	t.Run("label collision takes precedence over secret collision", func(t *testing.T) {
		t.Parallel()

		v := &Vault{
			Items: map[string]account.Entry{
				labelOwnerLabel:  {Issuer: labelOwnerLabel, Secret: testSecret},
				secretOwnerLabel: {Issuer: secretOwnerLabel, Secret: testSecret2},
			},
		}

		incoming := []account.Entry{
			{Issuer: labelOwnerLabel, Secret: testSecret2},
		}

		diff, err := v.CompareImport(incoming)
		if err != nil {
			t.Fatalf("CompareImport: %v", err)
		}

		if diff.Entries[0].Status != ImportStatusConflict ||
			diff.Entries[0].Reason != "Same label, different secret" {
			t.Fatalf("expected label-first conflict, got %+v", diff.Entries[0])
		}

		itemsCopy := map[string]account.Entry{
			labelOwnerLabel:  {Issuer: labelOwnerLabel, Secret: testSecret},
			secretOwnerLabel: {Issuer: secretOwnerLabel, Secret: testSecret2},
		}

		_, err = stageImport(itemsCopy, incoming, false)
		if err == nil || err.Error() != "OTP entry 1: duplicate account label" {
			t.Fatalf("expected duplicate account label error, got %v", err)
		}
	})

	t.Run(
		"intra-batch repeats and invalid final entry leave vault and disk unchanged",
		func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "vault.enc")

			v, err := NewVault(path, "pass")
			if err != nil {
				t.Fatal(err)
			}

			if err := v.Add(account.Entry{Issuer: "seed", Secret: testSecret3}, false); err != nil {
				t.Fatal(err)
			}

			// Intra-batch repeat on empty preview.
			res, err := PreviewImport([]account.Entry{
				{Issuer: "dup", Secret: testSecret},
				{Issuer: "dup", Secret: testSecret},
			}, true)
			if err != nil {
				t.Fatalf("PreviewImport: %v", err)
			}

			if res.Imported != 1 || res.Duplicates != 1 {
				t.Fatalf("unexpected preview result: %+v", res)
			}

			// Valid entry followed by invalid final entry must fail atomically.
			_, err = v.Import([]account.Entry{
				{Issuer: "first", Secret: testSecret},
				{Issuer: "bad", Secret: "!!!invalid!!!"},
			}, true)
			if err == nil || !strings.Contains(err.Error(), "OTP entry 2:") {
				t.Fatalf("expected error on entry 2, got %v", err)
			}

			if len(v.Items) != 1 {
				t.Fatalf("expected in-memory vault unchanged with 1 item, got %d", len(v.Items))
			}

			reopened, err := OpenExisting(path, "pass")
			if err != nil {
				t.Fatal(err)
			}

			if len(reopened.Items) != 1 {
				t.Fatalf(
					"expected on-disk vault unchanged with 1 item, got %d",
					len(reopened.Items),
				)
			}
		},
	)
}

// loadOrNew opens the vault at path, or returns a new unsaved one if it does not exist.

//nolint:testpackage // Exercise private TUI model state.
package app

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otpauth"
	"github.com/ayoisaiah/fob/internal/vault"
)

func newEditTestModel(t *testing.T, items []account.Entry) *tuiModel {
	t.Helper()

	v, err := vault.NewVault(t.TempDir()+"/vault.enc", "test-pass")
	if err != nil {
		t.Fatal(err)
	}

	for i := range items {
		if err := v.Add(items[i], false); err != nil {
			t.Fatal(err)
		}
	}

	m := newTUIModel(v.List())
	m.unlocked = v

	return m
}

func TestTUIEditLabelLimits(t *testing.T) {
	item := account.Entry{
		Issuer:  strings.Repeat("x", account.MaxIssuerLength),
		Account: strings.Repeat("y", account.MaxAccountLength),
		Secret:  testTUISecret, Digits: 6, Period: 1234567, Algorithm: account.AlgoSHA1,
	}
	m := newEditTestModel(t, []account.Entry{item})
	m.startEdit()
	m.edit.issuer.SetValue(strings.Repeat("x", account.MaxIssuerLength+1))
	m.edit.account.SetValue(strings.Repeat("y", account.MaxAccountLength+1))
	m.submitEdit()

	if m.screen != screenEdit || !strings.Contains(m.edit.err, "issuer") {
		t.Fatal("expected overlong issuer to block save")
	}

	m.edit.issuer.SetValue(testGitHubName)
	m.submitEdit()

	if m.screen != screenEdit || !strings.Contains(m.edit.err, "account") {
		t.Fatal("expected overlong account to block save")
	}

	m.edit.account.SetValue(testWorkAccount)
	m.submitEdit()

	if m.screen == screenEdit || m.accounts[0].Period != item.Period {
		t.Fatal("expected corrected labels to save with unchanged period")
	}
}

func TestTUIEditView(t *testing.T) {
	items := []account.Entry{
		{
			Issuer:    testGitHubIssuer,
			Account:   testWorkAccount,
			Secret:    testTUISecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
			PinOrder:  1,
		},
		testTOTPEntry("aws", "root", testCopySecret),
	}

	m := newEditTestModel(t, items)

	// Press 'e' to open the full edit view for the selected pinned item ("github:work").
	_, _ = m.Update(tea.KeyPressMsg{Code: 'e', Text: "e"})
	if m.screen != screenEdit || m.edit == nil || m.edit.target != testGitHubWork {
		t.Fatalf(
			"expected edit view for github:work, got editing=%v edit=%+v",
			m.screen == screenEdit,
			m.edit,
		)
	}

	view := ansi.Strip(m.View().Content)
	for _, want := range []string{"Edit Account", "Issuer", "Account", "Secret", "Algorithm", "Digits", "Period (s)", "ctrl+r show"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected %q in edit view, got:\n%s", want, view)
		}
	}

	// Secret should be masked by default, and ctrl+r should reveal it.
	if strings.Contains(view, testTUISecret) {
		t.Fatal("expected secret to be masked by default in edit view")
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})

	revealed := ansi.Strip(m.View().Content)
	if !strings.Contains(revealed, testTUISecret) || !strings.Contains(revealed, "ctrl+r hide") {
		t.Fatalf("expected secret revealed after ctrl+r, got:\n%s", revealed)
	}

	// Pressing esc cancels without modifying accounts.
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.screen == screenEdit || m.edit != nil {
		t.Fatal("expected esc to exit edit view")
	}

	// Re-open edit view and update every field.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'e', Text: "e"})
	m.edit.issuer.SetValue("gitlab")
	m.edit.account.SetValue("personal")
	m.edit.secret.SetValue("GEZDGNBVGY3TQOJQ")

	// Tab to Algorithm (issuer -> account -> secret -> algorithm) and cycle to SHA256.
	for range 3 {
		_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyRight})

	// Tab to Digits and cycle to 7, then 8.
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyRight})

	// Tab to Period and set to 60.
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m.edit.period.SetValue("60")

	// Focusing a sensitive OTP setting should display the warning.
	warnView := ansi.Strip(m.View().Content)
	if !strings.Contains(warnView, "changing these may break codes") {
		t.Fatalf(
			"expected OTP settings warning when sensitive field focused/modified, got:\n%s",
			warnView,
		)
	}

	// Try colliding with existing account "aws:root" first to verify error handling.
	m.edit.issuer.SetValue("aws")
	m.edit.account.SetValue("root")
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	// First enter asks for confirmation on sensitive OTP changes; second enter hits duplicate check.
	if m.screen != screenEdit || !m.edit.confirmSensitive {
		t.Fatalf(
			"expected confirmation prompt for modified OTP settings, got editing=%v confirm=%v",
			m.screen == screenEdit,
			m.edit.confirmSensitive,
		)
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.screen != screenEdit || !strings.Contains(m.edit.err, "already exists") {
		t.Fatalf(
			"expected duplicate error in edit view, got editing=%v err=%q",
			m.screen == screenEdit,
			m.edit.err,
		)
	}

	// Fix label and save (requires confirmation since OTP settings were modified).
	m.edit.issuer.SetValue("gitlab")
	m.edit.account.SetValue("personal")
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.screen != screenEdit || !m.edit.confirmSensitive {
		t.Fatal("expected confirmation prompt before saving modified OTP settings")
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.screen == screenEdit || m.edit != nil {
		t.Fatal("expected edit view to close after confirmation")
	}

	if !m.isPinned("gitlab:personal") || m.isPinned(testGitHubWork) {
		t.Fatal("expected pin to follow edited account")
	}

	if !m.mixedPeriods {
		t.Fatal("expected mixedPeriods to become true after changing period to 60s")
	}

	sel := m.rows[m.cursor].item
	if sel == nil || sel.Label() != "gitlab:personal" || sel.Secret != "GEZDGNBVGY3TQOJQ" ||
		sel.Algorithm != account.AlgoSHA256 || sel.Digits != 8 || sel.Period != 60 {
		t.Fatalf("expected all edited fields to be saved, got %+v", sel)
	}
}

func TestTUIAddManualAndValidation(t *testing.T) {
	items := []account.Entry{
		testTOTPEntry(testGitHubName, testWorkAccount, testTUISecret),
	}

	m := newEditTestModel(t, items)
	m.readEnrollClip = func() (*account.Entry, error) { return nil, otpauth.ErrClipboardEmpty }
	m.settings.defaults = account.Entry{
		Algorithm: account.AlgoSHA256,
		Digits:    8,
		Period:    60,
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if m.screen != screenEdit || m.edit == nil || !m.edit.creating || m.edit.fromClipboard {
		t.Fatalf("expected add form in manual mode, got screen=%v edit=%+v", m.screen, m.edit)
	}

	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "Add Account") {
		t.Fatalf("expected Add Account title, got:\n%s", view)
	}

	if got := editAlgorithms[m.edit.algoIdx]; got != account.AlgoSHA256 {
		t.Fatalf("expected default algo SHA256, got %v", got)
	}

	if got := m.edit.digits; got != 8 {
		t.Fatalf("expected default digits 8, got %d", got)
	}

	if got := m.edit.period.Value(); got != "60" {
		t.Fatalf("expected default period 60, got %q", got)
	}

	// Empty issuer fails validation.
	m.submitEdit()

	if m.screen != screenEdit || m.edit.err == "" {
		t.Fatal("expected empty issuer to fail validation")
	}

	// Duplicate label fails via vault.Add.
	m.edit.issuer.SetValue(testGitHubName)
	m.edit.account.SetValue(testWorkAccount)
	m.edit.secret.SetValue(testCopySecret)
	m.submitEdit()

	if m.screen != screenEdit || !strings.Contains(m.edit.err, "already exists") {
		t.Fatalf("expected duplicate label error, got screen=%v err=%q", m.screen, m.edit.err)
	}

	// Duplicate secret fails via vault.Add.
	m.edit.issuer.SetValue("GitLab")
	m.edit.account.SetValue("ops")
	m.edit.secret.SetValue(testTUISecret)
	m.submitEdit()

	if m.screen != screenEdit || !strings.Contains(m.edit.err, "secret key already exists") {
		t.Fatalf("expected duplicate secret error, got screen=%v err=%q", m.screen, m.edit.err)
	}

	// Valid manual account saves directly without sensitive-confirm double-enter.
	m.edit.secret.SetValue(testCopySecret)
	m.submitEdit()

	if m.screen != screenList || m.edit != nil {
		t.Fatalf("expected save to return to list, got screen=%v edit=%v", m.screen, m.edit)
	}

	if len(m.accounts) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(m.accounts))
	}

	if m.toast != "✓ Added GitLab:ops" {
		t.Fatalf("unexpected toast %q", m.toast)
	}

	if _, ok := m.unlocked.Get("GitLab:ops"); !ok {
		t.Fatal("expected GitLab:ops saved in vault")
	}

	// Pressing esc cancels add without modifying the vault.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.screen != screenList || m.edit != nil || len(m.accounts) != 2 {
		t.Fatalf("expected esc to cancel add, got screen=%v len=%d", m.screen, len(m.accounts))
	}
}

func TestTUIAddFromClipboard(t *testing.T) {
	m := newEditTestModel(t, nil)
	m.readEnrollClip = func() (*account.Entry, error) {
		return &account.Entry{
			Issuer:    "Fastmail",
			Account:   "admin@example.com",
			Secret:    testCopySecret,
			Algorithm: account.AlgoSHA512,
			Digits:    8,
			Period:    60,
		}, nil
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if m.screen != screenEdit || m.edit == nil || !m.edit.creating || !m.edit.fromClipboard {
		t.Fatalf("expected clipboard-prefilled add form, got screen=%v edit=%+v", m.screen, m.edit)
	}

	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "From clipboard") {
		t.Fatalf("expected clipboard subtitle, got:\n%s", view)
	}

	if strings.Contains(view, "changing these may break codes") {
		t.Fatalf("did not expect edit OTP warning in add mode, got:\n%s", view)
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != screenList || len(m.accounts) != 1 ||
		m.accounts[0].Label() != "Fastmail:admin@example.com" {
		t.Fatalf(
			"expected enter to save clipboard entry, got screen=%v accounts=%+v",
			m.screen,
			m.accounts,
		)
	}

	// Clipboard migration error opens manual form with error displayed.
	m.readEnrollClip = func() (*account.Entry, error) {
		return nil, otpauth.ErrMigrationURI
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if m.screen != screenEdit || m.edit == nil || !m.edit.creating || m.edit.fromClipboard {
		t.Fatalf(
			"expected manual add form on migration URI, got screen=%v edit=%+v",
			m.screen,
			m.edit,
		)
	}

	if !strings.Contains(m.edit.err, otpauth.ErrMigrationURI.Error()) {
		t.Fatalf("expected migration URI error, got %q", m.edit.err)
	}
}

func TestTUIDeleteConfirmation(t *testing.T) {
	items := []account.Entry{
		testTOTPEntry("Alpha", "one", testTUISecret),
		testTOTPEntry("Beta", "two", testCopySecret),
	}

	m := newEditTestModel(t, items)

	// Open confirmation with d; cancel with n.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	if m.screen != screenDelete || m.confirmDelete == nil || m.confirmDelete.label != "Alpha:one" {
		t.Fatalf(
			"expected delete confirmation for Alpha:one, got screen=%v del=%+v",
			m.screen,
			m.confirmDelete,
		)
	}

	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "Remove authenticator 'Alpha:one'?") ||
		!strings.Contains(view, "This cannot be undone.") {
		t.Fatalf("unexpected delete confirmation view:\n%s", view)
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if m.screen != screenList || m.confirmDelete != nil || len(m.accounts) != 2 {
		t.Fatalf("expected n to cancel delete, got screen=%v len=%d", m.screen, len(m.accounts))
	}

	// Open confirmation with d; cancel with esc.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.screen != screenList || m.confirmDelete != nil || len(m.accounts) != 2 {
		t.Fatalf("expected esc to cancel delete, got screen=%v len=%d", m.screen, len(m.accounts))
	}

	// Confirm with y removes Alpha:one and selects adjacent Beta:two.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})

	_, _ = m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if m.screen != screenList || m.confirmDelete != nil {
		t.Fatalf(
			"expected return to list after delete, got screen=%v del=%+v",
			m.screen,
			m.confirmDelete,
		)
	}

	if len(m.accounts) != 1 || m.accounts[0].Label() != "Beta:two" {
		t.Fatalf("expected only Beta:two remaining, got %+v", m.accounts)
	}

	if m.toast != "✓ Removed Alpha:one" {
		t.Fatalf("unexpected toast %q", m.toast)
	}

	if m.rows[m.cursor].item == nil || m.rows[m.cursor].item.Label() != "Beta:two" {
		t.Fatalf("expected cursor on Beta:two, got %+v", m.rows[m.cursor].item)
	}

	// Confirm last remaining account with enter leaves empty vault cleanly.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.accounts) != 0 || len(m.rows) != 0 {
		t.Fatalf(
			"expected empty vault after removing last account, got %d accounts",
			len(m.accounts),
		)
	}

	// Pressing d on an empty vault is a safe no-op.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	if m.screen != screenList || m.confirmDelete != nil {
		t.Fatalf("expected d on empty vault to be a no-op, got screen=%v", m.screen)
	}
}

func TestTUIAddDeleteIgnoredInSearchAndHelpListsKeys(t *testing.T) {
	items := []account.Entry{
		testTOTPEntry(testGitHubName, testWorkAccount, testTUISecret),
	}

	m := newEditTestModel(t, items)
	m.readEnrollClip = func() (*account.Entry, error) { return nil, otpauth.ErrClipboardEmpty }

	// Search mode treats a and d as query text.
	_, _ = m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	_, _ = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})

	_, _ = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	if m.screen != screenList || m.query.Value() != "ad" {
		t.Fatalf(
			"expected search query 'ad' on list screen, got screen=%v query=%q",
			m.screen,
			m.query.Value(),
		)
	}

	// Full help lists both add and delete bindings.
	m.help.ShowAll = true

	helpText := ansi.Strip(m.help.View(&keys))
	if !strings.Contains(helpText, "add") || !strings.Contains(helpText, "delete") {
		t.Fatalf("expected full help to list add and delete, got:\n%s", helpText)
	}
}

func TestTUILockClearsDeleteAndPreservesEnrollHook(t *testing.T) {
	items := []account.Entry{
		testTOTPEntry(testGitHubName, testWorkAccount, testTUISecret),
	}

	called := false
	m := newEditTestModel(t, items)
	m.readEnrollClip = func() (*account.Entry, error) {
		called = true
		return nil, otpauth.ErrClipboardEmpty
	}

	m.startDelete()
	m.lock()

	if m.screen != screenLocked || m.confirmDelete != nil {
		t.Fatalf(
			"expected lock to clear confirmDelete, got screen=%v del=%+v",
			m.screen,
			m.confirmDelete,
		)
	}

	if m.readEnrollClip == nil {
		t.Fatal("expected lock to preserve readEnrollClip")
	}

	_, _ = m.readEnrollClip()

	if !called {
		t.Fatal("expected preserved readEnrollClip hook to be called")
	}
}

func TestSchemeForms(t *testing.T) {
	for _, entry := range []account.Entry{
		{Type: account.TypeHOTP, Counter: 42, Secret: testCopySecret},
		{Type: account.TypeSteam, Secret: testCopySecret},
		{Type: account.TypeYandex, PIN: "0123", Secret: "GEZDGNBVGY3TQOJQGEZDGNBVGY"},
	} {
		t.Run(string(entry.Type), func(t *testing.T) {
			m := newEditTestModel(t, nil)
			entry.Issuer = testGitHubIssuer
			m.readEnrollClip = func() (*account.Entry, error) { return &entry, nil }
			m.startAdd()
			m.submitEdit()

			if m.edit != nil {
				t.Fatal(m.edit.err)
			}

			m.startEdit()
			m.edit.issuer.SetValue("Renamed")
			m.submitEdit()

			if m.edit != nil {
				t.Fatalf("label edit failed: %s", m.edit.err)
			}

			entry.Issuer = "Renamed"
			if err := entry.Normalize(); err != nil {
				t.Fatal(err)
			}

			got, ok := m.unlocked.Get(entry.Label())

			entry.CreatedAt = got.CreatedAt
			if !ok || got != entry {
				t.Fatal("scheme settings changed")
			}
		})
	}
}

func TestEditSchemeFields(t *testing.T) {
	m := newEditTestModel(
		t,
		[]account.Entry{{Issuer: testGitHubIssuer, Secret: "GEZDGNBVGY3TQOJQGEZDGNBVGY"}},
	)
	m.startEdit()
	ed := m.edit
	ed.setFocus(editFieldType)
	ed.cycleSelector(1)
	ed.moveFocus(-1)

	if ed.scheme.Type != account.TypeHOTP || ed.activeInput() != &ed.period {
		t.Fatal("expected counter field")
	}

	ed.period.SetValue("-1")
	m.submitEdit()

	if ed.err == "" || ed.confirmSensitive {
		t.Fatal("accepted invalid counter")
	}

	ed.period.SetValue("42")
	m.submitEdit()

	if !ed.confirmSensitive || m.accounts[0].Type != account.TypeTOTP {
		t.Fatal("type change did not require confirmation")
	}

	m.submitEdit()

	if m.accounts[0].Counter != 42 || m.accounts[0].Type != account.TypeHOTP {
		t.Fatal("HOTP counter lost")
	}

	m.startEdit()
	ed = m.edit
	ed.setFocus(editFieldType)
	ed.cycleSelector(1)
	ed.cycleSelector(1)
	ed.moveFocus(1)

	if ed.activeInput() != &ed.pin {
		t.Fatal("expected PIN field")
	}

	ed.pin.SetValue("0192")

	if strings.Contains(ansi.Strip(m.editView()), "0192") {
		t.Fatal("PIN exposed")
	}

	m.submitEdit()
	m.submitEdit()

	if m.accounts[0].PIN != "0192" || m.accounts[0].Counter != 0 || m.accounts[0].Digits != 8 {
		t.Fatal("wrong Yandex settings")
	}

	m.startEdit()
	m.edit.pin.SetValue("0000")
	m.submitEdit()

	if m.edit == nil || !m.edit.confirmSensitive {
		t.Fatal("PIN edit was not confirmed")
	}
}

func TestRecomputePeriodsHOTP(t *testing.T) {
	t.Parallel()

	hotp := account.Entry{
		Issuer:    "Token",
		Secret:    testCopySecret,
		Type:      account.TypeHOTP,
		Counter:   5,
		Digits:    6,
		Algorithm: account.AlgoSHA1,
	}
	totp30 := account.Entry{
		Issuer:    "Svc30",
		Secret:    testCopySecret,
		Type:      account.TypeTOTP,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}
	totp60 := account.Entry{
		Issuer:    "Svc60",
		Secret:    testCopySecret,
		Type:      account.TypeTOTP,
		Digits:    6,
		Period:    60,
		Algorithm: account.AlgoSHA1,
	}

	cases := []struct {
		name      string
		items     []account.Entry
		wantShare int
		wantMixed bool
		wantTimer bool
	}{
		{"empty vault", nil, 30, false, true},
		{"hotp only", []account.Entry{hotp}, 0, false, false},
		{"hotp and 30s", []account.Entry{hotp, totp30}, 30, false, true},
		{"hotp and 60s", []account.Entry{hotp, totp60}, 60, false, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newTUIModel(tc.items)
			if m.sharedPeriod != tc.wantShare || m.mixedPeriods != tc.wantMixed {
				t.Fatalf(
					"sharedPeriod=%d mixedPeriods=%v; want %d %v",
					m.sharedPeriod,
					m.mixedPeriods,
					tc.wantShare,
					tc.wantMixed,
				)
			}

			gotTimer := m.headerTimer(10) != ""
			if gotTimer != tc.wantTimer {
				t.Fatalf("headerTimer visible=%v, want %v", gotTimer, tc.wantTimer)
			}
		})
	}
}

func TestApplyThemeRestylesAllEditInputs(t *testing.T) {
	t.Parallel()

	m := newTUIModel([]account.Entry{
		{
			Issuer:    "GitHub",
			Secret:    testCopySecret,
			Period:    30,
			Digits:    6,
			Algorithm: account.AlgoSHA1,
		},
	})
	m.startEdit()
	m.applyTheme(false)

	wantBG := m.theme.panel
	for name, in := range map[string]textinput.Model{
		"issuer":  m.edit.issuer,
		"account": m.edit.account,
		"secret":  m.edit.secret,
		"period":  m.edit.period,
		"pin":     m.edit.pin,
	} {
		if got := in.Styles().Focused.Text.GetBackground(); got != wantBG {
			t.Errorf("%s focused text background = %v, want %v", name, got, wantBG)
		}
	}
}

func TestEditConfirmationFitsNarrowTerminal(t *testing.T) {
	t.Parallel()

	m := newTUIModel(
		[]account.Entry{
			{
				Issuer:    testGitHubIssuer,
				Secret:    testCopySecret,
				Period:    30,
				Digits:    6,
				Algorithm: account.AlgoSHA1,
			},
		},
	)
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 20})
	m.startEdit()
	m.edit.period.SetValue("60")
	m.submitEdit()
	view := m.View().Content
	assertFitsTerminal(t, view, 40, 20)

	if !strings.Contains(ansi.Strip(view), "confirm") {
		t.Fatal("missing sensitive edit confirmation")
	}
}

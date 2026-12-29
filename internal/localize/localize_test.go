//nolint:testpackage // Access package-level bundle directly.
package localize

import (
	"maps"
	"slices"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

func flattenTOMLKeys(m map[string]any, prefix string, out map[string]bool) {
	for k, v := range m {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}

		if sub, ok := v.(map[string]any); ok {
			flattenTOMLKeys(sub, key, out)
			continue
		}

		out[key] = true
	}
}

func TestAllLocalesHaveFullParityWithEnglish(t *testing.T) {
	t.Parallel()

	entries, err := i18nFS.ReadDir("i18n")
	if err != nil {
		t.Fatalf("read i18n dir: %v", err)
	}

	readKeys := func(name string) map[string]bool {
		t.Helper()

		data, err := i18nFS.ReadFile("i18n/" + name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}

		var raw map[string]any
		if err := toml.Unmarshal(data, &raw); err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}

		keys := make(map[string]bool)
		flattenTOMLKeys(raw, "", keys)

		return keys
	}

	enKeys := readKeys("en.toml")

	for _, entry := range entries {
		name := entry.Name()
		if name == "en.toml" {
			continue
		}

		locKeys := readKeys(name)
		for _, k := range slices.Sorted(maps.Keys(enKeys)) {
			if !locKeys[k] {
				t.Errorf("%s missing key %q present in en.toml", name, k)
			}
		}

		for _, k := range slices.Sorted(maps.Keys(locKeys)) {
			if !enKeys[k] {
				t.Errorf("%s has extra key %q not in en.toml", name, k)
			}
		}
	}
}

func TestAllLocalesHaveRequiredMessages(t *testing.T) {
	t.Parallel()

	locales := []string{"en", "ar", "de", "es", "fr", "pt", "ru", "vi", "zh"}

	ids := []string{
		"tui.help.move",
		"tui.help.top",
		"tui.help.bottom",
		"tui.help.search",
		"tui.help.copy",
		"tui.help.copy_quit",
		"tui.help.next",
		"tui.help.pin",
		"tui.help.pin_unpin",
		"tui.help.edit",
		"tui.help.lock",
		"tui.help.vaults",
		"tui.help.privacy",
		"tui.help.help",
		"tui.help.quit",
		"tui.help.clear_leave",
		"tui.header.vault",
		"tui.header.timer_30s",
		"tui.columns.issuer",
		"tui.columns.account",
		"tui.columns.code",
		"tui.columns.next",
		"tui.group.pinned",
		"tui.group.matches",
		"tui.group.all",
		"tui.search.placeholder",
		"tui.detail.type",
		"tui.detail.period",
		"tui.detail.counter",
		"tui.detail.digits",
		"tui.detail.algorithm",
		"tui.toast.generate_error",
		"tui.toast.clipboard_unavailable",
		"tui.toast.pin_error",
		"tui.toast.clipboard_clear_error",
		"tui.toast.privacy_selected",
		"tui.toast.privacy_hidden",
		"tui.toast.privacy_off",
		"tui.lock.password_prompt",
		"tui.lock.hint",
		"tui.lock.open_error",
		"tui.lock.auth_error",
		"tui.vaults.title",
		"tui.vaults.current",
		"tui.vaults.list_error",
		"tui.vaults.switch",
		"tui.vaults.unlock",
		"tui.vaults.back",
		"tui.edit.title",
		"tui.edit.issuer_placeholder",
		"tui.edit.account_placeholder",
		"tui.edit.secret_placeholder",
		"tui.edit.issuer_empty",
		"tui.edit.period_invalid",
		"tui.edit.show",
		"tui.edit.hide",
		"tui.edit.otp_settings",
		"tui.edit.otp_warning",
		"tui.edit.issuer",
		"tui.edit.account",
		"tui.edit.secret",
		"tui.edit.algorithm",
		"tui.edit.digits",
		"tui.edit.period",
		"tui.edit.select",
		"tui.edit.save",
		"tui.edit.cancel",
		"tui.edit.confirm_sensitive",
	}

	const (
		keyLabel   = "Label"
		keySeconds = "Seconds"
		keyVault   = "Vault"
		labelGH    = "GitHub"
	)

	testBundle := i18n.NewBundle(language.English)
	testBundle.RegisterUnmarshalFunc("toml", toml.Unmarshal)

	for _, lang := range locales {
		if err := loadMessageFile(testBundle, lang); err != nil {
			t.Fatalf("load locale %q: %v", lang, err)
		}
	}

	for _, lang := range locales {
		loc := i18n.NewLocalizer(testBundle, lang)

		for _, id := range ids {
			got, err := loc.Localize(&i18n.LocalizeConfig{MessageID: id})
			if err != nil || got == "" {
				t.Errorf("locale %q missing or empty message %q: %v", lang, id, err)
			}
		}

		for _, tc := range []struct {
			data map[string]any
			id   string
		}{
			{id: "tui.toast.copied", data: map[string]any{keyLabel: labelGH}},
			{
				id:   "tui.toast.copied_valid_for",
				data: map[string]any{keyLabel: labelGH, keySeconds: 15},
			},
			{
				id:   "tui.toast.copied_valid_in",
				data: map[string]any{keyLabel: labelGH, keySeconds: 5},
			},
			{id: "tui.toast.waiting_next", data: map[string]any{keySeconds: 3}},
			{id: "tui.status.seconds_left", data: map[string]any{keySeconds: 15}},
			{id: "tui.status.no_match", data: map[string]any{"Query": `"git"`}},
			{id: "tui.status.no_authenticators", data: map[string]any{"Cmd": "fob new"}},
			{id: "tui.header.accounts", data: map[string]any{"Total": 3, "Pinned": 1}},
			{id: "tui.detail.next", data: map[string]any{"Code": "123 456"}},
			{id: "tui.lock.status_min", data: map[string]any{"Minutes": 5}},
			{id: "tui.lock.status_sec", data: map[string]any{keySeconds: 30}},
			{id: "tui.lock.title", data: map[string]any{keyVault: "default"}},
			{id: "tui.vaults.missing", data: map[string]any{keyVault: "work"}},
			{id: "tui.vaults.switched", data: map[string]any{keyVault: "work"}},
		} {
			got, err := loc.Localize(&i18n.LocalizeConfig{
				MessageID:    tc.id,
				TemplateData: tc.data,
			})
			if err != nil || got == "" {
				t.Errorf("locale %q failed template %q: %v", lang, tc.id, err)
			}
		}
	}
}

func TestActiveLanguage(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  string
		want string
	}{
		{name: "empty", env: "", want: "en"},
		{name: "plain", env: "ja", want: "ja"},
		{name: "region", env: "pt_BR", want: "pt"},
		{name: "encoding", env: "de.UTF-8", want: "de"},
		{name: "region and encoding", env: "zh_CN.UTF-8", want: "zh"},
		{name: "modifier", env: "es_ES@euro", want: "es"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LC_ALL", "")
			t.Setenv("LC_MESSAGES", "")
			t.Setenv("LANG", tc.env)

			if got := activeLanguage(); got != tc.want {
				t.Fatalf("activeLanguage() with LANG=%q = %q, want %q", tc.env, got, tc.want)
			}
		})
	}
}
